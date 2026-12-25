package normalize

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizeDHCP_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 1, 2, 3, 0, time.UTC)
	normalizer := New()
	raw := ingest.RawEvent{
		EventID:    "evt-dhcp-1",
		SourceID:   "dhcp-1",
		SourceType: ingest.SourceTypeDHCP,
		Protocol:   "dhcp-udp",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2026-12-25T01:02:03Z","mac":"00:00:5e:00:53:01",` +
			`"ip":"192.0.2.60","hostname":"PC-01","dhcp.message_type":"ACK","dhcp.option55":"1,3,6,15"}`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize DHCP: %v", err)
	}
	if !event.Time.Equal(received) || event.Source != "pc-01" {
		t.Fatalf("unexpected time/source: time=%s source=%q", event.Time, event.Source)
	}
	if event.Quality.Completeness != 1 || event.Quality.SourceTrust != 0.9 {
		t.Fatalf("unexpected DHCP quality: %+v", event.Quality)
	}
	keyTypes := map[string]string{}
	for _, key := range event.DeviceKeys {
		keyTypes[key.Type] = key.Value
	}
	if keyTypes["mac"] != "00:00:5e:00:53:01" || keyTypes["ip_hostname"] != "192.0.2.60|pc-01" {
		t.Fatalf("unexpected DHCP device keys: %+v", event.DeviceKeys)
	}
	if event.Fields["dhcp.message_type"] != "ACK" || event.Fields["dhcp.option55"] != "1,3,6,15" {
		t.Fatalf("unexpected DHCP fields: %+v", event.Fields)
	}
	if _, exists := event.Fields["mac"]; exists {
		t.Fatalf("identity field must stay out of rule fields: %+v", event.Fields)
	}
}
