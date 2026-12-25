package lists

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/l3"
)

// TestPostgresStoreLifecycleAndRLSIsolation 需要 TEST_POSTGRES_DSN（非超级用户且 NOBYPASSRLS），
// 验证名单 PostgreSQL Store 的持久化、跨区域信封加密、DEK 轮换、导入回执、到期回收、
// 冲突语义与 RLS 隔离（FR-POL-03~06、STD-DATA-001 §4/§5/§9、STD-BE-001 §7）。
func TestPostgresStoreLifecycleAndRLSIsolation(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN 未设置，跳过 PostgreSQL 集成测试")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	schema := fmt.Sprintf("lists_it_%d", time.Now().UnixNano())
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
		"../../migrations/V5__audit.sql",
		"../../migrations/V12__lists.sql",
		"../../migrations/V15__lists_persistence_rls.sql",
	} {
		applyListsMigrationFile(t, ctx, pool, file)
	}
	// 集成测试以迁移角色（NOSUPERUSER NOBYPASSRLS）执行迁移，FORCE 使表 owner 同样受 RLS 约束。
	for _, table := range []string{"list", "list_entry", "list_version_key", "list_import_report"} {
		if _, err := pool.Exec(ctx, "ALTER TABLE "+table+" FORCE ROW LEVEL SECURITY"); err != nil {
			t.Fatalf("force rls on %s: %v", table, err)
		}
	}

	env, store := newPostgresTestEnv(t, pool)
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{
		Name: "pg-cross-region", MatchType: MatchExact,
		TargetRegions: []string{testRegionA, testRegionB},
	})
	batch := mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.77", Source: SourceAPI},
		EntryInput{Value: "host-pg-1", Source: SourceManual})
	if batch.Created != 2 || batch.Version != 2 {
		t.Fatalf("initial batch = %+v", batch)
	}
	if !mustMatch(t, env, scopeA(), "192.0.2.77", list.ID).Matched ||
		!mustMatch(t, env, Scope{TenantID: testTenantA, RegionID: testRegionB}, "192.0.2.77", list.ID).Matched {
		t.Fatalf("target regions A/B should match")
	}
	if mustMatch(t, env, Scope{TenantID: testTenantA, RegionID: testRegionC}, "192.0.2.77").Matched {
		t.Fatalf("non-target region C must not match")
	}
	if _, err := env.service.Match(ctx, Scope{TenantID: testTenantA, RegionID: testRegionC}, MatchRequest{
		Value: "192.0.2.77", ListIDs: []string{list.ID},
	}); !errors.Is(err, ErrOutOfScope) {
		t.Fatalf("non-target explicit match error = %v, want ErrOutOfScope", err)
	}

	// 新 Store/Service 实例从 PostgreSQL 重新加载，验证数据确实落库而非进程内缓存。
	reloaded, _ := newPostgresTestEnv(t, pool)
	if !mustMatch(t, reloaded, Scope{TenantID: testTenantA, RegionID: testRegionB}, "192.0.2.77", list.ID).Matched {
		t.Fatalf("reloaded service should match persisted entry in region B")
	}

	pageA, err := store.ListEntries(ctx, EntryQuery{
		TenantID: testTenantA, ListID: list.ID, RegionID: testRegionA, State: EntryActive,
	})
	if err != nil || pageA.Total != 2 {
		t.Fatalf("region A entries total=%d err=%v", pageA.Total, err)
	}
	pageB, err := store.ListEntries(ctx, EntryQuery{
		TenantID: testTenantA, ListID: list.ID, RegionID: testRegionB, State: EntryActive,
	})
	if err != nil || pageB.Total != 2 {
		t.Fatalf("region B entries total=%d err=%v", pageB.Total, err)
	}
	pageC, err := store.ListEntries(ctx, EntryQuery{
		TenantID: testTenantA, ListID: list.ID, RegionID: testRegionC, State: EntryActive,
	})
	if err != nil || pageC.Total != 0 {
		t.Fatalf("region C entries total=%d err=%v", pageC.Total, err)
	}
	if pageA.Items[0].ID != pageB.Items[0].ID || pageA.Items[0].ListID != list.ID {
		t.Fatalf("entry identity across regions mismatch: %+v vs %+v", pageA.Items[0], pageB.Items[0])
	}
	entryA, entryB := pageA.Items[0], pageB.Items[0]
	if string(entryA.ValueCipher) == string(entryB.ValueCipher) ||
		strings.Contains(string(entryA.ValueCipher), "host-pg-1") ||
		strings.Contains(string(entryB.ValueCipher), "host-pg-1") {
		t.Fatalf("region-bound ciphertext must differ and not contain plaintext")
	}
	if len(entryA.ValueHMAC) != 32 || len(entryB.ValueHMAC) != 32 ||
		string(entryA.ValueHMAC) == string(entryB.ValueHMAC) {
		t.Fatalf("HMAC index must be 32 bytes and differ per region")
	}
	if _, err := store.GetVersionKey(ctx, testTenantA, list.ID, 1, testRegionC); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-target region C version key error = %v, want ErrNotFound", err)
	}

	// DEK 轮换后旧条目仍可读取，新条目使用新版本。
	rotated, err := env.service.RotateDEK(ctx, scopeA(), "admin", list.ID)
	if err != nil || rotated.DEKVersion != 2 || rotated.ListVersion != 3 {
		t.Fatalf("rotate dek = %+v err=%v", rotated, err)
	}
	if !mustMatch(t, env, Scope{TenantID: testTenantA, RegionID: testRegionB}, "192.0.2.77", list.ID).Matched {
		t.Fatalf("old entry should remain readable after DEK rotation")
	}
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.88", Source: SourceTempAllow})
	rotatedPageB, err := store.ListEntries(ctx, EntryQuery{
		TenantID: testTenantA, ListID: list.ID, RegionID: testRegionB, State: EntryActive,
	})
	if err != nil || rotatedPageB.Total != 3 {
		t.Fatalf("region B entries after rotation total=%d err=%v", rotatedPageB.Total, err)
	}
	dekVersions := map[int]int{}
	for _, entry := range rotatedPageB.Items {
		dekVersions[entry.DEKVersion]++
	}
	if dekVersions[1] != 2 || dekVersions[2] != 1 {
		t.Fatalf("entry dek versions = %+v, want 2 entries v1 and 1 entry v2", dekVersions)
	}

	// 导入回执写入与重新加载（错误回执只含行号/原因，不回显卡密文或明文）。
	report, err := env.service.Import(ctx, scopeA(), "admin", ImportRequest{
		ListID: list.ID, Format: FormatCSV, Mode: ModeCreate,
		Content: "value,source\n192.0.2.90,IMPORT\n192.0.2.77,IMPORT\n",
	})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if report.Created != 1 || report.Failed != 1 || len(report.Errors) != 1 {
		t.Fatalf("import report = %+v", report)
	}
	reloadedReport, err := reloaded.service.GetImportReport(ctx, scopeA(), list.ID, report.ReportID)
	if err != nil {
		t.Fatalf("reload import report: %v", err)
	}
	if reloadedReport.ReportID != report.ReportID || reloadedReport.Created != 1 ||
		reloadedReport.Failed != 1 || len(reloadedReport.Errors) != 1 ||
		reloadedReport.Errors[0].Row != 3 || strings.Contains(reloadedReport.Errors[0].Reason, "192.0.2.77") {
		t.Fatalf("reloaded import report = %+v", reloadedReport)
	}

	// 动态解封同步更新所有目标区域副本。
	unblocked, err := env.service.UnblockEntry(ctx, scopeA(), "analyst", UnblockRequest{
		ListID: list.ID, Value: "192.0.2.88", Reason: "确认误报临时放行",
	})
	if err != nil || unblocked.Updated != 2 || unblocked.State != EntryDisabled {
		t.Fatalf("unblock = %+v err=%v", unblocked, err)
	}
	if mustMatch(t, env, Scope{TenantID: testTenantA, RegionID: testRegionB}, "192.0.2.88", list.ID).Matched {
		t.Fatalf("disabled entry must not match in region B")
	}

	// 应急名单批量撤销：按 entryId 在 PostgreSQL 单事务内更新所有目标区域副本并写入审计。
	activeBefore, err := store.ListEntries(ctx, EntryQuery{
		TenantID: testTenantA, ListID: list.ID, RegionID: testRegionA, State: EntryActive,
	})
	if err != nil || activeBefore.Total == 0 {
		t.Fatalf("active entries before bulk revoke = %+v err=%v", activeBefore, err)
	}
	revokeID := activeBefore.Items[0].ID
	bulkRevoked, err := env.service.RevokeEntries(ctx, scopeA(), "emergency-operator", RevokeRequest{
		ListID: list.ID, EntryIDs: []string{revokeID}, Reason: "应急批量撤销",
	})
	if err != nil || bulkRevoked.Revoked != 2 || bulkRevoked.Requested != 1 || bulkRevoked.Mode != RevokeModeIDs {
		t.Fatalf("bulk revoke = %+v err=%v", bulkRevoked, err)
	}
	for _, region := range []string{testRegionA, testRegionB} {
		revokedEntry, err := store.GetEntryByID(ctx, testTenantA, list.ID, region, revokeID)
		if err != nil || revokedEntry.State != EntryDisabled ||
			revokedEntry.Reason != "应急批量撤销" || revokedEntry.UpdatedBy != "emergency-operator" {
			t.Fatalf("region %s revoked entry = %+v err=%v", region, revokedEntry, err)
		}
	}

	// 到期回收：条目到期先回收，名单窗口结束后回收剩余条目并标记名单 EXPIRED。
	expiring := mustCreateList(t, env, scopeA(), "admin", CreateListInput{
		Name: "pg-expiring", MatchType: MatchExact,
		ExpireAt: timePtr(testBaseTime.Add(2 * time.Hour)),
	})
	mustBatch(t, env, scopeA(), "admin", expiring.ID, ModeCreate,
		EntryInput{Value: "192.0.2.120", Source: SourceTempAllow, ExpireAt: timePtr(testBaseTime.Add(time.Hour))},
		EntryInput{Value: "192.0.2.121", Source: SourceManual})
	env.clock.Set(testBaseTime.Add(90 * time.Minute))
	reclaimed, err := env.service.ReclaimExpired(ctx, scopeA(), "admin")
	if err != nil || reclaimed.ExpiredEntries != 1 || reclaimed.ExpiredLists != 0 {
		t.Fatalf("first reclaim = %+v err=%v", reclaimed, err)
	}
	if mustMatch(t, env, scopeA(), "192.0.2.121", expiring.ID).Matched != true {
		t.Fatalf("not-yet-expired entry should still match")
	}
	env.clock.Set(testBaseTime.Add(3 * time.Hour))
	reclaimed, err = env.service.ReclaimExpired(ctx, scopeA(), "admin")
	if err != nil || reclaimed.ExpiredEntries != 1 || reclaimed.ExpiredLists != 1 {
		t.Fatalf("second reclaim = %+v err=%v", reclaimed, err)
	}
	expiredList, err := store.GetList(ctx, testTenantA, expiring.ID)
	if err != nil || expiredList.State != ListExpired {
		t.Fatalf("expired list state = %+v err=%v", expiredList, err)
	}
	if mustMatch(t, env, scopeA(), "192.0.2.121", expiring.ID).Matched {
		t.Fatalf("expired list entry must not match")
	}

	// 禁用名单与冲突/隔离语义。
	disabled, err := env.service.DisableList(ctx, scopeA(), "admin", expiring.ID)
	if err != nil || disabled.State != ListDisabled {
		t.Fatalf("disable list = %+v err=%v", disabled, err)
	}
	if _, err := env.service.CreateList(ctx, scopeA(), "admin", CreateListInput{
		Name: "pg-cross-region", MatchType: MatchExact,
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate list name error = %v, want ErrConflict", err)
	}
	if err := store.CreateList(ctx, list); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate list id error = %v, want ErrConflict", err)
	}
	if err := store.PutEntry(ctx, entryA); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate entry id error = %v, want ErrConflict", err)
	}
	duplicateHMAC := entryA
	duplicateHMAC.ID = "ent-duplicate-hmac"
	if err := store.PutEntry(ctx, duplicateHMAC); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate entry hmac error = %v, want ErrConflict", err)
	}
	if _, err := store.GetList(ctx, testTenantB, list.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant get list error = %v, want ErrNotFound", err)
	}
	if _, err := store.GetListByName(ctx, testTenantB, "pg-cross-region"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant get list by name error = %v, want ErrNotFound", err)
	}
	byName, err := store.GetListByName(ctx, testTenantA, "pg-cross-region")
	if err != nil || byName.ID != list.ID {
		t.Fatalf("get list by name = %+v err=%v", byName, err)
	}

	// RLS 反例：原始 SQL 只能看到会话租户/区域的条目与密钥；会话区域 A 写入区域 B 条目应被策略拒绝。
	assertRawScopeCount(t, ctx, pool, testTenantA, testRegionA, "list_entry", 1)
	assertRawScopeCount(t, ctx, pool, testTenantA, testRegionB, "list_entry", 1)
	assertRawScopeCount(t, ctx, pool, testTenantB, testRegionA, "list_entry", 0)
	assertRawScopeCount(t, ctx, pool, testTenantA, testRegionA, "list_version_key", 1)
	assertRawScopeCount(t, ctx, pool, testTenantA, testRegionB, "list_version_key", 1)
	assertRawScopeCount(t, ctx, pool, testTenantA, testRegionA, "list", 1)
	assertRawScopeCount(t, ctx, pool, testTenantB, testRegionA, "list", 0)
	if err := assertRawInsertRejected(ctx, pool, testTenantA, testRegionA, testRegionB); err == nil {
		t.Fatalf("raw insert into region B entry under region A session must be rejected by RLS")
	}
}

