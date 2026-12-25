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

func testDNSQueryBytes(id uint16, qname string) []byte {
	message := make([]byte, 12)
	binary.BigEndian.PutUint16(message[0:2], id)
	binary.BigEndian.PutUint16(message[2:4], 0x0100)
	binary.BigEndian.PutUint16(message[4:6], 1)
	for _, label := range splitLabels(qname) {
		message = append(message, byte(len(label)))
		message = append(message, label...)
	}
	message = append(message, 0, 0, 1, 0, 1)
	return message
}

func splitLabels(name string) []string {
	labels := make([]string, 0, 4)
	current := ""
	for _, char := range name {
		if char == '.' {
			if current != "" {
				labels = append(labels, current)
				current = ""
			}
			continue
		}
		current += string(char)
	}
	if current != "" {
		labels = append(labels, current)
	}
	return labels
}

func sendDNSDatagram(t *testing.T, addr string, message []byte) {
	t.Helper()
	conn, err := net.Dial("udp", addr)
	if err != nil {
		return
	}
	_, _ = conn.Write(message)
	_ = conn.Close()
}

func sendDNSTCP(t *testing.T, addr string, message []byte) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return
	}
	defer conn.Close()
	frame := make([]byte, 2+len(message))
	binary.BigEndian.PutUint16(frame[0:2], uint16(len(message)))
	copy(frame[2:], message)
	_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
	_, _ = conn.Write(frame)
}

func TestDNSPluginUDPTCPHotUpdateAndValidation_STD_ING_01(t *testing.T) {
	udpAddr := freeUDPAddr(t)
	tcpAddr := freeTCPAddr(t)
	handler := &capturePluginHandler{}
	instance := NewDNSPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"udpAddr": udpAddr, "tcpAddr": tcpAddr, "sourceId": "dns-plugin-v1",
	}); err != nil {
		t.Fatalf("initialize dns plugin: %v", err)
	}
	if err := instance.Initialize(map[string]any{"sourceId": "no-addr"}); err == nil {
		t.Fatal("missing udpAddr/tcpAddr must fail initialization")
	}
	if err := instance.Initialize(map[string]any{"udpAddr": udpAddr, "sourceId": ""}); err == nil {
		t.Fatal("empty sourceId must fail initialization")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()

	deadline := time.Now().Add(2 * time.Second)
	for handler.count() == 0 && time.Now().Before(deadline) {
		sendDNSDatagram(t, udpAddr, testDNSQueryBytes(0x1111, "udp.example.com"))
		time.Sleep(20 * time.Millisecond)
	}
	if handler.count() == 0 {
		t.Fatalf("dns plugin did not deliver UDP event, startErr=%v", startErr)
	}
	handler.mu.Lock()
	udpEvent := handler.events[0]
	handler.mu.Unlock()
	if udpEvent.SourceID != "dns-plugin-v1" || udpEvent.SourceType != ingest.SourceTypeDNS ||
		udpEvent.Protocol != "dns-udp" || udpEvent.EventID == "" {
		t.Fatalf("unexpected DNS UDP raw event: %+v", udpEvent)
	}
	var payload map[string]any
	if err := json.Unmarshal(udpEvent.Payload, &payload); err != nil {
		t.Fatalf("decode DNS UDP payload: %v", err)
	}
	if payload["dns.qname"] != "udp.example.com" || payload["dns.qtype"] != "A" {
		t.Fatalf("unexpected DNS payload: %+v", payload)
	}

	before := handler.count()
	deadline = time.Now().Add(2 * time.Second)
	tcpReceived := false
	for time.Now().Before(deadline) && !tcpReceived {
		sendDNSTCP(t, tcpAddr, testDNSQueryBytes(0x2222, "tcp.example.com"))
		time.Sleep(20 * time.Millisecond)
		handler.mu.Lock()
		for _, event := range handler.events {
			if event.Protocol == "dns-tcp" {
				tcpReceived = true
			}
		}
		handler.mu.Unlock()
	}
	if !tcpReceived || handler.count() <= before {
		t.Fatal("dns plugin did not deliver TCP event")
	}

	// 畸形报文被丢弃。
	before = handler.count()
	sendDNSDatagram(t, udpAddr, []byte{1, 2, 3})
	time.Sleep(150 * time.Millisecond)
	if handler.count() != before {
		t.Fatalf("malformed DNS packet must be dropped, before=%d after=%d", before, handler.count())
	}

	// 热更新 sourceId 重启 UDP/TCP 监听。
	if err := instance.UpdateConfig(map[string]any{
		"udpAddr": udpAddr, "tcpAddr": tcpAddr, "sourceId": "dns-plugin-v2",
	}); err != nil {
		t.Fatalf("update dns config: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	updated := false
	for time.Now().Before(deadline) && !updated {
		sendDNSDatagram(t, udpAddr, testDNSQueryBytes(0x3333, "v2.example.com"))
		time.Sleep(20 * time.Millisecond)
		handler.mu.Lock()
		for _, event := range handler.events {
			if event.SourceID == "dns-plugin-v2" {
				updated = true
			}
		}
		handler.mu.Unlock()
	}
	if !updated {
		t.Fatal("dns plugin hot update did not switch sourceId")
	}
	if err := instance.UpdateConfig(map[string]any{"udpAddr": "", "tcpAddr": ""}); err == nil {
		t.Fatal("empty listeners must be rejected on hot update")
	}
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("dns plugin start returned error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("dns plugin did not stop")
	}
}
