package admission

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestPostgresStateStorePersistsAndIsolates 需要 TEST_POSTGRES_DSN（非超级用户且 NOBYPASSRLS），
// 验证 V18 准入状态持久化、数据面重启后会话恢复与租户/区域 RLS 隔离。
func TestPostgresStateStorePersistsAndIsolates(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN 未设置，跳过 PostgreSQL 集成测试")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	schema := fmt.Sprintf("admission_it_%d", time.Now().UnixNano())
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
	raw, err := os.ReadFile("../../migrations/V18__admission_state.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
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
			t.Fatalf("apply migration statement %q: %v", statement[:min(len(statement), 60)], err)
		}
	}
	if _, err := pool.Exec(ctx, "ALTER TABLE admission_state FORCE ROW LEVEL SECURITY"); err != nil {
		t.Fatalf("force rls: %v", err)
	}

	store := NewPostgresStateStore(pool)
	service1, _, _ := newTestService(t, func(options *Options) {
		options.StateStore = store
	})
	device := deviceHash("c")
	if result, err := service1.IngestEvent(ctx, testScope,
		admissionEvent("evt-pg-persist", MethodPortal, device)); err != nil || !result.Accepted {
		t.Fatalf("ingest=%+v err=%v", result, err)
	}

	service2, _, _ := newTestService(t, func(options *Options) {
		options.StateStore = store
	})
	view, err := service2.GetSession(ctx, testScope, device)
	if err != nil || view.State != StateAuthorized || view.VLAN != "100" || view.Method != MethodPortal {
		t.Fatalf("restored view=%+v err=%v", view, err)
	}
	replay, err := service2.IngestEvent(ctx, testScope,
		admissionEvent("evt-pg-persist", MethodPortal, device))
	if err != nil || !replay.Replayed {
		t.Fatalf("replay=%+v err=%v", replay, err)
	}

	// RLS：其他租户/区域读取不到本作用域状态；未设置上下文时策略拒绝。
	otherScope := Scope{
		TenantID: "44444444-4444-4444-8444-444444444444",
		RegionID: "55555555-5555-4555-8555-555555555555",
	}
	if raw, found, err := store.Load(ctx, otherScope); err != nil || found || len(raw) != 0 {
		t.Fatalf("cross-tenant load raw=%s found=%v err=%v", raw, found, err)
	}

	var stateText string
	// 直接查询表内容（owner 连接模拟无会话上下文时必须被 RLS 拦截，FORCE RLS 生效）。
	if err := pool.QueryRow(ctx, "SELECT state::text FROM admission_state LIMIT 1").Scan(&stateText); err == nil {
		t.Fatalf("unscoped query should be denied by RLS, got %s", stateText)
	}
}
