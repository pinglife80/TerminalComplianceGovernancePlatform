package ingest

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMemoryDedupTTLReleaseAndCap(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	dedup := NewMemoryDedup(24*time.Hour, 2)
	dedup.SetClock(func() time.Time { return now })
	ctx := context.Background()

	acquired, lease, err := dedup.Acquire(ctx, "evt-1")
	if err != nil || !acquired || lease == nil {
		t.Fatalf("first acquire acquired=%t leaseNil=%t err=%v", acquired, lease == nil, err)
	}
	duplicate, duplicateLease, err := dedup.Acquire(ctx, "evt-1")
	if err != nil || duplicate || duplicateLease != nil {
		t.Fatalf("duplicate acquire acquired=%t leaseNil=%t err=%v", duplicate, duplicateLease == nil, err)
	}
	if err := lease.Release(ctx); err != nil {
		t.Fatalf("release lease: %v", err)
	}
	acquired, lease, err = dedup.Acquire(ctx, "evt-1")
	if err != nil || !acquired {
		t.Fatalf("acquire after release acquired=%t err=%v", acquired, err)
	}
	// TTL 到达后可重新占用。
	now = now.Add(24*time.Hour + time.Second)
	acquired, _, err = dedup.Acquire(ctx, "evt-1")
	if err != nil || !acquired {
		t.Fatalf("acquire after ttl acquired=%t err=%v", acquired, err)
	}

	// 达到容量上限时淘汰最早到期条目。
	now = now.Add(time.Minute)
	if acquired, _, _ := dedup.Acquire(ctx, "evt-b"); !acquired {
		t.Fatal("acquire evt-b should succeed")
	}
	now = now.Add(time.Minute)
	if acquired, _, _ := dedup.Acquire(ctx, "evt-c"); !acquired {
		t.Fatal("acquire evt-c should succeed")
	}
	if acquired, _, _ := dedup.Acquire(ctx, "evt-1"); !acquired {
		t.Fatal("earliest entry evt-1 should have been evicted")
	}
}

func TestMemoryDedupReleaseOnlyOwnToken(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	dedup := NewMemoryDedup(time.Hour, 10)
	dedup.SetClock(func() time.Time { return now })
	ctx := context.Background()
	_, lease, err := dedup.Acquire(ctx, "evt-own")
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	dedup.mu.Lock()
	entry := dedup.entries["evt-own"]
	entry.token = "replaced-token"
	dedup.entries["evt-own"] = entry
	dedup.mu.Unlock()
	if err := lease.Release(ctx); err != nil {
		t.Fatalf("release stale lease: %v", err)
	}
	if acquired, _, _ := dedup.Acquire(ctx, "evt-own"); acquired {
		t.Fatal("stale lease must not delete current token entry")
	}
}

type failingDedup struct{}

func (failingDedup) Acquire(context.Context, string) (bool, DedupLease, error) {
	return false, nil, errors.New("primary unavailable")
}

func TestFallbackDedupUsesFallbackOnPrimaryError(t *testing.T) {
	memory := NewMemoryDedup(time.Hour, 10)
	fallback := NewFallbackDedup(failingDedup{}, memory)
	acquired, lease, err := fallback.Acquire(context.Background(), "evt-fallback")
	if err != nil || !acquired || lease == nil {
		t.Fatalf("fallback acquire acquired=%t leaseNil=%t err=%v", acquired, lease == nil, err)
	}
	if acquired, _, err := fallback.Acquire(context.Background(), "evt-fallback"); err != nil || acquired {
		t.Fatalf("fallback duplicate acquired=%t err=%v", acquired, err)
	}
}
