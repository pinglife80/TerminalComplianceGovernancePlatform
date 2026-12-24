package falsepositive

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestPostgresFalsePositiveLifecycleAndRLS 需要 TEST_POSTGRES_DSN（非超级用户且 NOBYPASSRLS），
// 验证 V17 迁移、误报标记事务、审计链写入、列表查询与租户/区域 RLS 隔离。
func TestPostgresFalsePositiveLifecycleAndRLS(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN 未设置，跳过 PostgreSQL 集成测试")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	schema := fmt.Sprintf("falsepositive_it_%d", time.Now().UnixNano())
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
		"../../migrations/V5__audit.sql",
		"../../migrations/V17__false_positive.sql",
	} {
		applyMigrationFile(t, ctx, pool, file)
	}
	// 仅加载 V17 所需迁移，显式补齐 compliance_result/audit_record 的 RLS 策略（与 V7 一致）。
	for _, statement := range []string{
		`ALTER TABLE device ENABLE ROW LEVEL SECURITY`,
		`CREATE POLICY rls_device_tenant_region ON device USING (
			tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
			AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)
		 WITH CHECK (
			tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
			AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`,
		`ALTER TABLE compliance_result ENABLE ROW LEVEL SECURITY`,
		`CREATE POLICY rls_compliance_result_tenant_region ON compliance_result USING (
			tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
			AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)
		 WITH CHECK (
			tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
			AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`,
		`ALTER TABLE audit_record ENABLE ROW LEVEL SECURITY`,
		`CREATE POLICY rls_audit_record_tenant_region ON audit_record USING (
			tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
			AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)
		 WITH CHECK (
			tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
			AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("apply rls policy %q: %v", statement[:min(len(statement), 60)], err)
		}
	}
	for _, table := range []string{
		"device", "compliance_result", "audit_record",
		"false_positive_review", "rule_sample", "improvement_item",
	} {
		if _, err := pool.Exec(ctx, "ALTER TABLE "+table+" FORCE ROW LEVEL SECURITY"); err != nil {
			t.Fatalf("force rls on %s: %v", table, err)
		}
	}
	// 初始化 audit_record 需要链域非空；regionaudit.Writer 会写入 region:<id>。

	seedScoped(t, ctx, pool, testTenantA, testRegionA, []any{
		`INSERT INTO compliance_result (
			result_id, tenant_id, region_id, device_id_hash, event_id, rule_id, rule_version,
			verdict, risk_level, matched_evidence, evaluated_at)
		 VALUES ('res-a-1', $1, $2, decode('` + testHash + `','hex'), 'evt-a-1', 'R-USB-001', 'v1',
			'FAIL', 'HIGH', '["device.mac in_list bad-usb"]', $3)`,
		testTenantA, testRegionA, testNow,
	})
	seedScoped(t, ctx, pool, testTenantB, testRegionB, []any{
		`INSERT INTO compliance_result (
			result_id, tenant_id, region_id, device_id_hash, event_id, rule_id, rule_version,
			verdict, risk_level, matched_evidence, evaluated_at)
		 VALUES ('res-b-1', $1, $2, decode('` + testHash + `','hex'), 'evt-b-1', 'R-USB-001', 'v1',
			'FAIL', 'HIGH', '["device.mac in_list bad-usb"]', $3)`,
		testTenantB, testRegionB, testNow,
	})

	audit := NewPostgresAuditSink(pool)
	unblocker := &fakeUnblocker{updated: 2}
	service, err := NewService(NewPostgresStore(pool), Options{
		Now:       func() time.Time { return testNow },
		Audit:     audit,
		Unblocker: unblocker,
		IDGenerator: func(prefix string) string {
			return prefix + "-pg1"
		},
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}

	result, err := service.Mark(ctx, scopeA(), "analyst-1", MarkRequest{
		ResultID: "res-a-1", Reason: "名单误命中供应商设备", ListID: "lst-1", EntryID: "ent-1",
	})
	if err != nil {
		t.Fatalf("mark: %v", err)
	}
	if result.AlreadyMarked || !result.Review.ListUnblocked || result.Review.ListUnblockCount != 2 ||
		result.Review.Category != CategoryList {
		t.Fatalf("result = %+v", result)
	}
	duplicate, err := service.Mark(ctx, scopeA(), "analyst-1", MarkRequest{
		ResultID: "res-a-1", Reason: "重复",
	})
	if err != nil || !duplicate.AlreadyMarked || duplicate.Review.ReviewID != result.Review.ReviewID {
		t.Fatalf("duplicate = %+v err=%v", duplicate, err)
	}

	snapshot, err := NewPostgresStore(pool).FindResult(ctx, scopeA(), "res-a-1")
	if err != nil || !snapshot.FalsePositive {
		t.Fatalf("snapshot = %+v err=%v", snapshot, err)
	}
	reviewsA, err := service.ListReviews(ctx, scopeA(), ReviewFilter{}, Paging{Page: 1, PageSize: 20})
	if err != nil || reviewsA.Total != 1 || reviewsA.Items[0].ReviewID != result.Review.ReviewID {
		t.Fatalf("reviews A = %+v err=%v", reviewsA, err)
	}
	reviewsB, err := service.ListReviews(ctx, Scope{TenantID: testTenantB, RegionID: testRegionB}, ReviewFilter{}, Paging{Page: 1, PageSize: 20})
	if err != nil || reviewsB.Total != 0 {
		t.Fatalf("reviews B = %+v err=%v", reviewsB, err)
	}
	samplesA, err := service.ListSamples(ctx, scopeA(), SampleFilter{RuleID: "R-USB-001"}, Paging{Page: 1, PageSize: 20})
	if err != nil || samplesA.Total != 1 || samplesA.Items[0].SampleID != result.Sample.SampleID ||
		samplesA.Items[0].ExpectedVerdict != "PASS" || len(samplesA.Items[0].MatchedEvidence) != 1 {
		t.Fatalf("samples A = %+v err=%v", samplesA, err)
	}
	improvementsA, err := service.ListImprovements(ctx, scopeA(), ImprovementFilter{Status: "OPEN"}, Paging{Page: 1, PageSize: 20})
	if err != nil || improvementsA.Total != 1 || improvementsA.Items[0].ImprovementID != result.Improvement.ImprovementID {
		t.Fatalf("improvements A = %+v err=%v", improvementsA, err)
	}

	// 跨租户标记不可见：B 租户服务无法读取或标记 A 的结果。
	if _, err := service.Mark(ctx, Scope{TenantID: testTenantB, RegionID: testRegionB}, "analyst-b", MarkRequest{
		ResultID: "res-a-1", Reason: "跨域",
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross tenant mark err = %v", err)
	}

	// 审计链中已写入 false_positive.marked 记录且 RLS 隔离。
	var auditCount int
	if err := execScopedQuery(ctx, pool, testTenantA, testRegionA,
		`SELECT count(*) FROM audit_record WHERE action = $1 AND resource = $2`,
		[]any{AuditActionMarked, "compliance_result:res-a-1"}, &auditCount); err != nil {
		t.Fatalf("query audit: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("audit count = %d, want 1", auditCount)
	}
	var auditCountB int
	if err := execScopedQuery(ctx, pool, testTenantB, testRegionB,
		`SELECT count(*) FROM audit_record WHERE action = $1`,
		[]any{AuditActionMarked}, &auditCountB); err != nil {
		t.Fatalf("query audit B: %v", err)
	}
	if auditCountB != 0 {
		t.Fatalf("audit count B = %d, want 0", auditCountB)
	}
}

func seedScoped(t *testing.T, ctx context.Context, pool *pgxpool.Pool, tenant, region string, values []any) {
	t.Helper()
	statement, ok := values[0].(string)
	if !ok {
		t.Fatalf("seed statement must be string")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin seed: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenant, region); err != nil {
		t.Fatalf("set seed scope: %v", err)
	}
	if _, err := tx.Exec(ctx, statement, values[1:]...); err != nil {
		t.Fatalf("seed insert: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit seed: %v", err)
	}
}

func execScopedQuery(
	ctx context.Context, pool *pgxpool.Pool, tenant, region, query string, args []any, target *int) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenant, region); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, query, args...).Scan(target); err != nil {
		return err
	}
	return tx.Commit(ctx)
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
