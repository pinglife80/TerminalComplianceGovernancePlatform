package journey

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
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
	RuleID       string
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

// NewPostgresPersister 使用共享的 KMS 盐派生身份派生器与 L3 信封服务创建持久化器。
func NewPostgresPersister(pool *pgxpool.Pool, deriver *identity.Deriver,
	cipher *l3.EnvelopeService) (*PostgresPersister, error) {
	if pool == nil {
		return nil, errors.New("journey: postgres persister requires a pool")
	}
	if cipher == nil {
		return nil, errors.New("journey: postgres persister requires an L3 cipher")
	}
	if deriver == nil {
		return nil, errors.New("journey: postgres persister requires an identity deriver")
	}
	return &PostgresPersister{pool: pool, cipher: cipher, deriver: deriver}, nil
}

// Persist 在同一事务内 upsert 设备、关联历史检测结果并 upsert 处置指令。
func (p *PostgresPersister) Persist(ctx context.Context, record PersistRecord) error {
	deviceIDHash, err := hex.DecodeString(record.DeviceIDHash)
	if err != nil || len(deviceIDHash) != sha256.Size {
		return errors.New("journey: invalid device id hash")
	}
	hostnamePair, err := p.deriver.IndexPairContext(ctx, record.TenantID, record.RegionID, "hostname", record.Hostname)
	if err != nil {
		return fmt.Errorf("journey: hostname index: %w", err)
	}
	ipPair, err := p.deriver.IndexPairContext(ctx, record.TenantID, record.RegionID, "ip", record.IP)
	if err != nil {
		return fmt.Errorf("journey: ip index: %w", err)
	}
	macPair, err := p.deriver.IndexPairContext(ctx, record.TenantID, record.RegionID, "mac", record.MAC)
	if err != nil {
		return fmt.Errorf("journey: mac index: %w", err)
	}
	macHMAC := deviceIDHash
	var macPrevious []byte
	if bytes.Equal(macPair.Active, deviceIDHash) {
		macPrevious = macPair.Previous
	}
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
	macHashes := journeyHashes(macHMAC, macPrevious)
	deviceHashes := journeyHashes(deviceIDHash, macPrevious)
	existingID, found, err := p.findDevice(ctx, tx, record.TenantID, record.RegionID, macHashes, deviceHashes)
	if err != nil {
		return err
	}
	var deviceID string
	if found {
		deviceID = existingID
		if _, err := tx.Exec(ctx, `
			UPDATE device SET
				mac_cipher = COALESCE($3, mac_cipher),
				mac_hmac = COALESCE($4, mac_hmac),
				mac_hmac_previous = COALESCE($5, mac_hmac_previous),
				ip_cipher = COALESCE($6, ip_cipher),
				ip_hmac = COALESCE($7, ip_hmac),
				ip_hmac_previous = COALESCE($8, ip_hmac_previous),
				hostname_cipher = COALESCE($9, hostname_cipher),
				hostname_hmac = COALESCE($10, hostname_hmac),
				hostname_hmac_previous = COALESCE($11, hostname_hmac_previous),
				status = 'ACTIVE',
				last_seen = $12, updated_at = now(), updated_by = $13,
				version = version + 1
			WHERE tenant_id = $1 AND region_id = $2 AND id = $14`,
			record.TenantID, record.RegionID, macCipher, macHMAC, nullableBytes(macPrevious),
			ipCipher, ipPair.Active, nullableBytes(ipPair.Previous),
			hostnameCipher, hostnamePair.Active, nullableBytes(hostnamePair.Previous),
			seen, actor(record.RequestedBy), deviceID); err != nil {
			return fmt.Errorf("journey: update device: %w", err)
		}
	} else {
		if err := tx.QueryRow(ctx, `
			INSERT INTO device (
				tenant_id, region_id, mac_cipher, mac_hmac, mac_hmac_previous,
				ip_cipher, ip_hmac, ip_hmac_previous,
				hostname_cipher, hostname_hmac, hostname_hmac_previous,
				device_type, confidence, status, first_seen, last_seen, created_by, updated_by
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
				'storage', 0.9500, 'ACTIVE', $12, $12, $13, $13)
			ON CONFLICT (tenant_id, region_id, mac_hmac)
				WHERE mac_hmac IS NOT NULL AND deleted_at IS NULL
			DO UPDATE SET
				mac_cipher = EXCLUDED.mac_cipher,
				mac_hmac_previous = COALESCE(EXCLUDED.mac_hmac_previous, device.mac_hmac_previous),
				ip_cipher = EXCLUDED.ip_cipher,
				ip_hmac = EXCLUDED.ip_hmac,
				ip_hmac_previous = COALESCE(EXCLUDED.ip_hmac_previous, device.ip_hmac_previous),
				hostname_cipher = EXCLUDED.hostname_cipher,
				hostname_hmac = EXCLUDED.hostname_hmac,
				hostname_hmac_previous = COALESCE(EXCLUDED.hostname_hmac_previous, device.hostname_hmac_previous),
				status = EXCLUDED.status,
				last_seen = EXCLUDED.last_seen,
				updated_at = now(),
				updated_by = EXCLUDED.updated_by,
				version = device.version + 1
			RETURNING id`,
			record.TenantID, record.RegionID, macCipher, macHMAC, nullableBytes(macPrevious),
			ipCipher, ipPair.Active, nullableBytes(ipPair.Previous),
			hostnameCipher, hostnamePair.Active, nullableBytes(hostnamePair.Previous),
			seen, actor(record.RequestedBy)).Scan(&deviceID); err != nil {
			return fmt.Errorf("journey: upsert device: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE compliance_result
		SET device_id = $1
		WHERE tenant_id = $2 AND region_id = $3 AND device_id IS NULL
		  AND (device_id_hash = $4 OR ($5::bytea IS NOT NULL AND device_id_hash = $5)
		       OR device_id_hash_previous = $4
		       OR ($5::bytea IS NOT NULL AND device_id_hash_previous = $5))`,
		deviceID, record.TenantID, record.RegionID, deviceIDHash, nullableBytes(macPrevious)); err != nil {
		return fmt.Errorf("journey: link compliance results: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO action (
			action_id, tenant_id, region_id, device_id_hash, device_id_hash_previous,
			action_type, target, state, rule_version, rule_id, command_id, idempotency_key,
			requested_by, reason, created_at, updated_at, created_by, updated_by
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, NULLIF($14, ''), $10, $10, $11, $12,
			$13, $13, $11, $11
		)
		ON CONFLICT (tenant_id, region_id, command_id)
		DO UPDATE SET
			state = EXCLUDED.state,
			target = EXCLUDED.target,
			rule_version = EXCLUDED.rule_version,
			rule_id = COALESCE(NULLIF(EXCLUDED.rule_id, ''), action.rule_id),
			reason = EXCLUDED.reason,
			device_id_hash_previous = COALESCE(EXCLUDED.device_id_hash_previous, action.device_id_hash_previous),
			updated_at = EXCLUDED.updated_at,
			updated_by = EXCLUDED.updated_by,
			version = action.version + 1`,
		record.CommandID, record.TenantID, record.RegionID, deviceIDHash, nullableBytes(macPrevious),
		defaultString(record.ActionType, "BLOCK"), defaultString(record.Target, demoBlockTarget),
		defaultString(record.ActionState, "FAILED"), defaultString(record.RuleVersion, "1"),
		record.CommandID, actor(record.RequestedBy), record.Reason, seen, defaultString(record.RuleID, "")); err != nil {
		return fmt.Errorf("journey: upsert action: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("journey: commit persist transaction: %w", err)
	}
	return nil
}

func (p *PostgresPersister) findDevice(ctx context.Context, tx pgx.Tx,
	tenantID, regionID string, macHashes, deviceHashes [][]byte) (string, bool, error) {
	if len(macHashes) == 0 && len(deviceHashes) == 0 {
		return "", false, nil
	}
	args := []any{tenantID, regionID}
	placeholderList := func(hashes [][]byte) string {
		placeholders := make([]string, len(hashes))
		for index, hash := range hashes {
			args = append(args, hash)
			placeholders[index] = fmt.Sprintf("$%d", len(args))
		}
		return strings.Join(placeholders, ",")
	}
	conditions := make([]string, 0, 4)
	if list := placeholderList(macHashes); list != "" {
		conditions = append(conditions,
			"mac_hmac IN ("+list+")", "mac_hmac_previous IN ("+list+")")
	}
	if list := placeholderList(deviceHashes); list != "" {
		conditions = append(conditions,
			"COALESCE(mac_hmac, hostname_hmac, ip_hmac) IN ("+list+")",
			"COALESCE(mac_hmac_previous, hostname_hmac_previous, ip_hmac_previous) IN ("+list+")")
	}
	query := `SELECT id FROM device
		WHERE tenant_id = $1 AND region_id = $2 AND deleted_at IS NULL
		  AND (` + strings.Join(conditions, " OR ") + `)
		ORDER BY last_seen DESC NULLS LAST, id LIMIT 1`
	var id string
	err := tx.QueryRow(ctx, query, args...).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("journey: find existing device: %w", err)
	}
	return id, true, nil
}

func journeyHashes(values ...[]byte) [][]byte {
	seen := make(map[string]struct{}, len(values))
	result := make([][]byte, 0, len(values))
	for _, value := range values {
		if len(value) == 0 {
			continue
		}
		key := string(value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	return result
}

func nullableBytes(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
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
