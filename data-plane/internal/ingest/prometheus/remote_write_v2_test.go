package prometheus

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"google.golang.org/protobuf/encoding/protowire"
)

func protoV2Request(symbols []string, series ...[]byte) []byte {
	message := make([]byte, 0)
	for _, symbol := range symbols {
		message = protowire.AppendTag(message, 4, protowire.BytesType)
		message = protowire.AppendString(message, symbol)
	}
	for _, item := range series {
		message = protowire.AppendTag(message, 5, protowire.BytesType)
		message = protowire.AppendBytes(message, item)
	}
	return message
}

func protoV2Series(labelRefs []uint32, samples, histograms [][]byte, metadata []byte) []byte {
	message := make([]byte, 0)
	if len(labelRefs) > 0 {
		packed := make([]byte, 0, len(labelRefs)*2)
		for _, ref := range labelRefs {
			packed = protowire.AppendVarint(packed, uint64(ref))
		}
		message = protowire.AppendTag(message, 1, protowire.BytesType)
		message = protowire.AppendBytes(message, packed)
	}
	for _, sample := range samples {
		message = protowire.AppendTag(message, 2, protowire.BytesType)
		message = protowire.AppendBytes(message, sample)
	}
	for _, histogram := range histograms {
		message = protowire.AppendTag(message, 3, protowire.BytesType)
		message = protowire.AppendBytes(message, histogram)
	}
	if len(metadata) > 0 {
		message = protowire.AppendTag(message, 5, protowire.BytesType)
		message = protowire.AppendBytes(message, metadata)
	}
	return message
}

func protoV2Sample(value float64, timestampMS, startMS int64) []byte {
	message := protowire.AppendTag(nil, 1, protowire.Fixed64Type)
	message = protowire.AppendFixed64(message, math.Float64bits(value))
	if timestampMS != 0 {
		message = protowire.AppendTag(message, 2, protowire.VarintType)
		message = protowire.AppendVarint(message, uint64(timestampMS))
	}
	if startMS != 0 {
		message = protowire.AppendTag(message, 3, protowire.VarintType)
		message = protowire.AppendVarint(message, uint64(startMS))
	}
	return message
}

func protoV2Metadata(metricType, helpRef, unitRef uint64) []byte {
	message := protowire.AppendTag(nil, 1, protowire.VarintType)
	message = protowire.AppendVarint(message, metricType)
	if helpRef != 0 {
		message = protowire.AppendTag(message, 3, protowire.VarintType)
		message = protowire.AppendVarint(message, helpRef)
	}
	if unitRef != 0 {
		message = protowire.AppendTag(message, 4, protowire.VarintType)
		message = protowire.AppendVarint(message, unitRef)
	}
	return message
}

func protoV2Span(offset int32, length uint32) []byte {
	message := protowire.AppendTag(nil, 1, protowire.VarintType)
	message = protowire.AppendVarint(message, protowire.EncodeZigZag(int64(offset)))
	message = protowire.AppendTag(message, 2, protowire.VarintType)
	return protowire.AppendVarint(message, uint64(length))
}

func protoV2Histogram(t *testing.T, count uint64, sum float64, schema int32, timestampMS int64) []byte {
	t.Helper()
	message := protowire.AppendTag(nil, 1, protowire.VarintType)
	message = protowire.AppendVarint(message, count)
	message = protowire.AppendTag(message, 3, protowire.Fixed64Type)
	message = protowire.AppendFixed64(message, math.Float64bits(sum))
	message = protowire.AppendTag(message, 4, protowire.VarintType)
	message = protowire.AppendVarint(message, protowire.EncodeZigZag(int64(schema)))
	message = protowire.AppendTag(message, 5, protowire.Fixed64Type)
	message = protowire.AppendFixed64(message, math.Float64bits(0.001))
	message = protowire.AppendTag(message, 6, protowire.VarintType)
	message = protowire.AppendVarint(message, 1)
	message = protowire.AppendTag(message, 11, protowire.BytesType)
	message = protowire.AppendBytes(message, protoV2Span(0, 2))
	packedDeltas := protowire.AppendVarint(nil, protowire.EncodeZigZag(1))
	packedDeltas = protowire.AppendVarint(packedDeltas, protowire.EncodeZigZag(1))
	message = protowire.AppendTag(message, 12, protowire.BytesType)
	message = protowire.AppendBytes(message, packedDeltas)
	message = protowire.AppendTag(message, 14, protowire.VarintType)
	message = protowire.AppendVarint(message, 2)
	message = protowire.AppendTag(message, 15, protowire.VarintType)
	message = protowire.AppendVarint(message, uint64(timestampMS))
	return message
}

func encodeV2WriteRequest(t *testing.T, raw []byte) []byte {
	t.Helper()
	return snappy.Encode(nil, raw)
}

