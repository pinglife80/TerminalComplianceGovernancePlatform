// Package federation 提供区域联邦查询下推能力，仅返回聚合结果，明细不出域。
//
// 设计依据：系统设计 §4.4、§5.12、§6、§7、§8.5，FR-GOV-07，D7。
// 查询在区域 PostgreSQL 的只读事务内执行下推聚合 SQL，并按 tcgp.tenant_id /
// tcgp.region_id 设置行级安全作用域；返回结构不包含任何设备、IP、MAC、主机名明细。
package federation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/l3"
)

// ErrInvalidFilter 表示筛选条件不在允许范围内。
var ErrInvalidFilter = errors.New("federation: invalid filter")

// ErrForbidden 表示查询范围越过请求头声明的租户或区域边界。
var ErrForbidden = errors.New("federation: forbidden scope")

// Scope 是请求的租户与区域数据域。
type Scope struct {
	TenantID string
	RegionID string
}

// Filter 是联邦聚合查询条件。
type Filter struct {
	Verdict   string
	RiskLevel string
	RuleID    string
	StartTime *time.Time
	EndTime   *time.Time
}

// RiskLevelCount 是按风险级别聚合的结果。
type RiskLevelCount struct {
	RiskLevel string `json:"riskLevel"`
	Count     int64  `json:"count"`
}

// RuleAggregate 是按规则与版本聚合的结果。
type RuleAggregate struct {
	RuleID      string `json:"ruleId"`
	RuleVersion string `json:"ruleVersion"`
	Count       int64  `json:"count"`
	FailCount   int64  `json:"failCount"`
}

// Aggregate 是联邦查询返回的聚合指标；严禁包含 deviceId/deviceIdHash/IP/MAC/主机名等明细字段。
type Aggregate struct {
	TenantID    string           `json:"tenantId"`
	RegionID    string           `json:"regionId"`
	Total       int64            `json:"total"`
	Pass        int64            `json:"pass"`
	Fail        int64            `json:"fail"`
	Unknown     int64            `json:"unknown"`
	ByRiskLevel []RiskLevelCount `json:"byRiskLevel"`
	ByRule      []RuleAggregate  `json:"byRule"`
}

// Querier 是联邦聚合查询依赖，便于处理程序单测使用测试替身。
type Querier interface {
	Aggregate(ctx context.Context, scope Scope, filter Filter) (Aggregate, error)
}

// StoreOption 配置联邦查询存储的可选能力。
type StoreOption func(*PostgresStore)

// WithCipher 注入 L3 信封服务用于设备下钻脱敏（仅内存解密并立即脱敏，不落中心库）。
func WithCipher(cipher *l3.EnvelopeService) StoreOption {
	return func(store *PostgresStore) {
		if cipher != nil {
			store.cipher = cipher
		}
	}
}

// WithMaskPolicy 注入脱敏策略；未配置时使用默认策略。
func WithMaskPolicy(policy l3.MaskPolicy) StoreOption {
	return func(store *PostgresStore) {
		if strings.TrimSpace(policy.Placeholder) == "" {
			return
		}
		store.maskPolicy = policy
	}
}

// PostgresStore 是区域 PostgreSQL 的联邦聚合查询实现。
type PostgresStore struct {
	pool       *pgxpool.Pool
	cipher     *l3.EnvelopeService
	maskPolicy l3.MaskPolicy
}

// NewPostgresStore 创建区域联邦聚合查询存储。
func NewPostgresStore(pool *pgxpool.Pool, options ...StoreOption) *PostgresStore {
	store := &PostgresStore{pool: pool, maskPolicy: l3.DefaultMaskPolicy()}
	for _, option := range options {
		option(store)
	}
	return store
}

var riskLevelOrder = []string{"LOW", "MEDIUM", "HIGH", "CRITICAL"}

