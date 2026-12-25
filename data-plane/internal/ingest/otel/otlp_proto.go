package otel

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"

	"google.golang.org/protobuf/encoding/protowire"
)

const maxOTLPProtoItems = 100000

// DecodeLogsProtobuf 解析 OTLP/HTTP Protobuf ExportLogsServiceRequest，并映射为与 JSON 等价的请求结构。
func DecodeLogsProtobuf(body []byte) (ExportLogsRequest, error) {
	var request ExportLogsRequest
	if len(body) == 0 {
		return request, errors.New("otel: empty protobuf body")
	}
	items := 0
	remaining := body
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return request, fmt.Errorf("otel: invalid logs request tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return request, fmt.Errorf("otel: logs resource_logs: %w", err)
			}
			remaining = remaining[consumed:]
			resourceLogs, count, err := decodeResourceLogs(value, maxOTLPProtoItems-items)
			if err != nil {
				return request, err
			}
			items += count
			request.ResourceLogs = append(request.ResourceLogs, resourceLogs)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return request, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return request, nil
}

// DecodeMetricsProtobuf 解析 OTLP/HTTP Protobuf ExportMetricsServiceRequest，并映射为与 JSON 等价的请求结构。
func DecodeMetricsProtobuf(body []byte) (ExportMetricsRequest, error) {
	var request ExportMetricsRequest
	if len(body) == 0 {
		return request, errors.New("otel: empty protobuf body")
	}
	items := 0
	remaining := body
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return request, fmt.Errorf("otel: invalid metrics request tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return request, fmt.Errorf("otel: metrics resource_metrics: %w", err)
			}
			remaining = remaining[consumed:]
			resourceMetrics, count, err := decodeResourceMetrics(value, maxOTLPProtoItems-items)
			if err != nil {
				return request, err
			}
			items += count
			request.ResourceMetrics = append(request.ResourceMetrics, resourceMetrics)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return request, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return request, nil
}

func decodeResourceLogs(raw []byte, remainingItems int) (ResourceLogs, int, error) {
	result := ResourceLogs{}
	items := 0
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, 0, fmt.Errorf("otel: invalid resource_logs tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: resource: %w", err)
			}
			remaining = remaining[consumed:]
			resource, err := decodeResource(value)
			if err != nil {
				return result, 0, err
			}
			result.Resource = resource
		case 2:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: scope_logs: %w", err)
			}
			remaining = remaining[consumed:]
			scopeLogs, count, err := decodeScopeLogs(value, remainingItems-items)
			if err != nil {
				return result, 0, err
			}
			items += count
			result.ScopeLogs = append(result.ScopeLogs, scopeLogs)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, 0, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, items, nil
}

func decodeScopeLogs(raw []byte, remainingItems int) (ScopeLogs, int, error) {
	result := ScopeLogs{}
	items := 0
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, 0, fmt.Errorf("otel: invalid scope_logs tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: instrumentation scope: %w", err)
			}
			remaining = remaining[consumed:]
			scope, err := decodeScope(value)
			if err != nil {
				return result, 0, err
			}
			result.Scope = scope
		case 2:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: log record: %w", err)
			}
			remaining = remaining[consumed:]
			if items >= remainingItems {
				return result, 0, errors.New("otel: too many OTLP log records")
			}
			record, err := decodeLogRecord(value)
			if err != nil {
				return result, 0, err
			}
			items++
			result.LogRecords = append(result.LogRecords, record)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, 0, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, items, nil
}

