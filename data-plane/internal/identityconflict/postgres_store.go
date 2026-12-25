package identityconflict

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/l3"
)

// PostgresStore 使用 V26 device_identity_conflict 表持久化冲突队列，并解密后仅返回 L3 掩码值。
type PostgresStore struct {
	pool       *pgxpool.Pool
	cipher     *l3.EnvelopeService
	maskPolicy l3.MaskPolicy
}

// PostgresStoreOption 配置冲突队列存储的可选行为。
type PostgresStoreOption func(*PostgresStore)

// WithMaskPolicy 注入 FR-NRM-02 可配置脱敏策略；零值保持设计默认策略。
func WithMaskPolicy(policy l3.MaskPolicy) PostgresStoreOption {
	return func(store *PostgresStore) {
		if strings.TrimSpace(policy.Placeholder) == "" {
			return
		}
		store.maskPolicy = policy
	}
}

func NewPostgresStore(pool *pgxpool.Pool, cipher *l3.EnvelopeService, options ...PostgresStoreOption) *PostgresStore {
	store := &PostgresStore{pool: pool, cipher: cipher, maskPolicy: l3.DefaultMaskPolicy()}
	for _, option := range options {
		option(store)
	}
	return store
}

var _ Store = (*PostgresStore)(nil)

const conflictSelect = `SELECT c.conflict_id::text, c.tenant_id::text, c.region_id::text,
	COALESCE(encode(COALESCE(d1.mac_hmac, d1.hostname_hmac, d1.ip_hmac), 'hex'), ''),
	COALESCE(encode(COALESCE(d2.mac_hmac, d2.hostname_hmac, d2.ip_hmac), 'hex'), ''),
	c.field, c.value_cipher, c.source, c.weight::float8, c.observed_at,
	c.status, c.note, COALESCE(c.resolved_by, ''), c.resolved_at, c.created_at
	FROM device_identity_conflict c
	JOIN device d1 ON d1.id = c.device_id AND d1.tenant_id = c.tenant_id AND d1.region_id = c.region_id
	JOIN device d2 ON d2.id = c.conflicting_device_id AND d2.tenant_id = c.tenant_id AND d2.region_id = c.region_id`

func (s *PostgresStore) List(ctx context.Context, scope Scope, status string) ([]Conflict, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("identityconflict: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("identityconflict: begin list: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setConflictScope(ctx, tx, scope); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, conflictSelect+`
		WHERE c.tenant_id = $1 AND c.region_id = $2 AND ($3 = '' OR c.status = $3)
		ORDER BY CASE WHEN c.status = 'OPEN' THEN 0 ELSE 1 END,
			c.observed_at DESC, c.created_at DESC
		LIMIT 200`, scope.TenantID, scope.RegionID, status)
	if err != nil {
		return nil, fmt.Errorf("identityconflict: list query: %w", err)
	}
	defer rows.Close()
	items := []Conflict{}
	for rows.Next() {
		item, scanErr := s.scanConflict(ctx, rows)
		if scanErr != nil {
			return nil, fmt.Errorf("identityconflict: scan conflict: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("identityconflict: iterate conflicts: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("identityconflict: commit list: %w", err)
	}
	return items, nil
}

func (s *PostgresStore) Resolve(
	ctx context.Context,
	scope Scope,
	conflictID, decision, note, actor string,
	at time.Time,
) (Conflict, error) {
	if s == nil || s.pool == nil {
		return Conflict{}, errors.New("identityconflict: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Conflict{}, fmt.Errorf("identityconflict: begin resolve: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setConflictScope(ctx, tx, scope); err != nil {
		return Conflict{}, err
	}
	var currentStatus string
	err = tx.QueryRow(ctx, `SELECT status FROM device_identity_conflict
		WHERE conflict_id = $1::uuid AND tenant_id = $2 AND region_id = $3 FOR UPDATE`,
		conflictID, scope.TenantID, scope.RegionID).Scan(&currentStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return Conflict{}, ErrNotFound
	}
	if err != nil {
		return Conflict{}, fmt.Errorf("identityconflict: lock conflict: %w", err)
	}
	if currentStatus != "OPEN" {
		return Conflict{}, ErrConflict
	}
	if _, err := tx.Exec(ctx, `UPDATE device_identity_conflict SET
		status = $4, note = $5, resolved_by = $6, resolved_at = $7
		WHERE conflict_id = $1::uuid AND tenant_id = $2 AND region_id = $3 AND status = 'OPEN'`,
		conflictID, scope.TenantID, scope.RegionID, decision, note, actor, at.UTC()); err != nil {
		return Conflict{}, fmt.Errorf("identityconflict: update conflict: %w", err)
	}
	row := tx.QueryRow(ctx, conflictSelect+`
		WHERE c.conflict_id = $1::uuid AND c.tenant_id = $2 AND c.region_id = $3`,
		conflictID, scope.TenantID, scope.RegionID)
	resolved, err := s.scanConflict(ctx, row)
	if err != nil {
		return Conflict{}, fmt.Errorf("identityconflict: load resolved conflict: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Conflict{}, fmt.Errorf("identityconflict: commit resolve: %w", err)
	}
	return resolved, nil
}

func (s *PostgresStore) scanConflict(ctx context.Context, row interface{ Scan(...any) error }) (Conflict, error) {
	var item Conflict
	var valueCipher []byte
	var observedAt, createdAt time.Time
	var resolvedAt pgtype.Timestamptz
	if err := row.Scan(
		&item.ConflictID, &item.TenantID, &item.RegionID,
		&item.DeviceIDHash, &item.ConflictingDeviceIDHash,
		&item.Field, &valueCipher, &item.Source, &item.Weight, &observedAt,
		&item.Status, &item.Note, &item.ResolvedBy, &resolvedAt, &createdAt,
	); err != nil {
		return Conflict{}, err
	}
	item.ObservedAt = observedAt.UTC()
	item.CreatedAt = createdAt.UTC()
	if resolvedAt.Valid {
		value := resolvedAt.Time.UTC()
		item.ResolvedAt = &value
	}
	item.ValueMasked = s.maskValue(ctx, item.Field, valueCipher)
	return item, nil
}

func (s *PostgresStore) maskValue(ctx context.Context, field string, cipherText []byte) string {
	if s.cipher == nil || len(cipherText) == 0 {
		return s.maskPolicy.Placeholder
	}
	plaintext, err := s.cipher.Decrypt(ctx, cipherText)
	if err != nil {
		return s.maskPolicy.Placeholder
	}
	switch strings.ToLower(field) {
	case "mac":
		return s.maskPolicy.MaskMAC(plaintext)
	case "ip":
		return s.maskPolicy.MaskIP(plaintext)
	case "hostname":
		return s.maskPolicy.MaskHostname(plaintext)
	default:
		return s.maskPolicy.Placeholder
	}
}

func setConflictScope(ctx context.Context, tx pgx.Tx, scope Scope) error {
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.RegionID) == "" {
		return fmt.Errorf("%w: tenant and region scope are required", ErrInvalid)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return fmt.Errorf("identityconflict: set tenant and region scope: %w", err)
	}
	return nil
}
