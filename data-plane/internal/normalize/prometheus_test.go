package normalize

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizePrometheusSample_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 10, 0, 30, 0, time.UTC)
	normalizer := New()
	normalizer.Now = func() time.Time { return received }
	raw := ingest.RawEvent{
		EventID:    "evt-prom-1",
		SourceID:   "prom-write-main",
		SourceType: ingest.SourceTypePrometheus,
		Protocol:   "prometheus-remote-write",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2025-12-25T10:00:00Z","source":"127.0.0.1",` +
			`"prometheus.metric":"http_requests_total","prometheus.labels":{"job":"api","method":"GET"},` +
			`"prometheus.value":42.5,"prometheus.timestamp_ms":1766656800000}`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize prometheus sample: %v", err)
	}
	if event.SourceType != ingest.SourceTypePrometheus ||
		!event.Time.Equal(time.Date(2025, 12, 25, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected event identity: %+v", event)
	}
	if event.Source != "127.0.0.1" || event.SourceID != "prom-write-main" {
		t.Fatalf("unexpected source: %+v", event)
	}
	if event.Quality.SourceTrust != 0.8 || event.Quality.Completeness != 0.6 {
		t.Fatalf("unexpected quality: %+v", event.Quality)
	}
	if event.Fields["prometheus.metric"] != "http_requests_total" ||
		stringify(event.Fields["prometheus.value"]) != "42.5" {
		t.Fatalf("unexpected fields: %+v", event.Fields)
	}
	labels, ok := event.Fields["prometheus.labels"].(map[string]any)
	if !ok || labels["job"] != "api" || labels["method"] != "GET" {
		t.Fatalf("unexpected metric labels: %+v", event.Fields["prometheus.labels"])
	}

	// 非有限值以文本保留，标准化不得失败。
	nanRaw := raw
	nanRaw.EventID = "evt-prom-nan"
	nanRaw.Payload = []byte(`{"time":"2025-12-25T10:00:05Z","source":"127.0.0.1",` +
		`"prometheus.metric":"up","prometheus.labels":{},"prometheus.value":"NaN"}`)
	nanEvent, err := normalizer.Normalize(nanRaw)
	if err != nil {
		t.Fatalf("normalize NaN sample: %v", err)
	}
	if nanEvent.Fields["prometheus.value"] != "NaN" {
		t.Fatalf("unexpected NaN field: %+v", nanEvent.Fields)
	}
}