func decodeLogRecord(raw []byte) (LogRecord, error) {
	result := LogRecord{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, fmt.Errorf("otel: invalid log record tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: log time_unix_nano: %w", err)
			}
			remaining = remaining[consumed:]
			result.TimeUnixNano = Uint64(value)
		case 11:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: log observed_time_unix_nano: %w", err)
			}
			remaining = remaining[consumed:]
			result.ObservedTimeUnixNano = Uint64(value)
		case 2:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: log severity_number: %w", err)
			}
			remaining = remaining[consumed:]
			result.SeverityNumber = int(value)
		case 3:
			value, consumed, err := consumeString(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: log severity_text: %w", err)
			}
			remaining = remaining[consumed:]
			result.SeverityText = value
		case 5:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: log body: %w", err)
			}
			remaining = remaining[consumed:]
			body, err := decodeAnyValue(value)
			if err != nil {
				return result, err
			}
			result.Body = body
		case 6:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: log attribute: %w", err)
			}
			remaining = remaining[consumed:]
			attribute, err := decodeKeyValue(value)
			if err != nil {
				return result, err
			}
			result.Attributes = append(result.Attributes, attribute)
		case 8:
			value, consumed, err := consumeFixed32(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: log flags: %w", err)
			}
			remaining = remaining[consumed:]
			result.Flags = value
		case 9:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: log trace_id: %w", err)
			}
			remaining = remaining[consumed:]
			result.TraceID = hex.EncodeToString(value)
		case 10:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: log span_id: %w", err)
			}
			remaining = remaining[consumed:]
			result.SpanID = hex.EncodeToString(value)
		case 12:
			value, consumed, err := consumeString(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: log event_name: %w", err)
			}
			remaining = remaining[consumed:]
			result.EventName = value
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, nil
}

func decodeResourceMetrics(raw []byte, remainingItems int) (ResourceMetrics, int, error) {
	result := ResourceMetrics{}
	items := 0
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, 0, fmt.Errorf("otel: invalid resource_metrics tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: resource: %w", err)
			}
			remaining = remaining[consumed:]
			resource, err := decodeResource(value)
			if err != nil {
				return result, 0, err
			}
			result.Resource = resource
		case 2:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: scope_metrics: %w", err)
			}
			remaining = remaining[consumed:]
			scopeMetrics, count, err := decodeScopeMetrics(value, remainingItems-items)
			if err != nil {
				return result, 0, err
			}
			items += count
			result.ScopeMetrics = append(result.ScopeMetrics, scopeMetrics)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, 0, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, items, nil
}

func decodeScopeMetrics(raw []byte, remainingItems int) (ScopeMetrics, int, error) {
	result := ScopeMetrics{}
	items := 0
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, 0, fmt.Errorf("otel: invalid scope_metrics tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: instrumentation scope: %w", err)
			}
			remaining = remaining[consumed:]
			scope, err := decodeScope(value)
			if err != nil {
				return result, 0, err
			}
			result.Scope = scope
		case 2:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: metric: %w", err)
			}
			remaining = remaining[consumed:]
			metric, points, err := decodeMetric(value, remainingItems-items)
			if err != nil {
				return result, 0, err
			}
			items += points
			result.Metrics = append(result.Metrics, metric)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, 0, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, items, nil
}

func decodeMetric(raw []byte, remainingItems int) (Metric, int, error) {
	result := Metric{}
	items := 0
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, 0, fmt.Errorf("otel: invalid metric tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeString(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: metric name: %w", err)
			}
			remaining = remaining[consumed:]
			result.Name = value
		case 2:
			value, consumed, err := consumeString(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: metric description: %w", err)
			}
			remaining = remaining[consumed:]
			result.Description = value
		case 3:
			value, consumed, err := consumeString(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: metric unit: %w", err)
			}
			remaining = remaining[consumed:]
			result.Unit = value
		case 5:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: gauge: %w", err)
			}
			remaining = remaining[consumed:]
			if items >= remainingItems {
				return result, 0, errors.New("otel: too many OTLP metric points")
			}
			gauge, count, err := decodeGauge(value, remainingItems-items)
			if err != nil {
				return result, 0, err
			}
			items += count
			result.Gauge = gauge
		case 7:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: sum: %w", err)
			}
			remaining = remaining[consumed:]
			if items >= remainingItems {
				return result, 0, errors.New("otel: too many OTLP metric points")
			}
			sum, count, err := decodeSum(value, remainingItems-items)
			if err != nil {
				return result, 0, err
			}
			items += count
			result.Sum = sum
		case 9:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: histogram: %w", err)
			}
			remaining = remaining[consumed:]
			if items >= remainingItems {
				return result, 0, errors.New("otel: too many OTLP metric points")
			}
			histogram, count, err := decodeHistogram(value, remainingItems-items)
			if err != nil {
				return result, 0, err
			}
			items += count
			result.Histogram = histogram
		case 10:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: exponential_histogram: %w", err)
			}
			remaining = remaining[consumed:]
			if items >= remainingItems {
				return result, 0, errors.New("otel: too many OTLP metric points")
			}
			histogram, count, err := decodeExponentialHistogram(value, remainingItems-items)
			if err != nil {
				return result, 0, err
			}
			items += count
			result.ExponentialHistogram = histogram
		case 11:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, 0, fmt.Errorf("otel: summary: %w", err)
			}
			remaining = remaining[consumed:]
			if items >= remainingItems {
				return result, 0, errors.New("otel: too many OTLP metric points")
			}
			summary, count, err := decodeSummary(value, remainingItems-items)
			if err != nil {
				return result, 0, err
			}
			items += count
			result.Summary = summary
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, 0, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, items, nil
}

