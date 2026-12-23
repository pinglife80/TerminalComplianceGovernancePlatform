package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/l3"
)

// PostgresEventSink 在检测前持久化事件与加密设备身份，再调用原下游。
type PostgresEventSink struct {
	pool     *pgxpool.Pool
	deriver  *identity.Deriver
	cipher   *l3.EnvelopeService
	tenantID string
	regionID string
	next     ingest.Sink
}

func NewPostgresEventSink(pool *pgxpool.Pool, deriver *identity.Deriver, cipher *l3.EnvelopeService,
	tenantID, regionID string, next ingest.Sink) (*PostgresEventSink, error) {
	if pool == nil || deriver == nil || cipher == nil {
		return nil, errors.New("pipeline: postgres event sink requires pool, identity deriver and L3 cipher")
	}
	if tenantID == "" || regionID == "" {
		return nil, errors.New("pipeline: postgres event sink requires tenant and region")
	}
	return &PostgresEventSink{pool: pool, deriver: deriver, cipher: cipher,
		tenantID: tenantID, regionID: regionID, next: next}, nil
}

func (s *PostgresEventSink) Emit(ctx context.Context, event ingest.NormalizedEvent) error {
	derived, err := s.deriver.DeriveContext(ctx, identity.Input{
		TenantID: s.tenantID, RegionID: s.regionID, Keys: event.DeviceKeys,
	})
	if errors.Is(err, identity.ErrNoStableKey) {
		return s.emitNext(ctx, event)
	}
	if err != nil {
		return fmt.Errorf("pipeline: derive event device: %w", err)
	}
	if event.EventID == "" || event.SourceID == "" {
		return errors.New("pipeline: persistent event requires event_id and source_id")
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("pipeline: encode event payload hash: %w", err)
	}
	payloadHash := sha256.Sum256(payload)
	seen := event.IngestTime.UTC()
	if seen.IsZero() {
		seen = time.Now().UTC()
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("pipeline: begin event persistence: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, s.tenantID, s.regionID); err != nil {
		return fmt.Errorf("pipeline: set event persistence scope: %w", err)
	}
	if err := s.upsertDevice(ctx, tx, event, derived.KeyHash, seen); err != nil {
		return err
	}
	eventType := stringifyField(event.Fields["event.type"])
	if eventType == "" {
		eventType = event.SourceType
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO event_record (
			event_id, tenant_id, region_id, event_type, source_id, device_id_hash,
			event_time, ingest_time, quality_score, payload_ref, payload_hash,
			idempotency_key, trace_id, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $1,
			NULLIF($12, ''), 'ingest-pipeline')
		ON CONFLICT (tenant_id, region_id, event_id) DO NOTHING`,
		event.EventID, s.tenantID, s.regionID, truncateText(eventType, 64), event.SourceID,
		derived.KeyHash, event.Time.UTC(), seen, event.Quality.Score,
		"normalized://"+event.EventID, payloadHash[:], event.TraceID); err != nil {
		return fmt.Errorf("pipeline: insert event record: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE compliance_result SET device_id = (
		SELECT id FROM device WHERE tenant_id = $1 AND region_id = $2
		  AND COALESCE(mac_hmac, hostname_hmac, ip_hmac) = $3
		ORDER BY last_seen DESC NULLS LAST, id LIMIT 1)
		WHERE tenant_id = $1 AND region_id = $2 AND device_id_hash = $3 AND device_id IS NULL`,
		s.tenantID, s.regionID, derived.KeyHash); err != nil {
		return fmt.Errorf("pipeline: link existing results to device: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("pipeline: commit event persistence: %w", err)
	}
	return s.emitNext(ctx, event)
}

func (s *PostgresEventSink) upsertDevice(ctx context.Context, tx pgx.Tx,
	event ingest.NormalizedEvent, deviceHash []byte, seen time.Time) error {
	var mac, ip, hostname string
	for _, key := range event.DeviceKeys {
		switch key.Type {
		case "mac":
			mac = key.Value
		case "ip_hostname":
			parts := strings.SplitN(key.Value, "|", 2)
			if len(parts) == 2 {
				ip, hostname = parts[0], parts[1]
			}
		case "hostname", "sysname":
			if hostname == "" {
				hostname = key.Value
			}
		}
	}
	macCipher, err := s.encrypt(ctx, mac)
	if err != nil {
		return err
	}
	ipCipher, err := s.encrypt(ctx, ip)
	if err != nil {
		return err
	}
	hostnameCipher, err := s.encrypt(ctx, hostname)
	if err != nil {
		return err
	}
	macHMAC, err := s.index(ctx, mac, "mac")
	if err != nil {
		return err
	}
	ipHMAC, err := s.index(ctx, ip, "ip")
	if err != nil {
		return err
	}
	hostnameHMAC, err := s.index(ctx, hostname, "hostname")
	if err != nil {
		return err
	}
	deviceType := truncateText(stringifyField(event.Fields["device.type"]), 32)
	var deviceID string
	err = tx.QueryRow(ctx, `
		INSERT INTO device (
			tenant_id, region_id, mac_cipher, mac_hmac, ip_cipher, ip_hmac,
			hostname_cipher, hostname_hmac, device_type, confidence, status,
			first_seen, last_seen, created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10,
			'ACTIVE', $11, $11, 'ingest-pipeline', 'ingest-pipeline')
		ON CONFLICT (tenant_id, region_id, mac_hmac)
			WHERE mac_hmac IS NOT NULL AND deleted_at IS NULL
		DO UPDATE SET
			mac_cipher = COALESCE(EXCLUDED.mac_cipher, device.mac_cipher),
			ip_cipher = COALESCE(EXCLUDED.ip_cipher, device.ip_cipher),
			ip_hmac = COALESCE(EXCLUDED.ip_hmac, device.ip_hmac),
			hostname_cipher = COALESCE(EXCLUDED.hostname_cipher, device.hostname_cipher),
			hostname_hmac = COALESCE(EXCLUDED.hostname_hmac, device.hostname_hmac),
			device_type = COALESCE(EXCLUDED.device_type, device.device_type),
			confidence = EXCLUDED.confidence, status = 'ACTIVE', last_seen = EXCLUDED.last_seen,
			updated_at = now(), updated_by = 'ingest-pipeline', version = device.version + 1
		RETURNING id`, s.tenantID, s.regionID, macCipher, macHMAC, ipCipher, ipHMAC,
		hostnameCipher, hostnameHMAC, deviceType, event.Quality.Score, seen).Scan(&deviceID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `SELECT id FROM device
			WHERE tenant_id = $1 AND region_id = $2 AND deleted_at IS NULL
			  AND COALESCE(mac_hmac, hostname_hmac, ip_hmac) = $3
			ORDER BY last_seen DESC NULLS LAST, id LIMIT 1`,
			s.tenantID, s.regionID, deviceHash).Scan(&deviceID)
	}
	if err != nil {
		return fmt.Errorf("pipeline: upsert event device: %w", err)
	}
	return nil
}

func (s *PostgresEventSink) encrypt(ctx context.Context, value string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	ciphertext, err := s.cipher.Encrypt(ctx, value)
	if err != nil {
		return nil, fmt.Errorf("pipeline: encrypt device identity: %w", err)
	}
	return ciphertext, nil
}

func (s *PostgresEventSink) index(ctx context.Context, value, field string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	index, err := s.deriver.IndexContext(ctx, s.tenantID, s.regionID, field, value)
	if err != nil {
		return nil, fmt.Errorf("pipeline: index device identity: %w", err)
	}
	return index, nil
}

func (s *PostgresEventSink) emitNext(ctx context.Context, event ingest.NormalizedEvent) error {
	if s.next == nil {
		return nil
	}
	return s.next.Emit(ctx, event)
}

func stringifyField(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

func truncateText(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
