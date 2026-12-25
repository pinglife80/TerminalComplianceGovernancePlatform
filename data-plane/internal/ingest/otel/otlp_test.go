package otel

import (
	"reflect"
	"testing"
	"time"
)

func TestDecodeLogsAndLogEvents_STD_ING_03(t *testing.T) {
	body := []byte(`{
		"resourceLogs": [{
			"resource": {"attributes": [
				{"key": "service.name", "value": {"stringValue": "payments"}},
				{"key": "host.name", "value": {"stringValue": "edge-01"}},
				{"key": "host.ip", "value": {"stringValue": "192.0.2.10"}},
				{"key": "host.mac", "value": {"stringValue": "00:00:5e:00:53:01"}},
				{"key": "user.name", "value": {"stringValue": "alice"}},
				{"key": "deployment.environment", "value": {"stringValue": "prod"}}
			]},
			"scopeLogs": [{
				"scope": {"name": "app", "version": "1.2.3"},
				"logRecords": [
					{
						"timeUnixNano": "1766656800000000000",
						"observedTimeUnixNano": "1766656801000000000",
						"severityNumber": 9,
						"severityText": "INFO",
						"body": {"stringValue": "login succeeded"},
						"attributes": [
							{"key": "http.method", "value": {"stringValue": "POST"}},
							{"key": "http.status", "value": {"intValue": "200"}},
							{"key": "sampled", "value": {"boolValue": true}},
							{"key": "ratio", "value": {"doubleValue": 0.5}},
							{"key": "tags", "value": {"arrayValue": {"values": [{"stringValue": "a"}, {"intValue": 2}]}}},
							{"key": "nested", "value": {"kvlistValue": {"values": [{"key": "k", "value": {"stringValue": "v"}}]}}}
						],
						"traceId": "0102030405060708090a0b0c0d0e0f10",
						"spanId": "0102030405060708",
						"eventName": "user.login"
					},
					{
						"observedTimeUnixNano": "1766656802000000000",
						"body": {"intValue": 7},
						"attributes": [{"key": "host.name", "value": {"stringValue": "edge-record"}}]
					},
					{
						"body": {"doubleValue": "Infinity"},
						"attributes": [{"key": "bytes", "value": {"bytesValue": "aGVsbG8="}}]
					}
				]
			}]
		}]
	}`)
	request, err := DecodeLogs(body)
	if err != nil {
		t.Fatalf("decode logs: %v", err)
	}
	received := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	events := LogEvents(request, received, "198.51.100.9")
	if len(events) != 3 {
		t.Fatalf("events=%d, want 3", len(events))
	}
	first := events[0]
	if first["time"] != "2025-12-25T10:00:00Z" || first["otel.signal"] != "logs" ||
		first["message"] != "login succeeded" || first["otel.body"] != "login succeeded" {
		t.Fatalf("unexpected first event basics: %+v", first)
	}
	if first["source"] != "edge-01" || first["hostname"] != "edge-01" ||
		first["ip"] != "192.0.2.10" || first["mac"] != "00:00:5e:00:53:01" ||
		first["account"] != "alice" {
		t.Fatalf("unexpected log identity mapping: %+v", first)
	}
	if first["otel.severity_number"] != 9 || first["otel.severity_text"] != "INFO" ||
		first["otel.trace_id"] != "0102030405060708090a0b0c0d0e0f10" ||
		first["otel.span_id"] != "0102030405060708" || first["otel.event_name"] != "user.login" {
		t.Fatalf("unexpected log trace/severity fields: %+v", first)
	}
	resource, ok := first["otel.resource"].(map[string]any)
	if !ok || resource["service.name"] != "payments" || resource["deployment.environment"] != "prod" {
		t.Fatalf("unexpected resource attributes: %+v", first["otel.resource"])
	}
	scope, ok := first["otel.scope"].(map[string]any)
	if !ok || scope["name"] != "app" || scope["version"] != "1.2.3" {
		t.Fatalf("unexpected scope: %+v", first["otel.scope"])
	}
	attributes, ok := first["otel.attributes"].(map[string]any)
	if !ok {
		t.Fatalf("missing attributes: %+v", first["otel.attributes"])
	}
	if attributes["http.method"] != "POST" || attributes["http.status"] != int64(200) ||
		attributes["sampled"] != true || attributes["ratio"] != 0.5 {
		t.Fatalf("unexpected scalar attributes: %+v", attributes)
	}
	if !reflect.DeepEqual(attributes["tags"], []any{"a", int64(2)}) ||
		!reflect.DeepEqual(attributes["nested"], map[string]any{"k": "v"}) {
		t.Fatalf("unexpected nested attributes: %+v", attributes)
	}

	second := events[1]
	if second["time"] != "2025-12-25T10:00:02Z" || second["hostname"] != "edge-record" ||
		second["source"] != "edge-record" || second["message"] != nil || second["otel.body"] != int64(7) {
		t.Fatalf("unexpected second log event: %+v", second)
	}
	third := events[2]
	if third["time"] != received.Format(time.RFC3339Nano) || third["source"] != "edge-01" ||
		third["otel.body"] != "+Inf" || third["message"] != nil {
		t.Fatalf("unexpected third log event: %+v", third)
	}
	thirdAttributes, _ := third["otel.attributes"].(map[string]any)
	if thirdAttributes["bytes"] != "aGVsbG8=" {
		t.Fatalf("unexpected bytes attribute: %+v", thirdAttributes)
	}
}

