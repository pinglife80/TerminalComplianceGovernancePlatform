package fluent

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"
)

const (
	maxEntriesPerFrame = 10000
	maxCompressedBytes = 16 << 20
	maxTagLength       = 512
)

// Entry 是 Forward 帧中的一个事件条目。
type Entry struct {
	Tag    string
	Time   time.Time
	Record map[string]any
}

// Frame 是解码后的 Fluent Forward v1 帧。
type Frame struct {
	Tag     string
	Mode    string
	Entries []Entry
	Ack     string
}

// DecodeFrame 解析 Message / Forward / PackedForward / CompressedPackedForward 模式帧。
func DecodeFrame(value any, receivedAt time.Time) (Frame, error) {
	items, ok := value.([]any)
	if !ok {
		return Frame{}, errors.New("fluent: forward frame must be an array")
	}
	if len(items) < 2 {
		return Frame{}, errors.New("fluent: forward frame too short")
	}
	tag, ok := items[0].(string)
	if !ok || tag == "" {
		return Frame{}, errors.New("fluent: forward frame tag must be non-empty string")
	}
	if len(tag) > maxTagLength {
		return Frame{}, errors.New("fluent: forward frame tag too long")
	}
	frame := Frame{Tag: tag}
	var option map[string]any
	var err error
	switch second := items[1].(type) {
	case []any:
		frame.Mode = "forward"
		if len(items) >= 3 {
			if option, err = frameOption(items[2]); err != nil {
				return Frame{}, err
			}
		}
		if option != nil && optionString(option, "compressed") != "" {
			return Frame{}, errors.New("fluent: compressed option only supported in packed forward mode")
		}
		frame.Entries, err = decodeEntries(second, tag)
		if err != nil {
			return Frame{}, err
		}
	case []byte:
		frame.Mode = "packed_forward"
		if len(items) >= 3 {
			if option, err = frameOption(items[2]); err != nil {
				return Frame{}, err
			}
		}
		raw := second
		compressed := strings.ToLower(optionString(option, "compressed"))
		if compressed != "" {
			if compressed != "gzip" {
				return Frame{}, fmt.Errorf("fluent: unsupported compressed option %q", compressed)
			}
			inflated, err := gunzipLimited(raw, maxCompressedBytes)
			if err != nil {
				return Frame{}, err
			}
			raw = inflated
			frame.Mode = "compressed_packed_forward"
		}
		decoded, err := decodeBytes(raw, maxCompressedBytes)
		if err != nil {
			return Frame{}, err
		}
		entries, ok := decoded.([]any)
		if !ok {
			return Frame{}, errors.New("fluent: packed forward entries must be an array")
		}
		frame.Entries, err = decodeEntries(entries, tag)
		if err != nil {
			return Frame{}, err
		}
	default:
		frame.Mode = "message"
		entryTime, err := parseEntryTime(second)
		if err != nil {
			return Frame{}, err
		}
		if len(items) < 3 {
			return Frame{}, errors.New("fluent: message mode missing record")
		}
		record, ok := items[2].(map[string]any)
		if !ok {
			return Frame{}, errors.New("fluent: message record must be a map")
		}
		if len(items) >= 4 {
			if option, err = frameOption(items[3]); err != nil {
				return Frame{}, err
			}
		}
		if option != nil && optionString(option, "compressed") != "" {
			return Frame{}, errors.New("fluent: compressed option only supported in packed forward mode")
		}
		frame.Entries = []Entry{{Tag: tag, Time: entryTime, Record: sanitizeRecord(record)}}
	}
	if option != nil {
		if chunk, ok := option["chunk"].(string); ok {
			frame.Ack = chunk
		}
	}
	for index := range frame.Entries {
		if frame.Entries[index].Time.IsZero() {
			frame.Entries[index].Time = receivedAt.UTC()
		}
	}
	return frame, nil
}

