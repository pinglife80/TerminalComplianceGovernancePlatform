package ingest

import (
	"errors"
	"testing"
	"time"
)

func TestSourceLimiterRateLimit(t *testing.T) {
	now := time.Unix(0, 0)
	limiter := newSourceLimiter(Limit{RatePerSecond: 1, Burst: 1, MaxInFlight: 10}, func() time.Time { return now })

	if err := limiter.TryAcquire(); err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}
	if err := limiter.TryAcquire(); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("second acquire error = %v, want rate limited", err)
	}
	limiter.Release()

	now = now.Add(time.Second)
	if err := limiter.TryAcquire(); err != nil {
		t.Fatalf("acquire after refill failed: %v", err)
	}
}

func TestSourceLimiterBackpressure(t *testing.T) {
	limiter := newSourceLimiter(Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 1}, nil)
	if err := limiter.TryAcquire(); err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}
	if err := limiter.TryAcquire(); !errors.Is(err, ErrBackpressure) {
		t.Fatalf("second acquire error = %v, want backpressure", err)
	}
	limiter.Release()
	if err := limiter.TryAcquire(); err != nil {
		t.Fatalf("acquire after release failed: %v", err)
	}
}

func TestLimiterRegistryIsolatesSources(t *testing.T) {
	registry := NewLimiterRegistry(Limit{RatePerSecond: 1, Burst: 1, MaxInFlight: 1}, func() time.Time {
		return time.Unix(0, 0)
	})
	if err := registry.For("source-a").TryAcquire(); err != nil {
		t.Fatalf("source-a acquire failed: %v", err)
	}
	if err := registry.For("source-b").TryAcquire(); err != nil {
		t.Fatalf("source-b should have its own bucket: %v", err)
	}
}
