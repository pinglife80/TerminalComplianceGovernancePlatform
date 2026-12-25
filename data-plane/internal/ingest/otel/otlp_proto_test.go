package otel

import (
	"encoding/hex"
	"math"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

func protoAppendBytesField(message []byte, field uint64, payload []byte) []byte {
	message = protowire.AppendTag(message, protowire.Number(field), protowire.BytesType)
	return protowire.AppendBytes(message, payload)
}

func protoAppendStringField(message []byte, field uint64, value string) []byte {
	message = protowire.AppendTag(message, protowire.Number(field), protowire.BytesType)
	return protowire.AppendString(message, value)
}

func protoAppendVarintField(message []byte, field uint64, value uint64) []byte {
	message = protowire.AppendTag(message, protowire.Number(field), protowire.VarintType)
	return protowire.AppendVarint(message, value)
}

func protoAppendFixed64Field(message []byte, field uint64, value uint64) []byte {
	message = protowire.AppendTag(message, protowire.Number(field), protowire.Fixed64Type)
	return protowire.AppendFixed64(message, value)
}

func protoAppendFixed32Field(message []byte, field uint64, value uint32) []byte {
	message = protowire.AppendTag(message, protowire.Number(field), protowire.Fixed32Type)
	return protowire.AppendFixed32(message, value)
}

func protoKeyValueString(key, value string) []byte {
	anyValue := protoAppendStringField(nil, 1, value)
	message := protoAppendStringField(nil, 1, key)
	return protoAppendBytesField(message, 2, anyValue)
}

func protoResource(attributes ...[]byte) []byte {
	message := make([]byte, 0)
	for _, attribute := range attributes {
		message = protoAppendBytesField(message, 1, attribute)
	}
	return message
}

func protoScope(name, version string) []byte {
	message := protoAppendStringField(nil, 1, name)
	return protoAppendStringField(message, 2, version)
}

func protoTestLogsRequest() []byte {
	record := protoAppendFixed64Field(nil, 1, 1766656800000000000)
	record = protoAppendVarintField(record, 2, 17)
	record = protoAppendStringField(record, 3, "ERROR")
	record = protoAppendBytesField(record, 5, protoAppendStringField(nil, 1, "disk full"))
	record = protoAppendBytesField(record, 6, protoKeyValueString("job", "api"))
	record = protoAppendBytesField(record, 6, protoKeyValueString("host.ip", "192.0.2.5"))
	record = protoAppendFixed32Field(record, 8, 1)
	record = protoAppendBytesField(record, 9, []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15})
	record = protoAppendBytesField(record, 10, []byte{0, 1, 2, 3, 4, 5, 6, 7})
	record = protoAppendStringField(record, 12, "disk_full")

	recordWithNested := protoAppendFixed64Field(nil, 1, 1766656801000000000)
	recordWithNested = protoAppendBytesField(recordWithNested, 5, protoAppendFixed64Field(nil, 4, math.Float64bits(2.5)))
	array := protoAppendBytesField(nil, 1, protoAppendVarintField(nil, 3, 7))
	array = protoAppendBytesField(array, 1, protoAppendStringField(nil, 1, "x"))
	kvlist := protoAppendBytesField(nil, 1, protoKeyValueString("env", "prod"))
	anyArray := protoAppendBytesField(nil, 5, array)
	anyKvlist := protoAppendBytesField(nil, 6, kvlist)
	anyBytes := protoAppendBytesField(nil, 7, []byte("raw"))
	recordWithNested = protoAppendBytesField(recordWithNested, 6, func() []byte {
		kv := protoAppendStringField(nil, 1, "nested_array")
		return protoAppendBytesField(kv, 2, anyArray)
	}())
	recordWithNested = protoAppendBytesField(recordWithNested, 6, func() []byte {
		kv := protoAppendStringField(nil, 1, "nested_kv")
		return protoAppendBytesField(kv, 2, anyKvlist)
	}())
	recordWithNested = protoAppendBytesField(recordWithNested, 6, func() []byte {
		kv := protoAppendStringField(nil, 1, "nested_bytes")
		return protoAppendBytesField(kv, 2, anyBytes)
	}())

	scopeLogs := protoAppendBytesField(nil, 1, protoScope("collector", "1.0"))
	scopeLogs = protoAppendBytesField(scopeLogs, 2, record)
	scopeLogs = protoAppendBytesField(scopeLogs, 2, recordWithNested)
	resourceLogs := protoAppendBytesField(nil, 1, protoResource(
		protoKeyValueString("service.name", "checkout"),
		protoKeyValueString("host.name", "edge-otel"),
	))
	resourceLogs = protoAppendBytesField(resourceLogs, 2, scopeLogs)
	return protoAppendBytesField(nil, 1, resourceLogs)
}

