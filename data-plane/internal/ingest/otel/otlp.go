// Package otel 解析 OpenTelemetry OTLP/HTTP JSON（logs/metrics）为可标准化事件字段（FR-ING-03）。
package otel

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"strconv"
	"strings"
	"time"
)

// Uint64 兼容 proto3 JSON 中 uint64 的字符串与数字两种编码。
type Uint64 uint64

func (value *Uint64) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	if text == "" || text == "null" {
		*value = 0
		return nil
	}
	text = strings.Trim(text, `"`)
	if text == "" {
		*value = 0
		return nil
	}
	parsed, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		return fmt.Errorf("otel: invalid uint64 %q", text)
	}
	*value = Uint64(parsed)
	return nil
}

// Int64 兼容 proto3 JSON 中 int64 的字符串与数字两种编码。
type Int64 int64

func (value *Int64) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	if text == "" || text == "null" {
		*value = 0
		return nil
	}
	text = strings.Trim(text, `"`)
	if text == "" {
		*value = 0
		return nil
	}
	parsed, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return fmt.Errorf("otel: invalid int64 %q", text)
	}
	*value = Int64(parsed)
	return nil
}

// Double 兼容 proto3 JSON 中 double 的数字与特殊字符串（"NaN"/"Infinity"/"-Infinity"）编码。
type Double float64

func (value *Double) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	if text == "" || text == "null" {
		*value = 0
		return nil
	}
	if strings.HasPrefix(text, `"`) {
		unquoted := strings.Trim(text, `"`)
		switch unquoted {
		case "NaN":
			*value = Double(math.NaN())
			return nil
		case "Infinity", "+Infinity", "Inf", "+Inf":
			*value = Double(math.Inf(1))
			return nil
		case "-Infinity", "-Inf":
			*value = Double(math.Inf(-1))
			return nil
		}
		parsed, err := strconv.ParseFloat(unquoted, 64)
		if err != nil {
			return fmt.Errorf("otel: invalid double %q", unquoted)
		}
		*value = Double(parsed)
		return nil
	}
	parsed, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return fmt.Errorf("otel: invalid double %q", text)
	}
	*value = Double(parsed)
	return nil
}

// AnyValue 是 OTLP AnyValue 的 JSON 表示，仅保留 oneof 命中字段。
type AnyValue struct {
	StringValue *string      `json:"stringValue"`
	BoolValue   *bool        `json:"boolValue"`
	IntValue    *Int64       `json:"intValue"`
	DoubleValue *Double      `json:"doubleValue"`
	ArrayValue  *ArrayValue  `json:"arrayValue"`
	KvlistValue *KvlistValue `json:"kvlistValue"`
	BytesValue  string       `json:"bytesValue"`
}

type ArrayValue struct {
	Values []AnyValue `json:"values"`
}

type KvlistValue struct {
	Values []KeyValue `json:"values"`
}

type KeyValue struct {
	Key   string    `json:"key"`
	Value *AnyValue `json:"value"`
}

type Resource struct {
	Attributes []KeyValue `json:"attributes"`
}

type Scope struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Value 将 AnyValue 转为可 JSON 序列化的 Go 值；空值返回 nil。
func (value *AnyValue) Value() any {
	if value == nil {
		return nil
	}
	switch {
	case value.StringValue != nil:
		return *value.StringValue
	case value.BoolValue != nil:
		return *value.BoolValue
	case value.IntValue != nil:
		return int64(*value.IntValue)
	case value.DoubleValue != nil:
		return finiteOrText(float64(*value.DoubleValue))
	case value.ArrayValue != nil:
		items := make([]any, 0, len(value.ArrayValue.Values))
		for index := range value.ArrayValue.Values {
			items = append(items, value.ArrayValue.Values[index].Value())
		}
		return items
	case value.KvlistValue != nil:
		return attributesToMap(value.KvlistValue.Values)
	case value.BytesValue != "":
		decoded, err := base64.StdEncoding.DecodeString(value.BytesValue)
		if err != nil {
			return value.BytesValue
		}
		return base64.StdEncoding.EncodeToString(decoded)
	default:
		return nil
	}
}

