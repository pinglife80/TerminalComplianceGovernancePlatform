package normalize

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizeOTelMetric_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 0, 30, 0, time.UTC)
	normalizer := New()
	normalizer.Now = func() time.Time { return received }
	raw := ingest.RawEvent{
		EventID:    "evt-otel-1",
		SourceID:   "otel-main",
		SourceType: ingest.SourceTypeOTel,
		Protocol:   "otlp-http",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2025-12-25T10:00:00Z","source":"edge-02","hostname":"edge-02",` +
			`"ip":"192.0.2.10","message":"login succeeded","otel.signal":"metrics",` +
			`"otel.metric":"cpu_usage","otel.value":0.42,"otel.attributes":{"http.status":200}}`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize otel event: %v", err)
	}
	if event.SourceType != ingest.SourceTypeOTel ||
		!event.Time.Equal(time.Date(2025, 12, 25, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected event identity: %+v", event)
	}
	if event.Source != "edge-02" || event.Quality.SourceTrust != 0.8 {
		t.Fatalf("unexpected source/trust: %+v", event)
	}
	keys := map[string]string{}
	for _, key := range event.DeviceKeys {
		keys[key.Type] = key.Value
	}
	if keys["ip_hostname"] != "192.0.2.10|edge-02" {
		t.Fatalf("unexpected device keys: %+v", event.DeviceKeys)
	}
	if event.Fields["otel.metric"] != "cpu_usage" || stringify(event.Fields["otel.value"]) != "0.42" ||
		event.Fields["message"] != "login succeeded" {
		t.Fatalf("unexpected fields: %+v", event.Fields)
	}
}
