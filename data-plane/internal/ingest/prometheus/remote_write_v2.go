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
	maxWriteSymbols   = 200000
	maxHistogramItems = 200000
)

// DecodeWriteRequestV2 解码 Snappy 压缩的 Prometheus Remote Write 2.0 Request（符号表 + 样本/原生直方图）。
func DecodeWriteRequestV2(compressed []byte) ([]Sample, error) {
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
	return parseWriteRequestV2(raw)
}

func parseWriteRequestV2(raw []byte) ([]Sample, error) {
	symbols := make([]string, 0)
	seriesPayloads := make([][]byte, 0)
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, fmt.Errorf("prometheus: invalid write request v2 tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 4:
			if wireType != protowire.BytesType {
				return nil, errors.New("prometheus: v2 symbol must be length-delimited")
			}
			value, consumed := protowire.ConsumeBytes(remaining)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
			if len(symbols) >= maxWriteSymbols {
				return nil, errors.New("prometheus: too many symbols in remote write v2 request")
			}
			symbols = append(symbols, string(value))
		case 5:
			if wireType != protowire.BytesType {
				return nil, errors.New("prometheus: v2 timeseries must be length-delimited")
			}
			value, consumed := protowire.ConsumeBytes(remaining)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
			if len(seriesPayloads) >= maxWriteSamples {
				return nil, errors.New("prometheus: too many series in remote write v2 request")
			}
			seriesPayloads = append(seriesPayloads, value)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	samples := make([]Sample, 0)
	for _, payload := range seriesPayloads {
		series, err := parseTimeSeriesV2(payload, symbols)
		if err != nil {
			return nil, err
		}
		if len(samples)+len(series) > maxWriteSamples {
			return nil, errors.New("prometheus: too many samples in remote write v2 request")
		}
		samples = append(samples, series...)
	}
	return samples, nil
}

type v2Metadata struct {
	metricType string
	helpRef    uint32
	hasHelpRef bool
	unitRef    uint32
	hasUnitRef bool
}

func parseTimeSeriesV2(raw []byte, symbols []string) ([]Sample, error) {
	labelRefs := make([]uint32, 0)
	samplePayloads := make([][]byte, 0)
	histogramPayloads := make([][]byte, 0)
	metadata := v2Metadata{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, fmt.Errorf("prometheus: invalid v2 timeseries tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			values, consumed, err := consumeRepeatedUint32(remaining, wireType)
			if err != nil {
				return nil, err
			}
			remaining = remaining[consumed:]
			labelRefs = append(labelRefs, values...)
			if len(labelRefs) > maxLabelsPerSeries*2 {
				return nil, errors.New("prometheus: too many label refs in remote write v2 timeseries")
			}
		case 2:
			if wireType != protowire.BytesType {
				return nil, errors.New("prometheus: v2 sample must be length-delimited")
			}
			value, consumed := protowire.ConsumeBytes(remaining)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
			samplePayloads = append(samplePayloads, value)
		case 3:
			if wireType != protowire.BytesType {
				return nil, errors.New("prometheus: v2 histogram must be length-delimited")
			}
			value, consumed := protowire.ConsumeBytes(remaining)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
			histogramPayloads = append(histogramPayloads, value)
		case 5:
			if wireType != protowire.BytesType {
				return nil, errors.New("prometheus: v2 metadata must be length-delimited")
			}
			value, consumed := protowire.ConsumeBytes(remaining)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
			parsed, err := parseMetadataV2(value)
			if err != nil {
				return nil, err
			}
			metadata = parsed
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	if len(labelRefs)%2 != 0 {
		return nil, errors.New("prometheus: v2 labels_refs length must be even")
	}
	if len(labelRefs)/2 > maxLabelsPerSeries {
		return nil, errors.New("prometheus: too many labels in remote write v2 timeseries")
	}
	labels := make(map[string]string, len(labelRefs)/2)
	for index := 0; index < len(labelRefs); index += 2 {
		name, err := symbolAt(symbols, labelRefs[index])
		if err != nil {
			return nil, fmt.Errorf("prometheus: v2 label name ref: %w", err)
		}
		value, err := symbolAt(symbols, labelRefs[index+1])
		if err != nil {
			return nil, fmt.Errorf("prometheus: v2 label value ref: %w", err)
		}
		if !validLabelName(name) {
			return nil, fmt.Errorf("prometheus: invalid v2 label name %q", name)
		}
		if _, exists := labels[name]; exists {
			return nil, fmt.Errorf("prometheus: duplicate label %q", name)
		}
		labels[name] = value
	}
	metric := labels["__name__"]
	if metric == "" || !validMetricName(metric) {
		return nil, fmt.Errorf("prometheus: missing or invalid __name__ label %q", metric)
	}
	delete(labels, "__name__")
	helpText, err := optionalSymbol(symbols, metadata.helpRef, metadata.hasHelpRef)
	if err != nil {
		return nil, fmt.Errorf("prometheus: v2 help ref: %w", err)
	}
	unitText, err := optionalSymbol(symbols, metadata.unitRef, metadata.hasUnitRef)
	if err != nil {
		return nil, fmt.Errorf("prometheus: v2 unit ref: %w", err)
	}
	if len(samplePayloads) > 0 && len(histogramPayloads) > 0 {
		return nil, errors.New("prometheus: v2 timeseries must not mix samples and histograms")
	}
	if len(histogramPayloads) > maxHistogramItems {
		return nil, errors.New("prometheus: too many histograms in remote write v2 timeseries")
	}
	result := make([]Sample, 0, len(samplePayloads)+len(histogramPayloads))
	for _, payload := range samplePayloads {
		parsed, err := parseSampleV2(payload)
		if err != nil {
			return nil, err
		}
		copied := copyLabels(labels)
		sample := Sample{
			Metric: metric, Labels: copied, Value: parsed.value,
			Help: helpText, Unit: unitText, MetricType: metadata.metricType,
		}
		if math.IsNaN(parsed.value) || math.IsInf(parsed.value, 0) {
			sample.ValueText = formatSpecialFloat(parsed.value)
		} else {
			sample.ValueText = strconv.FormatFloat(parsed.value, 'g', -1, 64)
		}
		if parsed.hasTimestamp {
			sample.Timestamp = time.UnixMilli(parsed.timestampMS).UTC()
			sample.HasTimestamp = true
		}
		if parsed.startTimestampMS != 0 {
			sample.StartTimestamp = time.UnixMilli(parsed.startTimestampMS).UTC()
			sample.HasStartTimestamp = true
		}
		result = append(result, sample)
	}
	for _, payload := range histogramPayloads {
		histogram, err := parseHistogramV2(payload)
		if err != nil {
			return nil, err
		}
		sample := Sample{
			Metric: metric, Labels: copyLabels(labels),
			Help: helpText, Unit: unitText, MetricType: metadata.metricType,
			Histogram: histogram,
		}
		if histogram.HasTimestamp {
			sample.Timestamp = histogram.Timestamp
			sample.HasTimestamp = true
		}
		result = append(result, sample)
	}
	return result, nil
}

type v2Sample struct {
	value            float64
	timestampMS      int64
	hasTimestamp     bool
	startTimestampMS int64
}

func parseSampleV2(raw []byte) (v2Sample, error) {
	result := v2Sample{}
	for len(raw) > 0 {
		number, wireType, length := protowire.ConsumeTag(raw)
		if length < 0 {
			return result, fmt.Errorf("prometheus: invalid v2 sample tag: %w", protowire.ParseError(length))
		}
		raw = raw[length:]
		switch number {
		case 1:
			if wireType != protowire.Fixed64Type {
				return result, errors.New("prometheus: v2 sample value must be fixed64")
			}
			bits, consumed := protowire.ConsumeFixed64(raw)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.value = math.Float64frombits(bits)
		case 2:
			if wireType != protowire.VarintType {
				return result, errors.New("prometheus: v2 sample timestamp must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.timestampMS = int64(value)
			result.hasTimestamp = true
		case 3:
			if wireType != protowire.VarintType {
				return result, errors.New("prometheus: v2 sample start_timestamp must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.startTimestampMS = int64(value)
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

func parseMetadataV2(raw []byte) (v2Metadata, error) {
	result := v2Metadata{}
	for len(raw) > 0 {
		number, wireType, length := protowire.ConsumeTag(raw)
		if length < 0 {
			return result, fmt.Errorf("prometheus: invalid v2 metadata tag: %w", protowire.ParseError(length))
		}
		raw = raw[length:]
		switch number {
		case 1:
			if wireType != protowire.VarintType {
				return result, errors.New("prometheus: v2 metadata type must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.metricType = metricTypeName(value)
		case 3:
			if wireType != protowire.VarintType {
				return result, errors.New("prometheus: v2 metadata help_ref must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.helpRef = uint32(value)
			result.hasHelpRef = true
		case 4:
			if wireType != protowire.VarintType {
				return result, errors.New("prometheus: v2 metadata unit_ref must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.unitRef = uint32(value)
			result.hasUnitRef = true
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

func parseHistogramV2(raw []byte) (*HistogramSample, error) {
	result := &HistogramSample{}
	for len(raw) > 0 {
		number, wireType, length := protowire.ConsumeTag(raw)
		if length < 0 {
			return nil, fmt.Errorf("prometheus: invalid v2 histogram tag: %w", protowire.ParseError(length))
		}
		raw = raw[length:]
		switch number {
		case 1:
			if wireType != protowire.VarintType {
				return nil, errors.New("prometheus: v2 histogram count_int must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.Count = value
			result.CountIsFloat = false
		case 2:
			if wireType != protowire.Fixed64Type {
				return nil, errors.New("prometheus: v2 histogram count_float must be fixed64")
			}
			bits, consumed := protowire.ConsumeFixed64(raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.CountFloat = math.Float64frombits(bits)
			result.CountIsFloat = true
		case 3:
			value, consumed, err := consumeFixed64(raw, wireType)
			if err != nil {
				return nil, fmt.Errorf("prometheus: v2 histogram sum: %w", err)
			}
			raw = raw[consumed:]
			result.Sum = math.Float64frombits(value)
		case 4:
			if wireType != protowire.VarintType {
				return nil, errors.New("prometheus: v2 histogram schema must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.Schema = int32(protowire.DecodeZigZag(value))
		case 5:
			value, consumed, err := consumeFixed64(raw, wireType)
			if err != nil {
				return nil, fmt.Errorf("prometheus: v2 histogram zero_threshold: %w", err)
			}
			raw = raw[consumed:]
			result.ZeroThreshold = math.Float64frombits(value)
		case 6:
			if wireType != protowire.VarintType {
				return nil, errors.New("prometheus: v2 histogram zero_count_int must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.ZeroCount = value
			result.ZeroIsFloat = false
		case 7:
			value, consumed, err := consumeFixed64(raw, wireType)
			if err != nil {
				return nil, fmt.Errorf("prometheus: v2 histogram zero_count_float: %w", err)
			}
			raw = raw[consumed:]
			result.ZeroCountFloat = math.Float64frombits(value)
			result.ZeroIsFloat = true
		case 8:
			value, consumed, err := consumeBytes(raw, wireType)
			if err != nil {
				return nil, fmt.Errorf("prometheus: v2 histogram negative_spans: %w", err)
			}
			raw = raw[consumed:]
			span, err := parseBucketSpan(value)
			if err != nil {
				return nil, err
			}
			result.NegativeSpans = append(result.NegativeSpans, span)
		case 9:
			values, consumed, err := consumeRepeatedSint64(raw, wireType)
			if err != nil {
				return nil, err
			}
			raw = raw[consumed:]
			result.NegativeDeltas = append(result.NegativeDeltas, values...)
		case 10:
			values, consumed, err := consumeRepeatedDouble(raw, wireType)
			if err != nil {
				return nil, err
			}
			raw = raw[consumed:]
			result.NegativeCounts = append(result.NegativeCounts, values...)
		case 11:
			value, consumed, err := consumeBytes(raw, wireType)
			if err != nil {
				return nil, fmt.Errorf("prometheus: v2 histogram positive_spans: %w", err)
			}
			raw = raw[consumed:]
			span, err := parseBucketSpan(value)
			if err != nil {
				return nil, err
			}
			result.PositiveSpans = append(result.PositiveSpans, span)
		case 12:
			values, consumed, err := consumeRepeatedSint64(raw, wireType)
			if err != nil {
				return nil, err
			}
			raw = raw[consumed:]
			result.PositiveDeltas = append(result.PositiveDeltas, values...)
		case 13:
			values, consumed, err := consumeRepeatedDouble(raw, wireType)
			if err != nil {
				return nil, err
			}
			raw = raw[consumed:]
			result.PositiveCounts = append(result.PositiveCounts, values...)
		case 14:
			if wireType != protowire.VarintType {
				return nil, errors.New("prometheus: v2 histogram reset_hint must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.ResetHint = int32(value)
		case 15:
			if wireType != protowire.VarintType {
				return nil, errors.New("prometheus: v2 histogram timestamp must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			result.Timestamp = time.UnixMilli(int64(value)).UTC()
			result.HasTimestamp = true
		case 16:
			values, consumed, err := consumeRepeatedDouble(raw, wireType)
			if err != nil {
				return nil, err
			}
			raw = raw[consumed:]
			result.CustomValues = append(result.CustomValues, values...)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, raw)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
		}
		if len(result.NegativeDeltas)+len(result.NegativeCounts)+
			len(result.PositiveDeltas)+len(result.PositiveCounts) > maxHistogramItems {
			return nil, errors.New("prometheus: too many histogram buckets")
		}
	}
	if err := validateHistogramSpans("negative", result.NegativeSpans, len(result.NegativeDeltas), len(result.NegativeCounts)); err != nil {
		return nil, err
	}
	if err := validateHistogramSpans("positive", result.PositiveSpans, len(result.PositiveDeltas), len(result.PositiveCounts)); err != nil {
		return nil, err
	}
	return result, nil
}

func parseBucketSpan(raw []byte) (BucketSpan, error) {
	span := BucketSpan{}
	for len(raw) > 0 {
		number, wireType, length := protowire.ConsumeTag(raw)
		if length < 0 {
			return span, fmt.Errorf("prometheus: invalid v2 bucket span tag: %w", protowire.ParseError(length))
		}
		raw = raw[length:]
		switch number {
		case 1:
			if wireType != protowire.VarintType {
				return span, errors.New("prometheus: v2 bucket span offset must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return span, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			span.Offset = int32(protowire.DecodeZigZag(value))
		case 2:
			if wireType != protowire.VarintType {
				return span, errors.New("prometheus: v2 bucket span length must be varint")
			}
			value, consumed := protowire.ConsumeVarint(raw)
			if consumed < 0 {
				return span, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
			span.Length = uint32(value)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, raw)
			if consumed < 0 {
				return span, protowire.ParseError(consumed)
			}
			raw = raw[consumed:]
		}
	}
	return span, nil
}

func validateHistogramSpans(side string, spans []BucketSpan, deltaCount, countCount int) error {
	if len(spans) == 0 {
		return nil
	}
	total := 0
	for _, span := range spans {
		total += int(span.Length)
		if total > maxHistogramItems {
			return fmt.Errorf("prometheus: v2 %s histogram spans exceed limit", side)
		}
	}
	if deltaCount > 0 && deltaCount != total {
		return fmt.Errorf("prometheus: v2 %s histogram deltas length %d does not match spans %d", side, deltaCount, total)
	}
	if countCount > 0 && countCount != total {
		return fmt.Errorf("prometheus: v2 %s histogram counts length %d does not match spans %d", side, countCount, total)
	}
	return nil
}

func symbolAt(symbols []string, ref uint32) (string, error) {
	if int(ref) >= len(symbols) {
		return "", fmt.Errorf("symbol ref %d out of range %d", ref, len(symbols))
	}
	return symbols[ref], nil
}

func optionalSymbol(symbols []string, ref uint32, present bool) (string, error) {
	if !present {
		return "", nil
	}
	return symbolAt(symbols, ref)
}

func metricTypeName(value uint64) string {
	switch value {
	case 1:
		return "counter"
	case 2:
		return "gauge"
	case 3:
		return "histogram"
	case 4:
		return "gaugehistogram"
	case 5:
		return "summary"
	case 6:
		return "info"
	case 7:
		return "stateset"
	default:
		return ""
	}
}

func copyLabels(labels map[string]string) map[string]string {
	copied := make(map[string]string, len(labels))
	for key, value := range labels {
		copied[key] = value
	}
	return copied
}

func consumeBytes(raw []byte, wireType protowire.Type) ([]byte, int, error) {
	if wireType != protowire.BytesType {
		return nil, 0, errors.New("field must be length-delimited")
	}
	value, consumed := protowire.ConsumeBytes(raw)
	if consumed < 0 {
		return nil, 0, protowire.ParseError(consumed)
	}
	return value, consumed, nil
}

func consumeFixed64(raw []byte, wireType protowire.Type) (uint64, int, error) {
	if wireType != protowire.Fixed64Type {
		return 0, 0, errors.New("field must be fixed64")
	}
	value, consumed := protowire.ConsumeFixed64(raw)
	if consumed < 0 {
		return 0, 0, protowire.ParseError(consumed)
	}
	return value, consumed, nil
}

func consumeRepeatedUint32(raw []byte, wireType protowire.Type) ([]uint32, int, error) {
	if wireType == protowire.VarintType {
		value, consumed := protowire.ConsumeVarint(raw)
		if consumed < 0 {
			return nil, 0, protowire.ParseError(consumed)
		}
		if value > math.MaxUint32 {
			return nil, 0, errors.New("prometheus: uint32 field exceeds range")
		}
		return []uint32{uint32(value)}, consumed, nil
	}
	if wireType != protowire.BytesType {
		return nil, 0, errors.New("prometheus: repeated uint32 field has invalid wire type")
	}
	value, consumed := protowire.ConsumeBytes(raw)
	if consumed < 0 {
		return nil, 0, protowire.ParseError(consumed)
	}
	result := make([]uint32, 0, len(value))
	for len(value) > 0 {
		item, size := protowire.ConsumeVarint(value)
		if size < 0 {
			return nil, 0, protowire.ParseError(size)
		}
		if item > math.MaxUint32 {
			return nil, 0, errors.New("prometheus: uint32 field exceeds range")
		}
		value = value[size:]
		result = append(result, uint32(item))
	}
	return result, consumed, nil
}

func consumeRepeatedSint64(raw []byte, wireType protowire.Type) ([]int64, int, error) {
	decode := func(value uint64) int64 { return int64(protowire.DecodeZigZag(value)) }
	if wireType == protowire.VarintType {
		value, consumed := protowire.ConsumeVarint(raw)
		if consumed < 0 {
			return nil, 0, protowire.ParseError(consumed)
		}
		return []int64{decode(value)}, consumed, nil
	}
	if wireType != protowire.BytesType {
		return nil, 0, errors.New("prometheus: repeated sint64 field has invalid wire type")
	}
	value, consumed := protowire.ConsumeBytes(raw)
	if consumed < 0 {
		return nil, 0, protowire.ParseError(consumed)
	}
	result := make([]int64, 0)
	for len(value) > 0 {
		item, size := protowire.ConsumeVarint(value)
		if size < 0 {
			return nil, 0, protowire.ParseError(size)
		}
		value = value[size:]
		result = append(result, decode(item))
		if len(result) > maxHistogramItems {
			return nil, 0, errors.New("prometheus: too many repeated values")
		}
	}
	return result, consumed, nil
}

func consumeRepeatedDouble(raw []byte, wireType protowire.Type) ([]float64, int, error) {
	if wireType == protowire.Fixed64Type {
		value, consumed := protowire.ConsumeFixed64(raw)
		if consumed < 0 {
			return nil, 0, protowire.ParseError(consumed)
		}
		return []float64{math.Float64frombits(value)}, consumed, nil
	}
	if wireType != protowire.BytesType {
		return nil, 0, errors.New("prometheus: repeated double field has invalid wire type")
	}
	value, consumed := protowire.ConsumeBytes(raw)
	if consumed < 0 {
		return nil, 0, protowire.ParseError(consumed)
	}
	if len(value)%8 != 0 {
		return nil, 0, errors.New("prometheus: packed double field length must be a multiple of 8")
	}
	result := make([]float64, 0, len(value)/8)
	for len(value) >= 8 {
		bits, size := protowire.ConsumeFixed64(value)
		if size < 0 {
			return nil, 0, protowire.ParseError(size)
		}
		value = value[size:]
		result = append(result, math.Float64frombits(bits))
	}
	return result, consumed, nil
}