func decodeGauge(raw []byte, remainingItems int) (*Gauge, int, error) {
	result := &Gauge{}
	items := 0
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, 0, fmt.Errorf("otel: invalid gauge tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		if number == 1 {
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return nil, 0, fmt.Errorf("otel: gauge data point: %w", err)
			}
			remaining = remaining[consumed:]
			if items >= remainingItems {
				return nil, 0, errors.New("otel: too many OTLP metric points")
			}
			point, err := decodeNumberDataPoint(value)
			if err != nil {
				return nil, 0, err
			}
			items++
			result.DataPoints = append(result.DataPoints, point)
			continue
		}
		consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
		if consumed < 0 {
			return nil, 0, protowire.ParseError(consumed)
		}
		remaining = remaining[consumed:]
	}
	return result, items, nil
}

func decodeSum(raw []byte, remainingItems int) (*Sum, int, error) {
	result := &Sum{}
	items := 0
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, 0, fmt.Errorf("otel: invalid sum tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return nil, 0, fmt.Errorf("otel: sum data point: %w", err)
			}
			remaining = remaining[consumed:]
			if items >= remainingItems {
				return nil, 0, errors.New("otel: too many OTLP metric points")
			}
			point, err := decodeNumberDataPoint(value)
			if err != nil {
				return nil, 0, err
			}
			items++
			result.DataPoints = append(result.DataPoints, point)
		case 2:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return nil, 0, fmt.Errorf("otel: sum temporality: %w", err)
			}
			remaining = remaining[consumed:]
			result.AggregationTemporality = int(value)
		case 3:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return nil, 0, fmt.Errorf("otel: sum monotonic: %w", err)
			}
			remaining = remaining[consumed:]
			result.IsMonotonic = value != 0
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return nil, 0, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, items, nil
}

func decodeNumberDataPoint(raw []byte) (NumberDataPoint, error) {
	result := NumberDataPoint{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, fmt.Errorf("otel: invalid number data point tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 7:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: number data point attribute: %w", err)
			}
			remaining = remaining[consumed:]
			attribute, err := decodeKeyValue(value)
			if err != nil {
				return result, err
			}
			result.Attributes = append(result.Attributes, attribute)
		case 2:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: number data point start_time: %w", err)
			}
			remaining = remaining[consumed:]
			result.StartTimeUnixNano = Uint64(value)
		case 3:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: number data point time: %w", err)
			}
			remaining = remaining[consumed:]
			result.TimeUnixNano = Uint64(value)
		case 4:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: number data point as_double: %w", err)
			}
			remaining = remaining[consumed:]
			converted := Double(math.Float64frombits(value))
			result.AsDouble = &converted
			result.AsInt = nil
		case 6:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: number data point as_int: %w", err)
			}
			remaining = remaining[consumed:]
			converted := Int64(int64(value))
			result.AsInt = &converted
			result.AsDouble = nil
		case 8:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: number data point flags: %w", err)
			}
			remaining = remaining[consumed:]
			result.Flags = uint32(value)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, nil
}

func decodeHistogram(raw []byte, remainingItems int) (*Histogram, int, error) {
	result := &Histogram{}
	items := 0
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, 0, fmt.Errorf("otel: invalid histogram tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return nil, 0, fmt.Errorf("otel: histogram data point: %w", err)
			}
			remaining = remaining[consumed:]
			if items >= remainingItems {
				return nil, 0, errors.New("otel: too many OTLP metric points")
			}
			point, err := decodeHistogramDataPoint(value)
			if err != nil {
				return nil, 0, err
			}
			items++
			result.DataPoints = append(result.DataPoints, point)
		case 2:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return nil, 0, fmt.Errorf("otel: histogram temporality: %w", err)
			}
			remaining = remaining[consumed:]
			result.AggregationTemporality = int(value)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return nil, 0, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, items, nil
}

