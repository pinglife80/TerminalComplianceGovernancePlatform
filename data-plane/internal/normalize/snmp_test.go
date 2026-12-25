package normalize

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizeSNMP_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 5, 0, 0, 0, time.UTC)
	normalizer := New()
	raw := ingest.RawEvent{
		EventID:    "evt-snmp-1",
		SourceID:   "snmp-1",
		SourceType: ingest.SourceTypeSNMP,
		Protocol:   "snmp-udp",
		ReceivedAt: received,
		Payload: []byte(`{"time":"2026-12-25T05:00:00Z","source":"Switch-1","sysname":"Switch-1",` +
			`"snmp.version":"v2c","snmp.pdu_type":"TRAP_V2","snmp.trap_oid":"1.3.6.1.4.1.9999.1.0",` +
			`"snmp.sys_descr":"Linux switch","snmp.sys_uptime":100,` +
			`"snmp.varbinds":{"1.3.6.1.2.1.2.2.1.4.1":"Gi0/1"}}`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize SNMP: %v", err)
	}
	if !event.Time.Equal(received) || event.Source != "switch-1" {
		t.Fatalf("unexpected SNMP time/source: time=%s source=%q", event.Time, event.Source)
	}
	if event.Quality.Completeness != 1 || event.Quality.SourceTrust != 0.85 {
		t.Fatalf("unexpected SNMP quality: %+v", event.Quality)
	}
	keys := map[string]string{}
	for _, key := range event.DeviceKeys {
		keys[key.Type] = key.Value
	}
	if keys["sysname"] != "switch-1" {
		t.Fatalf("unexpected SNMP device keys: %+v", event.DeviceKeys)
	}
	if event.Fields["snmp.trap_oid"] != "1.3.6.1.4.1.9999.1.0" ||
		event.Fields["snmp.sys_descr"] != "Linux switch" {
		t.Fatalf("unexpected SNMP fields: %+v", event.Fields)
	}
	varbinds, ok := event.Fields["snmp.varbinds"].(map[string]any)
	if !ok || varbinds["1.3.6.1.2.1.2.2.1.4.1"] != "Gi0/1" {
		t.Fatalf("unexpected SNMP varbinds: %T %+v", event.Fields["snmp.varbinds"], event.Fields["snmp.varbinds"])
	}
	if _, exists := event.Fields["sysname"]; exists {
		t.Fatalf("identity field must stay out of rule fields: %+v", event.Fields)
	}
}
