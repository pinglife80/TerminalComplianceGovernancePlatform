package plugin

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func testDHCPAck() []byte {
	packet := make([]byte, 240)
	packet[0] = 2
	packet[1] = 1
	packet[2] = 6
	binary.BigEndian.PutUint32(packet[4:8], 0x01020304)
	copy(packet[16:20], []byte{192, 0, 2, 60})
	copy(packet[28:34], []byte{0x00, 0x00, 0x5e, 0x00, 0x53, 0x01})
	binary.BigEndian.PutUint32(packet[236:240], 0x63825363)
	packet = append(packet, 53, 1, 5)
	packet = append(packet, 12, 5)
	packet = append(packet, 'P', 'C', '-', '0', '1')
	packet = append(packet, 255)
	return packet
}

func TestDHCPPluginReceiveHotUpdateAndValidation_STD_ING_01(t *testing.T) {
	addr := freeUDPAddr(t)
	handler := &capturePluginHandler{}
	instance := NewDHCPPlugin(nil)
	if err := instance.Initialize(map[string]any{"udpAddr": addr, "sourceId": "dhcp-plugin-v1"}); err != nil {
		t.Fatalf("initialize dhcp plugin: %v", err)
	}
	if err := instance.Initialize(map[string]any{"sourceId": "missing-addr"}); err == nil {
		t.Fatal("missing udpAddr must fail initialization")
	}
	if err := instance.Initialize(map[string]any{"udpAddr": addr, "sourceId": ""}); err == nil {
		t.Fatal("empty sourceId must fail initialization")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()

	deadline := time.Now().Add(2 * time.Second)
	for handler.count() == 0 && time.Now().Before(deadline) {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write(testDHCPAck())
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
	}
	if handler.count() == 0 {
		t.Fatalf("dhcp plugin did not deliver event, startErr=%v", startErr)
	}
	handler.mu.Lock()
	event := handler.events[0]
	handler.mu.Unlock()
	if event.SourceID != "dhcp-plugin-v1" || event.SourceType != ingest.SourceTypeDHCP ||
		event.Protocol != "dhcp-udp" || event.EventID == "" {
		t.Fatalf("unexpected DHCP raw event: %+v", event)
	}
	if event.Metadata["remoteAddr"] == "" {
		t.Fatalf("remoteAddr metadata missing: %+v", event.Metadata)
	}
	var payload map[string]any
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		t.Fatalf("decode DHCP payload: %v", err)
	}
	if payload["hostname"] != "PC-01" || payload["mac"] != "00:00:5e:00:53:01" ||
		payload["ip"] != "192.0.2.60" || payload["dhcp.message_type"] != "ACK" {
		t.Fatalf("unexpected DHCP payload: %+v", payload)
	}

	// 非法报文被丢弃，不产生事件。
	before := handler.count()
	conn, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatalf("dial udp for malformed packet: %v", err)
	}
	_, _ = conn.Write([]byte{1, 2, 3})
	_ = conn.Close()
	time.Sleep(150 * time.Millisecond)
	if handler.count() != before {
		t.Fatalf("malformed packet must be dropped, count before=%d after=%d", before, handler.count())
	}

	// 热更新 sourceId 重启监听。
	if err := instance.UpdateConfig(map[string]any{
		"udpAddr": addr, "sourceId": "dhcp-plugin-v2",
	}); err != nil {
		t.Fatalf("update dhcp config: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	updated := false
	for time.Now().Before(deadline) && !updated {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write(testDHCPAck())
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
		handler.mu.Lock()
		for _, item := range handler.events {
			if item.SourceID == "dhcp-plugin-v2" {
				updated = true
			}
		}
		handler.mu.Unlock()
	}
	if !updated {
		t.Fatal("dhcp plugin hot update did not switch sourceId")
	}
	if err := instance.UpdateConfig(map[string]any{"udpAddr": ""}); err == nil {
		t.Fatal("empty udpAddr must be rejected on hot update")
	}
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("dhcp plugin start returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("dhcp plugin did not stop")
	}
}
