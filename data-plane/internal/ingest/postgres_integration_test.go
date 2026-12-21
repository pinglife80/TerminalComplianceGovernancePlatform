package ingest_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/ingest"
)

type replayHandlerFunc func(context.Context, ingest.RawEvent) (ingest.Outcome, error)

func (f replayHandlerFunc) Handle(ctx context.Context, raw ingest.RawEvent) (ingest.Outcome, error) {
	return f(ctx, raw)
}

// STD-DATA-001：持久 DLQ 保留首次原始样本/原因，查询和重放均强制租户与区域作用域。
func TestPostgresDeadLetterQueryAndIdempotentReplay(t *testing.T) {
	pool := ingestIntegrationPool(t)
	store := ingest.NewPostgresDeadLetterStore(pool, 0)
	scope := randomIngestScope(t)
	item := ingest.DeadLetter{
		EventID: "evt-dead-letter", TenantID: scope.TenantID, RegionID: scope.RegionID,
		SourceID: "syslog-test", SourceType: ingest.SourceTypeSyslog, Protocol: "udp",
		Reason: "invalid synthetic sample", RawSample: string([]byte{0xff, '<', '1', '>', 0x00}),
		FailedAt: time.Now().UTC(),
	}
	inserted, err := store.Add(context.Background(), item)
	if err != nil || !inserted {
		t.Fatalf("inserted=%v err=%v", inserted, err)
	}
	duplicate := item
	duplicate.Reason = "must not overwrite"
	duplicate.RawSample = "new sample"
	inserted, err = store.Add(context.Background(), duplicate)
	if err != nil || inserted {
		t.Fatalf("duplicate inserted=%v err=%v", inserted, err)
	}
	persisted, found, err := store.Get(context.Background(), scope, item.EventID)
	if err != nil || !found || persisted.RawSample != item.RawSample || persisted.Reason != item.Reason {
		t.Fatalf("persisted=%+v found=%v err=%v", persisted, found, err)
	}
	otherScope := randomIngestScope(t)
	cross, err := store.List(context.Background(), otherScope, ingest.DeadLetterFilter{Limit: 10})
	if err != nil || len(cross) != 0 {
		t.Fatalf("cross-scope list=%+v err=%v", cross, err)
	}
	if _, err := store.List(context.Background(), scope, ingest.DeadLetterFilter{Limit: 201}); !errors.Is(err, ingest.ErrInvalidDeadLetterQuery) {
		t.Fatalf("unbounded query err=%v", err)
	}

	var mu sync.Mutex
	calls := 0
	var replayedEventID string
	handler := replayHandlerFunc(func(_ context.Context, raw ingest.RawEvent) (ingest.Outcome, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		replayedEventID = raw.EventID
		if string(raw.Payload) != item.RawSample {
			t.Fatalf("replay payload changed: %v", raw.Payload)
		}
		return ingest.OutcomeEmitted, nil
	})
	replayer := ingest.NewDeadLetterReplayer(store, handler, time.Second)
	result, err := replayer.Replay(context.Background(), scope, item.EventID, "replay-a")
	if err != nil || !result.Replayed || result.AlreadyReplayed {
		t.Fatalf("first replay=%+v err=%v", result, err)
	}
	result, err = replayer.Replay(context.Background(), scope, item.EventID, "replay-b")
	if err != nil || result.Replayed || !result.AlreadyReplayed {
		t.Fatalf("duplicate replay=%+v err=%v", result, err)
	}
	if calls != 1 || replayedEventID != item.EventID {
		t.Fatalf("handler calls=%d event=%q", calls, replayedEventID)
	}
	persisted, _, err = store.Get(context.Background(), scope, item.EventID)
	if err != nil || persisted.ReplayState != "REPLAYED" || persisted.ReplayAttempts != 1 || persisted.ReplayedAt.IsZero() {
		t.Fatalf("replayed record=%+v err=%v", persisted, err)
	}
}

func TestPostgresDeadLetterReplayFailureCanRetry(t *testing.T) {
	pool := ingestIntegrationPool(t)
	store := ingest.NewPostgresDeadLetterStore(pool, 0)
	scope := randomIngestScope(t)
	item := ingest.DeadLetter{EventID: "evt-retry", TenantID: scope.TenantID, RegionID: scope.RegionID,
		SourceID: "pull-test", SourceType: ingest.SourceTypeHTTPPull, Protocol: "https",
		Reason: "sink unavailable", RawSample: `{"time":"2026-12-21T00:00:00Z"}`, FailedAt: time.Now().UTC()}
	if _, err := store.Add(context.Background(), item); err != nil {
		t.Fatalf("add: %v", err)
	}
	attempts := 0
	handler := replayHandlerFunc(func(context.Context, ingest.RawEvent) (ingest.Outcome, error) {
		attempts++
		if attempts == 1 {
			return ingest.OutcomeDropped, errors.New("synthetic replay failure")
		}
		return ingest.OutcomeEmitted, nil
	})
	replayer := ingest.NewDeadLetterReplayer(store, handler, time.Second)
	if _, err := replayer.Replay(context.Background(), scope, item.EventID, "replay-a"); err == nil {
		t.Fatal("first replay must fail")
	}
	result, err := replayer.Replay(context.Background(), scope, item.EventID, "replay-b")
	if err != nil || !result.Replayed || result.Attempts != 2 || attempts != 2 {
		t.Fatalf("second replay=%+v attempts=%d err=%v", result, attempts, err)
	}
}

func ingestIntegrationPool(t *testing.T) *pgxpool.Pool {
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

func randomIngestScope(t *testing.T) ingest.Scope {
	t.Helper()
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	value[6] = value[6]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	tenant := hex.EncodeToString(value[:])
	return ingest.Scope{
		TenantID: tenant[0:8] + "-" + tenant[8:12] + "-" + tenant[12:16] + "-" + tenant[16:20] + "-" + tenant[20:32],
		RegionID: "22222222-2222-4222-8222-222222222222",
	}
}
