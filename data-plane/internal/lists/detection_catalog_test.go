package lists

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type failingRegionStore struct {
	*MemoryStore
	err error
}

func (s *failingRegionStore) ListListsForRegion(
	ctx context.Context, tenantID, regionID string,
) ([]List, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.MemoryStore.ListListsForRegion(ctx, tenantID, regionID)
}

// G2-01 / FR-DET-01 / FR-POL-03：区域检测目录快照仅包含生效窗口内且目标区域覆盖当前区域的名单条目；
// 刷新失败保留上一版快照，避免瞬时依赖故障将规则误判为 UNKNOWN。
func TestDetectionCatalogRefreshFiltersEffectiveLists_G2_01(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()
	active := mustCreateList(t, env, scopeA(), "admin", CreateListInput{
		Name: "detection-active", MatchType: MatchExact,
		TargetRegions: []string{testRegionA, testRegionB},
	})
	mustBatch(t, env, scopeA(), "admin", active.ID, ModeCreate,
		EntryInput{Value: "192.0.2.10", Source: SourceManual})

	disabled := mustCreateList(t, env, scopeA(), "admin", CreateListInput{
		Name: "detection-disabled", MatchType: MatchExact,
		TargetRegions: []string{testRegionA},
	})
	if _, err := env.service.DisableList(ctx, scopeA(), "admin", disabled.ID); err != nil {
		t.Fatalf("disable list: %v", err)
	}

	otherRegion := mustCreateList(t, env, scopeA(), "admin", CreateListInput{
		Name: "detection-region-b", MatchType: MatchExact, TargetRegions: []string{testRegionB},
	})
	mustBatch(t, env, scopeA(), "admin", otherRegion.ID, ModeCreate,
		EntryInput{Value: "192.0.2.20", Source: SourceManual})

	expiring := mustCreateList(t, env, scopeA(), "admin", CreateListInput{
		Name: "detection-expiring", MatchType: MatchExact,
		TargetRegions: []string{testRegionA},
		ExpireAt:      timePtr(testBaseTime.Add(time.Hour)),
	})
	mustBatch(t, env, scopeA(), "admin", expiring.ID, ModeCreate,
		EntryInput{Value: "192.0.2.30", Source: SourceManual})

	catalog := NewDetectionCatalog(env.service, scopeA())
	if err := catalog.Refresh(ctx); err != nil {
		t.Fatalf("refresh catalog: %v", err)
	}
	values, ok := catalog.Entries("detection-active")
	if !ok || len(values) != 1 {
		t.Fatalf("active snapshot=%v ok=%t", values, ok)
	}
	if _, present := values["192.0.2.10"]; !present {
		t.Fatalf("active snapshot missing expected value: %v", values)
	}
	if _, ok := catalog.Entries("detection-disabled"); ok {
		t.Fatal("disabled list must not enter detection catalog")
	}
	if _, ok := catalog.Entries("detection-region-b"); ok {
		t.Fatal("list targeting another region must not enter region A catalog")
	}
	if _, ok := catalog.Entries("detection-expiring"); !ok {
		t.Fatal("list within effective window should enter region A catalog")
	}

	catalogB := NewDetectionCatalog(env.service, Scope{TenantID: testTenantA, RegionID: testRegionB})
	if err := catalogB.Refresh(ctx); err != nil {
		t.Fatalf("refresh region B catalog: %v", err)
	}
	if _, ok := catalogB.Entries("detection-active"); !ok {
		t.Fatal("cross-region target list should enter region B catalog")
	}
	if _, ok := catalogB.Entries("detection-region-b"); !ok {
		t.Fatal("region B owned target list should enter region B catalog")
	}
	if _, ok := catalogB.Entries("detection-expiring"); ok {
		t.Fatal("list targeting only region A must not enter region B catalog")
	}

	// 名单到期后从目录移除。
	env.clock.Set(testBaseTime.Add(2 * time.Hour))
	if err := catalog.Refresh(ctx); err != nil {
		t.Fatalf("refresh after expiry: %v", err)
	}
	if _, ok := catalog.Entries("detection-expiring"); ok {
		t.Fatal("expired list must not enter detection catalog")
	}

	// 刷新失败保留上一版快照。
	faulty := &failingRegionStore{MemoryStore: env.store}
	faultyService, err := NewService(faulty, env.kms, Options{Now: env.clock.Now})
	if err != nil {
		t.Fatalf("create faulty service: %v", err)
	}
	faultyCatalog := NewDetectionCatalog(faultyService, scopeA())
	if err := faultyCatalog.Refresh(ctx); err != nil {
		t.Fatalf("initial faulty catalog refresh: %v", err)
	}
	faulty.err = errors.New("store unavailable")
	if err := faultyCatalog.Refresh(ctx); err == nil {
		t.Fatal("refresh failure expected")
	}
	if retained, ok := faultyCatalog.Entries("detection-active"); !ok || len(retained) != 1 {
		t.Fatalf("refresh failure must retain previous snapshot: values=%v ok=%t", retained, ok)
	}
}

// TestDetectionCatalogRefreshPostgres_G2_01 验证 PostgreSQL 名单存储经 DetectionCatalog 刷新后
// 为 in_list 运行态提供生效条目快照，并按目标区域隔离（需要 TEST_POSTGRES_DSN）。
func TestDetectionCatalogRefreshPostgres_G2_01(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN 未设置，跳过 PostgreSQL 集成测试")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	schema := fmt.Sprintf("lists_catalog_it_%d", time.Now().UnixNano())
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
	for _, table := range []string{"list", "list_entry", "list_version_key", "list_import_report"} {
		if _, err := pool.Exec(ctx, "ALTER TABLE "+table+" FORCE ROW LEVEL SECURITY"); err != nil {
			t.Fatalf("force rls on %s: %v", table, err)
		}
	}
	env, _ := newPostgresTestEnv(t, pool)
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{
		Name: "pg-detection-catalog", MatchType: MatchExact,
		TargetRegions: []string{testRegionA, testRegionB},
	})
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.210", Source: SourceManual})

	catalogA := NewDetectionCatalog(env.service, scopeA())
	if err := catalogA.Refresh(ctx); err != nil {
		t.Fatalf("refresh region A catalog: %v", err)
	}
	valuesA, ok := catalogA.Entries("pg-detection-catalog")
	if !ok {
		t.Fatal("region A catalog missing PostgreSQL list snapshot")
	}
	if _, present := valuesA["192.0.2.210"]; !present {
		t.Fatalf("region A snapshot=%v missing persisted entry", valuesA)
	}
	catalogC := NewDetectionCatalog(env.service, Scope{TenantID: testTenantA, RegionID: testRegionC})
	if err := catalogC.Refresh(ctx); err != nil {
		t.Fatalf("refresh region C catalog: %v", err)
	}
	if _, ok := catalogC.Entries("pg-detection-catalog"); ok {
		t.Fatal("non-target region C must not receive PostgreSQL list snapshot")
	}
}
