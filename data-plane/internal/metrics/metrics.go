// Package metrics 聚合数据面核心指标：事件吞吐、检测时延、处置成功率与对账差异。
package metrics

import (
	"encoding/json"
	"net/http"

	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/ingest"
)

// Throughput 是采集链路的吞吐计数。
type Throughput struct {
	Received      uint64 `json:"received"`
	Emitted       uint64 `json:"emitted"`
	DeadLettered  uint64 `json:"dead_lettered"`
	RateLimited   uint64 `json:"rate_limited"`
	Backpressured uint64 `json:"backpressured"`
	SinkErrors    uint64 `json:"sink_errors"`
	Shed          uint64 `json:"shed"`
}

// DetectionLatency 是检测评估的延迟分位，未启用检测时省略。
type DetectionLatency struct {
	EventsEvaluated uint64  `json:"events_evaluated"`
	ResultsProduced uint64  `json:"results_produced"`
	Errors          uint64  `json:"errors"`
	OutboxPublished uint64  `json:"outbox_published"`
	OutboxFailed    uint64  `json:"outbox_failed"`
	OutboxRetries   uint64  `json:"outbox_retries"`
	P50Ms           float64 `json:"p50_ms"`
	P95Ms           float64 `json:"p95_ms"`
	P99Ms           float64 `json:"p99_ms"`
	WithinBudget    bool    `json:"within_budget"`
}

// Snapshot 是一次指标抓取结果。
type Snapshot struct {
	Throughput       Throughput                `json:"throughput"`
	DetectionLatency *DetectionLatency         `json:"detection_latency,omitempty"`
	Enforcement      enforcement.StatsSnapshot `json:"enforcement"`
}

// NewHandler 暴露聚合指标；所有标签基数固定，不包含设备或事件明细。
func NewHandler(
	ingestStats *ingest.Stats,
	detectionStats *detection.Stats,
	enforcementStats *enforcement.Stats,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(snapshot(ingestStats, detectionStats, enforcementStats))
	})
}

func snapshot(
	ingestStats *ingest.Stats,
	detectionStats *detection.Stats,
	enforcementStats *enforcement.Stats,
) Snapshot {
	result := Snapshot{}
	if ingestStats != nil {
		stats := ingestStats.Snapshot()
		result.Throughput = Throughput{
			Received:      stats.Received,
			Emitted:       stats.Emitted,
			DeadLettered:  stats.DeadLettered,
			RateLimited:   stats.RateLimited,
			Backpressured: stats.Backpressured,
			SinkErrors:    stats.SinkErrors,
			Shed:          stats.Shed,
		}
	}
	if detectionStats != nil {
		stats := detectionStats.Snapshot()
		result.DetectionLatency = &DetectionLatency{
			EventsEvaluated: stats.EventsEvaluated,
			ResultsProduced: stats.ResultsProduced,
			Errors:          stats.Errors,
			OutboxPublished: stats.OutboxPublished,
			OutboxFailed:    stats.OutboxFailed,
			OutboxRetries:   stats.OutboxRetries,
			P50Ms:           stats.P50Ms,
			P95Ms:           stats.P95Ms,
			P99Ms:           stats.P99Ms,
			WithinBudget:    stats.WithinBudget,
		}
	}
	if enforcementStats != nil {
		result.Enforcement = enforcementStats.Snapshot()
	}
	return result
}
