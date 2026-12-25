package normalize

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizeInfluxPoint_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 0, 30, 0, time.UTC)
	normalizer := New()
	normalizer.Now = func() time.Time { return received }
	raw := ingest.RawEvent{
		EventID:    "evt-influx-1",
		SourceID:   "influx-main",
		SourceType: ingest.SourceTypeInflux,
		Protocol:   "influx-http",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2025-12-25T10:00:00Z","source":"edge-01","hostname":"edge-01",` +
			`"ip":"192.0.2.10","influx.measurement":"cpu","influx.fields":{"usage":42.5},` +
			`"influx.tags":{"host":"edge-01"}}`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize influx event: %v", err)
	}
	if event.SourceType != ingest.SourceTypeInflux ||
		!event.Time.Equal(time.Date(2025, 12, 25, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected event identity: %+v", event)
	}
	if event.Source != "edge-01" || event.Quality.SourceTrust != 0.8 {
		t.Fatalf("unexpected source/trust: %+v", event)
	}
	keys := map[string]string{}
	for _, key := range event.DeviceKeys {
		keys[key.Type] = key.Value
	}
	if keys["ip_hostname"] != "192.0.2.10|edge-01" {
		t.Fatalf("unexpected device keys: %+v", event.DeviceKeys)
	}
	if event.Fields["influx.measurement"] != "cpu" || event.Fields["influx.tags"] == nil {
		t.Fatalf("unexpected fields: %+v", event.Fields)
	}
	fields, ok := event.Fields["influx.fields"].(map[string]any)
	if !ok || stringify(fields["usage"]) != "42.5" {
		t.Fatalf("unexpected influx fields: %+v", event.Fields["influx.fields"])
	}
}
