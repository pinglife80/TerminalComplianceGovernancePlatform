package journey

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/l3"
)

// PersistRecord 是演示旅程产生的区域持久化记录。
// 只包含 L3 明文的短暂输入，持久化时立即加密，不在库内保留明文。
type PersistRecord struct {
	TenantID     string
	RegionID     string
	DeviceIDHash string
	Hostname     string
	IP           string
	MAC          string
	HostnameHMAC []byte
	IPHMAC       []byte
	ResultID     string
	CommandID    string
	ActionType   string
	Target       string
	ActionState  string
	RuleVersion  string
	Reason       string
	RequestedBy  string
	OccurredAt   time.Time
}

// Persister 将旅程结果写入区域库，供门户设备、检测结果、处置与审计页面联合验证。
type Persister interface {
	Persist(ctx context.Context, record PersistRecord) error
}

// PostgresPersister 使用区域 PostgreSQL 事务持久化设备、检测结果关联与处置指令。
type PostgresPersister struct {
	pool    *pgxpool.Pool
	cipher  *l3.EnvelopeService
	deriver *identity.Deriver
}

// NewPostgresPersister 使用相互独立的身份、HMAC 密钥和 L3 信封服务创建持久化器。
func NewPostgresPersister(pool *pgxpool.Pool, identityPepper, hmacMasterKey []byte,
	cipher *l3.EnvelopeService) (*PostgresPersister, error) {
	if pool == nil {
		return nil, errors.New("journey: postgres persister requires a pool")
	}
	if cipher == nil {
		return nil, errors.New("journey: postgres persister requires an L3 cipher")
	}
	deriver, err := identity.NewDeriver(identityPepper, hmacMasterKey)
	if err != nil {
		return nil, fmt.Errorf("journey: persister key configuration: %w", err)
	}
	return &PostgresPersister{pool: pool, cipher: cipher, deriver: deriver}, nil
}

// Persist 在同一事务内 upsert 设备、关联历史检测结果并 upsert 处置指令。
func (p *PostgresPersister) Persist(ctx context.Context, record PersistRecord) error {
	deviceIDHash, err := hex.DecodeString(record.DeviceIDHash)
	if err != nil || len(deviceIDHash) != sha256.Size {
		return errors.New("journey: invalid device id hash")
	}
	hostnameHMAC, err := p.deriver.Index(record.TenantID, record.RegionID, "hostname", record.Hostname)
	if err != nil {
		return fmt.Errorf("journey: hostname index: %w", err)
	}
	ipHMAC, err := p.deriver.Index(record.TenantID, record.RegionID, "ip", record.IP)
	if err != nil {
		return fmt.Errorf("journey: ip index: %w", err)
	}
	macHMAC := deviceIDHash
	hostnameCipher, err := p.cipher.Encrypt(ctx, record.Hostname)
	if err != nil {
		return fmt.Errorf("journey: encrypt hostname: %w", err)
	}
	ipCipher, err := p.cipher.Encrypt(ctx, record.IP)
	if err != nil {
		return fmt.Errorf("journey: encrypt ip: %w", err)
	}
	macCipher, err := p.cipher.Encrypt(ctx, record.MAC)
	if err != nil {
		return fmt.Errorf("journey: encrypt mac: %w", err)
	}

	tx, err := p.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("journey: begin persist transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		SELECT set_config('tcgp.tenant_id', $1, true),
		       set_config('tcgp.region_id', $2, true)`, record.TenantID, record.RegionID); err != nil {
		return fmt.Errorf("journey: set tenant scope: %w", err)
	}

	seen := record.OccurredAt.UTC()
	if seen.IsZero() {
		seen = time.Now().UTC()
	}
	var deviceID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO device (
			tenant_id, region_id, mac_cipher, mac_hmac, ip_cipher, ip_hmac,
			hostname_cipher, hostname_hmac, device_type, confidence, status,
			first_seen, last_seen, created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'storage', 0.9500, 'ACTIVE', $9, $9, $10, $10)
		ON CONFLICT (tenant_id, region_id, mac_hmac)
			WHERE mac_hmac IS NOT NULL AND deleted_at IS NULL
		DO UPDATE SET
			mac_cipher = EXCLUDED.mac_cipher,
			ip_cipher = EXCLUDED.ip_cipher,
			ip_hmac = EXCLUDED.ip_hmac,
			hostname_cipher = EXCLUDED.hostname_cipher,
			hostname_hmac = EXCLUDED.hostname_hmac,
			status = EXCLUDED.status,
			last_seen = EXCLUDED.last_seen,
			updated_at = now(),
			updated_by = EXCLUDED.updated_by,
			version = device.version + 1
		RETURNING id`,
		record.TenantID, record.RegionID, macCipher, macHMAC, ipCipher, ipHMAC,
		hostnameCipher, hostnameHMAC, seen, actor(record.RequestedBy)).Scan(&deviceID); err != nil {
		return fmt.Errorf("journey: upsert device: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE compliance_result
		SET device_id = $1
		WHERE tenant_id = $2 AND region_id = $3 AND device_id_hash = $4 AND device_id IS NULL`,
		deviceID, record.TenantID, record.RegionID, deviceIDHash); err != nil {
		return fmt.Errorf("journey: link compliance results: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO action (
			action_id, tenant_id, region_id, device_id_hash, action_type, target,
			state, rule_version, command_id, idempotency_key, requested_by, reason,
			created_at, updated_at, created_by, updated_by
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $9, $10, $11,
			$12, $12, $10, $10
		)
		ON CONFLICT (tenant_id, region_id, command_id)
		DO UPDATE SET
			state = EXCLUDED.state,
			target = EXCLUDED.target,
			rule_version = EXCLUDED.rule_version,
			reason = EXCLUDED.reason,
			updated_at = EXCLUDED.updated_at,
			updated_by = EXCLUDED.updated_by,
			version = action.version + 1`,
		record.CommandID, record.TenantID, record.RegionID, deviceIDHash,
		defaultString(record.ActionType, "BLOCK"), defaultString(record.Target, demoBlockTarget),
		defaultString(record.ActionState, "FAILED"), defaultString(record.RuleVersion, "1"),
		record.CommandID, actor(record.RequestedBy), record.Reason, seen); err != nil {
		return fmt.Errorf("journey: upsert action: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("journey: commit persist transaction: %w", err)
	}
	return nil
}

func actor(value string) string {
	if value == "" {
		return demoActor
	}
	return value
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
