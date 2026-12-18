package syslog

import (
	"testing"
	"time"
)

func TestParseRFC5424(t *testing.T) {
	input := []byte(`<34>1 2026-12-18T10:00:00.123Z edge-sw1 app 123 ID47 [exampleSDID@32473 iut="3" mac="00-11-22-33-44-55"] user logged in`)
	msg, err := ParseRFC5424(input)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if msg.Facility != 4 || msg.Severity != 2 {
		t.Fatalf("facility/severity = %d/%d, want 4/2", msg.Facility, msg.Severity)
	}
	wantTime := time.Date(2026, 12, 18, 10, 0, 0, 123000000, time.UTC)
	if !msg.Timestamp.Equal(wantTime) {
		t.Fatalf("timestamp = %s, want %s", msg.Timestamp, wantTime)
	}
	if msg.Hostname != "edge-sw1" || msg.AppName != "app" || msg.ProcID != "123" || msg.MsgID != "ID47" {
		t.Fatalf("unexpected header: %+v", msg)
	}
	if msg.StructuredData["exampleSDID@32473"]["mac"] != "00-11-22-33-44-55" {
		t.Fatalf("unexpected structured data: %+v", msg.StructuredData)
	}
	if msg.Message != "user logged in" {
		t.Fatalf("message = %q", msg.Message)
	}
}

func TestParseRFC5424NilValuesAndEscapes(t *testing.T) {
	msg, err := ParseRFC5424([]byte(`<13>1 - host app - - [meta key="a\"b\\c\]d"] hello`))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if !msg.TimestampMissing {
		t.Fatal("timestamp should be missing")
	}
	if msg.Hostname != "host" || msg.AppName != "app" || msg.ProcID != "" || msg.MsgID != "" {
		t.Fatalf("unexpected header: %+v", msg)
	}
	if got := msg.StructuredData["meta"]["key"]; got != `a"b\c]d` {
		t.Fatalf("escaped value = %q", got)
	}
	if msg.Message != "hello" {
		t.Fatalf("message = %q", msg.Message)
	}
}

func TestParseRFC5424Errors(t *testing.T) {
	cases := map[string]string{
		"empty":            "",
		"missing pri":      "1 2026-12-18T10:00:00Z host app - - - msg",
		"unterminated pri": "<34 2026-12-18T10:00:00Z host app - - - msg",
		"pri out of range": "<999>1 2026-12-18T10:00:00Z host app - - - msg",
		"bad version":      "<34>2 2026-12-18T10:00:00Z host app - - - msg",
		"bad timestamp":    "<34>1 not-a-time host app - - - msg",
		"bad structured":   "<34>1 2026-12-18T10:00:00Z host app - - not-sd msg",
		"unterminated sd":  `<34>1 2026-12-18T10:00:00Z host app - - [meta key="value" msg`,
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseRFC5424([]byte(input)); err == nil {
				t.Fatalf("expected error for %q", input)
			}
		})
	}
}
