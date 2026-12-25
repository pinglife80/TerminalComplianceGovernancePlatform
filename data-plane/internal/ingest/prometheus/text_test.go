package prometheus

import (
	"strings"
	"testing"
	"time"
)

func TestParseText_Valid_STD_ING_03(t *testing.T) {
	body := `# HELP http_requests_total Total requests
# TYPE http_requests_total counter
http_requests_total{job="api",method="GET",path="/a\"b\\c\nd"} 42 1766656800000
http_requests_total{method="POST"} 1.5
up NaN
saturation +Inf
negative -Inf
`
	samples, err := ParseText([]byte(body))
	if err != nil {
		t.Fatalf("parse text: %v", err)
	}
	if len(samples) != 5 {
		t.Fatalf("samples=%d, want 5", len(samples))
	}
	first := samples[0]
	if first.Metric != "http_requests_total" || first.Value != 42 {
		t.Fatalf("unexpected first sample: %+v", first)
	}
	if first.Labels["job"] != "api" || first.Labels["method"] != "GET" ||
		first.Labels["path"] != "/a\"b\\c\nd" {
		t.Fatalf("unexpected label decoding: %+v", first.Labels)
	}
	if !first.HasTimestamp || !first.Timestamp.Equal(time.Date(2025, 12, 25, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected timestamp: %+v", first)
	}
	if samples[1].HasTimestamp || samples[1].Value != 1.5 || samples[1].ValueText != "1.5" {
		t.Fatalf("unexpected second sample: %+v", samples[1])
	}
	if samples[2].ValueText != "NaN" || samples[2].Value != 0 ||
		samples[3].ValueText != "+Inf" || samples[4].ValueText != "-Inf" {
		t.Fatalf("unexpected special values: %+v", samples[2:])
	}
	if samples[0].Labels == nil {
		t.Fatal("labels map must be non-nil")
	}
}

func TestParseText_EmptyAndCommentsOnly(t *testing.T) {
	samples, err := ParseText([]byte("\n# comment\n\n"))
	if err != nil {
		t.Fatalf("parse empty text: %v", err)
	}
	if len(samples) != 0 {
		t.Fatalf("samples=%d, want 0", len(samples))
	}
}

func TestParseText_Invalid_STD_ING_03(t *testing.T) {
	cases := map[string]string{
		"invalid metric name":   "1metric 1\n",
		"missing value":         "metric\n",
		"bad value":             "metric abc\n",
		"extra fields":          "metric 1 2 3\n",
		"invalid timestamp":     "metric 1 later\n",
		"unterminated labels":   `metric{a="b" 1` + "\n",
		"unterminated value":    `metric{a="b 1` + "\n",
		"duplicate label":       `metric{a="1",a="2"} 1` + "\n",
		"invalid label name":    `metric{1a="b"} 1` + "\n",
		"missing equals":        `metric{a "b"} 1` + "\n",
		"unquoted label value":  `metric{a=b} 1` + "\n",
		"unsupported escape":    `metric{a="\x"} 1` + "\n",
		"truncated escape":      `metric{a="abc\` + "\n",
		"invalid char in label": `metric{a="b"c} 1` + "\n",
	}
	for name, body := range cases {
		if samples, err := ParseText([]byte(body)); err == nil {
			t.Fatalf("%s: expected error, got %+v", name, samples)
		} else if strings.Contains(err.Error(), "prometheus:") == false || !strings.Contains(err.Error(), "line 1") {
			t.Fatalf("%s: error must include prefix and line number, got %v", name, err)
		}
	}
}

func TestParseText_LineTooLong(t *testing.T) {
	body := "metric " + strings.Repeat("1", maxTextLineLength+1)
	if _, err := ParseText([]byte(body)); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("overlong line must be rejected, err=%v", err)
	}
}

func TestParseText_LineNumberAndCRLF(t *testing.T) {
	body := "# comment\r\nvalid 1\r\nbad metric\r\n"
	_, err := ParseText([]byte(body))
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("expected error on line 3, got %v", err)
	}
}