// TestPostgresAuditLogPersistsRegionalChain 验证名单变更审计写入区域 audit_record 哈希链、
// 可查询/校验与篡改检测（STD-DATA-001 §9）。
func TestPostgresAuditLogPersistsRegionalChain(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN 未设置，跳过 PostgreSQL 集成测试")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	schema := fmt.Sprintf("lists_audit_it_%d", time.Now().UnixNano())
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
		"../../migrations/V5__audit.sql",
		"../../migrations/V12__lists.sql",
		"../../migrations/V15__lists_persistence_rls.sql",
	} {
		applyListsMigrationFile(t, ctx, pool, file)
	}

	env, auditLog := newPostgresAuditEnv(t, pool)
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "pg-audit-list", MatchType: MatchExact})
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.200", Source: SourceAPI})
	if _, err := env.service.Import(ctx, scopeA(), "admin", ImportRequest{
		ListID: list.ID, Format: FormatCSV, Mode: ModeCreate,
		Content: "value,source\n192.0.2.201,IMPORT\n",
	}); err != nil {
		t.Fatalf("import: %v", err)
	}
	if _, err := env.service.RotateDEK(ctx, scopeA(), "admin", list.ID); err != nil {
		t.Fatalf("rotate dek: %v", err)
	}
	if _, err := env.service.UnblockEntry(ctx, scopeA(), "analyst", UnblockRequest{
		ListID: list.ID, Value: "192.0.2.200", Reason: "确认误报临时放行",
	}); err != nil {
		t.Fatalf("unblock: %v", err)
	}

	events, err := auditLog.List(ctx, scopeA(), list.ID)
	if err != nil {
		t.Fatalf("list audit events: %v", err)
	}
	expected := map[string]bool{
		AuditListCreated: false, AuditEntriesBatch: false, AuditEntriesImported: false,
		AuditDEKRotated: false, AuditEntryRevoked: false,
	}
	for index, event := range events {
		if _, ok := expected[event.Action]; ok {
			expected[event.Action] = true
		}
		if event.TenantID != testTenantA || event.RegionID != testRegionA ||
			event.ChainScope != "region:"+testRegionA || event.Resource != list.ID {
			t.Fatalf("audit event identity mismatch: %+v", event)
		}
		if event.Sequence != int64(index+1) {
			t.Fatalf("audit sequence = %d at index %d", event.Sequence, index)
		}
		if len(event.Hash) != 64 || len(event.PreviousHash) != 64 || event.ID == "" {
			t.Fatalf("audit hash/id incomplete: %+v", event)
		}
		encodedDetail, _ := json.Marshal(event.Detail)
		if strings.Contains(event.Reason, "192.0.2.200") ||
			strings.Contains(string(encodedDetail), "192.0.2.200") ||
			strings.Contains(string(encodedDetail), "192.0.2.201") {
			t.Fatalf("audit event must not contain L3 plaintext: %+v", event)
		}
	}
	for action, seen := range expected {
		if !seen {
			t.Fatalf("audit action %s missing from events=%+v", action, events)
		}
	}
	if len(events) != len(expected) {
		t.Fatalf("audit events count=%d, want %d actions", len(events), len(expected))
	}
	verification, err := auditLog.Verify(ctx, scopeA())
	if err != nil {
		t.Fatalf("verify audit chain: %v", err)
	}
	if !verification.Valid || verification.Length != int64(len(events)) ||
		verification.RootHash == strings.Repeat("0", 64) {
		t.Fatalf("audit verification = %+v", verification)
	}
	otherEvents, err := auditLog.List(ctx, Scope{TenantID: testTenantB, RegionID: testRegionA}, "")
	if err != nil || len(otherEvents) != 0 {
		t.Fatalf("cross-tenant audit list = %d err=%v", len(otherEvents), err)
	}
	otherVerification, err := auditLog.Verify(ctx, Scope{TenantID: testTenantB, RegionID: testRegionA})
	if err != nil || !otherVerification.Valid || otherVerification.Length != 0 {
		t.Fatalf("cross-tenant audit verify = %+v err=%v", otherVerification, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE audit_record
		SET after_state = jsonb_set(after_state, '{reason}', '"篡改"')
		WHERE tenant_id = $1 AND region_id = $2 AND action = $3`,
		testTenantA, testRegionA, AuditListCreated); err != nil {
		t.Fatalf("tamper audit record: %v", err)
	}
	tampered, err := auditLog.Verify(ctx, scopeA())
	if err != nil {
		t.Fatalf("verify tampered chain: %v", err)
	}
	if tampered.Valid || len(tampered.Problems) == 0 {
		t.Fatalf("tampered audit chain must be detected: %+v", tampered)
	}
}

func newPostgresAuditEnv(t *testing.T, pool *pgxpool.Pool) (*testEnv, *PostgresAuditLog) {
	t.Helper()
	clock := &fakeClock{now: testBaseTime}
	keys := map[string][]byte{
		testRegionA: repeatByte(0x11, 32),
		testRegionB: repeatByte(0x22, 32),
		testRegionC: repeatByte(0x33, 32),
	}
	hmacKeys := map[string][]byte{
		testTenantA: repeatByte(0x44, 32),
		testTenantB: repeatByte(0x55, 32),
	}
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(keys, hmacKeys)
	if err != nil {
		t.Fatalf("create fake KMS: %v", err)
	}
	store := NewPostgresStore(pool)
	audit := NewPostgresAuditLog(pool)
	audit.now = clock.Now
	service, err := NewService(store, kms, Options{Now: clock.Now, Audit: audit})
	if err != nil {
		t.Fatalf("create service: %v", err)
	}
	return &testEnv{service: service, kms: kms, clock: clock}, audit
}

func newPostgresTestEnv(t *testing.T, pool *pgxpool.Pool) (*testEnv, *PostgresStore) {
	t.Helper()
	clock := &fakeClock{now: testBaseTime}
	keys := map[string][]byte{
		testRegionA: repeatByte(0x11, 32),
		testRegionB: repeatByte(0x22, 32),
		testRegionC: repeatByte(0x33, 32),
	}
	hmacKeys := map[string][]byte{
		testTenantA: repeatByte(0x44, 32),
		testTenantB: repeatByte(0x55, 32),
	}
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(keys, hmacKeys)
	if err != nil {
		t.Fatalf("create fake KMS: %v", err)
	}
	store := NewPostgresStore(pool)
	audit := NewMemoryAuditLog(clock.Now, randomID)
	service, err := NewService(store, kms, Options{Now: clock.Now, Audit: audit})
	if err != nil {
		t.Fatalf("create service: %v", err)
	}
	return &testEnv{service: service, kms: kms, clock: clock, audit: audit}, store
}

func assertRawScopeCount(
	t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	tenantID, regionID, table string, expected int,
) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin raw scope tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx,
		`SELECT set_config('tcgp.tenant_id', $1, true), set_config('tcgp.region_id', $2, true)`,
		tenantID, regionID); err != nil {
		t.Fatalf("set raw scope: %v", err)
	}
	var distinctRegions int
	if err := tx.QueryRow(ctx, `SELECT count(DISTINCT region_id) FROM `+table).Scan(&distinctRegions); err != nil {
		t.Fatalf("count distinct regions on %s: %v", table, err)
	}
	if distinctRegions != expected {
		t.Fatalf("raw RLS view on %s for tenant=%s region=%s distinct regions=%d, want %d",
			table, tenantID, regionID, distinctRegions, expected)
	}
}

func assertRawInsertRejected(
	ctx context.Context, pool *pgxpool.Pool, tenantID, sessionRegion, rowRegion string,
) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx,
		`SELECT set_config('tcgp.tenant_id', $1, true), set_config('tcgp.region_id', $2, true)`,
		tenantID, sessionRegion); err != nil {
		return err
	}
	var listUUID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM list WHERE tenant_id = $1 AND list_id = $2`,
		tenantID, "pg-cross-region").Scan(&listUUID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO list_entry (
		entry_id, list_id, tenant_id, region_id, match_type, value_cipher, value_hmac, source, state
	) VALUES ('ent-rls-probe', $1, $2, $3, 'EXACT', '\x01'::bytea, repeat('\x02'::bytea, 32), 'MANUAL', 'ACTIVE')`,
		listUUID, tenantID, rowRegion)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42501" {
		return err
	}
	return fmt.Errorf("expected RLS rejection (42501), got %w", err)
}

func timePtr(value time.Time) *time.Time {
	return &value
}

func applyListsMigrationFile(t *testing.T, ctx context.Context, pool *pgxpool.Pool, path string) {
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
			t.Fatalf("apply migration %s statement %.80q: %v", path, statement, err)
		}
	}
}
