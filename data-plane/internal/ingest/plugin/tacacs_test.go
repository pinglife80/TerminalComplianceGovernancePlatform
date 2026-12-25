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
)

func tacacsTestCrypt(body, sessionID []byte, secret string, version, seqNo byte) []byte {
	base := make([]byte, 0, len(sessionID)+len(secret)+2)
	base = append(base, sessionID...)
	base = append(base, []byte(secret)...)
	base = append(base, version, seqNo)
	pad := md5.Sum(base)
	crypted := make([]byte, len(body))
	for offset := 0; offset < len(body); offset += 16 {
		blockLength := 16
		if remaining := len(body) - offset; remaining < blockLength {
			blockLength = remaining
		}
		for index := 0; index < blockLength; index++ {
			crypted[offset+index] = body[offset+index] ^ pad[index]
		}
		next := append(append([]byte(nil), pad[:]...), base...)
		pad = md5.Sum(next)
	}
	return crypted
}

func tacacsTestAccountingRequest(secret string) []byte {
	user := "admin"
	port := "tty0"
	remote := "192.0.2.77"
	args := []string{"service=shell", "cmd=show version"}
	body := []byte{
		0x02, 1, 15, 1, 1,
		byte(len(user)), byte(len(port)), byte(len(remote)), byte(len(args)),
	}
	body = append(body, []byte(user)...)
	body = append(body, []byte(port)...)
	body = append(body, []byte(remote)...)
	for _, arg := range args {
		body = append(body, byte(len(arg)))
		body = append(body, []byte(arg)...)
	}
	sessionID := []byte{0x10, 0x20, 0x30, 0x40}
	header := []byte{0xC0, 3, 1, 0}
	header = append(header, sessionID...)
	length := make([]byte, 4)
	binary.BigEndian.PutUint32(length, uint32(len(body)))
	header = append(header, length...)
	return append(header, tacacsTestCrypt(body, sessionID, secret, 0xC0, 1)...)
}

func TestTACACSPluginReceiveHotUpdateAndValidation_STD_ING_01(t *testing.T) {
	addr := freeTCPAddr(t)
	secret := "tacacs-demo-secret-0123456789"
	handler := &capturePluginHandler{}
	instance := NewTACACSPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"tcpAddr": addr, "secret": secret, "sourceId": "tacacs-plugin-v1",
	}); err != nil {
		t.Fatalf("initialize tacacs plugin: %v", err)
	}
	if err := instance.Initialize(map[string]any{"secret": secret}); err == nil {
		t.Fatal("missing tcpAddr must fail initialization")
	}
	if err := instance.Initialize(map[string]any{"tcpAddr": addr}); err == nil {
		t.Fatal("missing secret must fail initialization")
	}
	if err := instance.Initialize(map[string]any{"tcpAddr": addr, "secret": "short"}); err == nil {
		t.Fatal("short secret must fail initialization")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()

	send := func(packet []byte) {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err != nil {
			return
		}
		_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
		_, _ = conn.Write(packet)
		_ = conn.Close()
	}
	deadline := time.Now().Add(2 * time.Second)
	for handler.count() == 0 && time.Now().Before(deadline) {
		send(tacacsTestAccountingRequest(secret))
		time.Sleep(20 * time.Millisecond)
	}
	if handler.count() == 0 {
		t.Fatalf("tacacs plugin did not deliver event, startErr=%v", startErr)
	}
	handler.mu.Lock()
	event := handler.events[0]
	handler.mu.Unlock()
	if event.SourceID != "tacacs-plugin-v1" || event.SourceType != ingest.SourceTypeTACACS ||
		event.Protocol != "tacacs" || event.Metadata["format"] != "tacacs_accounting" || event.EventID == "" {
		t.Fatalf("unexpected TACACS+ raw event: %+v", event)
	}
	var payload map[string]any
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		t.Fatalf("decode TACACS+ payload: %v", err)
	}
	if payload["account"] != "admin" || payload["tacacs.cmd"] != "show version" ||
		payload["tacacs.service"] != "shell" || payload["tacacs.port"] != "tty0" {
		t.Fatalf("unexpected TACACS+ payload: %+v", payload)
	}

	before := handler.count()
	send(tacacsTestAccountingRequest("wrong-tacacs-secret-0123456789"))
	time.Sleep(150 * time.Millisecond)
	if handler.count() != before {
		t.Fatalf("wrong TACACS+ secret must be dropped, before=%d after=%d", before, handler.count())
	}

	if err := instance.UpdateConfig(map[string]any{
		"tcpAddr": addr, "secret": secret, "sourceId": "tacacs-plugin-v2",
	}); err != nil {
		t.Fatalf("update tacacs config: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	updated := false
	for time.Now().Before(deadline) && !updated {
		send(tacacsTestAccountingRequest(secret))
		time.Sleep(20 * time.Millisecond)
		handler.mu.Lock()
		for _, item := range handler.events {
			if item.SourceID == "tacacs-plugin-v2" {
				updated = true
			}
		}
		handler.mu.Unlock()
	}
	if !updated {
		t.Fatal("tacacs plugin hot update did not switch sourceId")
	}
	if err := instance.UpdateConfig(map[string]any{"tcpAddr": addr, "secret": "short"}); err == nil {
		t.Fatal("short secret must be rejected on hot update")
	}
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("tacacs plugin start returned error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("tacacs plugin did not stop")
	}
}