func decodeHistogramDataPoint(raw []byte) (HistogramDataPoint, error) {
	result := HistogramDataPoint{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, fmt.Errorf("otel: invalid histogram data point tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 9:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: histogram data point attribute: %w", err)
			}
			remaining = remaining[consumed:]
			attribute, err := decodeKeyValue(value)
			if err != nil {
				return result, err
			}
			result.Attributes = append(result.Attributes, attribute)
		case 2:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: histogram data point start_time: %w", err)
			}
			remaining = remaining[consumed:]
			result.StartTimeUnixNano = Uint64(value)
		case 3:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: histogram data point time: %w", err)
			}
			remaining = remaining[consumed:]
			result.TimeUnixNano = Uint64(value)
		case 4:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: histogram data point count: %w", err)
			}
			remaining = remaining[consumed:]
			result.Count = Uint64(value)
		case 5:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: histogram data point sum: %w", err)
			}
			remaining = remaining[consumed:]
			converted := Double(math.Float64frombits(value))
			result.Sum = &converted
		case 6:
			values, consumed, err := consumeRepeatedFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: histogram bucket_counts: %w", err)
			}
			remaining = remaining[consumed:]
			for _, value := range values {
				result.BucketCounts = append(result.BucketCounts, Uint64(value))
			}
		case 7:
			values, consumed, err := consumeRepeatedDouble(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: histogram explicit_bounds: %w", err)
			}
			remaining = remaining[consumed:]
			for _, value := range values {
				result.ExplicitBounds = append(result.ExplicitBounds, Double(value))
			}
		case 10:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: histogram data point flags: %w", err)
			}
			remaining = remaining[consumed:]
			result.Flags = uint32(value)
		case 11:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: histogram data point min: %w", err)
			}
			remaining = remaining[consumed:]
			converted := Double(math.Float64frombits(value))
			result.Min = &converted
		case 12:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: histogram data point max: %w", err)
			}
			remaining = remaining[consumed:]
			converted := Double(math.Float64frombits(value))
			result.Max = &converted
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, nil
}

func decodeExponentialHistogram(raw []byte, remainingItems int) (*ExponentialHistogram, int, error) {
	result := &ExponentialHistogram{}
	items := 0
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, 0, fmt.Errorf("otel: invalid exponential histogram tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return nil, 0, fmt.Errorf("otel: exponential histogram data point: %w", err)
			}
			remaining = remaining[consumed:]
			if items >= remainingItems {
				return nil, 0, errors.New("otel: too many OTLP metric points")
			}
			point, err := decodeExponentialHistogramDataPoint(value)
			if err != nil {
				return nil, 0, err
			}
			items++
			result.DataPoints = append(result.DataPoints, point)
		case 2:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return nil, 0, fmt.Errorf("otel: exponential histogram temporality: %w", err)
			}
			remaining = remaining[consumed:]
			result.AggregationTemporality = int(value)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return nil, 0, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, items, nil
}

func decodeExponentialHistogramDataPoint(raw []byte) (ExponentialHistogramDataPoint, error) {
	result := ExponentialHistogramDataPoint{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, fmt.Errorf("otel: invalid exponential histogram data point tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram data point attribute: %w", err)
			}
			remaining = remaining[consumed:]
			attribute, err := decodeKeyValue(value)
			if err != nil {
				return result, err
			}
			result.Attributes = append(result.Attributes, attribute)
		case 2:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram data point start_time: %w", err)
			}
			remaining = remaining[consumed:]
			result.StartTimeUnixNano = Uint64(value)
		case 3:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram data point time: %w", err)
			}
			remaining = remaining[consumed:]
			result.TimeUnixNano = Uint64(value)
		case 4:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram data point count: %w", err)
			}
			remaining = remaining[consumed:]
			result.Count = Uint64(value)
		case 5:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram data point sum: %w", err)
			}
			remaining = remaining[consumed:]
			converted := Double(math.Float64frombits(value))
			result.Sum = &converted
		case 6:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram scale: %w", err)
			}
			remaining = remaining[consumed:]
			result.Scale = int32(protowire.DecodeZigZag(value))
		case 7:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram zero_count: %w", err)
			}
			remaining = remaining[consumed:]
			result.ZeroCount = Uint64(value)
		case 8:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram positive buckets: %w", err)
			}
			remaining = remaining[consumed:]
			buckets, err := decodeBuckets(value)
			if err != nil {
				return result, err
			}
			result.Positive = buckets
		case 9:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram negative buckets: %w", err)
			}
			remaining = remaining[consumed:]
			buckets, err := decodeBuckets(value)
			if err != nil {
				return result, err
			}
			result.Negative = buckets
		case 10:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram data point flags: %w", err)
			}
			remaining = remaining[consumed:]
			result.Flags = uint32(value)
		case 12:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram data point min: %w", err)
			}
			remaining = remaining[consumed:]
			converted := Double(math.Float64frombits(value))
			result.Min = &converted
		case 13:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: exponential histogram data point max: %w", err)
			}
			remaining = remaining[consumed:]
			converted := Double(math.Float64frombits(value))
			result.Max = &converted
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, nil
}

