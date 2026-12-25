package fluent

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"math"
	"sort"
	"strings"
	"testing"
	"time"
)

func mpUint(value uint64) []byte {
	switch {
	case value <= 0x7f:
		return []byte{byte(value)}
	case value <= 0xff:
		return []byte{0xcc, byte(value)}
	case value <= 0xffff:
		return []byte{0xcd, byte(value >> 8), byte(value)}
	case value <= 0xffffffff:
		return []byte{0xce, byte(value >> 24), byte(value >> 16), byte(value >> 8), byte(value)}
	default:
		return []byte{0xcf, byte(value >> 56), byte(value >> 48), byte(value >> 40), byte(value >> 32),
			byte(value >> 24), byte(value >> 16), byte(value >> 8), byte(value)}
	}
}

func mpEncode(value any) []byte {
	switch typed := value.(type) {
	case nil:
		return []byte{0xc0}
	case bool:
		if typed {
			return []byte{0xc3}
		}
		return []byte{0xc2}
	case string:
		return encodeString(typed)
	case int:
		return mpEncode(int64(typed))
	case int64:
		if typed >= 0 {
			return mpUint(uint64(typed))
		}
		var buffer [9]byte
		buffer[0] = 0xd3
		binary.BigEndian.PutUint64(buffer[1:], uint64(typed))
		return buffer[:]
	case uint64:
		return mpUint(typed)
	case float64:
		var buffer [9]byte
		buffer[0] = 0xcb
		binary.BigEndian.PutUint64(buffer[1:], math.Float64bits(typed))
		return buffer[:]
	case []byte:
		return append([]byte{0xc4, byte(len(typed))}, typed...)
	case EventTime:
		buffer := []byte{0xd7, 0x00}
		var data [8]byte
		binary.BigEndian.PutUint32(data[0:4], typed.Seconds)
		binary.BigEndian.PutUint32(data[4:8], typed.Nanos)
		return append(buffer, data[:]...)
	case ExtValue:
		buffer := []byte{0xc7, byte(len(typed.Data)), byte(typed.Type)}
		return append(buffer, typed.Data...)
	case []any:
		var result []byte
		if len(typed) <= 15 {
			result = []byte{byte(0x90 | len(typed))}
		} else {
			result = []byte{0xdc, byte(len(typed) >> 8), byte(len(typed))}
		}
		for _, item := range typed {
			result = append(result, mpEncode(item)...)
		}
		return result
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		var result []byte
		if len(keys) <= 15 {
			result = []byte{byte(0x80 | len(keys))}
		} else {
			result = []byte{0xde, byte(len(keys) >> 8), byte(len(keys))}
		}
		for _, key := range keys {
			result = append(result, mpEncode(key)...)
			result = append(result, mpEncode(typed[key])...)
		}
		return result
	default:
		panic("unsupported test msgpack type")
	}
}

func decodeTestValue(t *testing.T, data []byte) any {
	t.Helper()
	decoder := NewDecoder(bytes.NewReader(data), 16<<20)
	value, err := decoder.Decode()
	if err != nil {
		t.Fatalf("decode msgpack value: %v", err)
	}
	return value
}

func decodeTestFrame(t *testing.T, value any, receivedAt time.Time) Frame {
	t.Helper()
	frame, err := DecodeFrame(value, receivedAt)
	if err != nil {
		t.Fatalf("decode forward frame: %v", err)
	}
	return frame
}