func TestDecodeLogsProtobuf_STD_ING_03(t *testing.T) {
	request, err := DecodeLogsProtobuf(protoTestLogsRequest())
	if err != nil {
		t.Fatalf("decode logs protobuf: %v", err)
	}
	events := LogEvents(request, time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), "192.0.2.9")
	if len(events) != 2 {
		t.Fatalf("events=%d, want 2", len(events))
	}
	first := events[0]
	if first["message"] != "disk full" || first["otel.severity_number"] != 17 || first["otel.severity_text"] != "ERROR" ||
		first["otel.event_name"] != "disk_full" || first["hostname"] != "edge-otel" || first["ip"] != "192.0.2.5" ||
		first["source"] != "edge-otel" || first["otel.signal"] != "logs" {
		t.Fatalf("unexpected first log event: %+v", first)
	}
	if first["otel.trace_id"] != hex.EncodeToString([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}) ||
		first["otel.span_id"] != hex.EncodeToString([]byte{0, 1, 2, 3, 4, 5, 6, 7}) {
		t.Fatalf("unexpected trace/span: %+v", first)
	}
	attributes, ok := first["otel.attributes"].(map[string]any)
	if !ok || attributes["job"] != "api" || attributes["host.ip"] != "192.0.2.5" {
		t.Fatalf("unexpected attributes: %+v", first["otel.attributes"])
	}
	second := events[1]
	if second["otel.body"] != float64(2.5) {
		t.Fatalf("unexpected double body: %+v", second["otel.body"])
	}
	secondAttrs, ok := second["otel.attributes"].(map[string]any)
	if !ok {
		t.Fatalf("missing nested attributes: %+v", second)
	}
	if _, ok := secondAttrs["nested_array"].([]any); !ok {
		t.Fatalf("nested array not decoded: %+v", secondAttrs["nested_array"])
	}
	if kv, ok := secondAttrs["nested_kv"].(map[string]any); !ok || kv["env"] != "prod" {
		t.Fatalf("nested kvlist not decoded: %+v", secondAttrs["nested_kv"])
	}
	if secondAttrs["nested_bytes"] != "cmF3" {
		t.Fatalf("nested bytes not base64 encoded: %+v", secondAttrs["nested_bytes"])
	}
}

func protoNumberPoint(attributes [][]byte, timeNanos uint64, asDouble *float64, asInt *int64) []byte {
	message := make([]byte, 0)
	for _, attribute := range attributes {
		message = protoAppendBytesField(message, 7, attribute)
	}
	message = protoAppendFixed64Field(message, 2, timeNanos-1000)
	message = protoAppendFixed64Field(message, 3, timeNanos)
	if asDouble != nil {
		message = protoAppendFixed64Field(message, 4, math.Float64bits(*asDouble))
	}
	if asInt != nil {
		message = protoAppendFixed64Field(message, 6, uint64(*asInt))
	}
	return protoAppendVarintField(message, 8, 1)
}

