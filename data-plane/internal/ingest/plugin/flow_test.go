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

func testNetFlowV5Packet() []byte {
	packet := make([]byte, 24)
	binary.BigEndian.PutUint16(packet[0:2], 5)
	binary.BigEndian.PutUint16(packet[2:4], 1)
	binary.BigEndian.PutUint32(packet[4:8], 100000)
	binary.BigEndian.PutUint32(packet[8:12], 1766656800)
	binary.BigEndian.PutUint32(packet[16:20], 55)
	record := make([]byte, 48)
	copy(record[0:4], []byte{192, 0, 2, 10})
	copy(record[4:8], []byte{198, 51, 100, 8})
	copy(record[8:12], []byte{192, 0, 2, 1})
	binary.BigEndian.PutUint32(record[16:20], 5)
	binary.BigEndian.PutUint32(record[20:24], 500)
	binary.BigEndian.PutUint32(record[24:28], 90000)
	binary.BigEndian.PutUint32(record[28:32], 91000)
	binary.BigEndian.PutUint16(record[32:34], 12345)
	binary.BigEndian.PutUint16(record[34:36], 443)
	record[37] = 0x12
	record[38] = 6
	return append(packet, record...)
}

func testSFlowPacket() []byte {
	u32 := func(value uint32) []byte {
		buffer := make([]byte, 4)
		binary.BigEndian.PutUint32(buffer, value)
		return buffer
	}
	sampleData := make([]byte, 0)
	for _, value := range []uint32{1, 1, 100, 1000, 0, 1, 2, 0} {
		sampleData = append(sampleData, u32(value)...)
	}
	packet := make([]byte, 0)
	packet = append(packet, u32(5)...)
	packet = append(packet, u32(1)...)
	packet = append(packet, []byte{192, 0, 2, 250}...)
	packet = append(packet, u32(0)...)
	packet = append(packet, u32(100)...)
	packet = append(packet, u32(5000)...)
	packet = append(packet, u32(1)...)
	packet = append(packet, u32(1)...)
	packet = append(packet, u32(uint32(len(sampleData)))...)
	packet = append(packet, sampleData...)
	return packet
}

func TestFlowPluginAcceptsSFlow_STD_ING_01(t *testing.T) {
	addr := freeUDPAddr(t)
	handler := &capturePluginHandler{}
	instance := NewFlowPlugin(nil)
	if err := instance.Initialize(map[string]any{"udpAddr": addr, "sourceId": "sflow-plugin-v1"}); err != nil {
		t.Fatalf("initialize sflow plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	deadline := time.Now().Add(2 * time.Second)
	for handler.count() == 0 && time.Now().Before(deadline) {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write(testSFlowPacket())
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
	}
	if handler.count() == 0 {
		t.Fatalf("flow plugin did not deliver sflow event, startErr=%v", startErr)
	}
	handler.mu.Lock()
	event := handler.events[0]
	handler.mu.Unlock()
	if event.Protocol != "sflow" || event.SourceType != ingest.SourceTypeFlow {
		t.Fatalf("unexpected sflow raw event: %+v", event)
	}
	var payload map[string]any
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		t.Fatalf("decode sflow payload: %v", err)
	}
	if payload["flow.version"] != "sflow5" || payload["flow.sflow.agent_ip"] != "192.0.2.250" {
		t.Fatalf("unexpected sflow payload: %+v", payload)
	}
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("sflow plugin start returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("sflow plugin did not stop")
	}
}

func TestFlowPluginReceiveHotUpdateAndValidation_STD_ING_01(t *testing.T) {
	addr := freeUDPAddr(t)
	handler := &capturePluginHandler{}
	instance := NewFlowPlugin(nil)
	if err := instance.Initialize(map[string]any{"udpAddr": addr, "sourceId": "flow-plugin-v1"}); err != nil {
		t.Fatalf("initialize flow plugin: %v", err)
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
			_, _ = conn.Write(testNetFlowV5Packet())
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
	}
	if handler.count() == 0 {
		t.Fatalf("flow plugin did not deliver event, startErr=%v", startErr)
	}
	handler.mu.Lock()
	event := handler.events[0]
	handler.mu.Unlock()
	if event.SourceID != "flow-plugin-v1" || event.SourceType != ingest.SourceTypeFlow ||
		event.Protocol != "netflow-v5" || event.Metadata["format"] != "flow" || event.EventID == "" {
		t.Fatalf("unexpected flow raw event: %+v", event)
	}
	var payload map[string]any
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		t.Fatalf("decode flow payload: %v", err)
	}
	if payload["flow.version"] != "v5" || payload["flow.src_ip"] != "192.0.2.10" ||
		payload["flow.dst_ip"] != "198.51.100.8" || payload["flow.protocol_name"] != "TCP" ||
		payload["flow.packets"] != float64(5) || payload["flow.octets"] != float64(500) {
		t.Fatalf("unexpected flow payload: %+v", payload)
	}

	before := handler.count()
	conn, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatalf("dial udp for malformed flow packet: %v", err)
	}
	_, _ = conn.Write([]byte{1, 2, 3})
	_ = conn.Close()
	time.Sleep(150 * time.Millisecond)
	if handler.count() != before {
		t.Fatalf("malformed flow packet must be dropped, before=%d after=%d", before, handler.count())
	}

	if err := instance.UpdateConfig(map[string]any{"udpAddr": addr, "sourceId": "flow-plugin-v2"}); err != nil {
		t.Fatalf("update flow config: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	updated := false
	for time.Now().Before(deadline) && !updated {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write(testNetFlowV5Packet())
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
		handler.mu.Lock()
		for _, item := range handler.events {
			if item.SourceID == "flow-plugin-v2" {
				updated = true
			}
		}
		handler.mu.Unlock()
	}
	if !updated {
		t.Fatal("flow plugin hot update did not switch sourceId")
	}
	if err := instance.UpdateConfig(map[string]any{"udpAddr": ""}); err == nil {
		t.Fatal("empty udpAddr must be rejected on hot update")
	}
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("flow plugin start returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("flow plugin did not stop")
	}
}