func TestLogEventsSourceFallback_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 30, 0, 0, time.UTC)
	request := ExportLogsRequest{ResourceLogs: []ResourceLogs{{
		ScopeLogs: []ScopeLogs{{LogRecords: []LogRecord{{Body: &AnyValue{}}}}},
	}}}
	events := LogEvents(request, received, "198.51.100.9")
	if len(events) != 1 {
		t.Fatalf("events=%d, want 1", len(events))
	}
	if events[0]["source"] != "198.51.100.9" ||
		events[0]["time"] != received.Format(time.RFC3339Nano) ||
		events[0]["otel.signal"] != "logs" {
		t.Fatalf("unexpected fallback event: %+v", events[0])
	}
}

func TestDecodeMetricsAndMetricEvents_STD_ING_03(t *testing.T) {
	body := []byte(`{
		"resourceMetrics": [{
			"resource": {"attributes": [
				{"key": "service.name", "value": {"stringValue": "payments"}},
				{"key": "host.name", "value": {"stringValue": "edge-02"}}
			]},
			"scopeMetrics": [{
				"scope": {"name": "meter", "version": "1.0"},
				"metrics": [
					{
						"name": "http.server.duration", "unit": "ms", "description": "latency",
						"gauge": {"dataPoints": [{
							"attributes": [{"key": "http.method", "value": {"stringValue": "GET"}}],
							"startTimeUnixNano": "1766656790000000000",
							"timeUnixNano": "1766656800000000000",
							"asDouble": 12.5
						}]}
					},
					{
						"name": "requests", "unit": "1",
						"sum": {"aggregationTemporality": 2, "isMonotonic": true, "dataPoints": [{
							"timeUnixNano": "1766656800000000000", "asInt": "7"
						}]}
					},
					{
						"name": "latency.histogram", "unit": "ms",
						"histogram": {"aggregationTemporality": 1, "dataPoints": [{
							"timeUnixNano": "1766656800000000000", "count": "3",
							"sum": 30.0, "min": 5.0, "max": 15.0,
							"bucketCounts": ["1", "2"], "explicitBounds": [10.0]
						}]}
					},
					{
						"name": "latency.summary",
						"summary": {"dataPoints": [{
							"timeUnixNano": "1766656800000000000", "count": "2", "sum": 20.0,
							"quantileValues": [{"quantile": 0.5, "value": 10.0}, {"quantile": 0.9, "value": "NaN"}]
						}]}
					},
					{
						"name": "exp.histogram",
						"exponentialHistogram": {"aggregationTemporality": 2, "dataPoints": [{
							"timeUnixNano": "1766656800000000000", "count": "4", "sum": 12.0,
							"scale": 1, "zeroCount": "0",
							"positive": {"offset": 0, "bucketCounts": ["2", "2"]},
							"min": 1.0, "max": 5.0
						}]}
					},
					{"name": "no.data"},
					{
						"name": "gauge.nan",
						"gauge": {"dataPoints": [{
							"timeUnixNano": "1766656800000000000", "asDouble": "NaN"
						}]}
					}
				]
			}]
		}]
	}`)
	request, err := DecodeMetrics(body)
	if err != nil {
		t.Fatalf("decode metrics: %v", err)
	}
	received := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	events := MetricEvents(request, received, "198.51.100.10")
	if len(events) != 6 {
		t.Fatalf("events=%d, want 6", len(events))
	}
	gauge := events[0]
	if gauge["otel.signal"] != "metrics" || gauge["otel.metric"] != "http.server.duration" ||
		gauge["otel.kind"] != "gauge" || gauge["otel.value"] != 12.5 ||
		gauge["otel.unit"] != "ms" || gauge["otel.description"] != "latency" ||
		gauge["otel.service"] != "payments" || gauge["time"] != "2025-12-25T10:00:00Z" ||
		gauge["otel.start_time"] != "2025-12-25T09:59:50Z" ||
		gauge["source"] != "edge-02" || gauge["hostname"] != "edge-02" {
		t.Fatalf("unexpected gauge event: %+v", gauge)
	}
	gaugeAttributes, _ := gauge["otel.attributes"].(map[string]any)
	if gaugeAttributes["http.method"] != "GET" {
		t.Fatalf("unexpected gauge attributes: %+v", gaugeAttributes)
	}

	sum := events[1]
	if sum["otel.kind"] != "sum" || sum["otel.value"] != int64(7) ||
		sum["otel.monotonic"] != true || sum["otel.temporality"] != "cumulative" {
		t.Fatalf("unexpected sum event: %+v", sum)
	}

	histogram := events[2]
	if histogram["otel.kind"] != "histogram" || histogram["otel.count"] != uint64(3) ||
		histogram["otel.sum"] != 30.0 || histogram["otel.min"] != 5.0 || histogram["otel.max"] != 15.0 ||
		histogram["otel.temporality"] != "delta" {
		t.Fatalf("unexpected histogram event: %+v", histogram)
	}
	if !reflect.DeepEqual(histogram["otel.bucket_counts"], []uint64{1, 2}) ||
		!reflect.DeepEqual(histogram["otel.explicit_bounds"], []any{10.0}) {
		t.Fatalf("unexpected histogram buckets: %+v", histogram)
	}

	summary := events[3]
	if summary["otel.kind"] != "summary" || summary["otel.count"] != uint64(2) || summary["otel.sum"] != 20.0 {
		t.Fatalf("unexpected summary event: %+v", summary)
	}
	quantiles, _ := summary["otel.quantiles"].([]map[string]any)
	if len(quantiles) != 2 || quantiles[0]["quantile"] != 0.5 || quantiles[0]["value"] != 10.0 ||
		quantiles[1]["value"] != "NaN" {
		t.Fatalf("unexpected summary quantiles: %+v", quantiles)
	}

	exponential := events[4]
	if exponential["otel.kind"] != "exponential_histogram" || exponential["otel.count"] != uint64(4) ||
		exponential["otel.sum"] != 12.0 || exponential["otel.scale"] != int32(1) ||
		exponential["otel.zero_count"] != uint64(0) {
		t.Fatalf("unexpected exponential histogram: %+v", exponential)
	}
	positive, _ := exponential["otel.positive_buckets"].(map[string]any)
	if positive["offset"] != int32(0) || !reflect.DeepEqual(positive["bucket_counts"], []uint64{2, 2}) {
		t.Fatalf("unexpected exponential buckets: %+v", positive)
	}

	nanGauge := events[5]
	if nanGauge["otel.metric"] != "gauge.nan" || nanGauge["otel.value"] != "NaN" ||
		nanGauge["source"] != "edge-02" {
		t.Fatalf("unexpected NaN gauge event: %+v", nanGauge)
	}
}

