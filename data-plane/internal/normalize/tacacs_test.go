package normalize

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizeTACACS_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	normalizer := New()
	raw := ingest.RawEvent{
		EventID:    "evt-tacacs-1",
		SourceID:   "tacacs-1",
		SourceType: ingest.SourceTypeTACACS,
		Protocol:   "tacacs",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2026-12-25T09:00:00Z","source":"192.0.2.88","account":"admin",` +
			`"tacacs.type":"ACCOUNTING","tacacs.service":"shell","tacacs.cmd":"show version",` +
			`"tacacs.port":"tty0","tacacs.rem_addr":"192.0.2.77"}`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize TACACS+: %v", err)
	}
	if !event.Time.Equal(received) || event.Source != "192.0.2.88" {
		t.Fatalf("unexpected TACACS+ time/source: time=%s source=%q", event.Time, event.Source)
	}
	if event.Quality.Completeness != 1 || event.Quality.SourceTrust != 0.85 {
		t.Fatalf("unexpected TACACS+ quality: %+v", event.Quality)
	}
	keys := map[string]string{}
	for _, key := range event.DeviceKeys {
		keys[key.Type] = key.Value
	}
	if keys["account"] != "admin" {
		t.Fatalf("unexpected TACACS+ device keys: %+v", event.DeviceKeys)
	}
	if event.Fields["tacacs.cmd"] != "show version" || event.Fields["tacacs.service"] != "shell" {
		t.Fatalf("unexpected TACACS+ fields: %+v", event.Fields)
	}
	if _, exists := event.Fields["account"]; exists {
		t.Fatalf("identity field must stay out of rule fields: %+v", event.Fields)
	}
}
