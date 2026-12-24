package falsepositive

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore 使用区域 PostgreSQL 持久化误报复核记录、样例库与改进项；
// 所有读写事务均先设置 tcgp.tenant_id / tcgp.region_id，由 RLS 强制数据域隔离。
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore 创建区域误报复核存储。
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) begin(ctx context.Context, scope Scope, readOnly bool) (pgx.Tx, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("falsepositive: postgres store requires a pool")
	}
	options := pgx.TxOptions{}
	if readOnly {
		options.AccessMode = pgx.ReadOnly
	}
	tx, err := s.pool.BeginTx(ctx, options)
	if err != nil {
		return nil, fmt.Errorf("falsepositive: begin transaction: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("falsepositive: set tenant and region scope: %w", err)
	}
	return tx, nil
}

// FindResult 读取检测结果最小视图。
func (s *PostgresStore) FindResult(
	ctx context.Context, scope Scope, resultID string) (ResultSnapshot, error) {
	tx, err := s.begin(ctx, scope, true)
	if err != nil {
		return ResultSnapshot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var item ResultSnapshot
	var evidence []byte
	err = tx.QueryRow(ctx, `
		SELECT result_id, tenant_id::text, region_id::text, encode(device_id_hash, 'hex'),
		       COALESCE(event_id, ''), rule_id, rule_version, verdict, matched_evidence, false_positive
		FROM compliance_result
		WHERE tenant_id = $1 AND region_id = $2 AND result_id = $3`,
		scope.TenantID, scope.RegionID, resultID).Scan(
		&item.ResultID, &item.TenantID, &item.RegionID, &item.DeviceIDHash,
		&item.EventID, &item.RuleID, &item.RuleVersion, &item.Verdict,
		&evidence, &item.FalsePositive)
	if errors.Is(err, pgx.ErrNoRows) {
		return ResultSnapshot{}, ErrNotFound
	}
	if err != nil {
		return ResultSnapshot{}, fmt.Errorf("falsepositive: find result: %w", err)
	}
	if err := json.Unmarshal(evidence, &item.MatchedEvidence); err != nil {
		return ResultSnapshot{}, fmt.Errorf("falsepositive: decode matched evidence: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ResultSnapshot{}, fmt.Errorf("falsepositive: commit find result: %w", err)
	}
	return item, nil
}

// Mark 在同一事务内回写检测结果误报标记并写入复核记录、样例与改进项。
func (s *PostgresStore) Mark(
	ctx context.Context, scope Scope, review Review, sample Sample, improvement Improvement) (bool, error) {
	tx, err := s.begin(ctx, scope, false)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	command, err := tx.Exec(ctx, `
		UPDATE compliance_result
		SET false_positive = true,
		    false_positive_marked_at = $4,
		    false_positive_marked_by = $5,
		    false_positive_reason = $6,
		    false_positive_category = $7,
		    false_positive_review_id = $8
		WHERE tenant_id = $1 AND region_id = $2 AND result_id = $3 AND false_positive = false`,
		scope.TenantID, scope.RegionID, review.ResultID, review.MarkedAt, review.MarkedBy,
		review.Reason, review.Category, review.ReviewID)
	if err != nil {
		return false, fmt.Errorf("falsepositive: mark compliance result: %w", err)
	}
	if command.RowsAffected() == 0 {
		var marked bool
		err := tx.QueryRow(ctx, `SELECT false_positive FROM compliance_result
			WHERE tenant_id = $1 AND region_id = $2 AND result_id = $3`,
			scope.TenantID, scope.RegionID, review.ResultID).Scan(&marked)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, ErrNotFound
		}
		if err != nil {
			return false, fmt.Errorf("falsepositive: check compliance result: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("falsepositive: commit existing mark: %w", err)
		}
		return false, nil
	}

	reviewDeviceHash, err := hex.DecodeString(review.DeviceIDHash)
	if err != nil {
		return false, fmt.Errorf("falsepositive: decode review device hash: %w", err)
	}
	command, err = tx.Exec(ctx, `
		INSERT INTO false_positive_review (
			review_id, tenant_id, region_id, result_id, rule_id, rule_version,
			device_id_hash, category, reason, list_unblock_requested, list_id, entry_id,
			list_unblocked, list_unblock_count, sample_id, improvement_id, marked_by, marked_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), NULLIF($12, ''),
		          $13, $14, $15, $16, $17, $18)
		ON CONFLICT (tenant_id, region_id, result_id) DO NOTHING`,
		review.ReviewID, scope.TenantID, scope.RegionID, review.ResultID,
		review.RuleID, review.RuleVersion, reviewDeviceHash, review.Category, review.Reason,
		review.ListUnblockRequested, review.ListID, review.EntryID, review.ListUnblocked,
		review.ListUnblockCount, review.SampleID, review.ImprovementID, review.MarkedBy, review.MarkedAt)
	if err != nil {
		return false, fmt.Errorf("falsepositive: insert review: %w", err)
	}
	if command.RowsAffected() == 0 {
		return false, nil
	}

	sampleDeviceHash, err := hex.DecodeString(sample.DeviceIDHash)
	if err != nil {
		return false, fmt.Errorf("falsepositive: decode sample device hash: %w", err)
	}
	evidence := sample.MatchedEvidence
	if evidence == nil {
		evidence = []string{}
	}
	evidenceJSON, err := json.Marshal(evidence)
	if err != nil {
		return false, fmt.Errorf("falsepositive: encode sample evidence: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO rule_sample (
			sample_id, tenant_id, region_id, rule_id, rule_version, result_id, event_id,
			device_id_hash, expected_verdict, matched_evidence, source, reason, created_by, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (tenant_id, region_id, result_id) DO NOTHING`,
		sample.SampleID, scope.TenantID, scope.RegionID, sample.RuleID, sample.RuleVersion,
		sample.ResultID, sample.EventID, sampleDeviceHash, sample.ExpectedVerdict,
		evidenceJSON, sample.Source, sample.Reason, sample.CreatedBy, sample.CreatedAt); err != nil {
		return false, fmt.Errorf("falsepositive: insert sample: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO improvement_item (
			improvement_id, tenant_id, region_id, rule_id, rule_version, category, status,
			summary, source_review_id, created_by, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (tenant_id, improvement_id) DO NOTHING`,
		improvement.ImprovementID, scope.TenantID, scope.RegionID, improvement.RuleID,
		improvement.RuleVersion, improvement.Category, improvement.Status, improvement.Summary,
		improvement.SourceReviewID, improvement.CreatedBy, improvement.CreatedAt,
		improvement.UpdatedAt); err != nil {
		return false, fmt.Errorf("falsepositive: insert improvement: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("falsepositive: commit mark: %w", err)
	}
	return true, nil
}

const reviewColumns = `review_id, tenant_id::text, region_id::text, result_id, rule_id, rule_version,
	encode(device_id_hash, 'hex'), category, reason, list_unblock_requested,
	COALESCE(list_id, ''), COALESCE(entry_id, ''), list_unblocked, list_unblock_count,
	sample_id, improvement_id, marked_by, marked_at`

func scanReview(scan func(...any) error) (Review, error) {
	var item Review
	err := scan(&item.ReviewID, &item.TenantID, &item.RegionID, &item.ResultID,
		&item.RuleID, &item.RuleVersion, &item.DeviceIDHash, &item.Category, &item.Reason,
		&item.ListUnblockRequested, &item.ListID, &item.EntryID, &item.ListUnblocked,
		&item.ListUnblockCount, &item.SampleID, &item.ImprovementID, &item.MarkedBy, &item.MarkedAt)
	return item, err
}

const sampleColumns = `sample_id, tenant_id::text, region_id::text, rule_id, rule_version, result_id,
	COALESCE(event_id, ''), encode(device_id_hash, 'hex'), expected_verdict, matched_evidence,
	source, reason, created_by, created_at`

func scanSample(scan func(...any) error) (Sample, error) {
	var item Sample
	var evidence []byte
	err := scan(&item.SampleID, &item.TenantID, &item.RegionID, &item.RuleID, &item.RuleVersion,
		&item.ResultID, &item.EventID, &item.DeviceIDHash, &item.ExpectedVerdict, &evidence,
		&item.Source, &item.Reason, &item.CreatedBy, &item.CreatedAt)
	if err != nil {
		return Sample{}, err
	}
	if err := json.Unmarshal(evidence, &item.MatchedEvidence); err != nil {
		return Sample{}, fmt.Errorf("falsepositive: decode sample evidence: %w", err)
	}
	if item.MatchedEvidence == nil {
		item.MatchedEvidence = []string{}
	}
	return item, nil
}

const improvementColumns = `improvement_id, tenant_id::text, region_id::text, rule_id, rule_version,
	category, status, summary, source_review_id, created_by, created_at, updated_at`

func scanImprovement(scan func(...any) error) (Improvement, error) {
	var item Improvement
	err := scan(&item.ImprovementID, &item.TenantID, &item.RegionID, &item.RuleID,
		&item.RuleVersion, &item.Category, &item.Status, &item.Summary, &item.SourceReviewID,
		&item.CreatedBy, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

// GetByResult 按检测结果读取复核关联数据。
func (s *PostgresStore) GetByResult(
	ctx context.Context, scope Scope, resultID string) (Bundle, bool, error) {
	tx, err := s.begin(ctx, scope, true)
	if err != nil {
		return Bundle{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	review, err := scanReview(tx.QueryRow(ctx, `SELECT `+reviewColumns+` FROM false_positive_review
		WHERE tenant_id = $1 AND region_id = $2 AND result_id = $3`,
		scope.TenantID, scope.RegionID, resultID).Scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return Bundle{}, false, nil
	}
	if err != nil {
		return Bundle{}, false, fmt.Errorf("falsepositive: get review by result: %w", err)
	}
	bundle := Bundle{Review: review}
	sample, err := scanSample(tx.QueryRow(ctx, `SELECT `+sampleColumns+` FROM rule_sample
		WHERE tenant_id = $1 AND region_id = $2 AND sample_id = $3`,
		scope.TenantID, scope.RegionID, review.SampleID).Scan)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Bundle{}, false, fmt.Errorf("falsepositive: get sample by id: %w", err)
	}
	if err == nil {
		bundle.Sample = sample
	}
	improvement, err := scanImprovement(tx.QueryRow(ctx, `SELECT `+improvementColumns+` FROM improvement_item
		WHERE tenant_id = $1 AND region_id = $2 AND improvement_id = $3`,
		scope.TenantID, scope.RegionID, review.ImprovementID).Scan)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Bundle{}, false, fmt.Errorf("falsepositive: get improvement by id: %w", err)
	}
	if err == nil {
		bundle.Improvement = improvement
	}
	if err := tx.Commit(ctx); err != nil {
		return Bundle{}, false, fmt.Errorf("falsepositive: commit get review: %w", err)
	}
	return bundle, true, nil
}

// ListReviews 分页查询复核记录。
func (s *PostgresStore) ListReviews(
	ctx context.Context, scope Scope, filter ReviewFilter, paging Paging) (Page[Review], error) {
	conditions := []string{"tenant_id = $1", "region_id = $2"}
	args := []any{scope.TenantID, scope.RegionID}
	appendEqual := func(column, value string) {
		if value == "" {
			return
		}
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	appendEqual("result_id", filter.ResultID)
	appendEqual("rule_id", filter.RuleID)
	appendEqual("category", filter.Category)
	where := strings.Join(conditions, " AND ")

	tx, err := s.begin(ctx, scope, true)
	if err != nil {
		return Page[Review]{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM false_positive_review WHERE "+where, args...).Scan(&total); err != nil {
		return Page[Review]{}, fmt.Errorf("falsepositive: count reviews: %w", err)
	}
	queryArgs := append(append([]any{}, args...), paging.PageSize, (paging.Page-1)*paging.PageSize)
	rows, err := tx.Query(ctx, `SELECT `+reviewColumns+` FROM false_positive_review WHERE `+where+`
		ORDER BY marked_at DESC, review_id DESC
		LIMIT $`+fmt.Sprint(len(args)+1)+` OFFSET $`+fmt.Sprint(len(args)+2), queryArgs...)
	if err != nil {
		return Page[Review]{}, fmt.Errorf("falsepositive: list reviews: %w", err)
	}
	defer rows.Close()
	items := make([]Review, 0, paging.PageSize)
	for rows.Next() {
		item, err := scanReview(rows.Scan)
		if err != nil {
			return Page[Review]{}, fmt.Errorf("falsepositive: scan review: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[Review]{}, fmt.Errorf("falsepositive: iterate reviews: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Page[Review]{}, fmt.Errorf("falsepositive: commit list reviews: %w", err)
	}
	return Page[Review]{Items: items, Page: paging.Page, PageSize: paging.PageSize, Total: total}, nil
}

// ListSamples 分页查询样例库。
func (s *PostgresStore) ListSamples(
	ctx context.Context, scope Scope, filter SampleFilter, paging Paging) (Page[Sample], error) {
	conditions := []string{"tenant_id = $1", "region_id = $2"}
	args := []any{scope.TenantID, scope.RegionID}
	appendEqual := func(column, value string) {
		if value == "" {
			return
		}
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	appendEqual("rule_id", filter.RuleID)
	appendEqual("result_id", filter.ResultID)
	where := strings.Join(conditions, " AND ")

	tx, err := s.begin(ctx, scope, true)
	if err != nil {
		return Page[Sample]{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM rule_sample WHERE "+where, args...).Scan(&total); err != nil {
		return Page[Sample]{}, fmt.Errorf("falsepositive: count samples: %w", err)
	}
	queryArgs := append(append([]any{}, args...), paging.PageSize, (paging.Page-1)*paging.PageSize)
	rows, err := tx.Query(ctx, `SELECT `+sampleColumns+` FROM rule_sample WHERE `+where+`
		ORDER BY created_at DESC, sample_id DESC
		LIMIT $`+fmt.Sprint(len(args)+1)+` OFFSET $`+fmt.Sprint(len(args)+2), queryArgs...)
	if err != nil {
		return Page[Sample]{}, fmt.Errorf("falsepositive: list samples: %w", err)
	}
	defer rows.Close()
	items := make([]Sample, 0, paging.PageSize)
	for rows.Next() {
		item, err := scanSample(rows.Scan)
		if err != nil {
			return Page[Sample]{}, fmt.Errorf("falsepositive: scan sample: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[Sample]{}, fmt.Errorf("falsepositive: iterate samples: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Page[Sample]{}, fmt.Errorf("falsepositive: commit list samples: %w", err)
	}
	return Page[Sample]{Items: items, Page: paging.Page, PageSize: paging.PageSize, Total: total}, nil
}

// ListImprovements 分页查询改进项。
func (s *PostgresStore) ListImprovements(
	ctx context.Context, scope Scope, filter ImprovementFilter, paging Paging) (Page[Improvement], error) {
	conditions := []string{"tenant_id = $1", "region_id = $2"}
	args := []any{scope.TenantID, scope.RegionID}
	appendEqual := func(column, value string) {
		if value == "" {
			return
		}
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	appendEqual("rule_id", filter.RuleID)
	appendEqual("status", filter.Status)
	where := strings.Join(conditions, " AND ")

	tx, err := s.begin(ctx, scope, true)
	if err != nil {
		return Page[Improvement]{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM improvement_item WHERE "+where, args...).Scan(&total); err != nil {
		return Page[Improvement]{}, fmt.Errorf("falsepositive: count improvements: %w", err)
	}
	queryArgs := append(append([]any{}, args...), paging.PageSize, (paging.Page-1)*paging.PageSize)
	rows, err := tx.Query(ctx, `SELECT `+improvementColumns+` FROM improvement_item WHERE `+where+`
		ORDER BY created_at DESC, improvement_id DESC
		LIMIT $`+fmt.Sprint(len(args)+1)+` OFFSET $`+fmt.Sprint(len(args)+2), queryArgs...)
	if err != nil {
		return Page[Improvement]{}, fmt.Errorf("falsepositive: list improvements: %w", err)
	}
	defer rows.Close()
	items := make([]Improvement, 0, paging.PageSize)
	for rows.Next() {
		item, err := scanImprovement(rows.Scan)
		if err != nil {
			return Page[Improvement]{}, fmt.Errorf("falsepositive: scan improvement: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[Improvement]{}, fmt.Errorf("falsepositive: iterate improvements: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Page[Improvement]{}, fmt.Errorf("falsepositive: commit list improvements: %w", err)
	}
	return Page[Improvement]{Items: items, Page: paging.Page, PageSize: paging.PageSize, Total: total}, nil
}
