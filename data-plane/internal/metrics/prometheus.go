package metrics

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/ingest"
)

// NewPrometheusHandler 以 Prometheus 文本格式暴露核心指标；标签基数固定，不含设备或事件明细。
func NewPrometheusHandler(
	ingestStats *ingest.Stats,
	detectionStats *detection.Stats,
	enforcementStats *enforcement.Stats,
	httpMetrics ...*HTTPMetrics,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = w.Write([]byte(render(snapshot(ingestStats, detectionStats, enforcementStats), detectionStats, httpMetrics...)))
	})
}

func render(s Snapshot, detectionStats *detection.Stats, httpMetrics ...*HTTPMetrics) string {
	var b strings.Builder
	writeCounterHeader(&b, "ingest_events_total", "采集事件计数，按处理阶段分组。")
	writeCounter(&b, "ingest_events_total", "stage", "received", s.Throughput.Received)
	writeCounter(&b, "ingest_events_total", "stage", "emitted", s.Throughput.Emitted)
	writeCounter(&b, "ingest_events_total", "stage", "dead_lettered", s.Throughput.DeadLettered)
	writeCounter(&b, "ingest_events_total", "stage", "rate_limited", s.Throughput.RateLimited)
	writeCounter(&b, "ingest_events_total", "stage", "backpressured", s.Throughput.Backpressured)
	writeCounter(&b, "ingest_events_total", "stage", "sink_errors", s.Throughput.SinkErrors)
	writeCounter(&b, "ingest_events_total", "stage", "shed", s.Throughput.Shed)

	if detectionStats != nil {
		writeCounterHeader(&b, "detection_events_evaluated_total", "已评估的检测事件数。")
		writeCounterValue(&b, "detection_events_evaluated_total", s.DetectionLatency.EventsEvaluated)
		writeCounterHeader(&b, "detection_results_produced_total", "已写入结果存储与 Outbox 的合规结果数。")
		writeCounterValue(&b, "detection_results_produced_total", s.DetectionLatency.ResultsProduced)
		writeCounterHeader(&b, "detection_errors_total", "检测评估、结果存储或本地事件写入失败数。")
		writeCounterValue(&b, "detection_errors_total", s.DetectionLatency.Errors)
		writeCounterHeader(&b, "detection_outbox_published_total", "已成功投递 Kafka 的 Outbox 事件数。")
		writeCounterValue(&b, "detection_outbox_published_total", s.DetectionLatency.OutboxPublished)
		writeCounterHeader(&b, "detection_outbox_failed_total", "本轮重试后仍失败的 Outbox 投递批次数。")
		writeCounterValue(&b, "detection_outbox_failed_total", s.DetectionLatency.OutboxFailed)
		writeCounterHeader(&b, "detection_outbox_retries_total", "Outbox 投递重试次数。")
		writeCounterValue(&b, "detection_outbox_retries_total", s.DetectionLatency.OutboxRetries)

		bounds, counts, sumSeconds, count := detectionStats.LatencyHistogram()
		b.WriteString("# HELP detection_latency_seconds 检测评估时延分布（秒）。\n")
		b.WriteString("# TYPE detection_latency_seconds histogram\n")
		for index, bound := range bounds {
			fmt.Fprintf(&b, "detection_latency_seconds_bucket{le=%q} %d\n",
				formatFloat(bound), counts[index])
		}
		fmt.Fprintf(&b, "detection_latency_seconds_bucket{le=\"+Inf\"} %d\n", count)
		fmt.Fprintf(&b, "detection_latency_seconds_sum %s\n", formatFloat(sumSeconds))
		fmt.Fprintf(&b, "detection_latency_seconds_count %d\n", count)
	}

	writeCounterHeader(&b, "enforcement_commands_total", "处置指令终态计数，按结果分组。")
	writeCounter(&b, "enforcement_commands_total", "outcome", "succeeded", s.Enforcement.Succeeded)
	writeCounter(&b, "enforcement_commands_total", "outcome", "failed", s.Enforcement.Failed)
	writeCounter(&b, "enforcement_commands_total", "outcome", "rolled_back", s.Enforcement.RolledBack)

	b.WriteString("# HELP enforcement_success_rate 处置成功率（0-1）。\n")
	b.WriteString("# TYPE enforcement_success_rate gauge\n")
	fmt.Fprintf(&b, "enforcement_success_rate %s\n", formatFloat(s.Enforcement.SuccessRate))

	writeCounterHeader(&b, "enforcement_reconciliation_differences_total", "回读对账差异累计条数。")
	writeCounterValue(&b, "enforcement_reconciliation_differences_total",
		s.Enforcement.ReconciliationDifferences)

	if len(httpMetrics) > 0 && httpMetrics[0] != nil {
		httpSnapshot := httpMetrics[0].Snapshot()
		okCount := httpSnapshot.Total - min(httpSnapshot.ServerErrors, httpSnapshot.Total)
		writeCounterHeader(&b, "tcgp_http_requests_total", "数据面 HTTP 响应计数，按状态类（ok/5xx）分组。")
		writeCounter(&b, "tcgp_http_requests_total", "status_class", "ok", okCount)
		writeCounter(&b, "tcgp_http_requests_total", "status_class", "5xx", httpSnapshot.ServerErrors)
	}
	return b.String()
}

func writeCounterHeader(b *strings.Builder, name, help string) {
	fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s counter\n", name, help, name)
}

func writeCounter(b *strings.Builder, name, label, value string, count uint64) {
	fmt.Fprintf(b, "%s{%s=%q} %d\n", name, label, value, count)
}

func writeCounterValue(b *strings.Builder, name string, count uint64) {
	fmt.Fprintf(b, "%s %d\n", name, count)
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}
