package detection

import (
	"encoding/json"
	"net/http"
	"sort"
	"sync"
	"time"
)

const latencyWindow = 4096

// latencyBucketBounds 是 Prometheus 直方图的固定上界（秒），标签基数固定。
var latencyBucketBounds = []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// Stats 记录检测评估计数与延迟分布；标签基数固定，满足可观测性规范。
type Stats struct {
	mu                  sync.Mutex
	budget              time.Duration
	eventsEvaluated     uint64
	resultsProduced     uint64
	resultsDeduplicated uint64
	skippedNoIdentity   uint64
	errors              uint64
	outboxPublished     uint64
	outboxFailed        uint64
	outboxRetries       uint64
	latencies           []time.Duration
	next                int
	count               int
	bucketCounts        []uint64
	latencySum          time.Duration
	latencyCount        uint64
}

type StatsSnapshot struct {
	EventsEvaluated     uint64  `json:"events_evaluated"`
	ResultsProduced     uint64  `json:"results_produced"`
	ResultsDeduplicated uint64  `json:"results_deduplicated"`
	SkippedNoIdentity   uint64  `json:"skipped_no_identity"`
	Errors              uint64  `json:"errors"`
	OutboxPublished     uint64  `json:"outbox_published"`
	OutboxFailed        uint64  `json:"outbox_failed"`
	OutboxRetries       uint64  `json:"outbox_retries"`
	LatencySamples      int     `json:"latency_samples"`
	P50Ms               float64 `json:"p50_ms"`
	P95Ms               float64 `json:"p95_ms"`
	P99Ms               float64 `json:"p99_ms"`
	P95BudgetMs         float64 `json:"p95_budget_ms"`
	WithinBudget        bool    `json:"within_budget"`
}

func NewStats(budget time.Duration) *Stats {
	if budget <= 0 {
		budget = 100 * time.Millisecond
	}
	return &Stats{
		budget:       budget,
		latencies:    make([]time.Duration, latencyWindow),
		bucketCounts: make([]uint64, len(latencyBucketBounds)),
	}
}

func (s *Stats) MarkEvaluated()         { s.mu.Lock(); s.eventsEvaluated++; s.mu.Unlock() }
func (s *Stats) MarkProduced()          { s.mu.Lock(); s.resultsProduced++; s.mu.Unlock() }
func (s *Stats) MarkDeduplicated()      { s.mu.Lock(); s.resultsDeduplicated++; s.mu.Unlock() }
func (s *Stats) MarkSkippedNoIdentity() { s.mu.Lock(); s.skippedNoIdentity++; s.mu.Unlock() }
func (s *Stats) MarkError()             { s.mu.Lock(); s.errors++; s.mu.Unlock() }
func (s *Stats) MarkOutboxPublished()   { s.mu.Lock(); s.outboxPublished++; s.mu.Unlock() }
func (s *Stats) MarkOutboxFailed()      { s.mu.Lock(); s.outboxFailed++; s.mu.Unlock() }
func (s *Stats) MarkOutboxRetried()     { s.mu.Lock(); s.outboxRetries++; s.mu.Unlock() }

// Observe 记录一次事件评估耗时，环形窗口避免高基数内存增长。
func (s *Stats) Observe(elapsed time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.latencies[s.next] = elapsed
	s.next = (s.next + 1) % latencyWindow
	if s.count < latencyWindow {
		s.count++
	}
	s.latencyCount++
	s.latencySum += elapsed
	seconds := elapsed.Seconds()
	for index, bound := range latencyBucketBounds {
		if seconds <= bound {
			s.bucketCounts[index]++
		}
	}
}

// LatencyHistogram 返回累计桶计数、观测总时长与总次数，供 Prometheus 文本导出。
// 桶计数在进程内单调递增，不受滑动窗口回绕影响。
func (s *Stats) LatencyHistogram() (bounds []float64, counts []uint64, sumSeconds float64, count uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	bounds = append([]float64(nil), latencyBucketBounds...)
	counts = append([]uint64(nil), s.bucketCounts...)
	return bounds, counts, s.latencySum.Seconds(), s.latencyCount
}

func (s *Stats) Snapshot() StatsSnapshot {
	s.mu.Lock()
	samples := make([]time.Duration, s.count)
	copy(samples, s.latencies[:s.count])
	snapshot := StatsSnapshot{
		EventsEvaluated:     s.eventsEvaluated,
		ResultsProduced:     s.resultsProduced,
		ResultsDeduplicated: s.resultsDeduplicated,
		SkippedNoIdentity:   s.skippedNoIdentity,
		Errors:              s.errors,
		OutboxPublished:     s.outboxPublished,
		OutboxFailed:        s.outboxFailed,
		OutboxRetries:       s.outboxRetries,
		LatencySamples:      s.count,
		P95BudgetMs:         milliseconds(s.budget),
	}
	s.mu.Unlock()

	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	snapshot.P50Ms = milliseconds(percentile(samples, 50))
	snapshot.P95Ms = milliseconds(percentile(samples, 95))
	snapshot.P99Ms = milliseconds(percentile(samples, 99))
	snapshot.WithinBudget = s.count == 0 || snapshot.P95Ms <= snapshot.P95BudgetMs
	return snapshot
}

func percentile(sorted []time.Duration, p int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	rank := (p*len(sorted) + 99) / 100
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

func milliseconds(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}

type statsResponse struct {
	Detection StatsSnapshot `json:"detection"`
}

// NewStatsHandler 暴露检测计数与 P95 延迟，不返回任何明细字段。
func NewStatsHandler(stats *Stats) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(statsResponse{Detection: stats.Snapshot()})
	})
}
