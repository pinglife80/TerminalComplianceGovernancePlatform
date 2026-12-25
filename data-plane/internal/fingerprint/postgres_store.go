package fingerprint

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore 使用 V24 fingerprint_rule/fingerprint_review 保存指纹库与复核记录。
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

var _ Store = (*PostgresStore)(nil)

const ruleSelectColumns = `fingerprint_id, tenant_id::text, region_id::text, name,
	signal_type, match_type, pattern, device_type, vendor, model, os_type,
	confidence, priority, enabled, version, created_by, created_at, updated_by, updated_at`

const reviewSelectColumns = `review_id::text, tenant_id::text, region_id::text,
	COALESCE(device_id::text, ''), encode(device_id_hash, 'hex'), event_id, fingerprint_id,
	observed_type, observed_confidence, signal_type, signal_value, status,
	COALESCE(reviewed_type, ''), COALESCE(reviewed_by, ''), COALESCE(review_note, ''),
	reviewed_at, created_at`

func (s *PostgresStore) SaveRule(
	ctx context.Context, scope Scope, rule Rule,
) (Rule, error) {
	if s == nil || s.pool == nil {
		return Rule{}, errors.New("fingerprint: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Rule{}, fmt.Errorf("fingerprint: begin save rule: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setScope(ctx, tx, scope); err != nil {
		return Rule{}, err
	}
	row := tx.QueryRow(ctx, `
		INSERT INTO fingerprint_rule (
			fingerprint_id, tenant_id, region_id, name, signal_type, match_type, pattern,
			device_type, vendor, model, os_type, confidence, priority, enabled, version,
			created_by, created_at, updated_by, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
		ON CONFLICT (fingerprint_id) DO UPDATE SET
			name = EXCLUDED.name,
			signal_type = EXCLUDED.signal_type,
			match_type = EXCLUDED.match_type,
			pattern = EXCLUDED.pattern,
			device_type = EXCLUDED.device_type,
			vendor = EXCLUDED.vendor,
			model = EXCLUDED.model,
			os_type = EXCLUDED.os_type,
			confidence = EXCLUDED.confidence,
			priority = EXCLUDED.priority,
			enabled = EXCLUDED.enabled,
			version = EXCLUDED.version,
			updated_by = EXCLUDED.updated_by,
			updated_at = EXCLUDED.updated_at
		RETURNING `+ruleSelectColumns,
		rule.FingerprintID, scope.TenantID, scope.RegionID, rule.Name, rule.SignalType,
		rule.MatchType, rule.Pattern, rule.DeviceType, rule.Vendor, rule.Model, rule.OSType,
		rule.Confidence, rule.Priority, rule.Enabled, rule.Version,
		rule.CreatedBy, rule.CreatedAt, rule.UpdatedBy, rule.UpdatedAt)
	saved, err := scanRule(row)
	if err != nil {
		if isUniqueViolation(err) {
			return Rule{}, ErrConflict
		}
		return Rule{}, fmt.Errorf("fingerprint: save rule: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Rule{}, fmt.Errorf("fingerprint: commit rule: %w", err)
	}
	return saved, nil
}

func (s *PostgresStore) ListRules(ctx context.Context, scope Scope) ([]Rule, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("fingerprint: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("fingerprint: begin list rules: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setScope(ctx, tx, scope); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+ruleSelectColumns+`
		FROM fingerprint_rule
		WHERE tenant_id = $1 AND region_id = $2
		ORDER BY priority DESC, confidence DESC, fingerprint_id`, scope.TenantID, scope.RegionID)
	if err != nil {
		return nil, fmt.Errorf("fingerprint: query rules: %w", err)
	}
	defer rows.Close()
	items := []Rule{}
	for rows.Next() {
		item, scanErr := scanRule(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("fingerprint: scan rule: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("fingerprint: iterate rules: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("fingerprint: commit list rules: %w", err)
	}
	return items, nil
}

func (s *PostgresStore) RecordReview(
	ctx context.Context, scope Scope, review Review,
) (Review, error) {
	if s == nil || s.pool == nil {
		return Review{}, errors.New("fingerprint: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Review{}, fmt.Errorf("fingerprint: begin record review: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setScope(ctx, tx, scope); err != nil {
		return Review{}, err
	}
	stored, err := s.RecordReviewTx(ctx, tx, scope, review)
	if err != nil {
		return Review{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Review{}, fmt.Errorf("fingerprint: commit review: %w", err)
	}
	return stored, nil
}

// RecordReviewTx 在调用方事务中写入 OPEN 复核；同设备/信号/类型已有 OPEN 记录时幂等返回。
func (s *PostgresStore) RecordReviewTx(
	ctx context.Context, tx pgx.Tx, scope Scope, review Review,
) (Review, error) {
	if s == nil || s.pool == nil {
		return Review{}, errors.New("fingerprint: postgres store requires a pool")
	}
	deviceHash, err := hex.DecodeString(review.DeviceIDHash)
	if err != nil || len(deviceHash) != 32 {
		return Review{}, fmt.Errorf("%w: device_id_hash must be 64 hex chars", ErrInvalid)
	}
	if err := setScope(ctx, tx, scope); err != nil {
		return Review{}, err
	}
	var deviceID any
	if review.DeviceID != "" {
		deviceID = review.DeviceID
	}
	row := tx.QueryRow(ctx, `
		INSERT INTO fingerprint_review (
			review_id, tenant_id, region_id, device_id, device_id_hash, event_id,
			fingerprint_id, observed_type, observed_confidence, signal_type, signal_value,
			status, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'OPEN', $12)
		ON CONFLICT (tenant_id, region_id, device_id_hash, signal_type, observed_type)
			WHERE status = 'OPEN'
		DO NOTHING
		RETURNING `+reviewSelectColumns,
		review.ReviewID, scope.TenantID, scope.RegionID, deviceID, deviceHash,
		review.EventID, review.FingerprintID, review.ObservedType, review.ObservedConfidence,
		review.SignalType, review.SignalValue, review.CreatedAt)
	stored, err := scanReview(row)
	if errors.Is(err, pgx.ErrNoRows) {
		existing, getErr := getOpenReviewTx(ctx, tx, scope, deviceHash,
			review.SignalType, review.ObservedType)
		if getErr != nil {
			return Review{}, getErr
		}
		return existing, nil
	}
	if err != nil {
		return Review{}, fmt.Errorf("fingerprint: insert review: %w", err)
	}
	return stored, nil
}

func getOpenReviewTx(
	ctx context.Context, tx pgx.Tx, scope Scope, deviceHash []byte, signalType, observedType string,
) (Review, error) {
	row := tx.QueryRow(ctx, `SELECT `+reviewSelectColumns+`
		FROM fingerprint_review
		WHERE tenant_id = $1 AND region_id = $2 AND device_id_hash = $3
		  AND signal_type = $4 AND observed_type = $5 AND status = 'OPEN'`,
		scope.TenantID, scope.RegionID, deviceHash, signalType, observedType)
	review, err := scanReview(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Review{}, ErrNotFound
	}
	if err != nil {
		return Review{}, fmt.Errorf("fingerprint: get open review: %w", err)
	}
	return review, nil
}

func (s *PostgresStore) ListReviews(
	ctx context.Context, scope Scope, status string,
) ([]Review, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("fingerprint: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("fingerprint: begin list reviews: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setScope(ctx, tx, scope); err != nil {
		return nil, err
	}
	query := `SELECT ` + reviewSelectColumns + `
		FROM fingerprint_review
		WHERE tenant_id = $1 AND region_id = $2`
	args := []any{scope.TenantID, scope.RegionID}
	if status != "" {
		args = append(args, status)
		query += fmt.Sprintf(" AND status = $%d", len(args))
	}
	query += " ORDER BY created_at DESC, review_id DESC LIMIT 200"
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("fingerprint: query reviews: %w", err)
	}
	defer rows.Close()
	items := []Review{}
	for rows.Next() {
		item, scanErr := scanReview(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("fingerprint: scan review: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("fingerprint: iterate reviews: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("fingerprint: commit list reviews: %w", err)
	}
	return items, nil
}

func (s *PostgresStore) ResolveReview(
	ctx context.Context,
	scope Scope,
	reviewID, decision, reviewedType, note, actor string,
	at time.Time,
) (Review, error) {
	if s == nil || s.pool == nil {
		return Review{}, errors.New("fingerprint: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Review{}, fmt.Errorf("fingerprint: begin resolve review: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setScope(ctx, tx, scope); err != nil {
		return Review{}, err
	}
	row := tx.QueryRow(ctx, `SELECT `+reviewSelectColumns+`
		FROM fingerprint_review
		WHERE review_id = $1 AND tenant_id = $2 AND region_id = $3
		FOR UPDATE`, reviewID, scope.TenantID, scope.RegionID)
	current, err := scanReview(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Review{}, ErrNotFound
	}
	if err != nil {
		return Review{}, fmt.Errorf("fingerprint: select review for update: %w", err)
	}
	if current.Status != ReviewOpen {
		return Review{}, ErrConflict
	}
	if decision == ReviewConfirmed && reviewedType == "" {
		reviewedType = current.ObservedType
	}
	row = tx.QueryRow(ctx, `
		UPDATE fingerprint_review SET
			status = $4,
			reviewed_type = NULLIF($5, ''),
			reviewed_by = $6,
			review_note = NULLIF($7, ''),
			reviewed_at = $8
		WHERE review_id = $1 AND tenant_id = $2 AND region_id = $3
		RETURNING `+reviewSelectColumns,
		reviewID, scope.TenantID, scope.RegionID, decision, reviewedType, actor, note, at)
	resolved, err := scanReview(row)
	if err != nil {
		return Review{}, fmt.Errorf("fingerprint: update review: %w", err)
	}
	if decision == ReviewCorrected && resolved.DeviceID != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE device SET device_type = $3, confidence = 1.0,
				updated_at = now(), updated_by = $4, version = version + 1
			WHERE tenant_id = $1 AND region_id = $2 AND id = $5 AND deleted_at IS NULL`,
			scope.TenantID, scope.RegionID, resolved.ReviewedType, actor, resolved.DeviceID); err != nil {
			return Review{}, fmt.Errorf("fingerprint: update corrected device type: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Review{}, fmt.Errorf("fingerprint: commit resolve review: %w", err)
	}
	return resolved, nil
}

func (s *PostgresStore) Accuracy(ctx context.Context, scope Scope) (AccuracyStats, error) {
	if s == nil || s.pool == nil {
		return AccuracyStats{}, errors.New("fingerprint: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return AccuracyStats{}, fmt.Errorf("fingerprint: begin accuracy: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setScope(ctx, tx, scope); err != nil {
		return AccuracyStats{}, err
	}
	stats := AccuracyStats{ByDeviceType: []TypeAccuracy{}}
	if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE enabled)
		FROM fingerprint_rule WHERE tenant_id = $1 AND region_id = $2`,
		scope.TenantID, scope.RegionID).Scan(&stats.RuleCount, &stats.EnabledRuleCount); err != nil {
		return AccuracyStats{}, fmt.Errorf("fingerprint: query rule accuracy: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT observed_type, status, count(*)
		FROM fingerprint_review WHERE tenant_id = $1 AND region_id = $2
		GROUP BY observed_type, status`, scope.TenantID, scope.RegionID)
	if err != nil {
		return AccuracyStats{}, fmt.Errorf("fingerprint: query review accuracy: %w", err)
	}
	defer rows.Close()
	byType := make(map[string]*TypeAccuracy)
	for rows.Next() {
		var observedType, status string
		var count int
		if err := rows.Scan(&observedType, &status, &count); err != nil {
			return AccuracyStats{}, fmt.Errorf("fingerprint: scan review accuracy: %w", err)
		}
		entry, ok := byType[observedType]
		if !ok {
			entry = &TypeAccuracy{DeviceType: observedType}
			byType[observedType] = entry
		}
		entry.Total += count
		switch status {
		case ReviewOpen:
			stats.OpenReviewCount += count
			entry.Open += count
		case ReviewConfirmed:
			stats.ReviewedCount += count
			stats.ConfirmedCount += count
			entry.Confirmed += count
		case ReviewCorrected:
			stats.ReviewedCount += count
			stats.CorrectedCount += count
			entry.Corrected += count
		case ReviewDismissed:
			stats.ReviewedCount += count
			stats.DismissedCount += count
			entry.Dismissed += count
		}
	}
	if err := rows.Err(); err != nil {
		return AccuracyStats{}, fmt.Errorf("fingerprint: iterate review accuracy: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AccuracyStats{}, fmt.Errorf("fingerprint: commit accuracy: %w", err)
	}
	stats.Accuracy = reviewAccuracy(stats.ConfirmedCount, stats.CorrectedCount)
	for _, entry := range byType {
		entry.Accuracy = reviewAccuracy(entry.Confirmed, entry.Corrected)
		stats.ByDeviceType = append(stats.ByDeviceType, *entry)
	}
	sort.Slice(stats.ByDeviceType, func(i, j int) bool {
		return stats.ByDeviceType[i].DeviceType < stats.ByDeviceType[j].DeviceType
	})
	return stats, nil
}

func setScope(ctx context.Context, tx pgx.Tx, scope Scope) error {
	if scope.TenantID == "" || scope.RegionID == "" {
		return fmt.Errorf("%w: tenant and region scope are required", ErrInvalid)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return fmt.Errorf("fingerprint: set tenant and region scope: %w", err)
	}
	return nil
}

func scanRule(row interface{ Scan(...any) error }) (Rule, error) {
	var rule Rule
	if err := row.Scan(
		&rule.FingerprintID, &rule.TenantID, &rule.RegionID, &rule.Name,
		&rule.SignalType, &rule.MatchType, &rule.Pattern, &rule.DeviceType,
		&rule.Vendor, &rule.Model, &rule.OSType,
		&rule.Confidence, &rule.Priority, &rule.Enabled, &rule.Version,
		&rule.CreatedBy, &rule.CreatedAt, &rule.UpdatedBy, &rule.UpdatedAt,
	); err != nil {
		return Rule{}, err
	}
	rule.CreatedAt = rule.CreatedAt.UTC()
	rule.UpdatedAt = rule.UpdatedAt.UTC()
	return rule, nil
}

func scanReview(row interface{ Scan(...any) error }) (Review, error) {
	var review Review
	var reviewedAt *time.Time
	if err := row.Scan(
		&review.ReviewID, &review.TenantID, &review.RegionID, &review.DeviceID,
		&review.DeviceIDHash, &review.EventID, &review.FingerprintID,
		&review.ObservedType, &review.ObservedConfidence, &review.SignalType, &review.SignalValue,
		&review.Status, &review.ReviewedType, &review.ReviewedBy, &review.ReviewNote,
		&reviewedAt, &review.CreatedAt,
	); err != nil {
		return Review{}, err
	}
	review.CreatedAt = review.CreatedAt.UTC()
	if reviewedAt != nil {
		utc := reviewedAt.UTC()
		review.ReviewedAt = &utc
	}
	return review, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
