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

type staticLimitResolver map[string]Limit

func (r staticLimitResolver) LimitFor(sourceID string) (Limit, bool) {
	limit, ok := r[sourceID]
	return limit, ok
}

func TestLimiterRegistryPerSourceResolverAndHotUpdate_STD_ING_04(t *testing.T) {
	now := time.Unix(0, 0)
	resolver := staticLimitResolver{
		"source-slow":     {RatePerSecond: 1, Burst: 1, MaxInFlight: 2},
		"source-inflight": {RatePerSecond: 100, Burst: 10, MaxInFlight: 1},
	}
	registry := NewLimiterRegistryWithResolver(
		Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 10}, resolver, func() time.Time { return now })

	slow := registry.For("source-slow")
	if err := slow.TryAcquire(); err != nil {
		t.Fatalf("first slow acquire failed: %v", err)
	}
	if err := slow.TryAcquire(); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("slow source second acquire = %v, want rate limited", err)
	}
	slow.Release()
	// 未配置独立限流的数据源使用全局默认额度。
	unknown := registry.For("source-unknown")
	for i := 0; i < 5; i++ {
		if err := unknown.TryAcquire(); err != nil {
			t.Fatalf("unknown source acquire %d failed: %v", i, err)
		}
		unknown.Release()
	}
	inFlight := registry.For("source-inflight")
	if err := inFlight.TryAcquire(); err != nil {
		t.Fatalf("in-flight first acquire failed: %v", err)
	}
	if err := inFlight.TryAcquire(); !errors.Is(err, ErrBackpressure) {
		t.Fatalf("in-flight second acquire = %v, want backpressure", err)
	}
	inFlight.Release()

	// 数据源限流配置刷新后，下一次访问即时生效且保留既有桶对象。
	resolver["source-slow"] = Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 2}
	registry.For("source-slow")
	now = now.Add(time.Second)
	if err := slow.TryAcquire(); err != nil {
		t.Fatalf("slow source acquire after hot update failed: %v", err)
	}
	slow.Release()
	if registry.For("source-slow") != slow {
		t.Fatal("limiter bucket must be reused across limit updates")
	}
	// 降低突发容量时裁剪当前令牌，避免超发。
	resolver["source-slow"] = Limit{RatePerSecond: 0.001, Burst: 1, MaxInFlight: 2}
	registry.For("source-slow")
	if err := slow.TryAcquire(); err != nil {
		// 上一轮 Release 后令牌为 9，被裁剪为 1 后仍可获取一次。
		t.Fatalf("first acquire after tightening failed: %v", err)
	}
	slow.Release()
	if err := slow.TryAcquire(); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("tightened limit acquire = %v, want rate limited", err)
	}
}
