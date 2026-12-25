package datasource

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func datasourceIntegrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("create postgres pool: %v", err)
	}
	if err := pool.Ping(t.Context()); err != nil {
		pool.Close()
		t.Fatalf("ping postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func randomDatasourceScope(t *testing.T) Scope {
	t.Helper()
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	value[6] = value[6]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	tenant := hex.EncodeToString(value[:])
	return Scope{
		TenantID: tenant[0:8] + "-" + tenant[8:12] + "-" + tenant[12:16] + "-" + tenant[16:20] + "-" + tenant[20:32],
		RegionID: "22222222-2222-4222-8222-222222222222",
	}
}

func TestPostgresDatasourceTaskStorePersistsAndIsolates(t *testing.T) {
	pool := datasourceIntegrationPool(t)
	ctx := context.Background()
	store := NewPostgresStore(pool)
	scope := randomDatasourceScope(t)
	other := randomDatasourceScope(t)
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	service, err := NewService(store, Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}

	datasource, err := service.CreateDatasource(ctx, scope, "operator-1", DatasourceCreateInput{
		Name: "边界 HTTP 拉取", Protocol: ProtocolHTTPPull, Mode: ModePull,
		Endpoint: "https://ingest.example.test/events",
		Config:   map[string]any{"format": "json", "limit": 100},
	})
	if err != nil {
		t.Fatalf("create datasource: %v", err)
	}
	if datasource.DatasourceID == "" || datasource.Version != 1 {
		t.Fatalf("unexpected datasource: %+v", datasource)
	}
	updated, err := service.UpdateDatasource(ctx, scope, datasource.DatasourceID, "operator-2", DatasourceUpdateInput{
		Endpoint: strPtr("https://ingest.example.test/events/v2"),
		Enabled:  boolPtr(false),
	})
	if err != nil || updated.Version != 2 || updated.Enabled {
		t.Fatalf("update datasource: %+v err=%v", updated, err)
	}
	if _, err := service.UpdateDatasource(ctx, scope, datasource.DatasourceID, "operator-2", DatasourceUpdateInput{
		Enabled: boolPtr(true),
	}); err != nil {
		t.Fatalf("re-enable datasource: %v", err)
	}

	task, err := service.CreateTask(ctx, scope, datasource.DatasourceID, "operator-1", TaskCreateInput{
		Name: "每五分钟", Cron: "*/5 * * * *", Timezone: "Asia/Shanghai",
		BatchParams: map[string]string{"limit": "100"},
	})
	if err != nil || task.NextRunAt == nil {
		t.Fatalf("create task: %+v err=%v", task, err)
	}
	// 推进时间到 nextRunAt 之后，验证 PostgreSQL 原子抢占到期任务。
	now = task.NextRunAt.Add(30 * time.Second)
	claimed, err := store.ClaimTaskSchedule(ctx, scope, task.TaskID, *task.NextRunAt, now.Add(5*time.Minute), now)
	if err != nil || !claimed {
		t.Fatalf("claim task: claimed=%v err=%v", claimed, err)
	}
	claimedAgain, err := store.ClaimTaskSchedule(ctx, scope, task.TaskID, *task.NextRunAt, now.Add(5*time.Minute), now)
	if err != nil || claimedAgain {
		t.Fatalf("duplicate claim should fail: claimed=%v err=%v", claimedAgain, err)
	}

	run := TaskRun{
		RunID: "run-pg-1", TaskID: task.TaskID, DatasourceID: datasource.DatasourceID,
		TenantID: scope.TenantID, RegionID: scope.RegionID, Trigger: TriggerManual,
		Status: StatusSucceeded, Attempt: 1, StartedAt: now, FinishedAt: now,
		Summary: "ok", EventsIngested: 2, Actor: "operator-1",
	}
	if _, err := store.CreateRun(ctx, scope, run); err != nil {
		t.Fatalf("create run: %v", err)
	}
	if err := store.UpdateTaskRunOutcome(ctx, scope, task.TaskID, now, StatusSucceeded); err != nil {
		t.Fatalf("update outcome: %v", err)
	}
	runs, total, err := store.ListRuns(ctx, scope, task.TaskID, StatusSucceeded, 1, 20)
	if err != nil || total != 1 || len(runs) != 1 || runs[0].RunID != "run-pg-1" {
		t.Fatalf("list runs: total=%d runs=%+v err=%v", total, runs, err)
	}
	if _, ok, err := store.GetRun(ctx, scope, task.TaskID, "run-pg-1"); err != nil || !ok {
		t.Fatalf("get run: ok=%v err=%v", ok, err)
	}

	// 跨租户不可见。
	if items, total, err := store.ListDatasources(ctx, other, DatasourceFilter{}); err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("other tenant saw datasources: total=%d items=%+v err=%v", total, items, err)
	}
	if _, ok, err := store.GetTask(ctx, other, task.TaskID); err != nil || ok {
		t.Fatalf("other tenant saw task: ok=%v err=%v", ok, err)
	}
	// 未设置租户/区域会话变量时 RLS 拒绝读取。
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM datasource WHERE tenant_id = $1", scope.TenantID).Scan(&count); err != nil {
		t.Fatalf("unscoped count: %v", err)
	}
	if count != 0 {
		t.Fatalf("RLS should hide rows without scope, count=%d", count)
	}
}

func strPtr(value string) *string { return &value }

func boolPtr(value bool) *bool { return &value }