func attributesToMap(attributes []KeyValue) map[string]any {
	if len(attributes) == 0 {
		return nil
	}
	result := make(map[string]any, len(attributes))
	for index := range attributes {
		item := attributes[index]
		if item.Key == "" {
			continue
		}
		converted := item.Value.Value()
		if converted == nil {
			continue
		}
		result[item.Key] = converted
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

// ExportLogsRequest 是 OTLP/HTTP JSON ExportLogsServiceRequest。
type ExportLogsRequest struct {
	ResourceLogs []ResourceLogs `json:"resourceLogs"`
}

type ResourceLogs struct {
	Resource  *Resource   `json:"resource"`
	ScopeLogs []ScopeLogs `json:"scopeLogs"`
}

type ScopeLogs struct {
	Scope      *Scope      `json:"scope"`
	LogRecords []LogRecord `json:"logRecords"`
}

type LogRecord struct {
	TimeUnixNano         Uint64     `json:"timeUnixNano"`
	ObservedTimeUnixNano Uint64     `json:"observedTimeUnixNano"`
	SeverityNumber       int        `json:"severityNumber"`
	SeverityText         string     `json:"severityText"`
	Body                 *AnyValue  `json:"body"`
	Attributes           []KeyValue `json:"attributes"`
	Flags                uint32     `json:"flags"`
	TraceID              string     `json:"traceId"`
	SpanID               string     `json:"spanId"`
	EventName            string     `json:"eventName"`
}

// ExportMetricsRequest 是 OTLP/HTTP JSON ExportMetricsServiceRequest。
type ExportMetricsRequest struct {
	ResourceMetrics []ResourceMetrics `json:"resourceMetrics"`
}

type ResourceMetrics struct {
	Resource     *Resource      `json:"resource"`
	ScopeMetrics []ScopeMetrics `json:"scopeMetrics"`
}

type ScopeMetrics struct {
	Scope   *Scope   `json:"scope"`
	Metrics []Metric `json:"metrics"`
}

type Metric struct {
	Name                 string                `json:"name"`
	Description          string                `json:"description"`
	Unit                 string                `json:"unit"`
	Gauge                *Gauge                `json:"gauge"`
	Sum                  *Sum                  `json:"sum"`
	Histogram            *Histogram            `json:"histogram"`
	ExponentialHistogram *ExponentialHistogram `json:"exponentialHistogram"`
	Summary              *Summary              `json:"summary"`
}

type Gauge struct {
	DataPoints []NumberDataPoint `json:"dataPoints"`
}

type Sum struct {
	DataPoints             []NumberDataPoint `json:"dataPoints"`
	AggregationTemporality int               `json:"aggregationTemporality"`
	IsMonotonic            bool              `json:"isMonotonic"`
}

type NumberDataPoint struct {
	Attributes        []KeyValue `json:"attributes"`
	StartTimeUnixNano Uint64     `json:"startTimeUnixNano"`
	TimeUnixNano      Uint64     `json:"timeUnixNano"`
	AsDouble          *Double    `json:"asDouble"`
	AsInt             *Int64     `json:"asInt"`
	Flags             uint32     `json:"flags"`
}

type Histogram struct {
	DataPoints             []HistogramDataPoint `json:"dataPoints"`
	AggregationTemporality int                  `json:"aggregationTemporality"`
}

type HistogramDataPoint struct {
	Attributes        []KeyValue `json:"attributes"`
	StartTimeUnixNano Uint64     `json:"startTimeUnixNano"`
	TimeUnixNano      Uint64     `json:"timeUnixNano"`
	Count             Uint64     `json:"count"`
	Sum               *Double    `json:"sum"`
	Min               *Double    `json:"min"`
	Max               *Double    `json:"max"`
	BucketCounts      []Uint64   `json:"bucketCounts"`
	ExplicitBounds    []Double   `json:"explicitBounds"`
	Flags             uint32     `json:"flags"`
}

type ExponentialHistogram struct {
	DataPoints             []ExponentialHistogramDataPoint `json:"dataPoints"`
	AggregationTemporality int                             `json:"aggregationTemporality"`
}

type ExponentialHistogramDataPoint struct {
	Attributes        []KeyValue `json:"attributes"`
	StartTimeUnixNano Uint64     `json:"startTimeUnixNano"`
	TimeUnixNano      Uint64     `json:"timeUnixNano"`
	Count             Uint64     `json:"count"`
	Sum               *Double    `json:"sum"`
	Scale             int32      `json:"scale"`
	ZeroCount         Uint64     `json:"zeroCount"`
	Positive          *Buckets   `json:"positive"`
	Negative          *Buckets   `json:"negative"`
	Min               *Double    `json:"min"`
	Max               *Double    `json:"max"`
	Flags             uint32     `json:"flags"`
}

type Buckets struct {
	Offset       int32    `json:"offset"`
	BucketCounts []Uint64 `json:"bucketCounts"`
}

type Summary struct {
	DataPoints []SummaryDataPoint `json:"dataPoints"`
}

type SummaryDataPoint struct {
	Attributes        []KeyValue      `json:"attributes"`
	StartTimeUnixNano Uint64          `json:"startTimeUnixNano"`
	TimeUnixNano      Uint64          `json:"timeUnixNano"`
	Count             Uint64          `json:"count"`
	Sum               float64         `json:"sum"`
	QuantileValues    []QuantileValue `json:"quantileValues"`
	Flags             uint32          `json:"flags"`
}

type QuantileValue struct {
	Quantile Double `json:"quantile"`
	Value    Double `json:"value"`
}

// DecodeLogs 解析 OTLP/HTTP JSON 日志导出请求。
func DecodeLogs(body []byte) (ExportLogsRequest, error) {
	var request ExportLogsRequest
	if err := decodeJSON(body, &request); err != nil {
		return request, err
	}
	return request, nil
}

// DecodeMetrics 解析 OTLP/HTTP JSON 指标导出请求。
func DecodeMetrics(body []byte) (ExportMetricsRequest, error) {
	var request ExportMetricsRequest
	if err := decodeJSON(body, &request); err != nil {
		return request, err
	}
	return request, nil
}

func decodeJSON(body []byte, target any) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return errors.New("otel: empty JSON body")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("otel: invalid OTLP JSON: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return errors.New("otel: unexpected multiple JSON values")
		}
		return fmt.Errorf("otel: trailing data after OTLP JSON body: %w", err)
	}
	return nil
}

