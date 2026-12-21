package normalize

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestNormalizeSyslog(t *testing.T) {
	received := time.Date(2026, 12, 18, 10, 0, 30, 0, time.UTC)
	normalizer := New()
	normalizer.Now = func() time.Time { return received }
	raw := ingest.RawEvent{
		EventID:    "evt-1",
		SourceID:   "syslog-1",
		SourceType: ingest.SourceTypeSyslog,
		Protocol:   "rfc5424-udp",
		ReceivedAt: received,
		Payload:    []byte(`<34>1 2026-12-18T10:00:00Z edge-sw1 app - - [meta@1 mac="00-00-5E-00-53-01" ip="192.0.2.8" device.authorized="false" event.bytes="42" event_id="metadata"] login ok`),
	}

	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize failed: %v", err)
	}
	if !event.Time.Equal(time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("time = %s", event.Time)
	}
	if event.Source != "edge-sw1/app" {
		t.Fatalf("source = %q", event.Source)
	}
	if len(event.DeviceKeys) != 2 {
		t.Fatalf("device keys = %+v", event.DeviceKeys)
	}
	if event.DeviceKeys[0].Type != "mac" || event.DeviceKeys[0].Value != "00:00:5e:00:53:01" || event.DeviceKeys[0].Priority != 1 {
		t.Fatalf("unexpected mac key: %+v", event.DeviceKeys[0])
	}
	if event.DeviceKeys[1].Type != "ip_hostname" || event.DeviceKeys[1].Value != "192.0.2.8|edge-sw1" {
		t.Fatalf("unexpected ip_hostname key: %+v", event.DeviceKeys[1])
	}
	if event.Quality.Completeness != 1 || event.Quality.SourceTrust != 0.9 {
		t.Fatalf("unexpected quality: %+v", event.Quality)
	}
	if event.Quality.Score <= 0 || event.Quality.Score > 1 {
		t.Fatalf("score out of range: %+v", event.Quality)
	}
	if event.Fields["message"] != "login ok" {
		t.Fatalf("fields = %+v", event.Fields)
	}
	if event.Fields["device.authorized"] != false || event.Fields["event.bytes"] != float64(42) {
		t.Fatalf("typed structured fields = %+v", event.Fields)
	}
	if _, exists := event.Fields["event_id"]; exists {
		t.Fatalf("event_id metadata leaked into rule fields: %+v", event.Fields)
	}
}

func TestNormalizeJSON(t *testing.T) {
	received := time.Date(2026, 12, 18, 10, 1, 0, 0, time.UTC)
	normalizer := New()
	raw := ingest.RawEvent{
		EventID:    "evt-2",
		SourceID:   "pull-1",
		SourceType: ingest.SourceTypeHTTPPull,
		Protocol:   "http",
		ReceivedAt: received,
		Payload:    []byte(`{"time":"2026-12-18T10:00:00Z","source":"dhcp-01","mac":"0000.5e00.5301","ip":"192.0.2.9","hostname":"PC-01","fields":{"vlan":20}}`),
	}

	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize failed: %v", err)
	}
	if event.Source != "dhcp-01" {
		t.Fatalf("source = %q", event.Source)
	}
	if len(event.DeviceKeys) != 2 || event.DeviceKeys[0].Value != "00:00:5e:00:53:01" {
		t.Fatalf("device keys = %+v", event.DeviceKeys)
	}
	if event.DeviceKeys[1].Value != "192.0.2.9|pc-01" {
		t.Fatalf("ip_hostname key = %+v", event.DeviceKeys[1])
	}
	if event.Fields["vlan"] == nil {
		t.Fatalf("nested fields not merged: %+v", event.Fields)
	}
	if event.Quality.SourceTrust != 0.8 {
		t.Fatalf("source trust = %v", event.Quality.SourceTrust)
	}
}

func TestNormalizeMarksRandomizedMACAsUnstable(t *testing.T) {
	normalizer := New()
	randomizedMAC := "02" + "00:00:5e:00:53:01"[2:]
	raw := ingest.RawEvent{
		EventID:    "evt-3",
		SourceID:   "syslog-1",
		SourceType: ingest.SourceTypeSyslog,
		ReceivedAt: time.Now().UTC(),
		Payload:    []byte(`<13>1 2026-12-18T10:00:00Z host app - - [meta@1 mac="` + randomizedMAC + `"] msg`),
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize failed: %v", err)
	}
	var randomized *ingest.DeviceKey
	for index := range event.DeviceKeys {
		if event.DeviceKeys[index].Type == "mac_randomized" {
			randomized = &event.DeviceKeys[index]
		}
	}
	if randomized == nil || randomized.Priority != 0 {
		t.Fatalf("unexpected keys: %+v", event.DeviceKeys)
	}
	if event.Quality.Completeness != 0.6 {
		t.Fatalf("completeness = %v, want 0.6", event.Quality.Completeness)
	}
}

func TestNormalizeDirtyData(t *testing.T) {
	cases := map[string]string{
		"invalid json":      `not-json`,
		"missing time":      `{"source":"dhcp-01","mac":"00:00:5e:00:53:01"}`,
		"invalid timestamp": `{"time":"yesterday","source":"dhcp-01"}`,
		"bad syslog":        `<34>1 not-a-time host app - - - msg`,
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			sourceType := ingest.SourceTypeHTTPPull
			if name == "bad syslog" {
				sourceType = ingest.SourceTypeSyslog
			}
			_, err := New().Normalize(ingest.RawEvent{
				EventID:    "evt-dirty",
				SourceID:   "source-1",
				SourceType: sourceType,
				ReceivedAt: time.Now().UTC(),
				Payload:    []byte(payload),
			})
			if err == nil {
				t.Fatal("expected normalization error")
			}
		})
	}
}

func TestQualityScoreFormula(t *testing.T) {
	normalizer := New()
	received := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	quality := normalizer.quality(1, received, received.Add(-10*time.Minute), ingest.SourceTypeSyslog)
	wantTimeliness := 1 - (10*time.Minute).Seconds()/time.Hour.Seconds()
	wantScore := 0.5*1 + 0.3*wantTimeliness + 0.2*0.9
	if diff := quality.Timeliness - round3(wantTimeliness); diff > 0.001 || diff < -0.001 {
		t.Fatalf("timeliness = %v, want %v", quality.Timeliness, wantTimeliness)
	}
	if diff := quality.Score - round3(wantScore); diff > 0.001 || diff < -0.001 {
		t.Fatalf("score = %v, want %v", quality.Score, wantScore)
	}
}
