package normalize

import (
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestParseCEFLEEF_CEF_STD_ING_03(t *testing.T) {
	payload := []byte(`CEF:0|Vendor|Product|1.0|100|Login|5|src=192.0.2.10 shost=PC-01 suser=alice smac=00-00-5E-00-53-01 rt=1766656800000 msg=hello\ world`)
	if !IsCEFLEEF(payload) {
		t.Fatal("CEF payload must be detected")
	}
	record, err := ParseCEFLEEF(payload)
	if err != nil {
		t.Fatalf("parse CEF: %v", err)
	}
	if record["format"] != "cef" || record["device_vendor"] != "Vendor" ||
		record["device_product"] != "Product" || record["signature_id"] != "100" ||
		record["event_name"] != "Login" || record["severity"] != "5" {
		t.Fatalf("unexpected CEF header: %+v", record)
	}
	if record["ip"] != "192.0.2.10" || record["hostname"] != "PC-01" ||
		record["account"] != "alice" || record["mac"] != "00-00-5E-00-53-01" {
		t.Fatalf("unexpected CEF identity mapping: %+v", record)
	}
	if record["time"] != "2025-12-25T10:00:00Z" {
		t.Fatalf("unexpected CEF time: %v", record["time"])
	}
	if record["msg"] != "hello world" {
		t.Fatalf("escaped extension value not decoded: %v", record["msg"])
	}
	if record["source"] != "PC-01" {
		t.Fatalf("unexpected CEF source fallback: %v", record["source"])
	}
	if record["src"] != "192.0.2.10" || record["shost"] != "PC-01" {
		t.Fatalf("raw extension keys must be preserved: %+v", record)
	}
}

func TestParseCEFLEEF_LEEF_STD_ING_03(t *testing.T) {
	leef1 := []byte(`LEEF:1.0|Vendor|Product|1.0|sig-1|src=192.0.2.11^devHost=LEEF-HOST^usrName=bob^devTime=1766656800000`)
	record, err := ParseCEFLEEF(leef1)
	if err != nil {
		t.Fatalf("parse LEEF 1.0: %v", err)
	}
	if record["format"] != "leef" || record["leef_version"] != "1.0" ||
		record["device_vendor"] != "Vendor" || record["signature_id"] != "sig-1" {
		t.Fatalf("unexpected LEEF header: %+v", record)
	}
	if record["ip"] != "192.0.2.11" || record["hostname"] != "LEEF-HOST" ||
		record["account"] != "bob" || record["time"] != "2025-12-25T10:00:00Z" {
		t.Fatalf("unexpected LEEF identity mapping: %+v", record)
	}
	if record["source"] != "LEEF-HOST" {
		t.Fatalf("unexpected LEEF source: %v", record["source"])
	}

	leef2 := []byte("LEEF:2.0|Vendor|Product|1.0|sig-2|0x09|src=192.0.2.12\tdevHost=HOST-2\tusrName=carol\tdevTime=1766656800")
	record, err = ParseCEFLEEF(leef2)
	if err != nil {
		t.Fatalf("parse LEEF 2.0: %v", err)
	}
	if record["ip"] != "192.0.2.12" || record["hostname"] != "HOST-2" ||
		record["account"] != "carol" || record["time"] != "2025-12-25T10:00:00Z" {
		t.Fatalf("unexpected LEEF 2.0 mapping: %+v", record)
	}

	leef2Caret := []byte(`LEEF:2.0|Vendor|Product|1.0|sig-3|^|src=192.0.2.13^devHost=HOST-3`)
	if record, err = ParseCEFLEEF(leef2Caret); err != nil || record["hostname"] != "HOST-3" {
		t.Fatalf("LEEF 2.0 caret delimiter failed: record=%+v err=%v", record, err)
	}
}

func TestParseCEFLEEF_InvalidPayload(t *testing.T) {
	if IsCEFLEEF([]byte(`{"a":1}`)) {
		t.Fatal("JSON payload must not be detected as CEF/LEEF")
	}
	for _, payload := range []string{
		`CEF:0|Vendor|Product`,
		`LEEF:1.0|Vendor|Product`,
		``,
	} {
		if _, err := ParseCEFLEEF([]byte(payload)); err == nil {
			t.Fatalf("payload %q must fail parsing", payload)
		}
	}
	normalizer := New()
	_, err := normalizer.Normalize(ingest.RawEvent{
		EventID: "evt-bad", SourceID: "webhook-1", SourceType: ingest.SourceTypeHTTPPush,
		Protocol: "webhook", ReceivedAt: time.Now().UTC(),
		Payload: []byte(`CEF:0|Vendor|Product`),
	})
	if err == nil || !strings.Contains(err.Error(), "invalid CEF header") {
		t.Fatalf("malformed CEF must fail normalize, err=%v", err)
	}
}

func TestNormalizeCEFLEEF_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 10, 0, 30, 0, time.UTC)
	normalizer := New()
	normalizer.Now = func() time.Time { return received }

	raw := ingest.RawEvent{
		EventID:    "evt-cef-1",
		SourceID:   "webhook-1",
		SourceType: ingest.SourceTypeHTTPPush,
		Protocol:   "webhook",
		ReceivedAt: received,
		Payload:    []byte(`CEF:0|Vendor|Product|1.0|100|Login|5|rt=1766656800 src=192.0.2.10 shost=PC-01 suser=alice smac=00-00-5E-00-53-01`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize CEF: %v", err)
	}
	if !event.Time.Equal(time.Date(2025, 12, 25, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("normalized time = %s", event.Time)
	}
	if event.Source != "pc-01" {
		t.Fatalf("normalized source = %q", event.Source)
	}
	if event.Quality.Completeness != 1 || event.Quality.SourceTrust != 0.8 {
		t.Fatalf("unexpected quality: %+v", event.Quality)
	}
	keyTypes := map[string]string{}
	for _, key := range event.DeviceKeys {
		keyTypes[key.Type] = key.Value
	}
	if keyTypes["mac"] != "00:00:5e:00:53:01" || keyTypes["account"] != "alice" ||
		keyTypes["ip_hostname"] != "192.0.2.10|pc-01" {
		t.Fatalf("unexpected device keys: %+v", event.DeviceKeys)
	}
	if event.Fields["format"] != "cef" || event.Fields["event_name"] != "Login" ||
		event.Fields["severity"] != "5" || event.Fields["src"] != "192.0.2.10" {
		t.Fatalf("unexpected fields: %+v", event.Fields)
	}

	noTime := ingest.RawEvent{
		EventID:    "evt-leef-notime",
		SourceID:   "webhook-1",
		SourceType: ingest.SourceTypeHTTPPush,
		Protocol:   "webhook",
		ReceivedAt: received,
		Payload:    []byte(`LEEF:1.0|Vendor|Product|1.0|sig-1|src=192.0.2.14^devHost=HOST-4`),
	}
	event, err = normalizer.Normalize(noTime)
	if err != nil {
		t.Fatalf("normalize LEEF without time: %v", err)
	}
	if !event.Time.Equal(received) {
		t.Fatalf("missing time must fall back to receivedAt, got %s", event.Time)
	}
	if event.Quality.Completeness >= 1 {
		t.Fatalf("expected reduced completeness for missing time, got %+v", event.Quality)
	}

	// 普通 JSON 报文保持原有解析路径。
	jsonRaw := ingest.RawEvent{
		EventID:    "evt-json-1",
		SourceID:   "webhook-1",
		SourceType: ingest.SourceTypeHTTPPush,
		Protocol:   "webhook",
		ReceivedAt: received,
		Payload:    []byte(`{"time":"2026-12-25T09:59:00Z","source":"edge-1","mac":"00:00:5E:00:53:72"}`),
	}
	event, err = normalizer.Normalize(jsonRaw)
	if err != nil {
		t.Fatalf("normalize JSON on webhook source: %v", err)
	}
	if event.Source != "edge-1" || event.Fields["format"] != nil {
		t.Fatalf("unexpected JSON normalization: %+v", event)
	}
}
