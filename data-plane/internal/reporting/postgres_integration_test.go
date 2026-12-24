package reporting

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestPostgresStoreAggregatesMetricsAndRuleDimensions 需要 TEST_POSTGRES_DSN，
// 验证报表 SQL 聚合、规则维度 join 与比率口径。
func TestPostgresStoreAggregatesMetricsAndRuleDimensions(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN 未设置，跳过 PostgreSQL 集成测试")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	schema := fmt.Sprintf("reporting_it_%d", time.Now().UnixNano())
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") }()
	for _, file := range []string{
		"../../migrations/V1__device.sql",
		"../../migrations/V3__compliance_result.sql",
		"../../migrations/V4__action.sql",
		"../../migrations/V10__alert_lifecycle.sql",
		"../../migrations/V14__action_rule_id.sql",
		"../../migrations/V17__false_positive.sql",
	} {
		applyMigrationFile(t, ctx, pool, file)
	}

	// RLS 未在测试 schema 启用（owner 连接）；用显式 tenant/region 条件验证聚合隔离。
	otherTenant := "44444444-4444-4444-8444-444444444444"
	for _, statement := range []string{
		`INSERT INTO device (tenant_id, region_id) VALUES ('` + testTenant + `', '` + testRegion + `')`,
		`INSERT INTO device (tenant_id, region_id) VALUES ('` + testTenant + `', '` + testRegion + `')`,
		`INSERT INTO device (tenant_id, region_id) VALUES ('` + otherTenant + `', '` + testRegion + `')`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seed device: %v", err)
		}
	}
	hashA := strings.Repeat("aa", 32)
	hashB := strings.Repeat("bb", 32)
	hashOther, _ := hex.DecodeString(strings.Repeat("cc", 32))
	_ = hashOther
	base := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	complianceStmts := []string{
		`INSERT INTO compliance_result (result_id, tenant_id, region_id, device_id_hash, rule_id, rule_version, verdict, risk_level, evaluated_at)
		 VALUES ('r1', '` + testTenant + `', '` + testRegion + `', decode('` + hashA + `','hex'), 'R-1', 'v1', 'PASS', 'LOW', '` + base.Format(time.RFC3339) + `')`,
		`INSERT INTO compliance_result (result_id, tenant_id, region_id, device_id_hash, rule_id, rule_version, verdict, risk_level, evaluated_at)
		 VALUES ('r2', '` + testTenant + `', '` + testRegion + `', decode('` + hashB + `','hex'), 'R-1', 'v1', 'FAIL', 'HIGH', '` + base.Add(time.Minute).Format(time.RFC3339) + `')`,
		`INSERT INTO compliance_result (result_id, tenant_id, region_id, device_id_hash, rule_id, rule_version, verdict, risk_level, evaluated_at)
		 VALUES ('r3', '` + testTenant + `', '` + testRegion + `', decode('` + hashB + `','hex'), 'R-1', 'v1', 'UNKNOWN', 'MEDIUM', '` + base.Add(2*time.Minute).Format(time.RFC3339) + `')`,
		`INSERT INTO compliance_result (result_id, tenant_id, region_id, device_id_hash, rule_id, rule_version, verdict, risk_level, evaluated_at)
		 VALUES ('r4', '` + otherTenant + `', '` + testRegion + `', decode('` + hashA + `','hex'), 'R-1', 'v1', 'PASS', 'LOW', '` + base.Format(time.RFC3339) + `')`,
	}
	for _, statement := range complianceStmts {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seed compliance result: %v", err)
		}
	}
	actionStmts := []string{
		`INSERT INTO action (action_id, tenant_id, region_id, device_id_hash, action_type, state, rule_version, rule_id, command_id, idempotency_key, requested_by, created_at, updated_at)
		 VALUES ('a1', '` + testTenant + `', '` + testRegion + `', decode('` + hashB + `','hex'), 'BLOCK', 'EFFECTIVE', 'v1', 'R-1', 'cmd-1', 'idem-1', 'system', '` + base.Format(time.RFC3339) + `', '` + base.Format(time.RFC3339) + `')`,
		`INSERT INTO action (action_id, tenant_id, region_id, device_id_hash, action_type, state, rule_version, rule_id, command_id, idempotency_key, requested_by, created_at, updated_at)
		 VALUES ('a2', '` + testTenant + `', '` + testRegion + `', decode('` + hashB + `','hex'), 'BLOCK', 'ROLLED_BACK', 'v1', 'R-1', 'cmd-2', 'idem-2', 'system', '` + base.Format(time.RFC3339) + `', '` + base.Format(time.RFC3339) + `')`,
		`INSERT INTO action (action_id, tenant_id, region_id, device_id_hash, action_type, state, rule_version, rule_id, command_id, idempotency_key, requested_by, created_at, updated_at)
		 VALUES ('a3', '` + otherTenant + `', '` + testRegion + `', decode('` + hashB + `','hex'), 'BLOCK', 'EFFECTIVE', 'v1', 'R-1', 'cmd-3', 'idem-3', 'system', '` + base.Format(time.RFC3339) + `', '` + base.Format(time.RFC3339) + `')`,
	}
	for _, statement := range actionStmts {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seed action: %v", err)
		}
	}
	// 独立误报标记：r2 被复核为误报，误报率口径为 标记误报的 FAIL 数 / FAIL 总数。
	if _, err := pool.Exec(ctx, `UPDATE compliance_result SET false_positive = true,
		false_positive_marked_at = $1, false_positive_marked_by = 'analyst',
		false_positive_reason = '规则误命中', false_positive_category = 'RULE',
		false_positive_review_id = 'fp-r2'
		WHERE tenant_id = $2 AND region_id = $3 AND result_id = 'r2'`,
		base.Add(3*time.Minute), testTenant, testRegion); err != nil {
		t.Fatalf("mark false positive: %v", err)
	}

	store := NewPostgresStore(pool)
	store.now = func() time.Time { return base.Add(time.Hour) }
	report, err := store.Report(ctx, Scope{TenantID: testTenant, RegionID: testRegion}, Query{
		From: base.Add(-time.Hour), To: base.Add(time.Hour), Timezone: "Asia/Shanghai",
	})
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	if report.Summary.TotalDevices != 2 || report.Summary.EvaluatedDevices != 2 ||
		report.Summary.CoverageRate != 1 {
		t.Fatalf("coverage summary=%+v", report.Summary)
	}
	if report.Summary.ComplianceTotal != 3 || report.Summary.Pass != 1 || report.Summary.Fail != 1 ||
		report.Summary.Unknown != 1 || report.Summary.ComplianceRate != 0.3333 {
		t.Fatalf("compliance summary=%+v", report.Summary)
	}
	if report.Summary.ActionTotal != 2 || report.Summary.Effective != 1 || report.Summary.RolledBack != 1 ||
		report.Summary.EnforcementRate != 0.5 || report.Summary.FalsePositiveRate != 1 {
		t.Fatalf("action summary=%+v", report.Summary)
	}
	if len(report.ByRule) != 1 {
		t.Fatalf("byRule=%+v", report.ByRule)
	}
	rule := report.ByRule[0]
	if rule.RuleID != "R-1" || rule.RuleVersion != "v1" || rule.Total != 3 || rule.ActionTotal != 2 ||
		rule.ComplianceRate != 0.3333 || rule.EnforcementRate != 0.5 || rule.FalsePositiveRate != 1 {
		t.Fatalf("rule report=%+v", rule)
	}
	if report.Timezone != "Asia/Shanghai" || !strings.Contains(report.FromLocal, "+08:00") {
		t.Fatalf("timezone fields=%+v", report)
	}
	if _, ok := report.MetricDefinitions["falsePositiveRate"]; !ok {
		t.Fatalf("metric definitions=%+v", report.MetricDefinitions)
	}
}

func applyMigrationFile(t *testing.T, ctx context.Context, pool *pgxpool.Pool, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read migration %s: %v", path, err)
	}
	var lines []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		lines = append(lines, line)
	}
	for _, statement := range strings.Split(strings.Join(lines, "\n"), ";") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("apply migration %s statement %q: %v", path, statement[:min(len(statement), 80)], err)
		}
	}
}