func TestMsgpackDecoderAllTypes_STD_ING_03(t *testing.T) {
	record := map[string]any{
		"str": "hello", "int": int64(-7), "uint": uint64(4294967296), "float": 1.5,
		"bool": true, "nil": nil, "bin": []byte{1, 2, 3},
		"array": []any{int64(1), "two"}, "nested": map[string]any{"k": "v"},
		"time": EventTime{Seconds: 1766656800, Nanos: 500}, "ext": ExtValue{Type: 3, Data: []byte{9, 8}},
	}
	encoded := mpEncode(record)
	value := decodeTestValue(t, encoded)
	decoded := value.(map[string]any)
	if decoded["str"] != "hello" || decoded["int"] != int64(-7) ||
		decoded["uint"] != uint64(4294967296) || decoded["float"] != 1.5 ||
		decoded["bool"] != true || decoded["nil"] != nil {
		t.Fatalf("unexpected decoded scalars: %+v", decoded)
	}
	if !bytes.Equal(decoded["bin"].([]byte), []byte{1, 2, 3}) {
		t.Fatalf("unexpected bin: %+v", decoded["bin"])
	}
	eventTime, ok := decoded["time"].(EventTime)
	if !ok || eventTime.Seconds != 1766656800 || eventTime.Nanos != 500 {
		t.Fatalf("unexpected event time ext: %+v", decoded["time"])
	}
	ext, ok := decoded["ext"].(ExtValue)
	if !ok || ext.Type != 3 || !bytes.Equal(ext.Data, []byte{9, 8}) {
		t.Fatalf("unexpected ext: %+v", decoded["ext"])
	}
	if !strings.HasPrefix(string(mpEncode("x"+strings.Repeat("y", 40))), "\xd9") {
		t.Fatal("str8 marker expected for 41-byte string")
	}
	if got := decodeTestValue(t, encodeString(strings.Repeat("z", 300))); got != strings.Repeat("z", 300) {
		t.Fatalf("str16 decode failed: %T", got)
	}
}

func TestMsgpackDecoderStreamingAndErrors_STD_ING_03(t *testing.T) {
	stream := append(mpEncode("first"), mpEncode(map[string]any{"n": int64(2)})...)
	decoder := NewDecoder(bytes.NewReader(stream), 1024)
	first, err := decoder.Decode()
	if err != nil || first != "first" {
		t.Fatalf("first stream value=%v err=%v", first, err)
	}
	second, err := decoder.Decode()
	if err != nil {
		t.Fatalf("second stream value: %v", err)
	}
	if second.(map[string]any)["n"] != int64(2) {
		t.Fatalf("unexpected second value: %+v", second)
	}
	if _, err := decoder.Decode(); err == nil {
		t.Fatal("stream EOF must return error")
	}

	for name, data := range map[string][]byte{
		"unsupported marker": {0xc1},
		"truncated string":   {0xa5, 'a', 'b'},
		"truncated array":    {0x92, 0x01},
		"non-string key":     {0x81, 0x01, 0xa1, 'a'},
		"trailing bytes":     mpEncode("x"),
	} {
		if name == "trailing bytes" {
			if _, err := decodeBytes(append(mpEncode("x"), 0x00), 1024); err == nil {
				t.Fatal("trailing bytes must be rejected")
			}
			continue
		}
		if _, err := decodeBytes(data, 1024); err == nil {
			t.Fatalf("%s must be rejected", name)
		}
	}
	if _, err := decodeBytes(mpEncode(map[string]any{"n": int64(1)}), 2); err == nil {
		t.Fatal("maxBytes limit must be enforced")
	}
	deep := any(int64(1))
	for index := 0; index < maxDepth+2; index++ {
		deep = []any{deep}
	}
	if _, err := decodeBytes(mpEncode(deep), 1<<20); err == nil {
		t.Fatal("excessive nesting must be rejected")
	}
	// 集合元素数量上限。
	tooMany := []byte{0xdd, 0x00, 0x01, 0x00, 0x01}
	if _, err := decodeBytes(tooMany, 1<<20); err == nil {
		t.Fatal("array over limit must be rejected")
	}
}

func TestEncodeAck_STD_ING_03(t *testing.T) {
	for _, chunk := range []string{"short", strings.Repeat("c", 40)} {
		encoded := EncodeAck(chunk)
		decoded := decodeTestValue(t, encoded).(map[string]any)
		if decoded["ack"] != chunk || len(decoded) != 1 {
			t.Fatalf("ack decode=%+v chunk=%q", decoded, chunk)
		}
	}
}

