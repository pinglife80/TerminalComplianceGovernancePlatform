package ingest

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidDeadLetterQuery = errors.New("ingest: invalid dead letter query")
	ErrReplayInProgress       = errors.New("ingest: dead letter replay already in progress")
	ErrReplayNotEmitted       = errors.New("ingest: replay did not emit")
)

// DeadLetterFilter 限制受控查询的返回量；Limit 最大 200。
type DeadLetterFilter struct {
	SourceID    string
	ReplayState string
	Limit       int
	Offset      int
}

// PostgresDeadLetterStore 持久保存原始样本与首次失败原因，按 event_id 去重。
type PostgresDeadLetterStore struct {
	pool           *pgxpool.Pool
	maxSampleBytes int
}

func NewPostgresDeadLetterStore(pool *pgxpool.Pool, maxSampleBytes int) *PostgresDeadLetterStore {
	return &PostgresDeadLetterStore{pool: pool, maxSampleBytes: maxSampleBytes}
}

func (s *PostgresDeadLetterStore) Add(ctx context.Context, item DeadLetter) (bool, error) {
	if s == nil || s.pool == nil {
		return false, errors.New("ingest: postgres dead letter store requires a pool")
	}
	if item.EventID == "" || item.TenantID == "" || item.RegionID == "" || item.SourceID == "" || item.Reason == "" {
		return false, errors.New("ingest: dead letter requires event, tenant, region, source and reason")
	}
	raw := []byte(item.RawSample)
	if s.maxSampleBytes > 0 && len(raw) > s.maxSampleBytes {
		raw = raw[:s.maxSampleBytes]
		item.Truncated = true
	}
	if item.FailedAt.IsZero() {
		item.FailedAt = time.Now().UTC()
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, fmt.Errorf("ingest: begin dead letter insert: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setDeadLetterScope(ctx, tx, Scope{TenantID: item.TenantID, RegionID: item.RegionID}); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO ingest_dead_letter (
			tenant_id, region_id, event_id, source_id, source_type, protocol,
			reason, raw_sample, truncated, failed_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (tenant_id, region_id, event_id) DO NOTHING`,
		item.TenantID, item.RegionID, item.EventID, item.SourceID, item.SourceType,
		item.Protocol, item.Reason, raw, item.Truncated, item.FailedAt)
	if err != nil {
		return false, fmt.Errorf("ingest: insert dead letter: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("ingest: commit dead letter: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (s *PostgresDeadLetterStore) Get(ctx context.Context, scope Scope, eventID string) (DeadLetter, bool, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return DeadLetter{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	item, err := scanDeadLetter(tx.QueryRow(ctx, `SELECT `+deadLetterColumns+`
		FROM ingest_dead_letter WHERE event_id = $1`, eventID))
	if errors.Is(err, pgx.ErrNoRows) {
		return DeadLetter{}, false, nil
	}
	if err != nil {
		return DeadLetter{}, false, fmt.Errorf("ingest: get dead letter: %w", err)
	}
	return item, true, nil
}

func (s *PostgresDeadLetterStore) List(ctx context.Context, scope Scope, filter DeadLetterFilter) ([]DeadLetter, error) {
	if filter.Limit == 0 {
		filter.Limit = 50
	}
	if filter.Limit < 1 || filter.Limit > 200 || filter.Offset < 0 || filter.Offset > 10000 {
		return nil, ErrInvalidDeadLetterQuery
	}
	if filter.ReplayState != "" && filter.ReplayState != "PENDING" && filter.ReplayState != "REPLAYING" &&
		filter.ReplayState != "REPLAYED" && filter.ReplayState != "FAILED" {
		return nil, ErrInvalidDeadLetterQuery
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT `+deadLetterColumns+` FROM ingest_dead_letter
		WHERE ($1 = '' OR source_id = $1) AND ($2 = '' OR replay_state = $2)
		ORDER BY failed_at DESC, id DESC LIMIT $3 OFFSET $4`,
		filter.SourceID, filter.ReplayState, filter.Limit, filter.Offset)
	if err != nil {
		return nil, fmt.Errorf("ingest: list dead letters: %w", err)
	}
	defer rows.Close()
	items := []DeadLetter{}
	for rows.Next() {
		item, err := scanDeadLetter(rows)
		if err != nil {
			return nil, fmt.Errorf("ingest: scan dead letter: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresDeadLetterStore) Count(ctx context.Context, scope Scope) (int, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM ingest_dead_letter`).Scan(&count); err != nil {
		return 0, fmt.Errorf("ingest: count dead letters: %w", err)
	}
	return count, nil
}

func (s *PostgresDeadLetterStore) scopedTx(ctx context.Context, scope Scope, mode pgx.TxAccessMode) (pgx.Tx, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("ingest: postgres dead letter store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: mode})
	if err != nil {
		return nil, err
	}
	if err := setDeadLetterScope(ctx, tx, scope); err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return tx, nil
}

const deadLetterColumns = `tenant_id, region_id, event_id, source_id, source_type, protocol,
	reason, raw_sample, truncated, failed_at, replay_state, replay_attempts,
	replayed_at, COALESCE(last_replay_error, '')`

func scanDeadLetter(row pgx.Row) (DeadLetter, error) {
	var item DeadLetter
	var raw []byte
	var replayedAt *time.Time
	if err := row.Scan(&item.TenantID, &item.RegionID, &item.EventID, &item.SourceID,
		&item.SourceType, &item.Protocol, &item.Reason, &raw, &item.Truncated, &item.FailedAt,
		&item.ReplayState, &item.ReplayAttempts, &replayedAt, &item.LastReplayError); err != nil {
		return DeadLetter{}, err
	}
	item.RawSample = string(raw)
	if replayedAt != nil {
		item.ReplayedAt = *replayedAt
	}
	return item, nil
}

func setDeadLetterScope(ctx context.Context, tx pgx.Tx, scope Scope) error {
	if scope.TenantID == "" || scope.RegionID == "" {
		return errors.New("ingest: tenant and region scope required")
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true), set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return fmt.Errorf("ingest: set tenant and region scope: %w", err)
	}
	return nil
}