func finiteOrText(value float64) any {
	switch {
	case math.IsNaN(value):
		return "NaN"
	case math.IsInf(value, 1):
		return "+Inf"
	case math.IsInf(value, -1):
		return "-Inf"
	default:
		return value
	}
}

// LogEvents 将日志导出请求转换为事件记录字段；每个 LogRecord 生成一条事件，时间缺失时使用 receivedAt。
func LogEvents(request ExportLogsRequest, receivedAt time.Time, remoteAddr string) []map[string]any {
	events := make([]map[string]any, 0)
	for _, resourceLogs := range request.ResourceLogs {
		resourceAttrs := map[string]any(nil)
		if resourceLogs.Resource != nil {
			resourceAttrs = attributesToMap(resourceLogs.Resource.Attributes)
		}
		for _, scopeLogs := range resourceLogs.ScopeLogs {
			scope := scopeAttributes(scopeLogs.Scope)
			for _, record := range scopeLogs.LogRecords {
				eventTime := receivedAt
				if record.TimeUnixNano > 0 {
					eventTime = time.Unix(0, int64(record.TimeUnixNano)).UTC()
				} else if record.ObservedTimeUnixNano > 0 {
					eventTime = time.Unix(0, int64(record.ObservedTimeUnixNano)).UTC()
				}
				recordAttrs := attributesToMap(record.Attributes)
				recordFields := map[string]any{
					"time":        eventTime.UTC().Format(time.RFC3339Nano),
					"otel.signal": "logs",
				}
				if scope != nil {
					recordFields["otel.scope"] = scope
				}
				if resourceAttrs != nil {
					recordFields["otel.resource"] = resourceAttrs
				}
				if recordAttrs != nil {
					recordFields["otel.attributes"] = recordAttrs
				}
				if record.SeverityNumber > 0 {
					recordFields["otel.severity_number"] = record.SeverityNumber
				}
				if record.SeverityText != "" {
					recordFields["otel.severity_text"] = record.SeverityText
				}
				if record.EventName != "" {
					recordFields["otel.event_name"] = record.EventName
				}
				if record.TraceID != "" {
					recordFields["otel.trace_id"] = record.TraceID
				}
				if record.SpanID != "" {
					recordFields["otel.span_id"] = record.SpanID
				}
				if bodyValue := record.Body.Value(); bodyValue != nil {
					recordFields["otel.body"] = bodyValue
					if record.Body.StringValue != nil {
						recordFields["message"] = *record.Body.StringValue
					}
				}
				merged := mergeAttributes(resourceAttrs, recordAttrs)
				applyIdentity(recordFields, merged)
				if source := pickSource(resourceAttrs, recordAttrs, remoteAddr); source != "" {
					recordFields["source"] = source
				}
				events = append(events, recordFields)
			}
		}
	}
	return events
}