func decodeBuckets(raw []byte) (*Buckets, error) {
	result := &Buckets{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, fmt.Errorf("otel: invalid exponential histogram buckets tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: exponential histogram bucket offset: %w", err)
			}
			remaining = remaining[consumed:]
			result.Offset = int32(protowire.DecodeZigZag(value))
		case 2:
			values, consumed, err := consumeRepeatedUint64(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: exponential histogram bucket_counts: %w", err)
			}
			remaining = remaining[consumed:]
			for _, value := range values {
				result.BucketCounts = append(result.BucketCounts, Uint64(value))
			}
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, nil
}

func decodeSummary(raw []byte, remainingItems int) (*Summary, int, error) {
	result := &Summary{}
	items := 0
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, 0, fmt.Errorf("otel: invalid summary tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		if number == 1 {
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return nil, 0, fmt.Errorf("otel: summary data point: %w", err)
			}
			remaining = remaining[consumed:]
			if items >= remainingItems {
				return nil, 0, errors.New("otel: too many OTLP metric points")
			}
			point, err := decodeSummaryDataPoint(value)
			if err != nil {
				return nil, 0, err
			}
			items++
			result.DataPoints = append(result.DataPoints, point)
			continue
		}
		consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
		if consumed < 0 {
			return nil, 0, protowire.ParseError(consumed)
		}
		remaining = remaining[consumed:]
	}
	return result, items, nil
}

func decodeSummaryDataPoint(raw []byte) (SummaryDataPoint, error) {
	result := SummaryDataPoint{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, fmt.Errorf("otel: invalid summary data point tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 7:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: summary data point attribute: %w", err)
			}
			remaining = remaining[consumed:]
			attribute, err := decodeKeyValue(value)
			if err != nil {
				return result, err
			}
			result.Attributes = append(result.Attributes, attribute)
		case 2:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: summary data point start_time: %w", err)
			}
			remaining = remaining[consumed:]
			result.StartTimeUnixNano = Uint64(value)
		case 3:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: summary data point time: %w", err)
			}
			remaining = remaining[consumed:]
			result.TimeUnixNano = Uint64(value)
		case 4:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: summary data point count: %w", err)
			}
			remaining = remaining[consumed:]
			result.Count = Uint64(value)
		case 5:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: summary data point sum: %w", err)
			}
			remaining = remaining[consumed:]
			result.Sum = math.Float64frombits(value)
		case 6:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: summary quantile value: %w", err)
			}
			remaining = remaining[consumed:]
			quantile, err := decodeQuantileValue(value)
			if err != nil {
				return result, err
			}
			result.QuantileValues = append(result.QuantileValues, quantile)
		case 8:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: summary data point flags: %w", err)
			}
			remaining = remaining[consumed:]
			result.Flags = uint32(value)
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, nil
}

func decodeQuantileValue(raw []byte) (QuantileValue, error) {
	result := QuantileValue{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, fmt.Errorf("otel: invalid quantile value tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: quantile: %w", err)
			}
			remaining = remaining[consumed:]
			result.Quantile = Double(math.Float64frombits(value))
		case 2:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: quantile value: %w", err)
			}
			remaining = remaining[consumed:]
			result.Value = Double(math.Float64frombits(value))
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, nil
}

