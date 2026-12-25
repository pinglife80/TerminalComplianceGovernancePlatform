package normalize

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizeBeatsEvent_STD_ING_05(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 0, 30, 0, time.UTC)
	normalizer := New()
	normalizer.Now = func() time.Time { return received }
	raw := ingest.RawEvent{
		EventID:    "evt-beats-1",
		SourceID:   "beats-main",
		SourceType: ingest.SourceTypeBeats,
		Protocol:   "beats-tcp",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2026-12-25T10:00:00Z","@timestamp":"2026-12-25T10:00:00Z",` +
			`"source":"edge-01","hostname":"edge-01","ip":"192.0.2.10","mac":"00:00:5e:00:53:01",` +
			`"account":"alice","message":"login succeeded","beats.frame":"D"}`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize beats event: %v", err)
	}
	if event.SourceType != ingest.SourceTypeBeats ||
		!event.Time.Equal(time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)) {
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
	if event.Fields["message"] != "login succeeded" || event.Fields["beats.frame"] != "D" {
		t.Fatalf("unexpected fields: %+v", event.Fields)
	}
}
