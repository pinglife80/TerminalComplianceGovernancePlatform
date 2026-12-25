package lifecycle_test

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/lifecycle"
)

func TestEvaluateStateMachine(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time {
		value := now.Add(-d)
		return &value
	}
	cases := []struct {
		name     string
		status   string
		lastSeen *time.Time
		want     string
	}{
		{"no last seen", "UNKNOWN", nil, "UNKNOWN"},
		{"zero last seen", "ACTIVE", &time.Time{}, "UNKNOWN"},
		{"just seen stays active", "ACTIVE", at(time.Minute), "ACTIVE"},
		{"five minutes still active", "ACTIVE", at(5 * time.Minute), "ACTIVE"},
		{"over five minutes stale", "ACTIVE", at(5*time.Minute + time.Second), "STALE"},
		{"stale recovers to active", "STALE", at(time.Minute), "ACTIVE"},
		{"under 24h stays stale", "ACTIVE", at(24 * time.Hour), "STALE"},
		{"over 24h offline", "ACTIVE", at(24*time.Hour + time.Second), "INACTIVE"},
		{"offline from stale", "STALE", at(25 * time.Hour), "INACTIVE"},
		{"offline recovers online", "INACTIVE", at(30 * time.Second), "ACTIVE"},
		{"under 90d offline", "ACTIVE", at(90*24*time.Hour - time.Second), "INACTIVE"},
		{"over 90d archived", "ACTIVE", at(90*24*time.Hour + time.Second), "ARCHIVED"},
		{"quarantine preserved", "QUARANTINED", at(time.Hour), "QUARANTINED"},
		{"blocked preserved", "BLOCKED", at(10 * 24 * time.Hour), "BLOCKED"},
		{"quarantine archived after 90d", "QUARANTINED", at(91 * 24 * time.Hour), "ARCHIVED"},
		{"archived stays archived", "ARCHIVED", at(120 * 24 * time.Hour), "ARCHIVED"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := lifecycle.Evaluate(testCase.status, testCase.lastSeen, now); got != testCase.want {
				t.Fatalf("Evaluate(%s, %v) = %s, want %s", testCase.status, testCase.lastSeen, got, testCase.want)
			}
		})
	}
}

func randomUUID(t *testing.T) string {
	t.Helper()
	var value [16]byte
	if _, err := cryptorand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	value[6] = value[6]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	encoded := hex.EncodeToString(value[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" +
		encoded[16:20] + "-" + encoded[20:32]
}

func TestPostgresSweeperTransitionsAndScopeIsolation(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}
	scope := lifecycle.Scope{TenantID: randomUUID(t), RegionID: randomUUID(t)}
	other := lifecycle.Scope{TenantID: randomUUID(t), RegionID: scope.RegionID}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

	insert := func(target lifecycle.Scope, status string, lastSeen *time.Time) string {
		t.Helper()
		tx, beginErr := pool.Begin(ctx)
		if beginErr != nil {
			t.Fatalf("begin insert: %v", beginErr)
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
			set_config('tcgp.region_id', $2, true)`, target.TenantID, target.RegionID); err != nil {
			t.Fatalf("set scope: %v", err)
		}
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO device (
			tenant_id, region_id, status, last_seen, created_by, updated_by
		) VALUES ($1, $2, $3, $4, 'test', 'test') RETURNING id::text`,
			target.TenantID, target.RegionID, status, lastSeen).Scan(&id); err != nil {
			t.Fatalf("insert device: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit insert: %v", err)
		}
		return id
	}
	ago := func(d time.Duration) *time.Time {
		value := now.Add(-d)
		return &value
	}
	activeID := insert(scope, "ACTIVE", ago(time.Minute))
	staleID := insert(scope, "ACTIVE", ago(2*time.Hour))
	offlineID := insert(scope, "STALE", ago(30*time.Hour))
	archivedID := insert(scope, "ACTIVE", ago(100*24*time.Hour))
	quarantineID := insert(scope, "QUARANTINED", ago(2*time.Hour))
	blockedID := insert(scope, "BLOCKED", ago(10*24*time.Hour))
	otherID := insert(other, "ACTIVE", ago(2*time.Hour))

	sweeper := lifecycle.NewSweeper(pool)
	result, err := sweeper.Sweep(ctx, scope, now)
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	// active 保持 ACTIVE 不迁移；stale→STALE、offline→INACTIVE、archived→ARCHIVED 共 3 条迁移。
	if result.Transitioned != 3 || result.Transitions["STALE"] != 1 ||
		result.Transitions["INACTIVE"] != 1 || result.Transitions["ARCHIVED"] != 1 {
		t.Fatalf("unexpected sweep result: %+v", result)
	}
	readStatus := func(target lifecycle.Scope, id string) string {
		t.Helper()
		tx, beginErr := pool.Begin(ctx)
		if beginErr != nil {
			t.Fatalf("begin read: %v", beginErr)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
			set_config('tcgp.region_id', $2, true)`, target.TenantID, target.RegionID); err != nil {
			t.Fatalf("set read scope: %v", err)
		}
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM device WHERE id = $1`, id).Scan(&status); err != nil {
			t.Fatalf("read status: %v", err)
		}
		return status
	}
	checks := map[string]string{
		activeID:     "ACTIVE",
		staleID:      "STALE",
		offlineID:    "INACTIVE",
		archivedID:   "ARCHIVED",
		quarantineID: "QUARANTINED",
		blockedID:    "BLOCKED",
	}
	for id, want := range checks {
		if got := readStatus(scope, id); got != want {
			t.Fatalf("device %s status=%s want=%s", id, got, want)
		}
	}
	if got := readStatus(other, otherID); got != "ACTIVE" {
		t.Fatalf("cross-tenant device changed to %s", got)
	}
}