func decodeResource(raw []byte) (*Resource, error) {
	result := &Resource{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, fmt.Errorf("otel: invalid resource tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		if number == 1 {
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: resource attribute: %w", err)
			}
			remaining = remaining[consumed:]
			attribute, err := decodeKeyValue(value)
			if err != nil {
				return nil, err
			}
			result.Attributes = append(result.Attributes, attribute)
			continue
		}
		consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
		if consumed < 0 {
			return nil, protowire.ParseError(consumed)
		}
		remaining = remaining[consumed:]
	}
	return result, nil
}

func decodeScope(raw []byte) (*Scope, error) {
	result := &Scope{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, fmt.Errorf("otel: invalid scope tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeString(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: scope name: %w", err)
			}
			remaining = remaining[consumed:]
			result.Name = value
		case 2:
			value, consumed, err := consumeString(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: scope version: %w", err)
			}
			remaining = remaining[consumed:]
			result.Version = value
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, nil
}

func decodeKeyValue(raw []byte) (KeyValue, error) {
	result := KeyValue{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return result, fmt.Errorf("otel: invalid key value tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeString(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: key value key: %w", err)
			}
			remaining = remaining[consumed:]
			result.Key = value
		case 2:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return result, fmt.Errorf("otel: key value value: %w", err)
			}
			remaining = remaining[consumed:]
			anyValue, err := decodeAnyValue(value)
			if err != nil {
				return result, err
			}
			result.Value = anyValue
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return result, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, nil
}

func decodeAnyValue(raw []byte) (*AnyValue, error) {
	result := &AnyValue{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, fmt.Errorf("otel: invalid any value tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		switch number {
		case 1:
			value, consumed, err := consumeString(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: any value string: %w", err)
			}
			remaining = remaining[consumed:]
			result = &AnyValue{StringValue: &value}
		case 2:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: any value bool: %w", err)
			}
			remaining = remaining[consumed:]
			converted := value != 0
			result = &AnyValue{BoolValue: &converted}
		case 3:
			value, consumed, err := consumeVarint(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: any value int: %w", err)
			}
			remaining = remaining[consumed:]
			converted := Int64(int64(value))
			result = &AnyValue{IntValue: &converted}
		case 4:
			value, consumed, err := consumeFixed64(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: any value double: %w", err)
			}
			remaining = remaining[consumed:]
			converted := Double(math.Float64frombits(value))
			result = &AnyValue{DoubleValue: &converted}
		case 5:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: any value array: %w", err)
			}
			remaining = remaining[consumed:]
			array, err := decodeArrayValue(value)
			if err != nil {
				return nil, err
			}
			result = &AnyValue{ArrayValue: array}
		case 6:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: any value kvlist: %w", err)
			}
			remaining = remaining[consumed:]
			kvlist, err := decodeKvlistValue(value)
			if err != nil {
				return nil, err
			}
			result = &AnyValue{KvlistValue: kvlist}
		case 7:
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: any value bytes: %w", err)
			}
			remaining = remaining[consumed:]
			result = &AnyValue{BytesValue: base64.StdEncoding.EncodeToString(value)}
		default:
			consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
			if consumed < 0 {
				return nil, protowire.ParseError(consumed)
			}
			remaining = remaining[consumed:]
		}
	}
	return result, nil
}

func decodeArrayValue(raw []byte) (*ArrayValue, error) {
	result := &ArrayValue{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, fmt.Errorf("otel: invalid array value tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		if number == 1 {
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: array value item: %w", err)
			}
			remaining = remaining[consumed:]
			item, err := decodeAnyValue(value)
			if err != nil {
				return nil, err
			}
			if len(result.Values) >= maxOTLPProtoItems {
				return nil, errors.New("otel: too many array values")
			}
			result.Values = append(result.Values, *item)
			continue
		}
		consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
		if consumed < 0 {
			return nil, protowire.ParseError(consumed)
		}
		remaining = remaining[consumed:]
	}
	return result, nil
}

