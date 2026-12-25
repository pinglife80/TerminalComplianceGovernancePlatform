package enforcement

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresSnapshotStore 使用 device_config_snapshot（V23）保存设备配置快照。
type PostgresSnapshotStore struct {
	pool *pgxpool.Pool
}

func NewPostgresSnapshotStore(pool *pgxpool.Pool) *PostgresSnapshotStore {
	return &PostgresSnapshotStore{pool: pool}
}

var _ SnapshotStore = (*PostgresSnapshotStore)(nil)

const snapshotSelectColumns = `snapshot_id, tenant_id::text, region_id::text,
	encode(device_id_hash, 'hex'), label, reason, source, COALESCE(command_id, ''),
	entries, entry_count, checksum, captured_by, captured_at`

func (s *PostgresSnapshotStore) Save(
	ctx context.Context, snapshot ConfigSnapshot,
) (ConfigSnapshot, error) {
	if s == nil || s.pool == nil {
		return ConfigSnapshot{}, errors.New("enforcement: postgres snapshot store requires a pool")
	}
	deviceHash, err := hex.DecodeString(snapshot.DeviceIDHash)
	if err != nil || len(deviceHash) != 32 {
		return ConfigSnapshot{}, fmt.Errorf("%w: device_id_hash must be a 64-char hex string", ErrSnapshotInvalid)
	}
	entries := canonicalEntries(snapshot.Entries)
	encoded, err := json.Marshal(entries)
	if err != nil {
		return ConfigSnapshot{}, fmt.Errorf("enforcement: encode config snapshot entries: %w", err)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ConfigSnapshot{}, fmt.Errorf("enforcement: begin save config snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	scope := CommandScope{TenantID: snapshot.TenantID, RegionID: snapshot.RegionID}
	if err := setCommandScope(ctx, tx, scope); err != nil {
		return ConfigSnapshot{}, err
	}
	row := tx.QueryRow(ctx, `
		INSERT INTO device_config_snapshot (
			snapshot_id, tenant_id, region_id, device_id_hash, label, reason, source,
			command_id, entries, entry_count, checksum, captured_by, captured_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9::jsonb, $10, $11, $12, $13)
		ON CONFLICT (snapshot_id) DO NOTHING
		RETURNING `+snapshotSelectColumns,
		snapshot.SnapshotID, snapshot.TenantID, snapshot.RegionID, deviceHash,
		snapshot.Label, snapshot.Reason, snapshot.Source, snapshot.CommandID,
		string(encoded), len(entries), snapshot.Checksum, snapshot.CapturedBy, snapshot.CapturedAt)
	saved, err := scanConfigSnapshot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		existing, getErr := getConfigSnapshotTx(ctx, tx, scope, snapshot.DeviceIDHash, snapshot.SnapshotID)
		if getErr != nil {
			return ConfigSnapshot{}, getErr
		}
		if err := tx.Commit(ctx); err != nil {
			return ConfigSnapshot{}, fmt.Errorf("enforcement: commit duplicate config snapshot: %w", err)
		}
		return existing, nil
	}
	if err != nil {
		return ConfigSnapshot{}, fmt.Errorf("enforcement: insert config snapshot: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ConfigSnapshot{}, fmt.Errorf("enforcement: commit config snapshot: %w", err)
	}
	return saved, nil
}

func (s *PostgresSnapshotStore) List(
	ctx context.Context, scope CommandScope, deviceHash string,
) ([]ConfigSnapshot, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("enforcement: postgres snapshot store requires a pool")
	}
	deviceBytes, err := hex.DecodeString(deviceHash)
	if err != nil || len(deviceBytes) != 32 {
		return nil, fmt.Errorf("%w: device_id_hash must be a 64-char hex string", ErrSnapshotInvalid)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("enforcement: begin list config snapshots: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setCommandScope(ctx, tx, scope); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+snapshotSelectColumns+`
		FROM device_config_snapshot
		WHERE tenant_id = $1 AND region_id = $2 AND device_id_hash = $3
		ORDER BY captured_at DESC, snapshot_id DESC
		LIMIT 200`, scope.TenantID, scope.RegionID, deviceBytes)
	if err != nil {
		return nil, fmt.Errorf("enforcement: query config snapshots: %w", err)
	}
	defer rows.Close()
	items := []ConfigSnapshot{}
	for rows.Next() {
		item, scanErr := scanConfigSnapshot(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("enforcement: scan config snapshot: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("enforcement: iterate config snapshots: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("enforcement: commit list config snapshots: %w", err)
	}
	return items, nil
}

func (s *PostgresSnapshotStore) Get(
	ctx context.Context, scope CommandScope, deviceHash, snapshotID string,
) (ConfigSnapshot, error) {
	if s == nil || s.pool == nil {
		return ConfigSnapshot{}, errors.New("enforcement: postgres snapshot store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return ConfigSnapshot{}, fmt.Errorf("enforcement: begin get config snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setCommandScope(ctx, tx, scope); err != nil {
		return ConfigSnapshot{}, err
	}
	snapshot, err := getConfigSnapshotTx(ctx, tx, scope, deviceHash, snapshotID)
	if err != nil {
		return ConfigSnapshot{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ConfigSnapshot{}, fmt.Errorf("enforcement: commit get config snapshot: %w", err)
	}
	return snapshot, nil
}

func getConfigSnapshotTx(
	ctx context.Context, tx pgx.Tx, scope CommandScope, deviceHash, snapshotID string,
) (ConfigSnapshot, error) {
	deviceBytes, err := hex.DecodeString(deviceHash)
	if err != nil || len(deviceBytes) != 32 {
		return ConfigSnapshot{}, fmt.Errorf("%w: device_id_hash must be a 64-char hex string", ErrSnapshotInvalid)
	}
	row := tx.QueryRow(ctx, `SELECT `+snapshotSelectColumns+`
		FROM device_config_snapshot
		WHERE snapshot_id = $1 AND tenant_id = $2 AND region_id = $3 AND device_id_hash = $4`,
		snapshotID, scope.TenantID, scope.RegionID, deviceBytes)
	snapshot, err := scanConfigSnapshot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return ConfigSnapshot{}, ErrSnapshotNotFound
	}
	if err != nil {
		return ConfigSnapshot{}, fmt.Errorf("enforcement: get config snapshot: %w", err)
	}
	return snapshot, nil
}

func scanConfigSnapshot(row interface{ Scan(...any) error }) (ConfigSnapshot, error) {
	var snapshot ConfigSnapshot
	var entriesRaw []byte
	var capturedAt time.Time
	if err := row.Scan(
		&snapshot.SnapshotID, &snapshot.TenantID, &snapshot.RegionID,
		&snapshot.DeviceIDHash, &snapshot.Label, &snapshot.Reason, &snapshot.Source,
		&snapshot.CommandID, &entriesRaw, &snapshot.EntryCount, &snapshot.Checksum,
		&snapshot.CapturedBy, &capturedAt,
	); err != nil {
		return ConfigSnapshot{}, err
	}
	if len(entriesRaw) > 0 {
		if err := json.Unmarshal(entriesRaw, &snapshot.Entries); err != nil {
			return ConfigSnapshot{}, fmt.Errorf("enforcement: decode config snapshot entries: %w", err)
		}
	}
	if snapshot.Entries == nil {
		snapshot.Entries = []ACLEntry{}
	}
	snapshot.CapturedAt = capturedAt.UTC()
	return snapshot, nil
}
