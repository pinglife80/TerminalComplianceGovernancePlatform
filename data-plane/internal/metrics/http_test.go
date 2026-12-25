package metrics_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/metrics"
)

// FR-OBS-02/NFR-AVL-01：数据面 HTTP 状态类指标用于接口可用性 SLO（非 5xx 比例），且不含 L3 明细。
func TestHTTPMetricsExposeStatusClassForAvailabilitySlo(t *testing.T) {
	httpMetrics := metrics.NewHTTPMetrics()
	handler := httpMetrics.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/fail", nil))

	recorder := httptest.NewRecorder()
	recorderRequest := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metrics.NewPrometheusHandler(
		ingest.NewStats(), nil, enforcement.NewStats(), httpMetrics).ServeHTTP(recorder, recorderRequest)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	body := recorder.Body.String()
	for _, expected := range []string{
		`tcgp_http_requests_total{status_class="ok"} 1`,
		`tcgp_http_requests_total{status_class="5xx"} 1`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("prometheus output missing %q:\n%s", expected, body)
		}
	}
	if snapshot := httpMetrics.Snapshot(); snapshot.Total != 2 || snapshot.ServerErrors != 1 {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
}
