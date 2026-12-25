package plugin

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/beats"
)

func beatsUint32(value uint32) []byte {
	buffer := make([]byte, 4)
	binary.BigEndian.PutUint32(buffer, value)
	return buffer
}

func beatsWindow(size uint32) []byte {
	return append([]byte{'2', 'W'}, beatsUint32(size)...)
}

func beatsFrame(frameType byte, sequence uint32, payload []byte) []byte {
	result := []byte{'2', frameType}
	result = append(result, beatsUint32(sequence)...)
	result = append(result, beatsUint32(uint32(len(payload)))...)
	return append(result, payload...)
}

func beatsPairs(pairs map[string]string) []byte {
	var result []byte
	for key, value := range pairs {
		result = append(result, beatsUint32(uint32(len(key)))...)
		result = append(result, key...)
		result = append(result, beatsUint32(uint32(len(value)))...)
		result = append(result, value...)
	}
	return result
}

func beatsJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal beats JSON: %v", err)
	}
	return encoded
}

func beatsZlib(t *testing.T, data []byte) []byte {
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

func TestParseBeatsPluginConfig_STD_ING_05(t *testing.T) {
	cfg, err := parseBeatsPluginConfig(map[string]any{"addr": "127.0.0.1:0"})
	if err != nil {
		t.Fatalf("parse defaults: %v", err)
	}
	if cfg.SourceID != "beats" || cfg.SourceType != ingest.SourceTypeBeats ||
		cfg.MaxFrameBytes != 4<<20 || cfg.ReadTimeout != 60*time.Second {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	invalid := []map[string]any{
		{},
		{"addr": "127.0.0.1:0", "sourceId": ""},
		{"addr": "127.0.0.1:0", "sourceId": strings.Repeat("a", 129)},
		{"addr": "127.0.0.1:0", "sourceType": strings.Repeat("b", 65)},
		{"addr": "127.0.0.1:0", "maxFrameBytes": 1023},
		{"addr": "127.0.0.1:0", "maxFrameBytes": 16<<20 + 1},
		{"addr": "127.0.0.1:0", "readTimeout": "0s"},
		{"addr": "127.0.0.1:0", "readTimeout": "-1s"},
	}
	for index, raw := range invalid {
		if _, err := parseBeatsPluginConfig(raw); err == nil {
			t.Fatalf("invalid config #%d must fail: %+v", index, raw)
		}
	}
	instance := NewBeatsPlugin(nil)
	if err := instance.Initialize(invalid[0]); err == nil {
		t.Fatal("initialize must reject invalid config")
	}
	if err := instance.UpdateConfig(map[string]any{"addr": "127.0.0.1:0"}); err == nil ||
		!strings.Contains(err.Error(), "not initialized") {
		t.Fatalf("update before initialize must fail, err=%v", err)
	}
	if err := instance.Start(context.Background(), &capturePluginHandler{}); err == nil {
		t.Fatal("start before initialize must fail")
	}
	if err := instance.Stop(context.Background()); err != nil {
		t.Fatalf("stop must be no-op: %v", err)
	}
}

func waitBeatsReady(t *testing.T, addr string) {
	t.Helper()
	waitForCondition(t, 3*time.Second, func() bool {
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		_ = conn.Close()
		return true
	}, "beats listener did not become ready")
}

func TestBeatsPluginFramesAckAndHotUpdate_STD_ING_05(t *testing.T) {
	addr := freeTCPAddr(t)
	handler := &capturePluginHandler{}
	instance := NewBeatsPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "sourceId": "beats-main", "readTimeout": "2s",
	}); err != nil {
		t.Fatalf("initialize beats plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("beats plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("beats plugin did not stop after cancel")
		}
	}()
	waitBeatsReady(t, addr)

	dataPayload := beatsPairs(map[string]string{
		"@timestamp": "2026-12-25T10:00:00Z",
		"message":    "login failed",
		"host.name":  "edge-01",
		"host.ip":    "192.0.2.10",
		"host.mac":   "00:00:5e:00:53:01",
		"user.name":  "alice",
	})
	jsonPayload := beatsJSON(t, map[string]any{
		"@timestamp": "2026-12-25T10:00:01Z",
		"message":    "login succeeded",
		"host":       map[string]any{"name": "edge-02"},
		"log":        map[string]any{"level": "INFO"},
	})
	compressedJSON := beatsZlib(t, beatsJSON(t, map[string]any{
		"@timestamp": "2026-12-25T10:00:02Z",
		"message":    "compressed json",
		"host.name":  "edge-03",
	}))
	compressedPairs := beatsZlib(t, beatsPairs(map[string]string{
		"@timestamp": "2026-12-25T10:00:03Z",
		"message":    "compressed pairs",
		"host.name":  "edge-04",
	}))
	stream := append(beatsWindow(1024*1024), beatsFrame('D', 1, dataPayload)...)
	stream = append(stream, beatsFrame('J', 2, jsonPayload)...)
	stream = append(stream, beatsFrame('C', 3, compressedJSON)...)
	stream = append(stream, beatsFrame('C', 4, compressedPairs)...)

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial beats listener: %v", err)
	}
	if _, err := conn.Write(stream); err != nil {
		t.Fatalf("write beats frames: %v", err)
	}
	for _, sequence := range []uint32{1, 2, 3, 4} {
		expected := beats.EncodeAck(sequence)
		buffer := make([]byte, len(expected))
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.ReadFull(conn, buffer); err != nil {
			t.Fatalf("read ack %d: %v", sequence, err)
		}
		if !bytes.Equal(buffer, expected) {
			t.Fatalf("ack mismatch for %d: got %x want %x", sequence, buffer, expected)
		}
	}
	_ = conn.Close()

	waitForCondition(t, 3*time.Second, func() bool {
		return handler.count() >= 4
	}, "beats frames did not emit expected events")
	events := snapshotEvents(handler)
	if len(events) != 4 {
		t.Fatalf("events=%d, want 4", len(events))
	}
	first := events[0]
	if first.SourceID != "beats-main" || first.SourceType != ingest.SourceTypeBeats ||
		first.Protocol != "beats-tcp" || first.Metadata["format"] != "beats_v2" ||
		first.Metadata["frame"] != "D" || first.Metadata["sequence"] != "1" {
		t.Fatalf("unexpected beats raw event: %+v", first)
	}
	firstPayload := decodeEventPayload(t, first)
	if firstPayload["time"] != "2026-12-25T10:00:00Z" || firstPayload["hostname"] != "edge-01" ||
		firstPayload["ip"] != "192.0.2.10" || firstPayload["mac"] != "00:00:5e:00:53:01" ||
		firstPayload["account"] != "alice" || firstPayload["source"] != "edge-01" ||
		firstPayload["message"] != "login failed" || firstPayload["beats.frame"] != "D" ||
		firstPayload["@timestamp"] != "2026-12-25T10:00:00Z" {
		t.Fatalf("unexpected beats D payload: %+v", firstPayload)
	}
	secondPayload := decodeEventPayload(t, events[1])
	if secondPayload["time"] != "2026-12-25T10:00:01Z" || secondPayload["hostname"] != "edge-02" ||
		secondPayload["source"] != "edge-02" || secondPayload["message"] != "login succeeded" ||
		secondPayload["beats.frame"] != "J" {
		t.Fatalf("unexpected beats J payload: %+v", secondPayload)
	}
	nestedLog, ok := secondPayload["log"].(map[string]any)
	if !ok || nestedLog["level"] != "INFO" {
		t.Fatalf("nested JSON fields must be preserved: %+v", secondPayload["log"])
	}
	thirdPayload := decodeEventPayload(t, events[2])
	if thirdPayload["hostname"] != "edge-03" || thirdPayload["message"] != "compressed json" ||
		thirdPayload["beats.frame"] != "C" || thirdPayload["time"] != "2026-12-25T10:00:02Z" {
		t.Fatalf("unexpected beats compressed JSON payload: %+v", thirdPayload)
	}
	fourthPayload := decodeEventPayload(t, events[3])
	if fourthPayload["hostname"] != "edge-04" || fourthPayload["message"] != "compressed pairs" ||
		fourthPayload["source"] != "edge-04" || fourthPayload["time"] != "2026-12-25T10:00:03Z" {
		t.Fatalf("unexpected beats compressed pairs payload: %+v", fourthPayload)
	}

	// 畸形帧关闭连接且监听保持可用。
	badConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial for bad frame: %v", err)
	}
	_, _ = badConn.Write([]byte{'2', 'X'})
	_ = badConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buffer := make([]byte, 1)
	_, _ = badConn.Read(buffer)
	_ = badConn.Close()
	time.Sleep(120 * time.Millisecond)
	if handler.count() != 4 {
		t.Fatalf("malformed frame must not emit events, got %d", handler.count())
	}

	// 热更新监听地址与来源 ID。
	updatedAddr := freeTCPAddr(t)
	if err := instance.UpdateConfig(map[string]any{
		"addr": updatedAddr, "sourceId": "beats-hot", "readTimeout": "2s",
	}); err != nil {
		t.Fatalf("hot update beats plugin: %v", err)
	}
	waitBeatsReady(t, updatedAddr)
	waitForCondition(t, 3*time.Second, func() bool {
		hotConn, err := net.Dial("tcp", updatedAddr)
		if err != nil {
			return false
		}
		payload := beatsFrame('J', 9, beatsJSON(t, map[string]any{
			"@timestamp": "2026-12-25T10:00:09Z", "message": "hot", "host.name": "edge-hot",
		}))
		_, writeErr := hotConn.Write(payload)
		if writeErr == nil {
			ack := make([]byte, 6)
			_ = hotConn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			_, _ = io.ReadFull(hotConn, ack)
		}
		_ = hotConn.Close()
		if writeErr != nil {
			return false
		}
		for _, event := range snapshotEvents(handler) {
			if event.SourceID == "beats-hot" {
				return true
			}
		}
		return false
	}, "hot updated beats listener did not emit event")
	if err := instance.UpdateConfig(map[string]any{
		"addr": updatedAddr, "sourceId": "", "readTimeout": "2s",
	}); err == nil {
		t.Fatal("invalid hot update config must fail")
	}
}

func TestBeatsPluginRejectsOversizedFrame_STD_ING_05(t *testing.T) {
	addr := freeTCPAddr(t)
	handler := &capturePluginHandler{}
	instance := NewBeatsPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "sourceId": "beats-small", "maxFrameBytes": 1024, "readTimeout": "2s",
	}); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("beats plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("beats plugin did not stop after cancel")
		}
	}()
	waitBeatsReady(t, addr)
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	oversized := beatsFrame('J', 1, beatsJSON(t, map[string]any{
		"@timestamp": "2026-12-25T10:00:00Z", "message": strings.Repeat("x", 2000),
	}))
	_, _ = conn.Write(oversized)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buffer := make([]byte, 1)
	_, _ = conn.Read(buffer)
	_ = conn.Close()
	time.Sleep(120 * time.Millisecond)
	if handler.count() != 0 {
		t.Fatalf("oversized frame must be dropped, got %d events", handler.count())
	}
}
