package plugin

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"io"
	"net"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/fluent"
)

func ffMpString(text string) []byte {
	length := len(text)
	switch {
	case length <= 31:
		return append([]byte{byte(0xa0 | length)}, text...)
	case length <= 0xff:
		return append([]byte{0xd9, byte(length)}, text...)
	default:
		return append([]byte{0xda, byte(length >> 8), byte(length)}, text...)
	}
}

func ffMpInt(value int64) []byte {
	if value >= 0 {
		return ffMpUint(uint64(value))
	}
	var buffer [9]byte
	buffer[0] = 0xd3
	binary.BigEndian.PutUint64(buffer[1:], uint64(value))
	return buffer[:]
}

func ffMpUint(value uint64) []byte {
	switch {
	case value <= 0x7f:
		return []byte{byte(value)}
	case value <= 0xff:
		return []byte{0xcc, byte(value)}
	case value <= 0xffff:
		return []byte{0xcd, byte(value >> 8), byte(value)}
	default:
		return []byte{0xce, byte(value >> 24), byte(value >> 16), byte(value >> 8), byte(value)}
	}
}

func ffMpArray(items ...[]byte) []byte {
	var result []byte
	if len(items) <= 15 {
		result = []byte{byte(0x90 | len(items))}
	} else {
		result = []byte{0xdc, byte(len(items) >> 8), byte(len(items))}
	}
	for _, item := range items {
		result = append(result, item...)
	}
	return result
}

func ffMpMap(entries map[string][]byte) []byte {
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := []byte{byte(0x80 | len(keys))}
	for _, key := range keys {
		result = append(result, ffMpString(key)...)
		result = append(result, entries[key]...)
	}
	return result
}

func ffMpBin(data []byte) []byte {
	return append([]byte{0xc4, byte(len(data))}, data...)
}

func ffMpEventTime(seconds, nanos uint32) []byte {
	buffer := []byte{0xd7, 0x00}
	var data [8]byte
	binary.BigEndian.PutUint32(data[0:4], seconds)
	binary.BigEndian.PutUint32(data[4:8], nanos)
	return append(buffer, data[:]...)
}

func ffMessageFrame(tag string, timestamp int64, record map[string][]byte, chunk string) []byte {
	option := map[string][]byte(nil)
	if chunk != "" {
		option = map[string][]byte{"chunk": ffMpString(chunk)}
	}
	parts := [][]byte{ffMpString(tag), ffMpInt(timestamp), ffMpMap(record)}
	if option != nil {
		parts = append(parts, ffMpMap(option))
	}
	return ffMpArray(parts...)
}

func ffForwardFrame(tag string, entries ...[]byte) []byte {
	return ffMpArray(ffMpString(tag), ffMpArray(entries...))
}

func ffEntry(timestamp int64, record map[string][]byte) []byte {
	return ffMpArray(ffMpInt(timestamp), ffMpMap(record))
}