func frameOption(value any) (map[string]any, error) {
	if value == nil {
		return nil, nil
	}
	option, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("fluent: frame option must be a map")
	}
	if compressed, exists := option["compressed"]; exists && compressed != nil {
		if _, ok := compressed.(string); !ok {
			return nil, errors.New("fluent: compressed option must be string")
		}
	}
	if chunk, exists := option["chunk"]; exists && chunk != nil {
		if _, ok := chunk.(string); !ok {
			return nil, errors.New("fluent: chunk option must be string")
		}
	}
	return option, nil
}

func optionString(option map[string]any, key string) string {
	if option == nil {
		return ""
	}
	value, _ := option[key].(string)
	return strings.TrimSpace(value)
}

func decodeEntries(items []any, tag string) ([]Entry, error) {
	if len(items) > maxEntriesPerFrame {
		return nil, errors.New("fluent: too many entries in forward frame")
	}
	entries := make([]Entry, 0, len(items))
	for index, item := range items {
		entryArray, ok := item.([]any)
		if !ok || len(entryArray) < 2 || len(entryArray) > 3 {
			return nil, fmt.Errorf("fluent: entry %d must be [time, record(, option)]", index)
		}
		entryTime, err := parseEntryTime(entryArray[0])
		if err != nil {
			return nil, fmt.Errorf("fluent: entry %d: %w", index, err)
		}
		record, ok := entryArray[1].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("fluent: entry %d record must be a map", index)
		}
		entries = append(entries, Entry{Tag: tag, Time: entryTime, Record: sanitizeRecord(record)})
	}
	return entries, nil
}

func parseEntryTime(value any) (time.Time, error) {
	switch typed := value.(type) {
	case EventTime:
		return time.Unix(int64(typed.Seconds), int64(typed.Nanos)).UTC(), nil
	case int64:
		return time.Unix(typed, 0).UTC(), nil
	case uint64:
		if typed > math.MaxInt64 {
			return time.Time{}, errors.New("fluent: entry time out of range")
		}
		return time.Unix(int64(typed), 0).UTC(), nil
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return time.Time{}, errors.New("fluent: invalid numeric entry time")
		}
		seconds := math.Floor(typed)
		return time.Unix(int64(seconds), int64((typed-seconds)*1e9)).UTC(), nil
	default:
		return time.Time{}, errors.New("fluent: entry time must be integer, float or EventTime ext")
	}
}

func gunzipLimited(data []byte, limit int) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("fluent: invalid gzip payload: %w", err)
	}
	defer reader.Close()
	inflated, err := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("fluent: gunzip payload: %w", err)
	}
	if len(inflated) > limit {
		return nil, errors.New("fluent: decompressed payload exceeds limit")
	}
	return inflated, nil
}

func sanitizeRecord(record map[string]any) map[string]any {
	if record == nil {
		return map[string]any{}
	}
	result := make(map[string]any, len(record))
	for key, value := range record {
		result[key] = sanitizeValue(value)
	}
	return result
}

func sanitizeValue(value any) any {
	switch typed := value.(type) {
	case nil, string, bool, int64, uint64:
		return typed
	case int:
		return int64(typed)
	case float64:
		switch {
		case math.IsNaN(typed):
			return "NaN"
		case math.IsInf(typed, 1):
			return "+Inf"
		case math.IsInf(typed, -1):
			return "-Inf"
		default:
			return typed
		}
	case []byte:
		return base64.StdEncoding.EncodeToString(typed)
	case ExtValue:
		return "0x" + hex.EncodeToString(typed.Data)
	case EventTime:
		return time.Unix(int64(typed.Seconds), int64(typed.Nanos)).UTC().Format(time.RFC3339Nano)
	case []any:
		items := make([]any, 0, len(typed))
		for _, item := range typed {
			items = append(items, sanitizeValue(item))
		}
		return items
	case map[string]any:
		return sanitizeRecord(typed)
	default:
		return fmt.Sprint(typed)
	}
}
