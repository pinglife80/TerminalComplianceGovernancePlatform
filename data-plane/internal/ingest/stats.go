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
	skipped       atomic.Uint64
	degraded      atomic.Uint64
	duplicates    atomic.Uint64
	shed          atomic.Uint64

	syslogEnqueued      atomic.Uint64
	syslogProcessed     atomic.Uint64
	syslogDropped       atomic.Uint64
	syslogQueueDepth    atomic.Uint64
	syslogQueuePeak     atomic.Uint64
	syslogQueueCapacity atomic.Uint64
}

type StatsSnapshot struct {
	Received      uint64 `json:"received"`
	Emitted       uint64 `json:"emitted"`
	DeadLettered  uint64 `json:"dead_lettered"`
	RateLimited   uint64 `json:"rate_limited"`
	Backpressured uint64 `json:"backpressured"`
	SinkErrors    uint64 `json:"sink_errors"`
	Skipped       uint64 `json:"skipped"`
	Degraded      uint64 `json:"degraded"`
	Duplicates    uint64 `json:"duplicates"`
	Shed          uint64 `json:"shed"`

	SyslogEnqueued      uint64 `json:"syslog_enqueued"`
	SyslogProcessed     uint64 `json:"syslog_processed"`
	SyslogDropped       uint64 `json:"syslog_dropped"`
	SyslogQueueDepth    uint64 `json:"syslog_queue_depth"`
	SyslogQueuePeak     uint64 `json:"syslog_queue_peak"`
	SyslogQueueCapacity uint64 `json:"syslog_queue_capacity"`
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
func (s *Stats) MarkSkipped()       { s.skipped.Add(1) }
func (s *Stats) MarkDegraded()      { s.degraded.Add(1) }
func (s *Stats) MarkDuplicate()     { s.duplicates.Add(1) }
func (s *Stats) MarkShed()          { s.shed.Add(1) }

// MarkSyslogEnqueued 记录 UDP 报文成功进入处理队列后的入队计数与队列深度。
func (s *Stats) MarkSyslogEnqueued(depth, capacity int) {
	s.syslogEnqueued.Add(1)
	if capacity > 0 {
		s.syslogQueueCapacity.Store(uint64(capacity))
	}
	s.observeSyslogQueue(depth)
}

// MarkSyslogProcessed 记录处理队列消费完成后的处理计数与剩余深度。
func (s *Stats) MarkSyslogProcessed(depth int) {
	s.syslogProcessed.Add(1)
	s.observeSyslogQueue(depth)
}

// MarkSyslogDropped 记录因关闭/背压未能入队的 UDP 报文。
func (s *Stats) MarkSyslogDropped() { s.syslogDropped.Add(1) }

func (s *Stats) observeSyslogQueue(depth int) {
	if depth < 0 {
		depth = 0
	}
	current := uint64(depth)
	s.syslogQueueDepth.Store(current)
	for {
		peak := s.syslogQueuePeak.Load()
		if current <= peak || s.syslogQueuePeak.CompareAndSwap(peak, current) {
			return
		}
	}
}

func (s *Stats) Snapshot() StatsSnapshot {
	return StatsSnapshot{
		Received:            s.received.Load(),
		Emitted:             s.emitted.Load(),
		DeadLettered:        s.deadLettered.Load(),
		RateLimited:         s.rateLimited.Load(),
		Backpressured:       s.backpressured.Load(),
		SinkErrors:          s.sinkErrors.Load(),
		Skipped:             s.skipped.Load(),
		Degraded:            s.degraded.Load(),
		Duplicates:          s.duplicates.Load(),
		Shed:                s.shed.Load(),
		SyslogEnqueued:      s.syslogEnqueued.Load(),
		SyslogProcessed:     s.syslogProcessed.Load(),
		SyslogDropped:       s.syslogDropped.Load(),
		SyslogQueueDepth:    s.syslogQueueDepth.Load(),
		SyslogQueuePeak:     s.syslogQueuePeak.Load(),
		SyslogQueueCapacity: s.syslogQueueCapacity.Load(),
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
