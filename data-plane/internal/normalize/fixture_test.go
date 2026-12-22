package normalize

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

const pilotFixtureDir = "testdata/pilot"

func loadPilotFixture(t *testing.T, name string) []byte {
	t.Helper()
	payload, err := os.ReadFile(filepath.Join(pilotFixtureDir, name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return payload
}

func fixtureRaw(sourceType, protocol, eventID, sourceID, name string, payload []byte) ingest.RawEvent {
	return ingest.RawEvent{
		EventID:    eventID,
		SourceID:   sourceID,
		SourceType: sourceType,
		Protocol:   protocol,
		ReceivedAt: time.Date(2026, 12, 18, 10, 0, 30, 0, time.UTC),
		Payload:    payload,
	}
}

// STD-QA-001 §8/§12：脱敏合成样例覆盖 Syslog 与 HTTP Pull 成功标准化路径。
func TestPilotFixturesNormalizeSuccessfully(t *testing.T) {
	t.Run("syslog rfc5424", func(t *testing.T) {
		event, err := New().Normalize(fixtureRaw(
			ingest.SourceTypeSyslog,
			"rfc5424-udp",
			"evt-syslog-001",
			"syslog-pilot",
			"syslog_success.log",
			loadPilotFixture(t, "syslog_success.log"),
		))
		if err != nil {
			t.Fatalf("normalize syslog fixture: %v", err)
		}
		if !event.Time.Equal(time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)) {
			t.Fatalf("time = %s", event.Time)
		}
		if event.Source != "host-001/tcgp-agent" {
			t.Fatalf("source = %q", event.Source)
		}
		if len(event.DeviceKeys) != 2 {
			t.Fatalf("device keys = %+v", event.DeviceKeys)
		}
		if event.DeviceKeys[0].Type != "mac" || event.DeviceKeys[0].Value != "00:00:5e:00:53:01" {
			t.Fatalf("mac key = %+v", event.DeviceKeys[0])
		}
		if event.DeviceKeys[1].Type != "ip_hostname" || event.DeviceKeys[1].Value != "192.0.2.8|host-001" {
			t.Fatalf("ip_hostname key = %+v", event.DeviceKeys[1])
		}
		if event.Fields["message"] != "login accepted" {
			t.Fatalf("message = %+v", event.Fields["message"])
		}
		if event.Fields["device.authorized"] != false || event.Fields["event.bytes"] != float64(42) {
			t.Fatalf("typed fields = %+v", event.Fields)
		}
		if event.Fields["device.type"] != "workstation" {
			t.Fatalf("device.type = %+v", event.Fields["device.type"])
		}
		if _, exists := event.Fields["event_id"]; exists {
			t.Fatalf("event_id metadata leaked into rule fields: %+v", event.Fields)
		}
	})

	t.Run("http pull json", func(t *testing.T) {
		event, err := New().Normalize(fixtureRaw(
			ingest.SourceTypeHTTPPull,
			"http",
			"evt-pull-001",
			"pull-pilot",
			"httppull_success.json",
			loadPilotFixture(t, "httppull_success.json"),
		))
		if err != nil {
			t.Fatalf("normalize http pull fixture: %v", err)
		}
		if !event.Time.Equal(time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)) {
			t.Fatalf("time = %s", event.Time)
		}
		if event.Source != "host-002" {
			t.Fatalf("source = %q", event.Source)
		}
		if len(event.DeviceKeys) != 4 {
			t.Fatalf("device keys = %+v", event.DeviceKeys)
		}
		want := []struct {
			keyType  string
			value    string
			priority int
		}{
			{"mac", "00:00:5e:00:53:02", 1},
			{"cert_fingerprint", strings.Repeat("abcdef0123456789", 4), 2},
			{"account", "user-001", 3},
			{"ip_hostname", "192.0.2.9|host-002", 4},
		}
		for index, expected := range want {
			actual := event.DeviceKeys[index]
			if actual.Type != expected.keyType || actual.Value != expected.value || actual.Priority != expected.priority {
				t.Fatalf("device key[%d] = %+v, want %+v", index, actual, expected)
			}
		}
		for _, reserved := range []string{"event_id", "time", "source", "mac", "ip", "hostname", "cert_fingerprint", "account", "fields"} {
			if _, exists := event.Fields[reserved]; exists {
				t.Fatalf("reserved identity/time field %q leaked into rule fields: %+v", reserved, event.Fields)
			}
		}
		if event.Fields["device.authorized"] != false {
			t.Fatalf("device.authorized = %+v", event.Fields["device.authorized"])
		}
		if stringify(event.Fields["event.bytes"]) != "2048" {
			t.Fatalf("event.bytes = %+v", event.Fields["event.bytes"])
		}
		if stringify(event.Fields["vlan"]) != "20" || event.Fields["custom_note"] != "synthetic" {
			t.Fatalf("nested fields = %+v", event.Fields)
		}
	})
}

// STD-QA-001 §12：解析失败样例必须返回错误，且错误信息不携带 MAC/IP 等 L3 值。
func TestPilotFixturesRejectMalformedSamplesWithoutLeakingL3(t *testing.T) {
	cases := []struct {
		name       string
		sourceType string
		protocol   string
		file       string
		wantError  string
	}{
		{"syslog invalid timestamp", ingest.SourceTypeSyslog, "rfc5424-udp", "syslog_invalid.log", "invalid timestamp"},
		{"http pull missing time", ingest.SourceTypeHTTPPull, "http", "httppull_invalid_missing_time.json", "missing event time"},
		{"http pull invalid json", ingest.SourceTypeHTTPPull, "http", "httppull_invalid_json.txt", "invalid json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := New().Normalize(fixtureRaw(
				tc.sourceType,
				tc.protocol,
				"evt-bad",
				"pilot-source",
				tc.file,
				loadPilotFixture(t, tc.file),
			))
			if err == nil {
				t.Fatal("expected normalization error")
			}
			if !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantError)
			}
			for _, forbidden := range []string{"00:00:5e", "192.0.2.", "user-001"} {
				if strings.Contains(err.Error(), forbidden) {
					t.Fatalf("error leaked L3 value %q: %v", forbidden, err)
				}
			}
		})
	}
}

// STD-DATA-001 §10 / STD-QA-001 §8：夹具仅允许文档保留地址与合成 MAC，防止真实数据入库。
func TestPilotFixturesUseSyntheticOnly(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(pilotFixtureDir, "*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("fixtures missing: files=%v err=%v", files, err)
	}
	ipPattern := regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	macPattern := regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b`)
	for _, path := range files {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, ip := range ipPattern.FindAllString(string(content), -1) {
			if !strings.HasPrefix(ip, "192.0.2.") {
				t.Fatalf("fixture %s uses non-documentation IPv4 %s", path, ip)
			}
		}
		for _, mac := range macPattern.FindAllString(string(content), -1) {
			normalized := strings.ToLower(strings.ReplaceAll(mac, "-", ":"))
			if !strings.HasPrefix(normalized, "00:00:5e") && !strings.HasPrefix(normalized, "02:00:00") {
				t.Fatalf("fixture %s uses non-synthetic MAC %s", path, mac)
			}
		}
	}
}
