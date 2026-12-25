package beats

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"testing"
)

func testUint32(value uint32) []byte {
	buffer := make([]byte, 4)
	binary.BigEndian.PutUint32(buffer, value)
	return buffer
}

func testWindowFrame(size uint32) []byte {
	return append([]byte{Version2, FrameWindow}, testUint32(size)...)
}

func testFrame(frameType byte, sequence uint32, payload []byte) []byte {
	result := []byte{Version2, frameType}
	result = append(result, testUint32(sequence)...)
	result = append(result, testUint32(uint32(len(payload)))...)
	return append(result, payload...)
}

func testPairs(pairs map[string]string) []byte {
	var result []byte
	for key, value := range pairs {
		result = append(result, testUint32(uint32(len(key)))...)
		result = append(result, key...)
		result = append(result, testUint32(uint32(len(value)))...)
		result = append(result, value...)
	}
	return result
}

func testJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal test JSON: %v", err)
	}
	return encoded
}

func testZlib(t *testing.T, data []byte) []byte {
	t.Helper()
	buffer := bytes.NewBuffer(nil)
	writer := zlib.NewWriter(buffer)
	if _, err := writer.Write(data); err != nil {
		t.Fatalf("zlib write: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("zlib close: %v", err)
	}
	return buffer.Bytes()
}

func TestDecoderFrames_STD_ING_05(t *testing.T) {
	stream := append(append(append(append(
		testWindowFrame(1024*1024),
		testFrame(FrameData, 1, testPairs(map[string]string{
			"@timestamp": "2026-12-25T10:00:00Z",
			"message":    "login failed",
			"host.name":  "edge-01",
		}))...),
		testFrame(FrameJSON, 2, testJSON(t, map[string]any{
			"@timestamp": "2026-12-25T10:00:01Z",
			"message":    "login succeeded",
			"host.name":  "edge-02",
			"log.level":  "INFO",
		}))...),
		testFrame(FrameCompressed, 3, testZlib(t, testJSON(t, map[string]any{
			"@timestamp": "2026-12-25T10:00:02Z",
			"message":    "compressed json",
			"host.name":  "edge-03",
		})))...),
		testFrame(FrameCompressed, 4, testZlib(t, testPairs(map[string]string{
			"@timestamp": "2026-12-25T10:00:03Z",
			"message":    "compressed pairs",
			"host.name":  "edge-04",
		})))...,
	)
	decoder := NewDecoder(bytes.NewReader(stream), 64*1024)
	window, err := decoder.Next()
	if err != nil || window.Type != FrameWindow || window.WindowSize != 1024*1024 {
		t.Fatalf("window frame=%+v err=%v", window, err)
	}
	first, err := decoder.Next()
	if err != nil || first.Type != FrameData || first.Sequence != 1 ||
		first.Record["message"] != "login failed" || first.Record["host.name"] != "edge-01" {
		t.Fatalf("data frame=%+v err=%v", first, err)
	}
	second, err := decoder.Next()
	if err != nil || second.Type != FrameJSON || second.Sequence != 2 ||
		second.Record["message"] != "login succeeded" || second.Record["log.level"] != "INFO" {
		t.Fatalf("json frame=%+v err=%v", second, err)
	}
	third, err := decoder.Next()
	if err != nil || third.Type != FrameCompressed || third.Sequence != 3 ||
		third.Record["message"] != "compressed json" || third.Record["host.name"] != "edge-03" {
		t.Fatalf("compressed json frame=%+v err=%v", third, err)
	}
	fourth, err := decoder.Next()
	if err != nil || fourth.Type != FrameCompressed || fourth.Sequence != 4 ||
		fourth.Record["message"] != "compressed pairs" || fourth.Record["host.name"] != "edge-04" {
		t.Fatalf("compressed pairs frame=%+v err=%v", fourth, err)
	}
	if _, err := decoder.Next(); err == nil {
		t.Fatal("EOF must return error")
	}
}

func TestDecoderRejectsInvalid_STD_ING_05(t *testing.T) {
	cases := map[string][]byte{
		"wrong version":       append([]byte{'1', FrameWindow}, testUint32(100)...),
		"unsupported type":    {Version2, 'X'},
		"truncated window":    {Version2, FrameWindow, 0, 0},
		"truncated header":    {Version2, FrameData, 0, 0},
		"oversized payload":   {Version2, FrameData, 0, 0, 0, 1, 0, 0, 0x10, 0},
		"truncated payload":   {Version2, FrameData, 0, 0, 0, 1, 0, 0, 0, 5, 'a'},
		"ack from client":     {Version2, FrameAck},
		"empty data payload":  testFrame(FrameData, 1, nil),
		"invalid json frame":  testFrame(FrameJSON, 1, []byte(`[1,2]`)),
		"trailing json":       testFrame(FrameJSON, 1, []byte(`{"a":1} {"b":2}`)),
		"empty json object":   testFrame(FrameJSON, 1, []byte(`{}`)),
		"invalid zlib":        testFrame(FrameCompressed, 1, []byte("not-zlib")),
		"pairs truncated key": testFrame(FrameData, 1, append(testUint32(10), []byte("abc")...)),
		"pairs truncated val": testFrame(FrameData, 1, append(append(testUint32(1), 'k'), testUint32(9)...)),
		"pairs empty key":     testFrame(FrameData, 1, append(append(testUint32(0), testUint32(1)...), 'v')),
		"pairs duplicate key": testFrame(FrameData, 1, append(
			append(append(append(testUint32(1), 'k'), testUint32(1)...), 'a'),
			append(append(append(testUint32(1), 'k'), testUint32(1)...), 'b')...)),
		"pairs empty payload": testFrame(FrameData, 1, nil),
	}
	for name, stream := range cases {
		decoder := NewDecoder(bytes.NewReader(stream), 1024*1024)
		if _, err := decoder.Next(); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
	// JSON 载荷超过 maxPayloadBytes 拒绝（stream 头部长度 2048，上限 1024）。
	oversizedJSON := testFrame(FrameJSON, 1, bytes.Repeat([]byte(" "), 2048))
	if _, err := NewDecoder(bytes.NewReader(oversizedJSON), 1024).Next(); err == nil {
		t.Fatal("payload over maxPayloadBytes must be rejected")
	}
	// 压缩载荷解压后超过上限拒绝。
	large := testZlib(t, bytes.Repeat([]byte("x"), maxInflatedBytes+1))
	largeFrame := testFrame(FrameCompressed, 1, large)
	if _, err := NewDecoder(bytes.NewReader(largeFrame), 32<<20).Next(); err == nil {
		t.Fatal("inflated payload over limit must be rejected")
	}
	// 键值对数量上限。
	var tooManyPairs []byte
	for index := 0; index < maxPairs+1; index++ {
		key := []byte(fmt.Sprintf("k%d", index))
		tooManyPairs = append(tooManyPairs, testUint32(uint32(len(key)))...)
		tooManyPairs = append(tooManyPairs, key...)
		tooManyPairs = append(tooManyPairs, testUint32(1)...)
		tooManyPairs = append(tooManyPairs, 'v')
	}
	if _, err := ParsePairs(tooManyPairs); err == nil {
		t.Fatal("too many pairs must be rejected")
	}
}

func TestEncodeAck_STD_ING_05(t *testing.T) {
	ack := EncodeAck(0x01020304)
	expected := []byte{'2', 'A', 0x01, 0x02, 0x03, 0x04}
	if !bytes.Equal(ack, expected) {
		t.Fatalf("ack=%x, want %x", ack, expected)
	}
}