// MetricEvents 将指标导出请求转换为事件记录字段；每个受支持的数据点生成一条事件。
func MetricEvents(request ExportMetricsRequest, receivedAt time.Time, remoteAddr string) []map[string]any {
	events := make([]map[string]any, 0)
	for _, resourceMetrics := range request.ResourceMetrics {
		resourceAttrs := map[string]any(nil)
		if resourceMetrics.Resource != nil {
			resourceAttrs = attributesToMap(resourceMetrics.Resource.Attributes)
		}
		for _, scopeMetrics := range resourceMetrics.ScopeMetrics {
			scope := scopeAttributes(scopeMetrics.Scope)
			for _, metric := range scopeMetrics.Metrics {
				if metric.Name == "" {
					continue
				}
				base := metricBase(metric, scope, resourceAttrs)
				switch {
				case metric.Gauge != nil:
					for _, point := range metric.Gauge.DataPoints {
						fields := cloneMap(base)
						fields["otel.kind"] = "gauge"
						fields["otel.value"] = numberPointValue(point)
						addPointFields(fields, point.Attributes, point.StartTimeUnixNano, point.TimeUnixNano,
							point.Flags, resourceAttrs, remoteAddr, receivedAt)
						events = append(events, fields)
					}
				case metric.Sum != nil:
					for _, point := range metric.Sum.DataPoints {
						fields := cloneMap(base)
						fields["otel.kind"] = "sum"
						fields["otel.monotonic"] = metric.Sum.IsMonotonic
						fields["otel.temporality"] = temporalityName(metric.Sum.AggregationTemporality)
						fields["otel.value"] = numberPointValue(point)
						addPointFields(fields, point.Attributes, point.StartTimeUnixNano, point.TimeUnixNano,
							point.Flags, resourceAttrs, remoteAddr, receivedAt)
						events = append(events, fields)
					}
				case metric.Histogram != nil:
					for _, point := range metric.Histogram.DataPoints {
						fields := cloneMap(base)
						fields["otel.kind"] = "histogram"
						fields["otel.temporality"] = temporalityName(metric.Histogram.AggregationTemporality)
						fields["otel.count"] = uint64(point.Count)
						if point.Sum != nil {
							fields["otel.sum"] = finiteOrText(float64(*point.Sum))
						}
						if point.Min != nil {
							fields["otel.min"] = finiteOrText(float64(*point.Min))
						}
						if point.Max != nil {
							fields["otel.max"] = finiteOrText(float64(*point.Max))
						}
						if len(point.BucketCounts) > 0 {
							counts := make([]uint64, 0, len(point.BucketCounts))
							for _, count := range point.BucketCounts {
								counts = append(counts, uint64(count))
							}
							fields["otel.bucket_counts"] = counts
						}
						if len(point.ExplicitBounds) > 0 {
							bounds := make([]any, 0, len(point.ExplicitBounds))
							for _, bound := range point.ExplicitBounds {
								bounds = append(bounds, finiteOrText(float64(bound)))
							}
							fields["otel.explicit_bounds"] = bounds
						}
						addPointFields(fields, point.Attributes, point.StartTimeUnixNano, point.TimeUnixNano,
							point.Flags, resourceAttrs, remoteAddr, receivedAt)
						events = append(events, fields)
					}
				case metric.Summary != nil:
					for _, point := range metric.Summary.DataPoints {
						fields := cloneMap(base)
						fields["otel.kind"] = "summary"
						fields["otel.count"] = uint64(point.Count)
						fields["otel.sum"] = finiteOrText(point.Sum)
						if len(point.QuantileValues) > 0 {
							quantiles := make([]map[string]any, 0, len(point.QuantileValues))
							for _, item := range point.QuantileValues {
								quantiles = append(quantiles, map[string]any{
									"quantile": finiteOrText(float64(item.Quantile)),
									"value":    finiteOrText(float64(item.Value)),
								})
							}
							fields["otel.quantiles"] = quantiles
						}
						addPointFields(fields, point.Attributes, point.StartTimeUnixNano, point.TimeUnixNano,
							point.Flags, resourceAttrs, remoteAddr, receivedAt)
						events = append(events, fields)
					}
				case metric.ExponentialHistogram != nil:
					for _, point := range metric.ExponentialHistogram.DataPoints {
						fields := cloneMap(base)
						fields["otel.kind"] = "exponential_histogram"
						fields["otel.temporality"] = temporalityName(metric.ExponentialHistogram.AggregationTemporality)
						fields["otel.count"] = uint64(point.Count)
						if point.Sum != nil {
							fields["otel.sum"] = finiteOrText(float64(*point.Sum))
						}
						if point.Min != nil {
							fields["otel.min"] = finiteOrText(float64(*point.Min))
						}
						if point.Max != nil {
							fields["otel.max"] = finiteOrText(float64(*point.Max))
						}
						fields["otel.scale"] = point.Scale
						fields["otel.zero_count"] = uint64(point.ZeroCount)
						if point.Positive != nil {
							fields["otel.positive_buckets"] = bucketsValue(point.Positive)
						}
						if point.Negative != nil {
							fields["otel.negative_buckets"] = bucketsValue(point.Negative)
						}
						addPointFields(fields, point.Attributes, point.StartTimeUnixNano, point.TimeUnixNano,
							point.Flags, resourceAttrs, remoteAddr, receivedAt)
						events = append(events, fields)
					}
				}
			}
		}
	}
	return events
}

