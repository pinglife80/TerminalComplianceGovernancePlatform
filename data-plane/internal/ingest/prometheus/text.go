// Package prometheus 解析 Prometheus 文本暴露格式与 Remote Write 请求为可标准化样本（FR-ING-03）。
package prometheus

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const maxTextLineLength = 64 * 1024

// Sample 是单个 Prometheus 指标样本；Histogram 非空时表示 Remote Write v2 原生直方图。
type Sample struct {
	Metric            string
	Labels            map[string]string
	Value             float64
	ValueText         string
	Timestamp         time.Time
	HasTimestamp      bool
	StartTimestamp    time.Time
	HasStartTimestamp bool
	Help              string
	Unit              string
	MetricType        string
	Histogram         *HistogramSample
}

// BucketSpan 是原生直方图连续桶跨度（offset 为相对前一个跨度的间隔）。
type BucketSpan struct {
	Offset int32
	Length uint32
}

// HistogramSample 是 Prometheus Remote Write v2 原生直方图（整数或浮点计数）。
type HistogramSample struct {
	Count          uint64
	CountFloat     float64
	CountIsFloat   bool
	Sum            float64
	Schema         int32
	ZeroThreshold  float64
	ZeroCount      uint64
	ZeroCountFloat float64
	ZeroIsFloat    bool
	NegativeSpans  []BucketSpan
	NegativeDeltas []int64
	NegativeCounts []float64
	PositiveSpans  []BucketSpan
	PositiveDeltas []int64
	PositiveCounts []float64
	ResetHint      int32
	CustomValues   []float64
	Timestamp      time.Time
	HasTimestamp   bool
}

// SpecialValue 表示样本值为 NaN/+Inf/-Inf，必须保留文本形式而不能作为数值落库。
func (s Sample) SpecialValue() bool {
	return s.ValueText == "NaN" || s.ValueText == "+Inf" || s.ValueText == "-Inf"
}

// ParseText 解析 Prometheus 文本暴露格式（0.0.4），忽略注释与空行；非法行返回带行号的错误。
func ParseText(body []byte) ([]Sample, error) {
	text := string(body)
	lines := strings.Split(text, "\n")
	samples := make([]Sample, 0, len(lines))
	for index, rawLine := range lines {
		lineNumber := index + 1
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(line) > maxTextLineLength {
			return nil, fmt.Errorf("prometheus: line %d exceeds %d bytes", lineNumber, maxTextLineLength)
		}
		sample, err := parseTextLine(line)
		if err != nil {
			return nil, fmt.Errorf("prometheus: line %d: %w", lineNumber, err)
		}
		samples = append(samples, sample)
	}
	return samples, nil
}

func parseTextLine(line string) (Sample, error) {
	sample := Sample{Labels: map[string]string{}}
	index := 0
	metricStart := index
	for index < len(line) && line[index] != '{' && line[index] != ' ' && line[index] != '\t' {
		index++
	}
	sample.Metric = line[metricStart:index]
	if !validMetricName(sample.Metric) {
		return Sample{}, fmt.Errorf("invalid metric name %q", sample.Metric)
	}
	if index < len(line) && line[index] == '{' {
		labels, next, err := parseLabelSet(line, index+1)
		if err != nil {
			return Sample{}, err
		}
		sample.Labels = labels
		index = next
	}
	remainder := strings.TrimSpace(line[index:])
	if remainder == "" {
		return Sample{}, errors.New("missing sample value")
	}
	fields := strings.Fields(remainder)
	if len(fields) < 1 || len(fields) > 2 {
		return Sample{}, errors.New("expected value and optional timestamp")
	}
	valueToken := fields[0]
	parsedValue, err := strconv.ParseFloat(valueToken, 64)
	if err != nil {
		return Sample{}, fmt.Errorf("invalid sample value %q", valueToken)
	}
	sample.ValueText = valueToken
	if !math.IsNaN(parsedValue) && !math.IsInf(parsedValue, 0) {
		sample.Value = parsedValue
	}
	if len(fields) == 2 {
		timestampMS, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return Sample{}, fmt.Errorf("invalid timestamp %q", fields[1])
		}
		sample.Timestamp = time.UnixMilli(timestampMS).UTC()
		sample.HasTimestamp = true
	}
	return sample, nil
}

func parseLabelSet(line string, index int) (map[string]string, int, error) {
	labels := map[string]string{}
	for {
		for index < len(line) && (line[index] == ' ' || line[index] == '\t') {
			index++
		}
		if index >= len(line) {
			return nil, 0, errors.New("unterminated label set")
		}
		if line[index] == '}' {
			return labels, index + 1, nil
		}
		nameStart := index
		for index < len(line) && isLabelNameChar(line[index], index == nameStart) {
			index++
		}
		name := line[nameStart:index]
		if name == "" || !validLabelName(name) {
			return nil, 0, fmt.Errorf("invalid label name near position %d", nameStart)
		}
		for index < len(line) && (line[index] == ' ' || line[index] == '\t') {
			index++
		}
		if index >= len(line) || line[index] != '=' {
			return nil, 0, fmt.Errorf("missing '=' after label %q", name)
		}
		index++
		for index < len(line) && (line[index] == ' ' || line[index] == '\t') {
			index++
		}
		if index >= len(line) || line[index] != '"' {
			return nil, 0, fmt.Errorf("label %q value must be quoted", name)
		}
		index++
		var builder strings.Builder
		closed := false
		for index < len(line) {
			char := line[index]
			if char == '"' {
				index++
				closed = true
				break
			}
			if char == '\\' {
				if index+1 >= len(line) {
					return nil, 0, errors.New("truncated label escape")
				}
				next := line[index+1]
				switch next {
				case 'n':
					builder.WriteByte('\n')
				case '\\':
					builder.WriteByte('\\')
				case '"':
					builder.WriteByte('"')
				default:
					return nil, 0, fmt.Errorf("unsupported label escape \\%c", next)
				}
				index += 2
				continue
			}
			if char == '\n' || char == '\r' {
				return nil, 0, errors.New("newline in label value")
			}
			builder.WriteByte(char)
			index++
		}
		if !closed {
			return nil, 0, fmt.Errorf("unterminated value for label %q", name)
		}
		if _, exists := labels[name]; exists {
			return nil, 0, fmt.Errorf("duplicate label %q", name)
		}
		labels[name] = builder.String()
		for index < len(line) && (line[index] == ' ' || line[index] == '\t') {
			index++
		}
		if index >= len(line) {
			return nil, 0, errors.New("unterminated label set")
		}
		switch line[index] {
		case ',':
			index++
		case '}':
			return labels, index + 1, nil
		default:
			return nil, 0, fmt.Errorf("unexpected character %q in label set", line[index])
		}
	}
}

func isLabelNameChar(char byte, first bool) bool {
	if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char == '_' || char == ':' {
		return true
	}
	return !first && char >= '0' && char <= '9'
}

func validMetricName(name string) bool {
	if name == "" {
		return false
	}
	for index := 0; index < len(name); index++ {
		char := name[index]
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char == '_' || char == ':' {
			continue
		}
		if index > 0 && char >= '0' && char <= '9' {
			continue
		}
		return false
	}
	return true
}

func validLabelName(name string) bool {
	if name == "" {
		return false
	}
	for index := 0; index < len(name); index++ {
		if !isLabelNameChar(name[index], index == 0) {
			return false
		}
	}
	return true
}
