package plugin

import (
	"bytes"
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest/beats"
)

func TestBeatsPluginBatchAckMaxUnackedAndNoWindow_STD_ING_05(t *testing.T) {
	addr := freeTCPAddr(t)
	handler := &capturePluginHandler{}
	instance := NewBeatsPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "sourceId": "beats-batch", "readTimeout": "2s",
		"ackFlushInterval": "5s", "maxUnackedFrames": 2,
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

	payload := beatsJSON(t, map[string]any{"@timestamp": "2026-12-25T10:00:00Z", "message": "batch", "host.name": "edge-batch"})
	readAck := func(conn net.Conn, sequence uint32) {
		t.Helper()
		expected := beats.EncodeAck(sequence)
		buffer := make([]byte, len(expected))
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := io.ReadFull(conn, buffer); err != nil {
			t.Fatalf("read ack %d: %v", sequence, err)
		}
		if !bytes.Equal(buffer, expected) {
			t.Fatalf("ack mismatch: got %x want %x", buffer, expected)
		}
	}

	// 窗口大于 MaxUnackedFrames 时，达到未确认积压上限立即刷新 ACK：先 2 后 4。
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial beats: %v", err)
	}
	for sequence := uint32(1); sequence <= 4; sequence++ {
		if _, err := conn.Write(beatsFrame('J', sequence, payload)); err != nil {
			t.Fatalf("write frame %d: %v", sequence, err)
		}
	}
	// 先发送窗口帧之前已发送的数据按无窗口语义逐帧 ACK 不适用；此处连接未发送 W，
	// 因此逐帧 ACK 1..4。
	for sequence := uint32(1); sequence <= 4; sequence++ {
		readAck(conn, sequence)
	}
	_ = conn.Close()

	// 发送 W 窗口帧且窗口大于未确认上限：按 maxUnackedFrames=2 批量刷新。
	windowConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial beats window: %v", err)
	}
	if _, err := windowConn.Write(beatsWindow(100)); err != nil {
		t.Fatalf("write window frame: %v", err)
	}
	// 等待服务端处理窗口帧后发送 4 个数据帧。
	time.Sleep(20 * time.Millisecond)
	for sequence := uint32(1); sequence <= 4; sequence++ {
		if _, err := windowConn.Write(beatsFrame('J', sequence, payload)); err != nil {
			t.Fatalf("write window frame %d: %v", sequence, err)
		}
	}
	readAck(windowConn, 2)
	readAck(windowConn, 4)
	_ = windowConn.Close()
	waitForCondition(t, 3*time.Second, func() bool { return handler.count() >= 8 }, "beats frames did not emit expected events")
}
