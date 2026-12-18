package ingest

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
)

// Stats 记录接入链路计数；指标不包含高基数标签，满足可观测性规范。
type Stats struct {
	received      atomic.Uint64
	emitted       atomic.Uint64
	deadLettered  atomic.Uint64
	rateLimited   atomic.Uint64
	backpressured atomic.Uint64
	sinkErrors    atomic.Uint64
}

type StatsSnapshot struct {
	Received      uint64 `json:"received"`
	Emitted       uint64 `json:"emitted"`
	DeadLettered  uint64 `json:"dead_lettered"`
	RateLimited   uint64 `json:"rate_limited"`
	Backpressured uint64 `json:"backpressured"`
	SinkErrors    uint64 `json:"sink_errors"`
}

func NewStats() *Stats {
	return &Stats{}
}

func (s *Stats) MarkReceived()      { s.received.Add(1) }
func (s *Stats) MarkEmitted()       { s.emitted.Add(1) }
func (s *Stats) MarkDeadLettered()  { s.deadLettered.Add(1) }
func (s *Stats) MarkRateLimited()   { s.rateLimited.Add(1) }
func (s *Stats) MarkBackpressured() { s.backpressured.Add(1) }
func (s *Stats) MarkSinkError()     { s.sinkErrors.Add(1) }

func (s *Stats) Snapshot() StatsSnapshot {
	return StatsSnapshot{
		Received:      s.received.Load(),
		Emitted:       s.emitted.Load(),
		DeadLettered:  s.deadLettered.Load(),
		RateLimited:   s.rateLimited.Load(),
		Backpressured: s.backpressured.Load(),
		SinkErrors:    s.sinkErrors.Load(),
	}
}

type statsResponse struct {
	Ingest           StatsSnapshot `json:"ingest"`
	DeadLetterQueued int           `json:"dead_letter_queued"`
}

// NewStatsHandler 暴露接入计数与死信积压量，不返回任何 L3/L4 明细。
func NewStatsHandler(stats *Stats, queue DeadLetterQueue) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(statsResponse{
			Ingest:           stats.Snapshot(),
			DeadLetterQueued: queue.Len(),
		})
	})
}