func metricBase(metric Metric, scope map[string]any, resourceAttrs map[string]any) map[string]any {
	fields := map[string]any{
		"otel.signal": "metrics",
		"otel.metric": metric.Name,
	}
	if metric.Unit != "" {
		fields["otel.unit"] = metric.Unit
	}
	if metric.Description != "" {
		fields["otel.description"] = metric.Description
	}
	if scope != nil {
		fields["otel.scope"] = scope
	}
	if resourceAttrs != nil {
		fields["otel.resource"] = resourceAttrs
		if service, ok := resourceAttrs["service.name"].(string); ok && service != "" {
			fields["otel.service"] = service
		}
	}
	return fields
}

func addPointFields(
	fields map[string]any, attributes []KeyValue, startNanos, timeNanos Uint64, flags uint32,
	resourceAttrs map[string]any, remoteAddr string, receivedAt time.Time,
) {
	pointAttrs := attributesToMap(attributes)
	if pointAttrs != nil {
		fields["otel.attributes"] = pointAttrs
	}
	eventTime := receivedAt
	if timeNanos > 0 {
		eventTime = time.Unix(0, int64(timeNanos)).UTC()
	}
	fields["time"] = eventTime.UTC().Format(time.RFC3339Nano)
	if startNanos > 0 {
		fields["otel.start_time"] = time.Unix(0, int64(startNanos)).UTC().Format(time.RFC3339Nano)
	}
	if flags > 0 {
		fields["otel.flags"] = flags
	}
	applyIdentity(fields, mergeAttributes(resourceAttrs, pointAttrs))
	if source := pickSource(resourceAttrs, pointAttrs, remoteAddr); source != "" {
		fields["source"] = source
	}
}