func TestDecodeOTLPRejectsInvalid_STD_ING_03(t *testing.T) {
	for name, body := range map[string][]byte{
		"empty":          nil,
		"blank":          []byte("   "),
		"invalid json":   []byte(`{"resourceLogs":[`),
		"trailing value": []byte(`{"resourceLogs":[]} {"resourceLogs":[]}`),
		"invalid int64":  []byte(`{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"body":{"intValue":"not-int"}}]}]}]}`),
	} {
		if _, err := DecodeLogs(body); err == nil {
			t.Fatalf("%s: invalid logs body must be rejected", name)
		}
	}
	for name, body := range map[string][]byte{
		"invalid uint64": []byte(`{"resourceMetrics":[{"scopeMetrics":[{"metrics":[{"name":"m","gauge":{"dataPoints":[{"timeUnixNano":"abc"}]}}]}]}]}`),
		"invalid double": []byte(`{"resourceMetrics":[{"scopeMetrics":[{"metrics":[{"name":"m","gauge":{"dataPoints":[{"asDouble":"oops"}]}}]}]}]}`),
	} {
		if _, err := DecodeMetrics(body); err == nil {
			t.Fatalf("%s: invalid metrics body must be rejected", name)
		}
	}
}

func TestDoubleUnmarshal_STD_ING_03(t *testing.T) {
	cases := map[string]float64{
		`1.5`:        1.5,
		`"2.5"`:      2.5,
		`"NaN"`:      0,
		`"Infinity"`: 0,
	}
	for raw, expected := range cases {
		var value Double
		if err := value.UnmarshalJSON([]byte(raw)); err != nil {
			t.Fatalf("unmarshal %s: %v", raw, err)
		}
		if expected != 0 && float64(value) != expected {
			t.Fatalf("value=%v, want %v", value, expected)
		}
	}
	var value Double
	if err := value.UnmarshalJSON([]byte(`"oops"`)); err == nil {
		t.Fatal("invalid double must be rejected")
	}
	if err := value.UnmarshalJSON([]byte(`"NaN"`)); err != nil {
		t.Fatal("NaN string must be accepted")
	}
	nan := float64(value)
	if nan == nan {
		t.Fatal("NaN must decode to NaN")
	}
	var inf Double
	if err := inf.UnmarshalJSON([]byte(`"Infinity"`)); err != nil || float64(inf) <= 0 {
		t.Fatalf("Infinity decode failed: %v %v", inf, err)
	}
}