func TestDecodeWriteRequestV2_Valid_STD_ING_03(t *testing.T) {
	symbols := []string{"", "__name__", "http_requests_total", "job", "api", "requests help", "s", "seconds"}
	sampleSeries := protoV2Series(
		[]uint32{1, 2, 3, 4},
		[][]byte{protoV2Sample(42.5, 1766656800000, 1766656799000)},
		nil,
		protoV2Metadata(1, 5, 7),
	)
	histogramSeries := protoV2Series(
		[]uint32{1, 2, 3, 4},
		nil,
		[][]byte{protoV2Histogram(t, 3, 6.5, 2, 1766656801000)},
		protoV2Metadata(3, 5, 7),
	)
	raw := protoV2Request(symbols, sampleSeries, histogramSeries)
	samples, err := DecodeWriteRequestV2(encodeV2WriteRequest(t, raw))
	if err != nil {
		t.Fatalf("decode v2 write request: %v", err)
	}
	if len(samples) != 2 {
		t.Fatalf("samples=%d, want 2", len(samples))
	}
	first := samples[0]
	if first.Metric != "http_requests_total" || first.Value != 42.5 || first.ValueText != "42.5" ||
		first.Labels["job"] != "api" || first.Help != "requests help" || first.Unit != "seconds" ||
		first.MetricType != "counter" {
		t.Fatalf("unexpected v2 sample: %+v", first)
	}
	if !first.HasTimestamp || !first.Timestamp.Equal(time.UnixMilli(1766656800000).UTC()) ||
		!first.HasStartTimestamp || !first.StartTimestamp.Equal(time.UnixMilli(1766656799000).UTC()) {
		t.Fatalf("unexpected v2 timestamps: %+v", first)
	}
	if _, exists := first.Labels["__name__"]; exists {
		t.Fatalf("__name__ must be removed from labels: %+v", first.Labels)
	}
	second := samples[1]
	if second.Metric != "http_requests_total" || second.Histogram == nil {
		t.Fatalf("expected histogram sample: %+v", second)
	}
	histogram := second.Histogram
	if histogram.Count != 3 || histogram.CountIsFloat || histogram.Sum != 6.5 || histogram.Schema != 2 ||
		histogram.ZeroThreshold != 0.001 || histogram.ZeroCount != 1 || histogram.ResetHint != 2 ||
		!histogram.HasTimestamp || !histogram.Timestamp.Equal(time.UnixMilli(1766656801000).UTC()) {
		t.Fatalf("unexpected histogram: %+v", histogram)
	}
	if !reflect.DeepEqual(histogram.PositiveSpans, []BucketSpan{{Offset: 0, Length: 2}}) ||
		!reflect.DeepEqual(histogram.PositiveDeltas, []int64{1, 1}) {
		t.Fatalf("unexpected histogram buckets: %+v", histogram)
	}
	if second.Labels["job"] != "api" ||
		reflect.ValueOf(second.Labels).Pointer() == reflect.ValueOf(first.Labels).Pointer() {
		t.Fatalf("each sample must own its labels map: %+v", second.Labels)
	}
}

func TestDecodeWriteRequestV2_Invalid_STD_ING_03(t *testing.T) {
	symbols := []string{"", "__name__", "up", "job", "api"}
	if _, err := DecodeWriteRequestV2(nil); err == nil {
		t.Fatal("empty body must be rejected")
	}
	if _, err := DecodeWriteRequestV2([]byte("not-snappy")); err == nil {
		t.Fatal("invalid snappy body must be rejected")
	}
	oversized := snappy.Encode(nil, make([]byte, maxDecodedWriteBytes+1))
	if _, err := DecodeWriteRequestV2(oversized); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("oversized payload must be rejected, err=%v", err)
	}
	cases := map[string][]byte{
		"odd label refs": protoV2Request(symbols, protoV2Series(
			[]uint32{1, 2, 3}, [][]byte{protoV2Sample(1, 0, 0)}, nil, nil)),
		"ref out of range": protoV2Request(symbols, protoV2Series(
			[]uint32{1, 99}, [][]byte{protoV2Sample(1, 0, 0)}, nil, nil)),
		"missing name": protoV2Request(symbols, protoV2Series(
			[]uint32{3, 4}, [][]byte{protoV2Sample(1, 0, 0)}, nil, nil)),
		"duplicate label": protoV2Request([]string{"", "__name__", "up", "job", "api"},
			protoV2Series([]uint32{1, 2, 3, 4, 3, 4}, [][]byte{protoV2Sample(1, 0, 0)}, nil, nil)),
		"mixed sample and histogram": protoV2Request(symbols, protoV2Series(
			[]uint32{1, 2}, [][]byte{protoV2Sample(1, 0, 0)},
			[][]byte{protoV2Histogram(t, 1, 1, 0, 0)}, nil)),
		"histogram spans mismatch": protoV2Request(symbols, protoV2Series(
			[]uint32{1, 2}, nil, [][]byte{func() []byte {
				message := protowire.AppendTag(nil, 1, protowire.VarintType)
				message = protowire.AppendVarint(message, 1)
				message = protowire.AppendTag(message, 11, protowire.BytesType)
				message = protowire.AppendBytes(message, protoV2Span(0, 2))
				packedDeltas := protowire.AppendVarint(nil, protowire.EncodeZigZag(1))
				packedDeltas = protowire.AppendVarint(packedDeltas, protowire.EncodeZigZag(1))
				packedDeltas = protowire.AppendVarint(packedDeltas, protowire.EncodeZigZag(1))
				message = protowire.AppendTag(message, 12, protowire.BytesType)
				return protowire.AppendBytes(message, packedDeltas)
			}()}, nil)),
	}
	for name, raw := range cases {
		if _, err := DecodeWriteRequestV2(encodeV2WriteRequest(t, raw)); err == nil {
			t.Fatalf("%s: invalid v2 request must be rejected", name)
		}
	}
}
