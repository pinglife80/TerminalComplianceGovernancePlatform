package federation

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestPostgresStoreAggregatesWithTenantAndRegionIsolation 需要 TEST_POSTGRES_DSN，
// 验证聚合下推在 RLS 作用域内执行且过滤条件生效（FR-GOV-07、STD-DATA-001 §6）。
func TestPostgresStoreAggregatesWithTenantAndRegionIsolation(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN 未设置，跳过 PostgreSQL 集成测试")
	}

	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	schema := fmt.Sprintf("federation_it_%d", time.Now().UnixNano())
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

	for _, statement := range federationSchemaStatements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("apply schema: %v", err)
		}
	}
	for _, statement := range federationSeedStatements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seed data: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, "ALTER TABLE compliance_result FORCE ROW LEVEL SECURITY"); err != nil {
		t.Fatalf("force rls: %v", err)
	}

	store := NewPostgresStore(pool)
	scopeA := Scope{TenantID: testTenantID, RegionID: testRegionID}
	scopeB := Scope{TenantID: otherTenant, RegionID: otherRegion}

	all, err := store.Aggregate(ctx, scopeA, Filter{})
	if err != nil {
		t.Fatalf("aggregate tenant A: %v", err)
	}
	if all.Total != 3 || all.Pass != 1 || all.Fail != 2 || all.Unknown != 0 {
		t.Fatalf("aggregate totals = %+v", all)
	}
	riskCounts := map[string]int64{}
	for _, item := range all.ByRiskLevel {
		riskCounts[item.RiskLevel] = item.Count
	}
	if riskCounts["LOW"] != 1 || riskCounts["HIGH"] != 1 || riskCounts["CRITICAL"] != 1 || riskCounts["MEDIUM"] != 0 {
		t.Fatalf("risk counts = %+v", riskCounts)
	}
	if len(all.ByRule) != 2 ||
		all.ByRule[0] != (RuleAggregate{RuleID: "R-1", RuleVersion: "v1", Count: 2, FailCount: 1}) ||
		all.ByRule[1] != (RuleAggregate{RuleID: "R-2", RuleVersion: "v2", Count: 1, FailCount: 1}) {
		t.Fatalf("rule aggregates = %+v", all.ByRule)
	}

	filtered, err := store.Aggregate(ctx, scopeA, Filter{Verdict: "FAIL", RiskLevel: "HIGH", RuleID: "R-1"})
	if err != nil {
		t.Fatalf("aggregate filtered: %v", err)
	}
	if filtered.Total != 1 || filtered.Fail != 1 || filtered.Pass != 0 || len(filtered.ByRule) != 1 ||
		filtered.ByRule[0].RuleID != "R-1" || filtered.ByRule[0].Count != 1 {
		t.Fatalf("filtered aggregate = %+v", filtered)
	}

	start := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 22, 23, 59, 59, 0, time.UTC)
	timeFiltered, err := store.Aggregate(ctx, scopeA, Filter{StartTime: &start, EndTime: &end})
	if err != nil {
		t.Fatalf("aggregate time filtered: %v", err)
	}
	if timeFiltered.Total != 2 || timeFiltered.Fail != 2 {
		t.Fatalf("time filtered aggregate = %+v", timeFiltered)
	}

	other, err := store.Aggregate(ctx, scopeB, Filter{})
	if err != nil {
		t.Fatalf("aggregate tenant B: %v", err)
	}
	if other.Total != 1 || other.Fail != 1 || len(other.ByRule) != 1 || other.ByRule[0].RuleID != "R-B" {
		t.Fatalf("tenant B aggregate = %+v", other)
	}
}

var federationSchemaStatements = []string{
	`CREATE TABLE compliance_result (
		result_id TEXT PRIMARY KEY,
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		device_id UUID,
		device_id_hash BYTEA NOT NULL,
		device_id_hash_previous BYTEA,
		verdict TEXT NOT NULL,
		risk_level TEXT NOT NULL,
		rule_id TEXT NOT NULL,
		rule_version TEXT NOT NULL,
		matched_evidence JSONB NOT NULL,
		evaluated_at TIMESTAMPTZ NOT NULL,
		device_group VARCHAR(64) NOT NULL DEFAULT 'default'
	)`,
	`CREATE POLICY rls_federation_compliance_result ON compliance_result USING (
		tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
		AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`,
}

var federationSeedStatements = []string{
	`INSERT INTO compliance_result
		(result_id, tenant_id, region_id, device_id_hash, verdict, risk_level, rule_id, rule_version, matched_evidence, evaluated_at)
	 VALUES
		('r1', '` + testTenantID + `', '` + testRegionID + `', decode('aa','hex'), 'PASS', 'LOW', 'R-1', 'v1', '[]'::jsonb, '2026-12-20T00:00:00Z'),
		('r2', '` + testTenantID + `', '` + testRegionID + `', decode('bb','hex'), 'FAIL', 'HIGH', 'R-1', 'v1', '[]'::jsonb, '2026-12-21T00:00:00Z'),
		('r3', '` + testTenantID + `', '` + testRegionID + `', decode('cc','hex'), 'FAIL', 'CRITICAL', 'R-2', 'v2', '[]'::jsonb, '2026-12-22T00:00:00Z'),
		('rb1', '` + otherTenant + `', '` + otherRegion + `', decode('dd','hex'), 'FAIL', 'HIGH', 'R-B', 'v1', '[]'::jsonb, '2026-12-21T00:00:00Z')`,
}
