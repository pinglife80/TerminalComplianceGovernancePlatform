package reporting

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var metricDefinitions = map[string]string{
	"complianceRate":    "PASS / 检测结果总数（PASS+FAIL+UNKNOWN）",
	"coverageRate":      "窗口内有检测结果的设备数 / 区域内未删除设备总数",
	"enforcementRate":   "EFFECTIVE / (EFFECTIVE+FAILED+ROLLED_BACK)",
	"falsePositiveRate": "被独立标记为误报的 FAIL 结果数 / FAIL 结果总数（false_positive=true 且原 verdict=FAIL）；不以处置回滚替代误报标记",
}

// PostgresStore 使用区域 PostgreSQL 只读事务聚合报表指标。
type PostgresStore struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool, now: time.Now}
}

func (s *PostgresStore) begin(ctx context.Context, scope Scope) (pgx.Tx, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("reporting: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("reporting: begin read-only transaction: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("reporting: set tenant and region scope: %w", err)
	}
	return tx, nil
}

func (s *PostgresStore) Report(ctx context.Context, scope Scope, query Query) (Report, error) {
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.RegionID) == "" {
		return Report{}, errors.New("reporting: tenant and region scope required")
	}
	location, err := time.LoadLocation(query.Timezone)
	if err != nil {
		return Report{}, fmt.Errorf("reporting: invalid timezone: %w", err)
	}
	tx, err := s.begin(ctx, scope)
	if err != nil {
		return Report{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	summary := Metrics{}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device
		WHERE tenant_id = $1 AND region_id = $2 AND deleted_at IS NULL`,
		scope.TenantID, scope.RegionID).Scan(&summary.TotalDevices); err != nil {
		return Report{}, fmt.Errorf("reporting: count devices: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(DISTINCT device_id_hash) FROM compliance_result
		WHERE tenant_id = $1 AND region_id = $2 AND evaluated_at >= $3 AND evaluated_at <= $4`,
		scope.TenantID, scope.RegionID, query.From, query.To).Scan(&summary.EvaluatedDevices); err != nil {
		return Report{}, fmt.Errorf("reporting: count evaluated devices: %w", err)
	}
	summary.CoverageRate = rate(summary.EvaluatedDevices, summary.TotalDevices)

	args := []any{scope.TenantID, scope.RegionID, query.From, query.To}
	ruleClause := ""
	if strings.TrimSpace(query.RuleID) != "" {
		args = append(args, strings.TrimSpace(query.RuleID))
		ruleClause = fmt.Sprintf(" AND rule_id = $%d", len(args))
	}

	var falsePositiveMarked int
	if err := tx.QueryRow(ctx, `SELECT count(*),
		count(*) FILTER (WHERE verdict = 'PASS'),
		count(*) FILTER (WHERE verdict = 'FAIL'),
		count(*) FILTER (WHERE verdict = 'UNKNOWN'),
		count(*) FILTER (WHERE verdict = 'FAIL' AND false_positive)
		FROM compliance_result
		WHERE tenant_id = $1 AND region_id = $2 AND evaluated_at >= $3 AND evaluated_at <= $4`+ruleClause,
		args...).Scan(
		&summary.ComplianceTotal, &summary.Pass, &summary.Fail, &summary.Unknown,
		&falsePositiveMarked); err != nil {
		return Report{}, fmt.Errorf("reporting: compliance summary: %w", err)
	}
	summary.ComplianceRate = rate(summary.Pass, summary.ComplianceTotal)
	summary.FalsePositiveRate = rate(falsePositiveMarked, summary.Fail)

	if err := tx.QueryRow(ctx, `SELECT count(*),
		count(*) FILTER (WHERE state = 'EFFECTIVE'),
		count(*) FILTER (WHERE state = 'FAILED'),
		count(*) FILTER (WHERE state = 'ROLLED_BACK')
		FROM action
		WHERE tenant_id = $1 AND region_id = $2 AND created_at >= $3 AND created_at <= $4`+ruleClause,
		args...).Scan(
		&summary.ActionTotal, &summary.Effective, &summary.Failed, &summary.RolledBack); err != nil {
		return Report{}, fmt.Errorf("reporting: action summary: %w", err)
	}
	summary.OtherActions = summary.ActionTotal - summary.Effective - summary.Failed - summary.RolledBack
	if summary.OtherActions < 0 {
		summary.OtherActions = 0
	}
	summary.EnforcementRate = rate(summary.Effective, summary.Effective+summary.Failed+summary.RolledBack)

	if err := tx.QueryRow(ctx, `SELECT count(*),
		count(*) FILTER (WHERE state IN ('NEW', 'ACKNOWLEDGED', 'ESCALATED')),
		count(*) FILTER (WHERE state = 'RESOLVED'),
		count(*) FILTER (WHERE state = 'CLOSED')
		FROM alert
		WHERE tenant_id = $1 AND region_id = $2 AND created_at >= $3 AND created_at <= $4`+ruleClause,
		args...).Scan(
		&summary.AlertTotal, &summary.AlertOpen, &summary.AlertResolved, &summary.AlertClosed); err != nil {
		return Report{}, fmt.Errorf("reporting: alert summary: %w", err)
	}

	byRule, err := buildRuleReports(ctx, tx, args, ruleClause)
	if err != nil {
		return Report{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Report{}, fmt.Errorf("reporting: commit report query: %w", err)
	}
	now := time.Now().UTC()
	if s.now != nil {
		now = s.now().UTC()
	}
	return Report{
		TenantID:          scope.TenantID,
		RegionID:          scope.RegionID,
		From:              query.From.UTC(),
		To:                query.To.UTC(),
		FromLocal:         query.From.In(location).Format("2006-01-02 15:04:05 -07:00"),
		ToLocal:           query.To.In(location).Format("2006-01-02 15:04:05 -07:00"),
		Timezone:          query.Timezone,
		GeneratedAt:       now,
		MetricDefinitions: metricDefinitions,
		Summary:           summary,
		ByRule:            byRule,
	}, nil
}

type ruleKey struct {
	ruleID      string
	ruleVersion string
}

func buildRuleReports(
	ctx context.Context, tx pgx.Tx, args []any, ruleClause string,
) ([]RuleReport, error) {
	rows := map[ruleKey]*RuleReport{}
	get := func(ruleID, ruleVersion string) *RuleReport {
		key := ruleKey{ruleID: ruleID, ruleVersion: ruleVersion}
		if existing, ok := rows[key]; ok {
			return existing
		}
		item := &RuleReport{RuleID: ruleID, RuleVersion: ruleVersion}
		rows[key] = item
		return item
	}

	complianceRows, err := tx.Query(ctx, `SELECT rule_id, rule_version, count(*),
		count(*) FILTER (WHERE verdict = 'PASS'),
		count(*) FILTER (WHERE verdict = 'FAIL'),
		count(*) FILTER (WHERE verdict = 'UNKNOWN'),
		count(*) FILTER (WHERE verdict = 'FAIL' AND false_positive)
		FROM compliance_result
		WHERE tenant_id = $1 AND region_id = $2 AND evaluated_at >= $3 AND evaluated_at <= $4`+ruleClause+`
		GROUP BY rule_id, rule_version ORDER BY rule_id, rule_version`, args...)
	if err != nil {
		return nil, fmt.Errorf("reporting: rule compliance: %w", err)
	}
	for complianceRows.Next() {
		var ruleID, ruleVersion string
		var total, pass, fail, unknown, falsePositiveMarked int
		if err := complianceRows.Scan(&ruleID, &ruleVersion, &total, &pass, &fail, &unknown,
			&falsePositiveMarked); err != nil {
			complianceRows.Close()
			return nil, fmt.Errorf("reporting: scan rule compliance: %w", err)
		}
		item := get(ruleID, ruleVersion)
		item.Total = total
		item.Pass = pass
		item.Fail = fail
		item.Unknown = unknown
		item.ComplianceRate = rate(pass, total)
		item.FalsePositiveRate = rate(falsePositiveMarked, fail)
	}
	if err := complianceRows.Err(); err != nil {
		complianceRows.Close()
		return nil, err
	}
	complianceRows.Close()

	actionRows, err := tx.Query(ctx, `SELECT rule_id, rule_version, count(*),
		count(*) FILTER (WHERE state = 'EFFECTIVE'),
		count(*) FILTER (WHERE state = 'FAILED'),
		count(*) FILTER (WHERE state = 'ROLLED_BACK')
		FROM action
		WHERE tenant_id = $1 AND region_id = $2 AND created_at >= $3 AND created_at <= $4
		  AND rule_id IS NOT NULL AND rule_id <> ''`+ruleClause+`
		GROUP BY rule_id, rule_version ORDER BY rule_id, rule_version`, args...)
	if err != nil {
		return nil, fmt.Errorf("reporting: rule actions: %w", err)
	}
	for actionRows.Next() {
		var ruleID, ruleVersion string
		var total, effective, failed, rolledBack int
		if err := actionRows.Scan(&ruleID, &ruleVersion, &total, &effective, &failed, &rolledBack); err != nil {
			actionRows.Close()
			return nil, fmt.Errorf("reporting: scan rule actions: %w", err)
		}
		item := get(ruleID, ruleVersion)
		item.ActionTotal = total
		item.Effective = effective
		item.Failed = failed
		item.RolledBack = rolledBack
		item.EnforcementRate = rate(effective, effective+failed+rolledBack)
	}
	if err := actionRows.Err(); err != nil {
		actionRows.Close()
		return nil, err
	}
	actionRows.Close()

	result := make([]RuleReport, 0, len(rows))
	for _, item := range rows {
		result = append(result, *item)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].RuleID != result[j].RuleID {
			return result[i].RuleID < result[j].RuleID
		}
		return result[i].RuleVersion < result[j].RuleVersion
	})
	return result, nil
}

func rate(numerator, denominator int) float64 {
	if denominator <= 0 {
		return 0
	}
	return math.Round(float64(numerator)/float64(denominator)*10000) / 10000
}