func gzipTestBytes(t *testing.T, data []byte) []byte {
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

func TestParseFluentForwardPluginConfig_STD_ING_03(t *testing.T) {
	cfg, err := parseFluentForwardPluginConfig(map[string]any{"addr": "127.0.0.1:0"})
	if err != nil {
		t.Fatalf("parse defaults: %v", err)
	}
	if cfg.SourceID != "fluent-forward" || cfg.SourceType != ingest.SourceTypeFluent ||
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
		if _, err := parseFluentForwardPluginConfig(raw); err == nil {
			t.Fatalf("invalid config #%d must fail: %+v", index, raw)
		}
	}
	instance := NewFluentForwardPlugin(nil)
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

func waitFluentReady(t *testing.T, addr string) {
	t.Helper()
	waitForCondition(t, 3*time.Second, func() bool {
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		_ = conn.Close()
		return true
	}, "fluent_forward listener did not become ready")
}

func TestFluentForwardPluginReceiveAckAndHotUpdate_STD_ING_03(t *testing.T) {
	addr := freeTCPAddr(t)
	handler := &capturePluginHandler{}
	instance := NewFluentForwardPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "sourceId": "fluent-main", "readTimeout": "2s",
	}); err != nil {
		t.Fatalf("initialize fluent plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("fluent plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("fluent plugin did not stop after cancel")
		}
	}()
	waitFluentReady(t, addr)

	messageFrame := ffMessageFrame("app.access", 1766656800, map[string][]byte{
		"host":    ffMpString("edge-01"),
		"ip":      ffMpString("192.0.2.10"),
		"mac":     ffMpString("00:00:5e:00:53:01"),
		"account": ffMpString("alice"),
		"message": ffMpString("login succeeded"),
		"time":    ffMpString("record-time"),
	}, "chunk-msg-1")
	forwardFrame := ffForwardFrame("app.forward",
		ffEntry(1766656801, map[string][]byte{"host": ffMpString("edge-02")}),
		ffEntry(1766656802, map[string][]byte{"host": ffMpString("edge-03")}),
	)
	packedEntries := ffMpArray(
		ffEntry(1766656803, map[string][]byte{"host": ffMpString("edge-04")}),
		ffEntry(1766656804, map[string][]byte{"host": ffMpString("edge-05")}),
	)
	compressedFrame := ffMpArray(
		ffMpString("app.compressed"), ffMpBin(gzipTestBytes(t, packedEntries)),
		ffMpMap(map[string][]byte{
			"chunk": ffMpString("chunk-gzip-1"), "compressed": ffMpString("gzip"),
		}),
	)

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial fluent listener: %v", err)
	}
	stream := append(append(append([]byte(nil), messageFrame...), forwardFrame...), compressedFrame...)
	if _, err := conn.Write(stream); err != nil {
		t.Fatalf("write frames: %v", err)
	}
	readAck := func(chunk string) {
		expected := fluent.EncodeAck(chunk)
		buffer := make([]byte, len(expected))
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.ReadFull(conn, buffer); err != nil {
			t.Fatalf("read ack %q: %v", chunk, err)
		}
		if !bytes.Equal(buffer, expected) {
			t.Fatalf("ack mismatch: got %x want %x", buffer, expected)
		}
	}
	readAck("chunk-msg-1")
	readAck("chunk-gzip-1")
	_ = conn.Close()

	waitForCondition(t, 3*time.Second, func() bool {
		return handler.count() >= 5
	}, "fluent forward frames did not emit expected events")
	events := snapshotEvents(handler)
	if len(events) != 5 {
		t.Fatalf("events=%d, want 5", len(events))
	}
	first := events[0]
	if first.SourceID != "fluent-main" || first.SourceType != ingest.SourceTypeFluent ||
		first.Protocol != "fluent-forward" || first.Metadata["format"] != "fluent_forward" ||
		first.Metadata["tag"] != "app.access" || first.Metadata["mode"] != "message" {
		t.Fatalf("unexpected fluent raw event: %+v", first)
	}
	firstPayload := decodeEventPayload(t, first)
	if firstPayload["time"] != "2025-12-25T10:00:00Z" ||
		firstPayload["fluent.record_time"] != "record-time" ||
		firstPayload["fluent.tag"] != "app.access" || firstPayload["fluent.mode"] != "message" ||
		firstPayload["source"] != "edge-01" || firstPayload["hostname"] != "edge-01" ||
		firstPayload["ip"] != "192.0.2.10" || firstPayload["mac"] != "00:00:5e:00:53:01" ||
		firstPayload["account"] != "alice" || firstPayload["message"] != "login succeeded" {
		t.Fatalf("unexpected fluent payload: %+v", firstPayload)
	}

	secondPayload := decodeEventPayload(t, events[1])
	if secondPayload["source"] != "edge-02" || secondPayload["hostname"] != "edge-02" ||
		secondPayload["time"] != "2025-12-25T10:00:01Z" ||
		events[1].Metadata["mode"] != "forward" || events[1].Metadata["tag"] != "app.forward" {
		t.Fatalf("unexpected forward event: %+v payload=%+v", events[1], secondPayload)
	}
	fourthPayload := decodeEventPayload(t, events[3])
	if fourthPayload["source"] != "edge-04" ||
		fourthPayload["time"] != "2025-12-25T10:00:03Z" ||
		events[3].Metadata["mode"] != "compressed_packed_forward" ||
		events[3].Metadata["tag"] != "app.compressed" {
		t.Fatalf("unexpected compressed event: %+v payload=%+v", events[3], fourthPayload)
	}

	// 畸形帧被丢弃并关闭连接，监听保持可用。
	badConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial for bad frame: %v", err)
	}
	_, _ = badConn.Write([]byte{0xc1})
	_ = badConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buffer := make([]byte, 1)
	_, _ = badConn.Read(buffer)
	_ = badConn.Close()
	malformedConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial for malformed frame: %v", err)
	}
	_, _ = malformedConn.Write(ffMpArray(ffMpString("app.bad"), ffMpInt(1), ffMpString("not-map")))
	_ = malformedConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _ = malformedConn.Read(buffer)
	_ = malformedConn.Close()
	time.Sleep(120 * time.Millisecond)
	if handler.count() != 5 {
		t.Fatalf("malformed frames must not emit events, got %d", handler.count())
	}

	// 热更新监听地址与来源 ID。
	updatedAddr := freeTCPAddr(t)
	if err := instance.UpdateConfig(map[string]any{
		"addr": updatedAddr, "sourceId": "fluent-hot", "readTimeout": "2s",
	}); err != nil {
		t.Fatalf("hot update fluent plugin: %v", err)
	}
	waitFluentReady(t, updatedAddr)
	waitForCondition(t, 3*time.Second, func() bool {
		hotConn, err := net.Dial("tcp", updatedAddr)
		if err != nil {
			return false
		}
		_, writeErr := hotConn.Write(ffMessageFrame("app.hot", 1766656810, map[string][]byte{
			"host": ffMpString("edge-hot"),
		}, ""))
		_ = hotConn.Close()
		if writeErr != nil {
			return false
		}
		for _, event := range snapshotEvents(handler) {
			if event.SourceID == "fluent-hot" {
				return true
			}
		}
		return false
	}, "hot updated fluent listener did not emit event")
	if err := instance.UpdateConfig(map[string]any{
		"addr": updatedAddr, "sourceId": "", "readTimeout": "2s",
	}); err == nil {
		t.Fatal("invalid hot update config must fail")
	}
}

func TestFluentForwardPluginRejectsOversizedFrame_STD_ING_03(t *testing.T) {
	addr := freeTCPAddr(t)
	handler := &capturePluginHandler{}
	instance := NewFluentForwardPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "sourceId": "fluent-small", "maxFrameBytes": 1024, "readTimeout": "2s",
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
				t.Fatalf("fluent plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("fluent plugin did not stop after cancel")
		}
	}()
	waitFluentReady(t, addr)
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	bigRecord := map[string][]byte{"host": ffMpString("edge-big"), "payload": ffMpString(strings.Repeat("x", 2000))}
	_, _ = conn.Write(ffMessageFrame("app.big", 1766656800, bigRecord, ""))
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buffer := make([]byte, 1)
	_, _ = conn.Read(buffer)
	_ = conn.Close()
	time.Sleep(120 * time.Millisecond)
	if handler.count() != 0 {
		t.Fatalf("oversized frame must be dropped, got %d events", handler.count())
	}
}
