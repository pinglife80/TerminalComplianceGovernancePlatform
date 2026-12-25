package normalize

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

// FR-NRM-01/§5.2：DEGRADE 策略生成受控质量分的降级事件，不回显原始报文。
func TestNormalizeDegradedInvalidJSONDoesNotLeakPayload(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	normalizer := New()
	normalizer.Now = func() time.Time { return now }
	raw := ingest.RawEvent{
		EventID: "evt-degrade-1", SourceID: "source-degrade", SourceType: ingest.SourceTypeHTTPPull,
		Protocol: "http", ReceivedAt: now,
		Payload: []byte(`{"broken": "contains-sensitive-payload"`),
	}
	event, err := normalizer.NormalizeDegraded(raw, errors.New("normalize: invalid json: unexpected EOF"))
	if err != nil {
		t.Fatalf("normalize degraded: %v", err)
	}
	if event.EventID != raw.EventID || event.Source != "source-degrade" ||
		!event.Time.Equal(now) || !event.IngestTime.Equal(now) {
		t.Fatalf("event identity/time=%+v", event)
	}
	if event.Quality.Completeness != 0 || event.Quality.Score > 0.5 {
		t.Fatalf("degraded quality=%+v, want completeness 0 and score<=0.5", event.Quality)
	}
	if event.Fields["ingest.degraded"] != true || event.Fields["ingest.error"] != "invalid_json" {
		t.Fatalf("degraded markers=%+v", event.Fields)
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("encode event: %v", err)
	}
	if string(encoded) == "" || containsText(string(encoded), "contains-sensitive-payload") {
		t.Fatalf("degraded event must not echo raw payload: %s", encoded)
	}
}

func TestNormalizeDegradedRecoversFieldsAndKeysForMissingTime(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	registry := NewRegistry()
	normalizer := New()
	normalizer.Now = func() time.Time { return now }
	normalizer.Mappings = registry
	if err := registry.ApplyMapping(Mapping{
		SourceType: "HTTP_PULL", Version: 1,
		FieldMap: map[string]string{"sev": "severity"},
		EnumMap:  map[string]map[string]string{"device.type": {"laptop": "WORKSTATION"}},
	}); err != nil {
		t.Fatalf("apply mapping: %v", err)
	}
	raw := ingest.RawEvent{
		EventID: "evt-degrade-2", SourceID: "source-fallback", SourceType: ingest.SourceTypeHTTPPull,
		Protocol: "http", ReceivedAt: now,
		Payload: []byte(`{"source":"edge-2","mac":"00:00:5E:00:53:52",
			"sev":"high","device.type":"laptop","custom":1}`),
	}
	event, err := normalizer.NormalizeDegraded(raw, errors.New("normalize: missing event time"))
	if err != nil {
		t.Fatalf("normalize degraded: %v", err)
	}
	if event.Source != "edge-2" || !event.Time.Equal(now) {
		t.Fatalf("source/time=%q/%s", event.Source, event.Time)
	}
	if len(event.DeviceKeys) == 0 || event.DeviceKeys[0].Type != "mac" {
		t.Fatalf("device keys=%+v", event.DeviceKeys)
	}
	if event.Fields["severity"] != "high" || event.Fields["device.type"] != "WORKSTATION" ||
		event.Fields["custom"] != json.Number("1") {
		t.Fatalf("degraded fields=%+v", event.Fields)
	}
	if event.Fields["ingest.error"] != "missing_event_time" {
		t.Fatalf("degrade error=%v", event.Fields["ingest.error"])
	}
	if _, err := normalizer.NormalizeDegraded(
		ingest.RawEvent{SourceID: "x", SourceType: ingest.SourceTypeHTTPPull}, errors.New("bad"),
	); err == nil {
		t.Fatal("degraded event without event_id must fail")
	}
}

func containsText(haystack, needle string) bool {
	for index := 0; index+len(needle) <= len(haystack); index++ {
		if haystack[index:index+len(needle)] == needle {
			return true
		}
	}
	return false
}