func numberPointValue(point NumberDataPoint) any {
	if point.AsDouble != nil {
		return finiteOrText(float64(*point.AsDouble))
	}
	if point.AsInt != nil {
		return int64(*point.AsInt)
	}
	return float64(0)
}

func temporalityName(value int) string {
	switch value {
	case 1:
		return "delta"
	case 2:
		return "cumulative"
	default:
		return "unspecified"
	}
}

func bucketsValue(buckets *Buckets) map[string]any {
	counts := make([]uint64, 0, len(buckets.BucketCounts))
	for _, count := range buckets.BucketCounts {
		counts = append(counts, uint64(count))
	}
	return map[string]any{"offset": buckets.Offset, "bucket_counts": counts}
}

func scopeAttributes(scope *Scope) map[string]any {
	if scope == nil || (scope.Name == "" && scope.Version == "") {
		return nil
	}
	result := map[string]any{}
	if scope.Name != "" {
		result["name"] = scope.Name
	}
	if scope.Version != "" {
		result["version"] = scope.Version
	}
	return result
}

func mergeAttributes(resource, point map[string]any) map[string]any {
	if len(resource) == 0 && len(point) == 0 {
		return nil
	}
	merged := make(map[string]any, len(resource)+len(point))
	for key, value := range resource {
		merged[key] = value
	}
	for key, value := range point {
		merged[key] = value
	}
	return merged
}

func cloneMap(source map[string]any) map[string]any {
	result := make(map[string]any, len(source)+8)
	for key, value := range source {
		result[key] = value
	}
	return result
}

func applyIdentity(record map[string]any, attributes map[string]any) {
	if len(attributes) == 0 {
		return
	}
	if hostname := firstString(attributes, "host.name", "hostname", "device.hostname", "k8s.pod.name", "k8s.node.name"); hostname != "" {
		record["hostname"] = hostname
	}
	if value := firstString(attributes, "host.ip", "net.host.ip", "ip"); value != "" {
		if ip := net.ParseIP(strings.TrimSpace(value)); ip != nil {
			record["ip"] = ip.String()
		}
	}
	if mac := firstString(attributes, "host.mac", "mac"); mac != "" {
		record["mac"] = mac
	}
	if account := firstString(attributes, "user.name", "enduser.id", "account"); account != "" {
		record["account"] = account
	}
	if sysname := firstString(attributes, "device.sysname", "sysname"); sysname != "" {
		record["sysname"] = sysname
	}
}

func firstString(attributes map[string]any, keys ...string) string {
	for _, key := range keys {
		value, exists := attributes[key]
		if !exists {
			continue
		}
		if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text)
		}
	}
	return ""
}

func pickSource(resource, point map[string]any, remoteAddr string) string {
	for _, attributes := range []map[string]any{point, resource} {
		if len(attributes) == 0 {
			continue
		}
		if value := firstString(attributes, "host.name", "hostname", "device.hostname", "service.name", "k8s.node.name"); value != "" {
			return value
		}
	}
	if strings.TrimSpace(remoteAddr) != "" {
		return strings.TrimSpace(remoteAddr)
	}
	return ""
}
