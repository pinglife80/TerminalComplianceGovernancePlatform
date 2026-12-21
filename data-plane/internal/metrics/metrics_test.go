package metrics_test

import (
	"encoding/json"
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

func TestMetricsEndpointExposesCoreSignalsWithoutL3(t *testing.T) {
	ingestStats := ingest.NewStats()
	ingestStats.MarkReceived()
	ingestStats.MarkReceived()
	ingestStats.MarkEmitted()
	ingestStats.MarkDeadLettered()

	detectionStats := detection.NewStats(100 * time.Millisecond)
	detectionStats.MarkEvaluated()
	detectionStats.MarkProduced()
	detectionStats.Observe(2 * time.Millisecond)

	enforcementStats := enforcement.NewStats()
	enforcementStats.MarkSucceeded()
	enforcementStats.MarkRolledBack()
	enforcementStats.MarkReconciliationDiff(2)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil)
	metrics.NewHandler(ingestStats, detectionStats, enforcementStats).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	var payload struct {
		Throughput struct {
			Received     uint64 `json:"received"`
			Emitted      uint64 `json:"emitted"`
			DeadLettered uint64 `json:"dead_lettered"`
		} `json:"throughput"`
		DetectionLatency struct {
			P95Ms        float64 `json:"p95_ms"`
			WithinBudget bool    `json:"within_budget"`
		} `json:"detection_latency"`
		Enforcement enforcement.StatsSnapshot `json:"enforcement"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.Throughput.Received != 2 || payload.Throughput.Emitted != 1 || payload.Throughput.DeadLettered != 1 {
		t.Fatalf("unexpected throughput: %+v", payload.Throughput)
	}
	if payload.DetectionLatency.P95Ms <= 0 || !payload.DetectionLatency.WithinBudget {
		t.Fatalf("unexpected detection latency: %+v", payload.DetectionLatency)
	}
	if payload.Enforcement.SuccessRate != 0.5 || payload.Enforcement.ReconciliationDifferences != 2 {
		t.Fatalf("unexpected enforcement metrics: %+v", payload.Enforcement)
	}

	body := recorder.Body.String()
	for _, forbidden := range []string{"mac", "hostname", "account", "192.0.2.3", "00:00:5e"} {
		if strings.Contains(strings.ToLower(body), forbidden) {
			t.Fatalf("metrics response leaks L3 field %q: %s", forbidden, body)
		}
	}
}

func TestMetricsEndpointRejectsNonGet(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", nil)
	metrics.NewHandler(ingest.NewStats(), nil, enforcement.NewStats()).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}
}
