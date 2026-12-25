package prometheus

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"google.golang.org/protobuf/encoding/protowire"
)

func protoLabel(name, value string) []byte {
	message := protowire.AppendTag(nil, 1, protowire.BytesType)
	message = protowire.AppendString(message, name)
	message = protowire.AppendTag(message, 2, protowire.BytesType)
	return protowire.AppendString(message, value)
}

func protoSampleMessage(value float64, timestampMS int64, withTimestamp bool) []byte {
	message := protowire.AppendTag(nil, 1, protowire.Fixed64Type)
	message = protowire.AppendFixed64(message, math.Float64bits(value))
	if withTimestamp {
		message = protowire.AppendTag(message, 2, protowire.VarintType)
		message = protowire.AppendVarint(message, uint64(timestampMS))
	}
	return message
}

func protoTimeSeries(labels [][]byte, samples ...[]byte) []byte {
	message := make([]byte, 0)
	for _, label := range labels {
		message = protowire.AppendTag(message, 1, protowire.BytesType)
		message = protowire.AppendBytes(message, label)
	}
	for _, sample := range samples {
		message = protowire.AppendTag(message, 2, protowire.BytesType)
		message = protowire.AppendBytes(message, sample)
	}
	return message
}

func protoWriteRequest(series ...[]byte) []byte {
	message := make([]byte, 0)
	for _, item := range series {
		message = protowire.AppendTag(message, 1, protowire.BytesType)
		message = protowire.AppendBytes(message, item)
	}
	return message
}

func encodeWriteRequest(t *testing.T, raw []byte) []byte {
	t.Helper()
	return snappy.Encode(nil, raw)
}

