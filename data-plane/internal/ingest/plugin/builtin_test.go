package plugin

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func freeUDPAddr(t *testing.T) string {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve udp addr: %v", err)
	}
	addr := conn.LocalAddr().String()
	_ = conn.Close()
	return addr
}

func TestSyslogPluginReceiveAndHotUpdate_STD_ING_02(t *testing.T) {
	handler := &capturePluginHandler{}
	instance := NewSyslogPlugin(ingest.NewStats(), nil, nil)
	addr := freeUDPAddr(t)
	if err := instance.Initialize(map[string]any{
		"udpAddr": addr, "sourceId": "syslog-plugin-v1",
	}); err != nil {
		t.Fatalf("initialize syslog plugin: %v", err)
	}
	if err := instance.Initialize(map[string]any{"tlsAddr": ":0", "tlsCertFile": "/missing/cert"}); err == nil {
		t.Fatal("invalid TLS config must fail initialization")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	message := "<34>1 2026-12-24T10:00:00Z host-1 app - - - hello"
	deadline := time.Now().Add(2 * time.Second)
	for handler.count() == 0 && time.Now().Before(deadline) {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write([]byte(message))
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
	}
	if handler.count() == 0 {
		t.Fatalf("syslog plugin did not deliver event, startErr=%v", startErr)
	}
	if err := instance.UpdateConfig(map[string]any{
		"udpAddr": addr, "sourceId": "syslog-plugin-v2",
	}); err != nil {
		t.Fatalf("update syslog config: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	receivedV2 := false
	for time.Now().Before(deadline) && !receivedV2 {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write([]byte("<34>1 2026-12-24T10:00:01Z host-1 app - - - v2"))
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
		handler.mu.Lock()
		for _, event := range handler.events {
			if event.SourceID == "syslog-plugin-v2" {
				receivedV2 = true
			}
		}
		handler.mu.Unlock()
	}
	if !receivedV2 {
		t.Fatal("syslog plugin hot update did not switch sourceId")
	}
	if err := instance.UpdateConfig(map[string]any{"udpAddr": ""}); err == nil {
		t.Fatal("empty listener config must be rejected")
	}
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("syslog plugin start returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("syslog plugin did not stop")
	}
}

func TestHTTPPullPluginReceiveAndHotUpdate_STD_ING_02(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"event_id":"evt-pull-1","source":"edge-1","mac":"00:00:5E:00:53:71","v":"` +
			r.URL.Query().Get("v") + `"}`))
	}))
	defer server.Close()
	handler := &capturePluginHandler{}
	instance := NewHTTPPullPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"id": "pull-plugin", "url": server.URL + "?v=1", "interval": "40ms", "timeout": "1s",
	}); err != nil {
		t.Fatalf("initialize http pull plugin: %v", err)
	}
	if err := instance.Initialize(map[string]any{"url": "ftp://bad"}); err == nil {
		t.Fatal("invalid pull url must fail initialization")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	deadline := time.Now().Add(2 * time.Second)
	for handler.count() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if handler.count() == 0 {
		t.Fatalf("http pull plugin did not deliver event, startErr=%v", startErr)
	}
	handler.mu.Lock()
	first := handler.events[0]
	handler.mu.Unlock()
	if first.SourceID != "pull-plugin" || first.SourceType != ingest.SourceTypeHTTPPull {
		t.Fatalf("pull event=%+v", first)
	}
	before := handler.count()
	if err := instance.UpdateConfig(map[string]any{
		"id": "pull-plugin", "url": server.URL + "?v=2", "interval": "40ms", "timeout": "1s",
	}); err != nil {
		t.Fatalf("update pull config: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for handler.count() <= before && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if handler.count() <= before {
		t.Fatal("http pull plugin did not continue after hot update")
	}
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("http pull plugin start returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("http pull plugin did not stop")
	}
}

func TestProcessPluginRunsOutOfProcessAndReportsCrash(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh is required for process plugin test")
	}
	handler := &capturePluginHandler{}
	script := `printf '%s\n' '{"event_id":"evt-proc-1","source_id":"custom-proc","source_type":"custom","protocol":"stdio","payload":"aGVsbG8="}'; sleep 30`
	instance := NewProcessPlugin("/bin/sh", []string{"-c", script}, nil)
	if err := instance.Initialize(map[string]any{"token": "v1"}); err != nil {
		t.Fatalf("initialize process plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	deadline := time.Now().Add(2 * time.Second)
	for handler.count() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if handler.count() == 0 {
		t.Fatalf("process plugin did not deliver event, startErr=%v", startErr)
	}
	handler.mu.Lock()
	event := handler.events[0]
	handler.mu.Unlock()
	if event.EventID != "evt-proc-1" || event.SourceID != "custom-proc" || string(event.Payload) != "hello" {
		t.Fatalf("process event=%+v payload=%q", event, event.Payload)
	}
	if err := instance.UpdateConfig(map[string]any{"token": "v2"}); err != nil {
		t.Fatalf("update process config: %v", err)
	}
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("process plugin stop returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("process plugin did not stop")
	}

	// 子进程异常退出时返回错误，由 Manager 隔离并重启。
	crash := NewProcessPlugin("/bin/sh", []string{"-c", "exit 7"}, nil)
	if err := crash.Initialize(nil); err != nil {
		t.Fatalf("initialize crash plugin: %v", err)
	}
	err := crash.Start(context.Background(), handler)
	if err == nil || !strings.Contains(err.Error(), "process plugin") {
		t.Fatalf("crash plugin err=%v", err)
	}
}

func TestConfigParsingHelpers(t *testing.T) {
	if _, err := configString(map[string]any{"a": 1}, "a", ""); err == nil {
		t.Fatal("non-string config must fail")
	}
	if value, err := configDuration(map[string]any{"interval": "2s"}, "interval", time.Second); err != nil || value != 2*time.Second {
		t.Fatalf("duration=%s err=%v", value, err)
	}
	if _, err := configDuration(map[string]any{"interval": "bad"}, "interval", time.Second); err == nil {
		t.Fatal("invalid duration must fail")
	}
	headers, err := configStringMap(map[string]any{"headers": map[string]any{"X-Test": "1"}}, "headers")
	if err != nil || headers["X-Test"] != "1" {
		t.Fatalf("headers=%v err=%v", headers, err)
	}
	if _, err := configStringMap(map[string]any{"headers": map[string]any{"X-Test": 1}}, "headers"); err == nil {
		t.Fatalf("non-string header must fail: %v", fmt.Sprint(headers))
	}
}