func protoTestMetricsRequest() []byte {
	metricAttr := protoKeyValueString("method", "GET")
	timeNanos := uint64(1766656800000000000)
	value := 42.5
	doublePoint := protoNumberPoint([][]byte{metricAttr}, timeNanos, &value, nil)
	negative := int64(-7)
	intPoint := protoNumberPoint(nil, timeNanos, nil, &negative)

	histogramPoint := make([]byte, 0)
	histogramPoint = protoAppendBytesField(histogramPoint, 9, metricAttr)
	histogramPoint = protoAppendFixed64Field(histogramPoint, 2, timeNanos-1000)
	histogramPoint = protoAppendFixed64Field(histogramPoint, 3, timeNanos)
	histogramPoint = protoAppendFixed64Field(histogramPoint, 4, 3)
	histogramPoint = protoAppendFixed64Field(histogramPoint, 5, math.Float64bits(6.5))
	histogramPoint = protoAppendFixed64Field(histogramPoint, 6, 1)
	histogramPoint = protoAppendFixed64Field(histogramPoint, 6, 2)
	histogramPoint = protoAppendFixed64Field(histogramPoint, 7, math.Float64bits(0.5))
	histogramPoint = protoAppendFixed64Field(histogramPoint, 7, math.Float64bits(1.0))
	histogramPoint = protoAppendFixed64Field(histogramPoint, 11, math.Float64bits(0.1))
	histogramPoint = protoAppendFixed64Field(histogramPoint, 12, math.Float64bits(9.9))

	expPoint := protoAppendBytesField(nil, 1, metricAttr)
	expPoint = protoAppendFixed64Field(expPoint, 2, timeNanos-1000)
	expPoint = protoAppendFixed64Field(expPoint, 3, timeNanos)
	expPoint = protoAppendFixed64Field(expPoint, 4, 5)
	expPoint = protoAppendFixed64Field(expPoint, 5, math.Float64bits(7.5))
	expPoint = protoAppendVarintField(expPoint, 6, protowire.EncodeZigZag(-2))
	expPoint = protoAppendFixed64Field(expPoint, 7, 1)
	positive := protoAppendVarintField(nil, 1, protowire.EncodeZigZag(-1))
	packed := protowire.AppendVarint(nil, 2)
	packed = protowire.AppendVarint(packed, 3)
	positive = protoAppendBytesField(positive, 2, packed)
	expPoint = protoAppendBytesField(expPoint, 8, positive)

	summaryPoint := protoAppendBytesField(nil, 7, metricAttr)
	summaryPoint = protoAppendFixed64Field(summaryPoint, 2, timeNanos-1000)
	summaryPoint = protoAppendFixed64Field(summaryPoint, 3, timeNanos)
	summaryPoint = protoAppendFixed64Field(summaryPoint, 4, 2)
	summaryPoint = protoAppendFixed64Field(summaryPoint, 5, math.Float64bits(4.0))
	quantile := protoAppendFixed64Field(nil, 1, math.Float64bits(0.95))
	quantile = protoAppendFixed64Field(quantile, 2, math.Float64bits(3.5))
	summaryPoint = protoAppendBytesField(summaryPoint, 6, quantile)

	sum := protoAppendBytesField(nil, 1, doublePoint)
	sum = protoAppendVarintField(sum, 2, 2)
	sum = protoAppendVarintField(sum, 3, 1)
	gauge := protoAppendBytesField(nil, 1, intPoint)
	histogram := protoAppendBytesField(nil, 1, histogramPoint)
	histogram = protoAppendVarintField(histogram, 2, 2)
	expHistogram := protoAppendBytesField(nil, 1, expPoint)
	expHistogram = protoAppendVarintField(expHistogram, 2, 2)
	summary := protoAppendBytesField(nil, 1, summaryPoint)

	metricSum := protoAppendStringField(nil, 1, "http_requests_total")
	metricSum = protoAppendStringField(metricSum, 2, "requests")
	metricSum = protoAppendStringField(metricSum, 3, "1")
	metricSum = protoAppendBytesField(metricSum, 7, sum)
	metricGauge := protoAppendStringField(nil, 1, "temperature")
	metricGauge = protoAppendBytesField(metricGauge, 5, gauge)
	metricHistogram := protoAppendStringField(nil, 1, "request_duration")
	metricHistogram = protoAppendBytesField(metricHistogram, 9, histogram)
	metricExpHistogram := protoAppendStringField(nil, 1, "request_duration_native")
	metricExpHistogram = protoAppendBytesField(metricExpHistogram, 10, expHistogram)
	metricSummary := protoAppendStringField(nil, 1, "latency_summary")
	metricSummary = protoAppendBytesField(metricSummary, 11, summary)

	scopeMetrics := protoAppendBytesField(nil, 1, protoScope("collector", "1.0"))
	for _, metric := range [][]byte{metricSum, metricGauge, metricHistogram, metricExpHistogram, metricSummary} {
		scopeMetrics = protoAppendBytesField(scopeMetrics, 2, metric)
	}
	resourceMetrics := protoAppendBytesField(nil, 1, protoResource(protoKeyValueString("service.name", "gateway")))
	resourceMetrics = protoAppendBytesField(resourceMetrics, 2, scopeMetrics)
	return protoAppendBytesField(nil, 1, resourceMetrics)
}