func TestDecodeFrameModes_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

	messageFrame := decodeTestFrame(t, decodeTestValue(t, mpEncode([]any{
		"app.access", int64(1766656800),
		map[string]any{"host": "edge-01", "message": "hello"}, nil,
	})), received)
	if messageFrame.Mode != "message" || messageFrame.Tag != "app.access" || len(messageFrame.Entries) != 1 {
		t.Fatalf("unexpected message frame: %+v", messageFrame)
	}
	if !messageFrame.Entries[0].Time.Equal(time.Date(2025, 12, 25, 10, 0, 0, 0, time.UTC)) ||
		messageFrame.Entries[0].Record["host"] != "edge-01" {
		t.Fatalf("unexpected message entry: %+v", messageFrame.Entries[0])
	}

	eventTimeFrame := decodeTestFrame(t, decodeTestValue(t, mpEncode([]any{
		"app.time", EventTime{Seconds: 1766656800, Nanos: 500000000},
		map[string]any{"host": "edge-02"},
	})), received)
	if !eventTimeFrame.Entries[0].Time.Equal(time.Date(2025, 12, 25, 10, 0, 0, 500000000, time.UTC)) {
		t.Fatalf("EventTime entry time=%s", eventTimeFrame.Entries[0].Time)
	}

	floatTimeFrame := decodeTestFrame(t, decodeTestValue(t, mpEncode([]any{
		"app.float", 1766656800.25, map[string]any{"host": "edge-03"},
	})), received)
	if !floatTimeFrame.Entries[0].Time.Equal(time.Date(2025, 12, 25, 10, 0, 0, 250000000, time.UTC)) {
		t.Fatalf("float time entry=%s", floatTimeFrame.Entries[0].Time)
	}

	forwardFrame := decodeTestFrame(t, decodeTestValue(t, mpEncode([]any{
		"app.forward", []any{
			[]any{int64(1766656800), map[string]any{"host": "edge-04"}},
			[]any{EventTime{Seconds: 1766656801, Nanos: 0}, map[string]any{"host": "edge-05"}},
		},
	})), received)
	if forwardFrame.Mode != "forward" || len(forwardFrame.Entries) != 2 ||
		forwardFrame.Entries[1].Record["host"] != "edge-05" {
		t.Fatalf("unexpected forward frame: %+v", forwardFrame)
	}

	packedEntries := mpEncode([]any{
		[]any{int64(1766656800), map[string]any{"host": "edge-06"}},
		[]any{int64(1766656802), map[string]any{"host": "edge-07"}},
	})
	packedFrame := decodeTestFrame(t, decodeTestValue(t, mpEncode([]any{
		"app.packed", packedEntries, map[string]any{"chunk": "chunk-packed", "size": int64(100)},
	})), received)
	if packedFrame.Mode != "packed_forward" || packedFrame.Ack != "chunk-packed" ||
		len(packedFrame.Entries) != 2 || packedFrame.Entries[1].Record["host"] != "edge-07" {
		t.Fatalf("unexpected packed frame: %+v", packedFrame)
	}

	compressed := gzipBytes(t, packedEntries)
	compressedFrame := decodeTestFrame(t, decodeTestValue(t, mpEncode([]any{
		"app.compressed", compressed, map[string]any{"chunk": "chunk-gzip", "compressed": "gzip"},
	})), received)
	if compressedFrame.Mode != "compressed_packed_forward" || compressedFrame.Ack != "chunk-gzip" ||
		len(compressedFrame.Entries) != 2 {
		t.Fatalf("unexpected compressed frame: %+v", compressedFrame)
	}

	emptyForward := decodeTestFrame(t, decodeTestValue(t, mpEncode([]any{
		"app.empty", []any{},
	})), received)
	if len(emptyForward.Entries) != 0 || emptyForward.Mode != "forward" {
		t.Fatalf("unexpected empty forward frame: %+v", emptyForward)
	}

	sanitized := decodeTestFrame(t, decodeTestValue(t, mpEncode([]any{
		"app.sanitize", int64(1766656800), map[string]any{
			"bin": []byte("hi"), "nan": math.NaN(), "inf": math.Inf(1),
			"time_in_record": EventTime{Seconds: 1766656800, Nanos: 0},
			"ext":            ExtValue{Type: 5, Data: []byte{0xab}}, "list": []any{math.Inf(-1)},
		},
	})), received)
	entryRecord := sanitized.Entries[0].Record
	if entryRecord["bin"] != base64.StdEncoding.EncodeToString([]byte("hi")) ||
		entryRecord["nan"] != "NaN" || entryRecord["inf"] != "+Inf" ||
		entryRecord["ext"] != "0xab" ||
		entryRecord["time_in_record"] != "2025-12-25T10:00:00Z" {
		t.Fatalf("unexpected sanitized record: %+v", entryRecord)
	}
	if list, ok := entryRecord["list"].([]any); !ok || list[0] != "-Inf" {
		t.Fatalf("unexpected nested sanitize: %+v", entryRecord["list"])
	}
}

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	buffer := bytes.NewBuffer(nil)
	writer := gzip.NewWriter(buffer)
	if _, err := writer.Write(data); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buffer.Bytes()
}

