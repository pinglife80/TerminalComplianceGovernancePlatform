package normalize

import (
	"fmt"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizeFlow_STD_ING_01(t *testing.T) {
	received := time.Date(2025, 12, 25, 10, 0, 0, 500000000, time.UTC)
	normalizer := New()
	raw := ingest.RawEvent{
		EventID:    "evt-flow-1",
		SourceID:   "flow-1",
		SourceType: ingest.SourceTypeFlow,
		Protocol:   "netflow-v5",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2025-12-25T10:00:00.5Z","source":"192.0.2.200",` +
			`"ip":"192.0.2.10","mac":"00:00:5e:00:53:02","flow.version":"v5",` +
			`"flow.exporter_ip":"192.0.2.200","flow.src_ip":"192.0.2.10",` +
			`"flow.dst_ip":"198.51.100.8","flow.protocol":6,"flow.protocol_name":"TCP",` +
			`"flow.packets":5,"flow.octets":500,"flow.duration_ms":1000}`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize flow: %v", err)
	}
	if !event.Time.Equal(received) || event.Source != "192.0.2.200" {
		t.Fatalf("unexpected flow time/source: time=%s source=%q", event.Time, event.Source)
	}
	if event.Quality.Completeness != 1 || event.Quality.SourceTrust != 0.7 {
		t.Fatalf("unexpected flow quality: %+v", event.Quality)
	}
	keys := map[string]string{}
	for _, key := range event.DeviceKeys {
		keys[key.Type] = key.Value
	}
	if keys["mac"] != "00:00:5e:00:53:02" {
		t.Fatalf("unexpected flow device keys: %+v", event.DeviceKeys)
	}
	if event.Fields["flow.src_ip"] != "192.0.2.10" || event.Fields["flow.dst_ip"] != "198.51.100.8" ||
		event.Fields["flow.protocol_name"] != "TCP" || fmt.Sprint(event.Fields["flow.duration_ms"]) != "1000" {
		t.Fatalf("unexpected flow fields: %+v", event.Fields)
	}
	if _, exists := event.Fields["mac"]; exists {
		t.Fatalf("identity field must stay out of rule fields: %+v", event.Fields)
	}
}
