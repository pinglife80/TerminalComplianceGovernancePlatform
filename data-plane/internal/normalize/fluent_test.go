package normalize

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizeFluentEvent_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 0, 30, 0, time.UTC)
	normalizer := New()
	normalizer.Now = func() time.Time { return received }
	raw := ingest.RawEvent{
		EventID:    "evt-fluent-1",
		SourceID:   "fluent-main",
		SourceType: ingest.SourceTypeFluent,
		Protocol:   "fluent-forward",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2025-12-25T10:00:00Z","source":"edge-01","hostname":"edge-01",` +
			`"ip":"192.0.2.10","mac":"00:00:5e:00:53:01","account":"alice","message":"login succeeded",` +
			`"fluent.tag":"app.access","fluent.mode":"message"}`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize fluent event: %v", err)
	}
	if event.SourceType != ingest.SourceTypeFluent ||
		!event.Time.Equal(time.Date(2025, 12, 25, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected event identity: %+v", event)
	}
	if event.Source != "edge-01" || event.Quality.SourceTrust != 0.8 ||
		event.Quality.Completeness != 1 {
		t.Fatalf("unexpected quality: %+v", event.Quality)
	}
	keys := map[string]string{}
	for _, key := range event.DeviceKeys {
		keys[key.Type] = key.Value
	}
	if keys["mac"] != "00:00:5e:00:53:01" || keys["account"] != "alice" ||
		keys["ip_hostname"] != "192.0.2.10|edge-01" {
		t.Fatalf("unexpected device keys: %+v", event.DeviceKeys)
	}
	if event.Fields["message"] != "login succeeded" || event.Fields["fluent.tag"] != "app.access" {
		t.Fatalf("unexpected fields: %+v", event.Fields)
	}
}
