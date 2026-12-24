package auditarchive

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

// TestPostgresArchiveAnchorAndVerify 需要 TEST_POSTGRES_DSN，验证真实 PostgreSQL 归档索引、
// 锚点索引、RLS 事务上下文与归档/热链/锚点校验闭环。
func TestPostgresArchiveAnchorAndVerify(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN 未设置，跳过 PostgreSQL 集成测试")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	schema := fmt.Sprintf("auditarchive_it_%d", time.Now().UnixNano())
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
		"../../migrations/V13__audit_archive.sql",
		"../../migrations/V16__audit_archive_deletion.sql",
	} {
		applyMigrationFile(t, ctx, pool, file)
	}

	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	records := buildChain(now.AddDate(0, 0, -200), 2)
	recent := Record{
		ID:           "audit-0003",
		TenantID:     testTenant,
		RegionID:     testRegion,
		ChainScope:   "region:" + testRegion,
		Sequence:     3,
		Actor:        "operator",
		Action:       "command.completed",
		Resource:     "cmd-3",
		BeforeState:  `{"state":"PENDING"}`,
		AfterState:   `{"state":"EFFECTED"}`,
		Result:       "SUCCESS",
		TraceID:      "trace-3",
		PreviousHash: records[1].Hash,
		OccurredAt:   now.AddDate(0, 0, -10),
	}
	previous, err := hex.DecodeString(records[1].Hash)
	if err != nil {
		t.Fatalf("decode prev: %v", err)
	}
	recentHash, err := recordHash(previous, recent)
	if err != nil {
		t.Fatalf("hash recent: %v", err)
	}
	recent.Hash = hex.EncodeToString(recentHash)
	all := append(append([]Record{}, records...), recent)
	for _, record := range all {
		if _, err := pool.Exec(ctx, `INSERT INTO audit_record (
			tenant_id, region_id, chain_scope, seq_no, actor, action, resource,
			before_state, after_state, result, trace_id, prev_hash, hash, occurred_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, decode($12, 'hex'), decode($13, 'hex'), $14)`,
			record.TenantID, record.RegionID, record.ChainScope, record.Sequence,
			record.Actor, record.Action, record.Resource, record.BeforeState, record.AfterState,
			record.Result, record.TraceID, record.PreviousHash, record.Hash, record.OccurredAt); err != nil {
			t.Fatalf("insert audit record: %v", err)
		}
	}

	store, err := NewFileWORMStore(t.TempDir())
	if err != nil {
		t.Fatalf("new worm store: %v", err)
	}
	repo := NewPostgresRepository(pool)
	alerts := &recordingAlerts{}
	service := newTestService(t, repo, store, alerts, nil, now, 10)

	result, err := service.RunOnce(ctx)
	if err != nil {
		t.Fatalf("run once: %v", err)
	}
	if len(result.Archived) != 1 || result.Archived[0].FromSeq != 1 || result.Archived[0].ToSeq != 2 {
		t.Fatalf("archived=%+v", result.Archived)
	}
	if result.Anchor == nil || result.Anchor.ChainLength != 3 || result.Anchor.RootHash != recent.Hash {
		t.Fatalf("anchor=%+v", result.Anchor)
	}
	if result.Anchor.ReportedToCenter {
		t.Fatalf("reporter is nil, anchor should not be marked reported: %+v", result.Anchor)
	}

	second, err := service.RunOnce(ctx)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(second.Archived) != 0 {
		t.Fatalf("second archived=%+v, want none", second.Archived)
	}
	archives, err := repo.ListArchives(ctx, testScope())
	if err != nil || len(archives) != 1 {
		t.Fatalf("archives=%+v err=%v", archives, err)
	}
	anchors, err := repo.ListAnchors(ctx, testScope())
	if err != nil || len(anchors) != 1 || anchors[0].ChainLength != 3 {
		t.Fatalf("anchors=%+v err=%v", anchors, err)
	}
	report, err := service.Verify(ctx)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !report.Valid || !report.Chain.Valid || len(report.Archives) != 1 || len(report.Anchors) != 1 {
		t.Fatalf("verify report=%+v", report)
	}
	if !report.Archives[0].Valid || !report.Anchors[0].Valid || !report.Anchors[0].ChainMatch {
		t.Fatalf("verify details=%+v", report)
	}

	current := now
	deletingService, err := NewService(Config{
		TenantID:              testTenant,
		RegionID:              testRegion,
		HotRetentionDays:      180,
		ArchiveRetentionYears: 3,
		MaxBatch:              100,
		MaxPending:            10,
		WORMStore:             store,
		Repository:            repo,
		Alerts:                alerts,
		Clock:                 func() time.Time { return current },
	})
	if err != nil {
		t.Fatalf("new deleting service: %v", err)
	}
	hotDeleted, err := deletingService.DeleteExpired(ctx, DeleteRequest{
		ApprovalID: "pg-ap-hot", Purpose: "在线热数据 180 天到期清理", Actor: "audit-admin",
	})
	if err != nil {
		t.Fatalf("delete expired hot records: %v", err)
	}
	if !hotDeleted.Executed || hotDeleted.HotPurge.DeletedCount != 2 ||
		hotDeleted.HotPurge.CheckpointSeq != 2 || len(hotDeleted.DeletedArchives) != 0 {
		t.Fatalf("hot deletion=%+v", hotDeleted)
	}
	report, err = deletingService.Verify(ctx)
	if err != nil || !report.Valid || report.Chain.Length != 3 || len(report.DeletionProofs) != 1 {
		t.Fatalf("verify after hot purge: err=%v report=%+v", err, report)
	}
	current = result.Archived[0].DeleteAfter.Add(24 * time.Hour)
	archiveDeleted, err := deletingService.DeleteExpired(ctx, DeleteRequest{
		ApprovalID: "pg-ap-archive", Purpose: "WORM 归档保留期到期清理", Actor: "audit-admin",
	})
	if err != nil {
		t.Fatalf("delete expired archive: %v", err)
	}
	if !archiveDeleted.Executed || len(archiveDeleted.DeletedArchives) != 1 || archiveDeleted.HotPurge.DeletedCount != 0 {
		t.Fatalf("archive deletion=%+v", archiveDeleted)
	}
	report, err = deletingService.Verify(ctx)
	if err != nil || !report.Valid || len(report.Archives) != 1 || !report.Archives[0].Deleted ||
		len(report.DeletionProofs) != 2 {
		t.Fatalf("verify after archive deletion: err=%v report=%+v", err, report)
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
			t.Fatalf("apply migration %s statement %q: %v", path, truncate(statement, 80), err)
		}
	}
}
