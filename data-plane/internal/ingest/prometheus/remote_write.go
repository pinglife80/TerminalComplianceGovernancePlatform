package prometheus

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/klauspost/compress/snappy"
	"google.golang.org/protobuf/encoding/protowire"
)

const (
	maxDecodedWriteBytes = 16 << 20
	maxWriteSamples      = 50000
	maxLabelsPerSeries   = 128
)

// DecodeWriteRequest 解码 Snappy 压缩的 Prometheus Remote Write v1 WriteRequest。
func DecodeWriteRequest(compressed []byte) ([]Sample, error) {
	if len(compressed) == 0 {
		return nil, errors.New("prometheus: empty remote write body")
	}
	decodedLength, err := snappy.DecodedLen(compressed)
	if err != nil {
		return nil, fmt.Errorf("prometheus: invalid snappy body: %w", err)
	}
	if decodedLength > maxDecodedWriteBytes {
		return nil, errors.New("prometheus: remote write body too large after decompression")
	}
	raw, err := snappy.Decode(nil, compressed)
	if err != nil {
		return nil, fmt.Errorf("prometheus: snappy decode: %w", err)
	}
	return parseWriteRequest(raw)
}

func parseWriteRequest(raw []byte) ([]Sample, error) {
	samples := make([]Sample, 0)
	for len(raw) > 0 {
		number, wireType, length := protowire.ConsumeTag(raw)
		if length < 0 {
			return nil, fmt.Errorf("prometheus: invalid write request tag: %w", protowire.ParseError(length))
		}
		raw = raw[length:]
		switch number {
		case 1:
			if wireType != protowire.BytesType {
				return nil, errors.New("prometheus: timeseries must be length-delimited")
			}
			value, consumed := protowire.ConsumeBytes(raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			series, err := parseTimeSeries(value)
			if err != nil {
				return nil, err
			}
			if len(samples)+len(series) > maxWriteSamples {
				return nil, errors.New("prometheus: too many samples in remote write request")
			}
			samples = append(samples, series...)
		default:
			if number == 4 || number == 5 {
				return nil, errors.New("prometheus: remote write v2 request requires v2 content-type or version header")
			}
			consumed := protowire.ConsumeFieldValue(number, wireType, raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
		}
	}
	return samples, nil
}

type protoSample struct {
	value        float64
	timestampMS  int64
	hasTimestamp bool
}

func parseTimeSeries(raw []byte) ([]Sample, error) {
	labels := make(map[string]string)
	series := make([]protoSample, 0)
	for len(raw) > 0 {
		number, wireType, length := protowire.ConsumeTag(raw)
		if length < 0 {
			return nil, fmt.Errorf("prometheus: invalid timeseries tag: %w", protowire.ParseError(length))
		}
		raw = raw[length:]
		switch number {
		case 1:
			if wireType != protowire.BytesType {
				return nil, errors.New("prometheus: label must be length-delimited")
			}
			value, consumed := protowire.ConsumeBytes(raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			name, labelValue, err := parseLabel(value)
			if err != nil {
				return nil, err
			}
			if _, exists := labels[name]; exists {
				return nil, fmt.Errorf("prometheus: duplicate label %q", name)
			}
			if len(labels) >= maxLabelsPerSeries {
				return nil, errors.New("prometheus: too many labels")
			}
			labels[name] = labelValue
		case 2:
			if wireType != protowire.BytesType {
				return nil, errors.New("prometheus: sample must be length-delimited")
			}
			value, consumed := protowire.ConsumeBytes(raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			sample, err := parseProtoSample(value)
			if err != nil {
				return nil, err
			}
			series = append(series, sample)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
		}
	}
	metric := labels["__name__"]
	if metric == "" || !validMetricName(metric) {
		return nil, fmt.Errorf("prometheus: missing or invalid __name__ label %q", metric)
	}
	delete(labels, "__name__")
	if len(series) == 0 {
		return nil, nil
	}
	result := make([]Sample, 0, len(series))
	for _, item := range series {
		copiedLabels := make(map[string]string, len(labels))
		for key, value := range labels {
			copiedLabels[key] = value
		}
		sample := Sample{
			Metric: metric,
			Labels: copiedLabels,
			Value:  item.value,
		}
		if math.IsNaN(item.value) || math.IsInf(item.value, 0) {
			sample.ValueText = formatSpecialFloat(item.value)
		} else {
			sample.ValueText = strconv.FormatFloat(item.value, 'g', -1, 64)
		}
		if item.hasTimestamp {
			sample.Timestamp = time.UnixMilli(item.timestampMS).UTC()
			sample.HasTimestamp = true
		}
		result = append(result, sample)
	}
	return result, nil
}

func parseLabel(raw []byte) (string, string, error) {
	var name, value string
	var hasName, hasValue bool
	for len(raw) > 0 {
		number, wireType, length := protowire.ConsumeTag(raw)
		if length < 0 {
			return "", "", fmt.Errorf("prometheus: invalid label tag: %w", protowire.ParseError(length))
		}
		raw = raw[length:]
		if number == 1 || number == 2 {
			if wireType != protowire.BytesType {
				return "", "", errors.New("prometheus: label field must be string")
			}
			bytesValue, consumed := protowire.ConsumeBytes(raw)
			if consumed < 0 {
				return "", "", protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			if number == 1 {
				name = string(bytesValue)
				hasName = true
			} else {
				value = string(bytesValue)
				hasValue = true
			}
			continue
		}
		consumed := protowire.ConsumeFieldValue(number, wireType, raw)
		if consumed < 0 {
			return "", "", protowire.ParseError(consumed)
		}
		raw = raw[consumed:]
	}
	if !hasName || name == "" || !validLabelName(name) {
		return "", "", fmt.Errorf("prometheus: invalid label name %q", name)
	}
	if !hasValue {
		return "", "", fmt.Errorf("prometheus: label %q missing value", name)
	}
	return name, value, nil
}

func parseProtoSample(raw []byte) (protoSample, error) {
	result := protoSample{}
	for len(raw) > 0 {
		number, wireType, length := protowire.ConsumeTag(raw)
		if length < 0 {
			return result, fmt.Errorf("prometheus: invalid sample tag: %w", protowire.ParseError(length))
		}
		raw = raw[length:]
		switch number {
		case 1:
			if wireType != protowire.Fixed64Type {
				return result, errors.New("prometheus: sample value must be fixed64")
			}
			bits, consumed := protowire.ConsumeFixed64(raw)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.value = math.Float64frombits(bits)
		case 2:
			if wireType != protowire.VarintType {
				return result, errors.New("prometheus: sample timestamp must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.timestampMS = int64(value)
			result.hasTimestamp = true
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, raw)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
		}
	}
	return result, nil
}

func formatSpecialFloat(value float64) string {
	if math.IsNaN(value) {
		return "NaN"
	}
	if math.IsInf(value, 1) {
		return "+Inf"
	}
	return "-Inf"
}