func TestDecodeFrameRejectsInvalid_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	validPacked := mpEncode([]any{[]any{int64(1766656800), map[string]any{"host": "a"}}})
	cases := map[string]any{
		"not array":              "text",
		"too short":              []any{"tag"},
		"empty tag":              []any{"", int64(1), map[string]any{}},
		"tag too long":           []any{strings.Repeat("t", maxTagLength+1), int64(1), map[string]any{}},
		"message missing record": []any{"tag", int64(1)},
		"record not map":         []any{"tag", int64(1), "record"},
		"invalid time type":      []any{"tag", "not-time", map[string]any{}},
		"float NaN time":         []any{"tag", math.NaN(), map[string]any{}},
		"option not map":         []any{"tag", int64(1), map[string]any{}, "option"},
		"chunk not string":       []any{"tag", int64(1), map[string]any{}, map[string]any{"chunk": int64(1)}},
		"compressed not string":  []any{"tag", int64(1), map[string]any{}, map[string]any{"compressed": true}},
		"message compressed": []any{
			"tag", int64(1), map[string]any{}, map[string]any{"compressed": "gzip"},
		},
		"forward compressed": []any{
			"tag", []any{}, map[string]any{"compressed": "gzip"},
		},
		"packed invalid msgpack": []any{"tag", []byte{0xc1}, map[string]any{}},
		"packed not array":       []any{"tag", mpEncode(map[string]any{"a": int64(1)}), map[string]any{}},
		"packed trailing bytes":  []any{"tag", append(append([]byte(nil), validPacked...), 0x00), map[string]any{}},
		"unknown compression":    []any{"tag", validPacked, map[string]any{"compressed": "zstd"}},
		"corrupt gzip":           []any{"tag", []byte("not-gzip"), map[string]any{"compressed": "gzip"}},
		"entry not array":        []any{"tag", []any{"bad"}},
		"entry missing record":   []any{"tag", []any{[]any{int64(1)}}},
		"entry record not map":   []any{"tag", []any{[]any{int64(1), "record"}}},
		"entry time invalid":     []any{"tag", []any{[]any{"bad", map[string]any{}}}},
	}
	for name, value := range cases {
		if frame, err := DecodeFrame(value, received); err == nil {
			t.Fatalf("%s: expected error, got %+v", name, frame)
		}
	}
	tooManyEntries := make([]any, maxEntriesPerFrame+1)
	for index := range tooManyEntries {
		tooManyEntries[index] = []any{int64(1), map[string]any{}}
	}
	if _, err := DecodeFrame([]any{"tag", tooManyEntries}, received); err == nil {
		t.Fatal("too many entries must be rejected")
	}
}