func TestDecodeWriteRequest_Valid_STD_ING_03(t *testing.T) {
	seriesOne := protoTimeSeries(
		[][]byte{
			protoLabel("__name__", "http_requests_total"),
			protoLabel("job", "api"),
			protoLabel("method", "GET"),
		},
		protoSampleMessage(42.5, 1766656800000, true),
		protoSampleMessage(math.NaN(), 0, false),
	)
	seriesTwo := protoTimeSeries(
		[][]byte{
			protoLabel("__name__", "saturation"),
			protoLabel("host", "edge-1"),
		},
		// 仅含标签、无样本的序列应被忽略。
	)
	seriesThree := protoTimeSeries(
		[][]byte{protoLabel("__name__", "up")},
		protoSampleMessage(math.Inf(1), 0, false),
	)
	raw := protoWriteRequest(seriesOne, seriesTwo, seriesThree)
	// 未知字段（metadata=3）必须被跳过而不是报错。
	raw = protowire.AppendTag(raw, 3, protowire.BytesType)
	raw = protowire.AppendBytes(raw, protoLabel("metric_family_name", "ignored"))

	samples, err := DecodeWriteRequest(encodeWriteRequest(t, raw))
	if err != nil {
		t.Fatalf("decode write request: %v", err)
	}
	if len(samples) != 3 {
		t.Fatalf("samples=%d, want 3", len(samples))
	}
	first := samples[0]
	if first.Metric != "http_requests_total" || first.Value != 42.5 || first.ValueText != "42.5" {
		t.Fatalf("unexpected first sample: %+v", first)
	}
	if _, exists := first.Labels["__name__"]; exists {
		t.Fatalf("__name__ must be removed from labels: %+v", first.Labels)
	}
	if first.Labels["job"] != "api" || first.Labels["method"] != "GET" {
		t.Fatalf("unexpected labels: %+v", first.Labels)
	}
	if !first.HasTimestamp || !first.Timestamp.Equal(time.Date(2025, 12, 25, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected timestamp: %+v", first)
	}
	second := samples[1]
	if second.Metric != "http_requests_total" || second.ValueText != "NaN" || second.HasTimestamp {
		t.Fatalf("unexpected NaN sample: %+v", second)
	}
	// 序列内样本共享标签，但必须各自持有独立 map。
	if second.Labels["job"] != "api" ||
		reflect.ValueOf(second.Labels).Pointer() == reflect.ValueOf(first.Labels).Pointer() {
		t.Fatalf("each sample must own its labels map: %+v", second.Labels)
	}
	third := samples[2]
	if third.Metric != "up" || third.ValueText != "+Inf" || len(third.Labels) != 0 {
		t.Fatalf("unexpected +Inf sample: %+v", third)
	}
}

func TestDecodeWriteRequest_Invalid_STD_ING_03(t *testing.T) {
	if _, err := DecodeWriteRequest(nil); err == nil {
		t.Fatal("empty body must be rejected")
	}
	if _, err := DecodeWriteRequest([]byte("not-snappy")); err == nil {
		t.Fatal("invalid snappy body must be rejected")
	}
	// 解压后超过 16MiB 上限必须在解压前拒绝。
	oversized := snappy.Encode(nil, make([]byte, maxDecodedWriteBytes+1))
	if _, err := DecodeWriteRequest(oversized); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("oversized payload must be rejected, err=%v", err)
	}

	noName := protoTimeSeries([][]byte{protoLabel("job", "api")}, protoSampleMessage(1, 0, false))
	invalidName := protoTimeSeries([][]byte{protoLabel("__name__", "1bad")}, protoSampleMessage(1, 0, false))
	duplicateLabel := protoTimeSeries(
		[][]byte{protoLabel("__name__", "up"), protoLabel("job", "a"), protoLabel("job", "b")},
		protoSampleMessage(1, 0, false),
	)
	// label 只带 name 不带 value。
	deviceLabel := protowire.AppendTag(nil, 1, protowire.BytesType)
	deviceLabel = protowire.AppendString(deviceLabel, "job")
	missingLabelValue := protoTimeSeries(
		[][]byte{protoLabel("__name__", "up"), deviceLabel}, protoSampleMessage(1, 0, false),
	)

	wrongSeriesType := protowire.AppendTag(nil, 1, protowire.VarintType)
	wrongSeriesType = protowire.AppendVarint(wrongSeriesType, 1)

	wrongLabelType := protowire.AppendTag(nil, 1, protowire.VarintType)
	wrongLabelType = protowire.AppendVarint(wrongLabelType, 1)
	wrongLabelSeries := protowire.AppendTag(nil, 1, protowire.BytesType)
	wrongLabelSeries = protowire.AppendBytes(wrongLabelSeries, wrongLabelType)
	wrongLabelRequest := protowire.AppendTag(nil, 1, protowire.BytesType)
	wrongLabelRequest = protowire.AppendBytes(wrongLabelRequest, wrongLabelSeries)

	sampleWrongValueType := protowire.AppendTag(nil, 1, protowire.VarintType)
	sampleWrongValueType = protowire.AppendVarint(sampleWrongValueType, 1)
	wrongSampleSeries := protoTimeSeries([][]byte{protoLabel("__name__", "up")}, sampleWrongValueType)
	wrongSampleRequest := protowire.AppendTag(nil, 1, protowire.BytesType)
	wrongSampleRequest = protowire.AppendBytes(wrongSampleRequest, wrongSampleSeries)

	sampleWrongTimestampType := protowire.AppendTag(nil, 1, protowire.Fixed64Type)
	sampleWrongTimestampType = protowire.AppendFixed64(sampleWrongTimestampType, math.Float64bits(1))
	sampleWrongTimestampType = protowire.AppendTag(sampleWrongTimestampType, 2, protowire.Fixed64Type)
	sampleWrongTimestampType = protowire.AppendFixed64(sampleWrongTimestampType, 1)
	badTimestampSeries := protoTimeSeries([][]byte{protoLabel("__name__", "up")}, sampleWrongTimestampType)
	badTimestampRequest := protowire.AppendTag(nil, 1, protowire.BytesType)
	badTimestampRequest = protowire.AppendBytes(badTimestampRequest, badTimestampSeries)

	cases := map[string][]byte{
		"missing __name__":          protoWriteRequest(noName),
		"invalid __name__":          protoWriteRequest(invalidName),
		"duplicate label":           protoWriteRequest(duplicateLabel),
		"missing label value":       protoWriteRequest(missingLabelValue),
		"wrong timeseries wiretype": wrongSeriesType,
		"wrong label wiretype":      wrongLabelRequest,
		"wrong sample value type":   wrongSampleRequest,
		"wrong sample time type":    badTimestampRequest,
		"truncated message":         {0x0a, 0x05, 0x01},
	}
	for name, raw := range cases {
		if samples, err := DecodeWriteRequest(encodeWriteRequest(t, raw)); err == nil {
			t.Fatalf("%s: expected error, got %d samples", name, len(samples))
		}
	}
}

func TestDecodeWriteRequest_SampleLimit_STD_ING_03(t *testing.T) {
	samples := make([][]byte, 0, maxWriteSamples+1)
	for index := 0; index < maxWriteSamples+1; index++ {
		samples = append(samples, protoSampleMessage(float64(index), int64(index), true))
	}
	series := protoTimeSeries([][]byte{protoLabel("__name__", "up")}, samples...)
	raw := protoWriteRequest(series)
	if _, err := DecodeWriteRequest(encodeWriteRequest(t, raw)); err == nil ||
		!strings.Contains(err.Error(), "too many samples") {
		t.Fatalf("sample limit must be enforced, err=%v", err)
	}
}

func TestDecodeWriteRequest_LabelLimit_STD_ING_03(t *testing.T) {
	labels := make([][]byte, 0, maxLabelsPerSeries+1)
	labels = append(labels, protoLabel("__name__", "up"))
	for index := 0; index < maxLabelsPerSeries; index++ {
		labels = append(labels, protoLabel(fmt.Sprintf("label_%d", index), "value"))
	}
	series := protoTimeSeries(labels, protoSampleMessage(1, 0, false))
	raw := protoWriteRequest(series)
	if _, err := DecodeWriteRequest(encodeWriteRequest(t, raw)); err == nil ||
		!strings.Contains(err.Error(), "too many labels") {
		t.Fatalf("label limit must be enforced, err=%v", err)
	}
}
