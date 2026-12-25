package plugin

import (
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/radius"
)

func testRadiusAttr(code byte, value []byte) []byte {
	attribute := []byte{code, byte(len(value) + 2)}
	return append(attribute, value...)
}

func testRadiusUint32(value uint32) []byte {
	buffer := make([]byte, 4)
	binary.BigEndian.PutUint32(buffer, value)
	return buffer
}

func testRadiusAccountingRequest(id byte, secret string) []byte {
	packet := []byte{radius.AccountingRequestCode, id, 0, 0}
	packet = append(packet, make([]byte, 16)...)
	packet = append(packet, testRadiusAttr(1, []byte("alice"))...)
	packet = append(packet, testRadiusAttr(31, []byte("00-00-5E-00-53-01"))...)
	packet = append(packet, testRadiusAttr(8, []byte{192, 0, 2, 60})...)
	packet = append(packet, testRadiusAttr(32, []byte("NAS-SH-1"))...)
	packet = append(packet, testRadiusAttr(40, testRadiusUint32(2))...)
	packet = append(packet, testRadiusAttr(44, []byte("sess-1"))...)
	packet = append(packet, testRadiusAttr(42, testRadiusUint32(1000))...)
	packet = append(packet, testRadiusAttr(43, testRadiusUint32(2000))...)
	binary.BigEndian.PutUint16(packet[2:4], uint16(len(packet)))
	digest := md5.New()
	_, _ = digest.Write(packet)
	_, _ = digest.Write([]byte(secret))
	copy(packet[4:20], digest.Sum(nil)[:16])
	return packet
}

func TestRadiusPluginReceiveAuthHotUpdateAndValidation_STD_ING_01(t *testing.T) {
	addr := freeUDPAddr(t)
	secret := "radius-demo-secret-0123456789"
	handler := &capturePluginHandler{}
	instance := NewRadiusPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"udpAddr": addr, "secret": secret, "sourceId": "radius-plugin-v1",
	}); err != nil {
		t.Fatalf("initialize radius plugin: %v", err)
	}
	if err := instance.Initialize(map[string]any{"secret": secret}); err == nil {
		t.Fatal("missing udpAddr must fail initialization")
	}
	if err := instance.Initialize(map[string]any{"udpAddr": addr}); err == nil {
		t.Fatal("missing secret must fail initialization")
	}
	if err := instance.Initialize(map[string]any{"udpAddr": addr, "secret": "short"}); err == nil {
		t.Fatal("short secret must fail initialization")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()

	deadline := time.Now().Add(2 * time.Second)
	for handler.count() == 0 && time.Now().Before(deadline) {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write(testRadiusAccountingRequest(7, secret))
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
	}
	if handler.count() == 0 {
		t.Fatalf("radius plugin did not deliver event, startErr=%v", startErr)
	}
	handler.mu.Lock()
	event := handler.events[0]
	handler.mu.Unlock()
	if event.SourceID != "radius-plugin-v1" || event.SourceType != ingest.SourceTypeRADIUS ||
		event.Protocol != "radius-udp" || event.EventID == "" {
		t.Fatalf("unexpected RADIUS raw event: %+v", event)
	}
	var payload map[string]any
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		t.Fatalf("decode RADIUS payload: %v", err)
	}
	if payload["account"] != "alice" || payload["mac"] != "00:00:5e:00:53:01" ||
		payload["ip"] != "192.0.2.60" || payload["radius.acct_status_type"] != "STOP" ||
		payload["radius.acct_session_id"] != "sess-1" {
		t.Fatalf("unexpected RADIUS payload: %+v", payload)
	}

	// 认证字错误的请求被丢弃。
	before := handler.count()
	badConn, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatalf("dial udp for bad radius packet: %v", err)
	}
	_, _ = badConn.Write(testRadiusAccountingRequest(8, "wrong-secret-0123456789"))
	// 非计费请求（Accounting-Response）被丢弃。
	response := []byte{radius.AccountingResponse, 9, 0, 20}
	response = append(response, make([]byte, 16)...)
	_, _ = badConn.Write(response)
	_ = badConn.Close()
	time.Sleep(150 * time.Millisecond)
	if handler.count() != before {
		t.Fatalf("invalid RADIUS packets must be dropped, before=%d after=%d", before, handler.count())
	}

	// 热更新 sourceId 重启监听并继续接收。
	if err := instance.UpdateConfig(map[string]any{
		"udpAddr": addr, "secret": secret, "sourceId": "radius-plugin-v2",
	}); err != nil {
		t.Fatalf("update radius config: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	updated := false
	for time.Now().Before(deadline) && !updated {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write(testRadiusAccountingRequest(10, secret))
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
		handler.mu.Lock()
		for _, item := range handler.events {
			if item.SourceID == "radius-plugin-v2" {
				updated = true
			}
		}
		handler.mu.Unlock()
	}
	if !updated {
		t.Fatal("radius plugin hot update did not switch sourceId")
	}
	if err := instance.UpdateConfig(map[string]any{"udpAddr": addr, "secret": "short"}); err == nil {
		t.Fatal("short secret must be rejected on hot update")
	}
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("radius plugin start returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("radius plugin did not stop")
	}
}