func decodeKvlistValue(raw []byte) (*KvlistValue, error) {
	result := &KvlistValue{}
	remaining := raw
	for len(remaining) > 0 {
		number, wireType, length := protowire.ConsumeTag(remaining)
		if length < 0 {
			return nil, fmt.Errorf("otel: invalid kvlist value tag: %w", protowire.ParseError(length))
		}
		remaining = remaining[length:]
		if number == 1 {
			value, consumed, err := consumeBytes(remaining, wireType)
			if err != nil {
				return nil, fmt.Errorf("otel: kvlist value item: %w", err)
			}
			remaining = remaining[consumed:]
			item, err := decodeKeyValue(value)
			if err != nil {
				return nil, err
			}
			if len(result.Values) >= maxOTLPProtoItems {
				return nil, errors.New("otel: too many kvlist values")
			}
			result.Values = append(result.Values, item)
			continue
		}
		consumed := protowire.ConsumeFieldValue(number, wireType, remaining)
		if consumed < 0 {
			return nil, protowire.ParseError(consumed)
		}
		remaining = remaining[consumed:]
	}
	return result, nil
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

func consumeString(raw []byte, wireType protowire.Type) (string, int, error) {
	value, consumed, err := consumeBytes(raw, wireType)
	if err != nil {
		return "", 0, err
	}
	return string(value), consumed, nil
}

func consumeVarint(raw []byte, wireType protowire.Type) (uint64, int, error) {
	if wireType != protowire.VarintType {
		return 0, 0, errors.New("field must be varint")
	}
	value, consumed := protowire.ConsumeVarint(raw)
	if consumed < 0 {
		return 0, 0, protowire.ParseError(consumed)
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

func consumeFixed32(raw []byte, wireType protowire.Type) (uint32, int, error) {
	if wireType != protowire.Fixed32Type {
		return 0, 0, errors.New("field must be fixed32")
	}
	value, consumed := protowire.ConsumeFixed32(raw)
	if consumed < 0 {
		return 0, 0, protowire.ParseError(consumed)
	}
	return value, consumed, nil
}

func consumeRepeatedFixed64(raw []byte, wireType protowire.Type) ([]uint64, int, error) {
	if wireType == protowire.Fixed64Type {
		value, consumed, err := consumeFixed64(raw, wireType)
		if err != nil {
			return nil, 0, err
		}
		return []uint64{value}, consumed, nil
	}
	if wireType != protowire.BytesType {
		return nil, 0, errors.New("repeated fixed64 field has invalid wire type")
	}
	value, consumed, err := consumeBytes(raw, wireType)
	if err != nil {
		return nil, 0, err
	}
	if len(value)%8 != 0 {
		return nil, 0, errors.New("packed fixed64 field length must be a multiple of 8")
	}
	result := make([]uint64, 0, len(value)/8)
	for len(value) > 0 {
		item, size := protowire.ConsumeFixed64(value)
		if size < 0 {
			return nil, 0, protowire.ParseError(size)
		}
		value = value[size:]
		result = append(result, item)
		if len(result) > maxOTLPProtoItems {
			return nil, 0, errors.New("too many repeated fixed64 values")
		}
	}
	return result, consumed, nil
}

func consumeRepeatedDouble(raw []byte, wireType protowire.Type) ([]float64, int, error) {
	values, consumed, err := consumeRepeatedFixed64(raw, wireType)
	if err != nil {
		return nil, 0, err
	}
	result := make([]float64, 0, len(values))
	for _, value := range values {
		result = append(result, math.Float64frombits(value))
	}
	return result, consumed, nil
}

func consumeRepeatedUint64(raw []byte, wireType protowire.Type) ([]uint64, int, error) {
	if wireType == protowire.VarintType {
		value, consumed, err := consumeVarint(raw, wireType)
		if err != nil {
			return nil, 0, err
		}
		return []uint64{value}, consumed, nil
	}
	if wireType != protowire.BytesType {
		return nil, 0, errors.New("repeated uint64 field has invalid wire type")
	}
	value, consumed, err := consumeBytes(raw, wireType)
	if err != nil {
		return nil, 0, err
	}
	result := make([]uint64, 0)
	for len(value) > 0 {
		item, size := protowire.ConsumeVarint(value)
		if size < 0 {
			return nil, 0, protowire.ParseError(size)
		}
		value = value[size:]
		result = append(result, item)
		if len(result) > maxOTLPProtoItems {
			return nil, 0, errors.New("too many repeated uint64 values")
		}
	}
	return result, consumed, nil
}
