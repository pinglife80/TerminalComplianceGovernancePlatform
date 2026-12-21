package metrics_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/metrics"
)

func TestPrometheusEndpointExposesSLOSignals(t *testing.T) {
	ingestStats := ingest.NewStats()
	ingestStats.MarkReceived()
	ingestStats.MarkReceived()
	ingestStats.MarkEmitted()
	ingestStats.MarkBackpressured()

	detectionStats := detection.NewStats(100 * time.Millisecond)
	detectionStats.MarkEvaluated()
	detectionStats.MarkProduced()
	detectionStats.MarkError()
	detectionStats.MarkOutboxPublished()
	detectionStats.MarkOutboxFailed()
	detectionStats.MarkOutboxRetried()
	detectionStats.MarkOutboxRetried()
	detectionStats.Observe(20 * time.Millisecond)
	detectionStats.Observe(200 * time.Millisecond)

	enforcementStats := enforcement.NewStats()
	enforcementStats.MarkSucceeded()
	enforcementStats.MarkFailed()
	enforcementStats.MarkReconciliationDiff(3)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metrics.NewPrometheusHandler(ingestStats, detectionStats, enforcementStats).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.Contains(contentType, "text/plain") {
		t.Fatalf("content type = %q, want text/plain", contentType)
	}

	body := recorder.Body.String()
	expected := []string{
		`ingest_events_total{stage="received"} 2`,
		`ingest_events_total{stage="emitted"} 1`,
		`ingest_events_total{stage="backpressured"} 1`,
		"detection_errors_total 1",
		"detection_outbox_published_total 1",
		"detection_outbox_failed_total 1",
		"detection_outbox_retries_total 2",
		`detection_latency_seconds_bucket{le="0.025"} 1`,
		`detection_latency_seconds_bucket{le="0.25"} 2`,
		`detection_latency_seconds_bucket{le="+Inf"} 2`,
		"detection_latency_seconds_count 2",
		`enforcement_commands_total{outcome="succeeded"} 1`,
		`enforcement_commands_total{outcome="failed"} 1`,
		"enforcement_success_rate 0.5",
		"enforcement_reconciliation_differences_total 3",
	}
	for _, line := range expected {
		if !strings.Contains(body, line) {
			t.Fatalf("missing %q in:\n%s", line, body)
		}
	}

	for _, forbidden := range []string{"mac", "hostname", "account", "192.0.2.3", "00:00:5e"} {
		if strings.Contains(strings.ToLower(body), forbidden) {
			t.Fatalf("prometheus response leaks L3 field %q: %s", forbidden, body)
		}
	}
}

func TestPrometheusEndpointRejectsNonGet(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/metrics", nil)
	metrics.NewPrometheusHandler(ingest.NewStats(), nil, enforcement.NewStats()).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}
}