func TestDecodeMetricsProtobuf_STD_ING_03(t *testing.T) {
	request, err := DecodeMetricsProtobuf(protoTestMetricsRequest())
	if err != nil {
		t.Fatalf("decode metrics protobuf: %v", err)
	}
	events := MetricEvents(request, time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), "192.0.2.9")
	if len(events) != 5 {
		t.Fatalf("events=%d, want 5", len(events))
	}
	byMetric := map[string]map[string]any{}
	for _, event := range events {
		byMetric[event["otel.metric"].(string)] = event
	}
	sum := byMetric["http_requests_total"]
	if sum["otel.kind"] != "sum" || sum["otel.value"] != 42.5 || sum["otel.monotonic"] != true ||
		sum["otel.temporality"] != "cumulative" || sum["otel.service"] != "gateway" ||
		sum["time"] != "2025-12-25T10:00:00Z" {
		t.Fatalf("unexpected sum event: %+v", sum)
	}
	if gauge := byMetric["temperature"]; gauge["otel.kind"] != "gauge" || gauge["otel.value"] != int64(-7) {
		t.Fatalf("unexpected gauge event: %+v", gauge)
	}
	histogram := byMetric["request_duration"]
	if histogram["otel.kind"] != "histogram" || histogram["otel.count"] != uint64(3) ||
		histogram["otel.sum"] != 6.5 || histogram["otel.min"] != 0.1 || histogram["otel.max"] != 9.9 ||
		histogram["otel.temporality"] != "cumulative" {
		t.Fatalf("unexpected histogram event: %+v", histogram)
	}
	if counts, ok := histogram["otel.bucket_counts"].([]uint64); !ok || len(counts) != 2 || counts[0] != 1 || counts[1] != 2 {
		t.Fatalf("unexpected histogram bucket counts: %+v", histogram["otel.bucket_counts"])
	}
	if bounds, ok := histogram["otel.explicit_bounds"].([]any); !ok || len(bounds) != 2 || bounds[0] != 0.5 || bounds[1] != 1.0 {
		t.Fatalf("unexpected histogram explicit bounds: %+v", histogram["otel.explicit_bounds"])
	}
	expHistogram := byMetric["request_duration_native"]
	if expHistogram["otel.kind"] != "exponential_histogram" || expHistogram["otel.count"] != uint64(5) ||
		expHistogram["otel.sum"] != 7.5 || expHistogram["otel.scale"] != int32(-2) || expHistogram["otel.zero_count"] != uint64(1) {
		t.Fatalf("unexpected exponential histogram event: %+v", expHistogram)
	}
	positive, ok := expHistogram["otel.positive_buckets"].(map[string]any)
	if !ok || positive["offset"] != int32(-1) {
		t.Fatalf("unexpected positive buckets: %+v", expHistogram["otel.positive_buckets"])
	}
	if counts, ok := positive["bucket_counts"].([]uint64); !ok || len(counts) != 2 || counts[0] != 2 || counts[1] != 3 {
		t.Fatalf("unexpected exponential bucket counts: %+v", positive["bucket_counts"])
	}
	summary := byMetric["latency_summary"]
	if summary["otel.kind"] != "summary" || summary["otel.count"] != uint64(2) || summary["otel.sum"] != 4.0 {
		t.Fatalf("unexpected summary event: %+v", summary)
	}
	quantiles, ok := summary["otel.quantiles"].([]map[string]any)
	if !ok || len(quantiles) != 1 || quantiles[0]["quantile"] != 0.95 || quantiles[0]["value"] != 3.5 {
		t.Fatalf("unexpected summary quantiles: %+v", summary["otel.quantiles"])
	}
}

func TestDecodeOTLPProtobufRejectsInvalid_STD_ING_03(t *testing.T) {
	if _, err := DecodeLogsProtobuf(nil); err == nil {
		t.Fatal("empty logs body must be rejected")
	}
	if _, err := DecodeMetricsProtobuf(nil); err == nil {
		t.Fatal("empty metrics body must be rejected")
	}
	if _, err := DecodeLogsProtobuf([]byte{0x0a, 0x05, 0x01}); err == nil {
		t.Fatal("truncated logs body must be rejected")
	}
	badWire := protowire.AppendTag(nil, 1, protowire.VarintType)
	badWire = protowire.AppendVarint(badWire, 1)
	if _, err := DecodeLogsProtobuf(badWire); err == nil || !strings.Contains(err.Error(), "resource_logs") {
		t.Fatalf("wrong wire type must be rejected, err=%v", err)
	}
	badTime := protoAppendVarintField(nil, 1, 5)
	scopeLogs := protoAppendBytesField(nil, 2, badTime)
	resourceLogs := protoAppendBytesField(nil, 2, scopeLogs)
	raw := protoAppendBytesField(nil, 1, resourceLogs)
	if _, err := DecodeLogsProtobuf(raw); err == nil {
		t.Fatal("wrong log time wire type must be rejected")
	}
}
