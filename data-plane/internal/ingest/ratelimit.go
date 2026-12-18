package ingest

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrRateLimited  = errors.New("ingest: source rate limit exceeded")
	ErrBackpressure = errors.New("ingest: source backpressure limit reached")
)

// Limit 描述单个数据源的令牌桶速率、突发容量与最大并发。
type Limit struct {
	RatePerSecond float64
	Burst         int
	MaxInFlight   int
}

func (l Limit) normalized() Limit {
	if l.RatePerSecond <= 0 {
		l.RatePerSecond = 1
	}
	if l.Burst <= 0 {
		l.Burst = 1
	}
	if l.MaxInFlight <= 0 {
		l.MaxInFlight = 1
	}
	return l
}

// SourceLimiter 对一个数据源同时实施令牌桶限流与在途并发上限。
type SourceLimiter struct {
	mu          sync.Mutex
	rate        float64
	burst       float64
	tokens      float64
	last        time.Time
	inFlight    int
	maxInFlight int
	now         func() time.Time
}

func newSourceLimiter(limit Limit, now func() time.Time) *SourceLimiter {
	limit = limit.normalized()
	if now == nil {
		now = time.Now
	}
	return &SourceLimiter{
		rate:        limit.RatePerSecond,
		burst:       float64(limit.Burst),
		tokens:      float64(limit.Burst),
		last:        now(),
		maxInFlight: limit.MaxInFlight,
		now:         now,
	}
}

// TryAcquire 获取一次处理配额；超限返回 ErrRateLimited 或 ErrBackpressure。
func (l *SourceLimiter) TryAcquire() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if elapsed := now.Sub(l.last).Seconds(); elapsed > 0 {
		l.tokens += elapsed * l.rate
		if l.tokens > l.burst {
			l.tokens = l.burst
		}
		l.last = now
	}
	if l.inFlight >= l.maxInFlight {
		return ErrBackpressure
	}
	if l.tokens < 1 {
		return ErrRateLimited
	}
	l.tokens--
	l.inFlight++
	return nil
}

func (l *SourceLimiter) Release() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.inFlight > 0 {
		l.inFlight--
	}
}

// LimiterRegistry 按 source_id 隔离限流器，确保单源超限不影响其他数据源。
type LimiterRegistry struct {
	mu      sync.Mutex
	limit   Limit
	now     func() time.Time
	buckets map[string]*SourceLimiter
}

func NewLimiterRegistry(limit Limit, now func() time.Time) *LimiterRegistry {
	if now == nil {
		now = time.Now
	}
	return &LimiterRegistry{
		limit:   limit.normalized(),
		now:     now,
		buckets: make(map[string]*SourceLimiter),
	}
}

func (r *LimiterRegistry) For(sourceID string) *SourceLimiter {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limiter, ok := r.buckets[sourceID]; ok {
		return limiter
	}
	limiter := newSourceLimiter(r.limit, r.now)
	r.buckets[sourceID] = limiter
	return limiter
}
