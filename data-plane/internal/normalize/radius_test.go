package normalize

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizeRADIUS_STD_ING_01(t *testing.T) {
	received := time.Date(2025, 12, 25, 10, 0, 0, 0, time.UTC)
	normalizer := New()
	raw := ingest.RawEvent{
		EventID:    "evt-radius-1",
		SourceID:   "radius-1",
		SourceType: ingest.SourceTypeRADIUS,
		Protocol:   "radius-udp",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2025-12-25T10:00:00Z","source":"NAS-SH-1","account":"alice",` +
			`"mac":"00:00:5e:00:53:01","ip":"192.0.2.60","radius.acct_status_type":"STOP",` +
			`"radius.acct_session_id":"sess-1","radius.acct_session_time":300}`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize RADIUS: %v", err)
	}
	if !event.Time.Equal(received) || event.Source != "nas-sh-1" {
		t.Fatalf("unexpected RADIUS time/source: time=%s source=%q", event.Time, event.Source)
	}
	if event.Quality.Completeness != 1 || event.Quality.SourceTrust != 0.8 {
		t.Fatalf("unexpected RADIUS quality: %+v", event.Quality)
	}
	keys := map[string]string{}
	for _, key := range event.DeviceKeys {
		keys[key.Type] = key.Value
	}
	if keys["mac"] != "00:00:5e:00:53:01" || keys["account"] != "alice" {
		t.Fatalf("unexpected RADIUS device keys: %+v", event.DeviceKeys)
	}
	if event.Fields["radius.acct_status_type"] != "STOP" ||
		event.Fields["radius.acct_session_id"] != "sess-1" {
		t.Fatalf("unexpected RADIUS fields: %+v", event.Fields)
	}
	if _, exists := event.Fields["account"]; exists {
		t.Fatalf("identity fields must stay out of rule fields: %+v", event.Fields)
	}
}