// Aggregate 在区域库执行下推聚合 SQL，只返回聚合指标，不读取或返回明细列。
func (s *PostgresStore) Aggregate(ctx context.Context, scope Scope, filter Filter) (Aggregate, error) {
	normalized, err := normalizeFilter(filter)
	if err != nil {
		return Aggregate{}, err
	}
	where, args, err := buildWhere(scope, normalized)
	if err != nil {
		return Aggregate{}, err
	}

	tx, err := s.begin(ctx, scope)
	if err != nil {
		return Aggregate{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	result := Aggregate{
		TenantID:    scope.TenantID,
		RegionID:    scope.RegionID,
		ByRiskLevel: make([]RiskLevelCount, 0, len(riskLevelOrder)),
		ByRule:      make([]RuleAggregate, 0),
	}

	if err := tx.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE verdict = 'PASS'),
		       count(*) FILTER (WHERE verdict = 'FAIL'),
		       count(*) FILTER (WHERE verdict = 'UNKNOWN'),
		       count(*)
		FROM compliance_result
		WHERE `+where, args...).Scan(&result.Pass, &result.Fail, &result.Unknown, &result.Total); err != nil {
		return Aggregate{}, fmt.Errorf("federation: aggregate verdict counts: %w", err)
	}

	riskRows, err := tx.Query(ctx, `
		SELECT risk_level, count(*)
		FROM compliance_result
		WHERE `+where+`
		GROUP BY risk_level`, args...)
	if err != nil {
		return Aggregate{}, fmt.Errorf("federation: aggregate risk levels: %w", err)
	}
	defer riskRows.Close()
	riskCounts := map[string]int64{}
	for riskRows.Next() {
		var level string
		var count int64
		if err := riskRows.Scan(&level, &count); err != nil {
			return Aggregate{}, fmt.Errorf("federation: scan risk level: %w", err)
		}
		riskCounts[level] = count
	}
	if err := riskRows.Err(); err != nil {
		return Aggregate{}, fmt.Errorf("federation: iterate risk levels: %w", err)
	}
	for _, level := range riskLevelOrder {
		result.ByRiskLevel = append(result.ByRiskLevel, RiskLevelCount{
			RiskLevel: level,
			Count:     riskCounts[level],
		})
	}

	ruleRows, err := tx.Query(ctx, `
		SELECT rule_id, rule_version, count(*), count(*) FILTER (WHERE verdict = 'FAIL')
		FROM compliance_result
		WHERE `+where+`
		GROUP BY rule_id, rule_version
		ORDER BY rule_id, rule_version`, args...)
	if err != nil {
		return Aggregate{}, fmt.Errorf("federation: aggregate rules: %w", err)
	}
	defer ruleRows.Close()
	for ruleRows.Next() {
		var item RuleAggregate
		if err := ruleRows.Scan(&item.RuleID, &item.RuleVersion, &item.Count, &item.FailCount); err != nil {
			return Aggregate{}, fmt.Errorf("federation: scan rule aggregate: %w", err)
		}
		result.ByRule = append(result.ByRule, item)
	}
	if err := ruleRows.Err(); err != nil {
		return Aggregate{}, fmt.Errorf("federation: iterate rule aggregates: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Aggregate{}, fmt.Errorf("federation: commit aggregate query: %w", err)
	}
	return result, nil
}

func (s *PostgresStore) begin(ctx context.Context, scope Scope) (pgx.Tx, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("federation: postgres store requires a pool")
	}
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.RegionID) == "" {
		return nil, fmt.Errorf("%w: tenant and region context are required", ErrForbidden)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("federation: begin read-only transaction: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		SELECT set_config('tcgp.tenant_id', $1, true),
		       set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("federation: set tenant and region scope: %w", err)
	}
	return tx, nil
}

// buildWhere 生成带参数占位的租户/区域与过滤条件，SQL 仅投影聚合函数。
func buildWhere(scope Scope, filter Filter) (string, []any, error) {
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.RegionID) == "" {
		return "", nil, fmt.Errorf("%w: tenant and region context are required", ErrForbidden)
	}
	normalized, err := normalizeFilter(filter)
	if err != nil {
		return "", nil, err
	}
	conditions := []string{"tenant_id = $1", "region_id = $2"}
	args := []any{scope.TenantID, scope.RegionID}
	if normalized.Verdict != "" {
		args = append(args, normalized.Verdict)
		conditions = append(conditions, fmt.Sprintf("verdict = $%d", len(args)))
	}
	if normalized.RiskLevel != "" {
		args = append(args, normalized.RiskLevel)
		conditions = append(conditions, fmt.Sprintf("risk_level = $%d", len(args)))
	}
	if normalized.RuleID != "" {
		args = append(args, normalized.RuleID)
		conditions = append(conditions, fmt.Sprintf("rule_id = $%d", len(args)))
	}
	if normalized.StartTime != nil {
		args = append(args, *normalized.StartTime)
		conditions = append(conditions, fmt.Sprintf("evaluated_at >= $%d", len(args)))
	}
	if normalized.EndTime != nil {
		args = append(args, *normalized.EndTime)
		conditions = append(conditions, fmt.Sprintf("evaluated_at <= $%d", len(args)))
	}
	return strings.Join(conditions, " AND "), args, nil
}

func normalizeFilter(filter Filter) (Filter, error) {
	normalized := Filter{
		Verdict:   strings.ToUpper(strings.TrimSpace(filter.Verdict)),
		RiskLevel: strings.ToUpper(strings.TrimSpace(filter.RiskLevel)),
		RuleID:    strings.TrimSpace(filter.RuleID),
		StartTime: filter.StartTime,
		EndTime:   filter.EndTime,
	}
	if normalized.Verdict != "" && !validVerdicts[normalized.Verdict] {
		return Filter{}, fmt.Errorf("%w: verdict=%s", ErrInvalidFilter, normalized.Verdict)
	}
	if normalized.RiskLevel != "" && !validRiskLevels[normalized.RiskLevel] {
		return Filter{}, fmt.Errorf("%w: riskLevel=%s", ErrInvalidFilter, normalized.RiskLevel)
	}
	if len(normalized.RuleID) > maxRuleIDLength {
		return Filter{}, fmt.Errorf("%w: ruleId length exceeds %d", ErrInvalidFilter, maxRuleIDLength)
	}
	if normalized.StartTime != nil && normalized.EndTime != nil && normalized.StartTime.After(*normalized.EndTime) {
		return Filter{}, fmt.Errorf("%w: startTime must not be after endTime", ErrInvalidFilter)
	}
	return normalized, nil
}

const maxRuleIDLength = 128

var validVerdicts = map[string]bool{"PASS": true, "FAIL": true, "UNKNOWN": true}

var validRiskLevels = map[string]bool{
	"LOW": true, "MEDIUM": true, "HIGH": true, "CRITICAL": true,
}
