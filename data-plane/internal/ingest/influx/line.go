// Package influx 解析 InfluxDB 行协议（Telegraf/Vector 等通用输出）为可标准化事件字段（FR-ING-03）。
package influx

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	maxLineLength   = 64 * 1024
	maxLines        = 10000
	maxMeasurement  = 256
	maxTags         = 128
	maxFields       = 256
	maxStringLength = 4096
)

// Point 是行协议中的一个数据点。
type Point struct {
	Measurement  string
	Tags         map[string]string
	Fields       map[string]any
	Time         time.Time
	HasTimestamp bool
}

// NormalizePrecision 归一 Influx 查询参数 precision 为统一名称与纳秒倍率；空值默认 ns。
func NormalizePrecision(name string) (string, time.Duration, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "n", "ns":
		return "ns", time.Nanosecond, nil
	case "u", "us", "µs":
		return "us", time.Microsecond, nil
	case "ms":
		return "ms", time.Millisecond, nil
	case "s":
		return "s", time.Second, nil
	case "m":
		return "m", time.Minute, nil
	case "h":
		return "h", time.Hour, nil
	default:
		return "", 0, fmt.Errorf("influx: unsupported precision %q", name)
	}
}

// Parse 解析行协议正文；空行与以 # 开头的注释行忽略，非法行返回带行号的错误。
func Parse(body []byte, receivedAt time.Time, precision string) ([]Point, error) {
	normalizedName, multiplier, err := NormalizePrecision(precision)
	if err != nil {
		return nil, err
	}
	_ = normalizedName
	lines := strings.Split(string(body), "\n")
	if len(lines) > maxLines+1 {
		return nil, fmt.Errorf("influx: too many lines (%d)", len(lines))
	}
	points := make([]Point, 0, len(lines))
	for index, rawLine := range lines {
		lineNumber := index + 1
		line := strings.TrimSuffix(rawLine, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if len(line) > maxLineLength {
			return nil, fmt.Errorf("influx: line %d exceeds %d bytes", lineNumber, maxLineLength)
		}
		point, err := parseLine(line, receivedAt, multiplier)
		if err != nil {
			return nil, fmt.Errorf("influx: line %d: %w", lineNumber, err)
		}
		points = append(points, point)
	}
	return points, nil
}

func parseLine(line string, receivedAt time.Time, multiplier time.Duration) (Point, error) {
	pos := 0
	measurement, err := readEscapedToken(line, &pos, func(char byte) bool {
		return char == ',' || char == ' '
	})
	if err != nil {
		return Point{}, err
	}
	if measurement == "" {
		return Point{}, errors.New("missing measurement")
	}
	if len(measurement) > maxMeasurement {
		return Point{}, fmt.Errorf("measurement exceeds %d bytes", maxMeasurement)
	}
	tags := map[string]string{}
	for pos < len(line) && line[pos] == ',' {
		pos++
		key, err := readEscapedToken(line, &pos, func(char byte) bool {
			return char == '=' || char == ',' || char == ' '
		})
		if err != nil {
			return Point{}, err
		}
		if key == "" {
			return Point{}, errors.New("empty tag key")
		}
		if pos >= len(line) || line[pos] != '=' {
			return Point{}, fmt.Errorf("tag %q missing '='", key)
		}
		pos++
		value, err := readEscapedToken(line, &pos, func(char byte) bool {
			return char == ',' || char == ' '
		})
		if err != nil {
			return Point{}, err
		}
		if value == "" {
			return Point{}, fmt.Errorf("tag %q has empty value", key)
		}
		if _, exists := tags[key]; exists {
			return Point{}, fmt.Errorf("duplicate tag %q", key)
		}
		if len(tags) >= maxTags {
			return Point{}, errors.New("too many tags")
		}
		tags[key] = value
	}
	if pos >= len(line) || line[pos] != ' ' {
		return Point{}, errors.New("missing fields section")
	}
	for pos < len(line) && line[pos] == ' ' {
		pos++
	}
	if pos >= len(line) {
		return Point{}, errors.New("missing fields")
	}
	fields := map[string]any{}
	for {
		key, err := readEscapedToken(line, &pos, func(char byte) bool {
			return char == '=' || char == ',' || char == ' '
		})
		if err != nil {
			return Point{}, err
		}
		if key == "" {
			return Point{}, errors.New("empty field key")
		}
		if pos >= len(line) || line[pos] != '=' {
			return Point{}, fmt.Errorf("field %q missing '='", key)
		}
		pos++
		if pos >= len(line) || line[pos] == ' ' || line[pos] == ',' {
			return Point{}, fmt.Errorf("field %q has empty value", key)
		}
		var value any
		if line[pos] == '"' {
			text, err := readQuotedString(line, &pos)
			if err != nil {
				return Point{}, err
			}
			if len(text) > maxStringLength {
				return Point{}, fmt.Errorf("field %q string exceeds %d bytes", key, maxStringLength)
			}
			value = text
		} else {
			start := pos
			for pos < len(line) && line[pos] != ',' && line[pos] != ' ' {
				pos++
			}
			value, err = parseFieldValue(line[start:pos])
			if err != nil {
				return Point{}, err
			}
		}
		if _, exists := fields[key]; exists {
			return Point{}, fmt.Errorf("duplicate field %q", key)
		}
		if len(fields) >= maxFields {
			return Point{}, errors.New("too many fields")
		}
		fields[key] = value
		if pos < len(line) && line[pos] == ',' {
			pos++
			continue
		}
		break
	}
	for pos < len(line) && line[pos] == ' ' {
		pos++
	}
	point := Point{Measurement: measurement, Tags: tags, Fields: fields, Time: receivedAt.UTC()}
	if pos < len(line) {
		start := pos
		for pos < len(line) && line[pos] != ' ' {
			pos++
		}
		token := line[start:pos]
		timestamp, err := strconv.ParseInt(token, 10, 64)
		if err != nil {
			return Point{}, fmt.Errorf("invalid timestamp %q", token)
		}
		nanos, err := timestampToNanos(timestamp, multiplier)
		if err != nil {
			return Point{}, err
		}
		point.Time = time.Unix(0, nanos).UTC()
		point.HasTimestamp = true
		for pos < len(line) && line[pos] == ' ' {
			pos++
		}
		if pos < len(line) {
			return Point{}, errors.New("unexpected trailing data after timestamp")
		}
	}
	return point, nil
}

func timestampToNanos(timestamp int64, multiplier time.Duration) (int64, error) {
	if multiplier == time.Nanosecond {
		return timestamp, nil
	}
	multiplierNanos := int64(multiplier)
	if timestamp > 0 && timestamp > math.MaxInt64/multiplierNanos {
		return 0, errors.New("timestamp overflow")
	}
	if timestamp < 0 && timestamp < math.MinInt64/multiplierNanos {
		return 0, errors.New("timestamp overflow")
	}
	return timestamp * multiplierNanos, nil
}

func readEscapedToken(line string, pos *int, stop func(byte) bool) (string, error) {
	var builder strings.Builder
	for *pos < len(line) {
		char := line[*pos]
		if char == '\\' {
			if *pos+1 >= len(line) {
				return "", errors.New("trailing backslash escape")
			}
			builder.WriteByte(line[*pos+1])
			*pos += 2
			continue
		}
		if stop(char) {
			break
		}
		builder.WriteByte(char)
		*pos++
	}
	return builder.String(), nil
}

func readQuotedString(line string, pos *int) (string, error) {
	if *pos >= len(line) || line[*pos] != '"' {
		return "", errors.New("expected quoted string")
	}
	*pos++
	var builder strings.Builder
	for *pos < len(line) {
		char := line[*pos]
		if char == '\\' {
			if *pos+1 >= len(line) {
				return "", errors.New("unterminated string escape")
			}
			next := line[*pos+1]
			if next == '"' || next == '\\' {
				builder.WriteByte(next)
			} else {
				builder.WriteByte('\\')
				builder.WriteByte(next)
			}
			*pos += 2
			continue
		}
		if char == '"' {
			*pos++
			return builder.String(), nil
		}
		builder.WriteByte(char)
		*pos++
	}
	return "", errors.New("unterminated quoted string")
}

func parseFieldValue(raw string) (any, error) {
	if raw == "" {
		return nil, errors.New("empty field value")
	}
	switch strings.ToLower(raw) {
	case "t", "true":
		return true, nil
	case "f", "false":
		return false, nil
	}
	if len(raw) > 1 && strings.HasSuffix(raw, "i") {
		value, err := strconv.ParseInt(raw[:len(raw)-1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid integer field %q", raw)
		}
		return value, nil
	}
	if len(raw) > 1 && strings.HasSuffix(raw, "u") {
		value, err := strconv.ParseUint(raw[:len(raw)-1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid unsigned field %q", raw)
		}
		return value, nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid numeric field %q", raw)
	}
	switch {
	case math.IsNaN(value):
		return "NaN", nil
	case math.IsInf(value, 1):
		return "+Inf", nil
	case math.IsInf(value, -1):
		return "-Inf", nil
	default:
		return value, nil
	}
}
