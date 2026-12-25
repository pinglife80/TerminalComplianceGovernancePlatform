package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func freeTCPAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve tcp addr: %v", err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()
	return addr
}

func postWebhook(t *testing.T, url, token string, body []byte) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("post webhook: %v", err)
	}
	return response
}

func TestWebhookPluginJSONCEFLEEFAndAuth_STD_ING_03(t *testing.T) {
	addr := freeTCPAddr(t)
	token := "webhook-secret-token-v1"
	handler := &capturePluginHandler{}
	instance := NewWebhookPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "sourceId": "webhook-test", "token": token,
	}); err != nil {
		t.Fatalf("initialize webhook plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	url := "http://" + addr + "/api/v1/ingest/webhook"

	// 未鉴权请求在后端就绪后必须返回 401。
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(3 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		request, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(`{"event_id":"evt-unauth"}`))
		response, err := client.Do(request)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 without token, got %d", response.StatusCode)
		}
		ready = true
		break
	}
	if !ready {
		t.Fatal("webhook plugin listener did not become ready")
	}
	response := postWebhook(t, url, "wrong-token", []byte(`{"event_id":"evt-bad-token"}`))
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong token, got %d", response.StatusCode)
	}
	if handler.count() != 0 {
		t.Fatalf("unauthorized requests must not emit events, got %d", handler.count())
	}

	// 单对象 JSON。
	response = postWebhook(t, url, token, []byte(`{"event_id":"evt-wh-1","time":"2026-12-24T10:00:00Z","source":"edge-1","trace_id":"trace-1"}`))
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("single JSON status=%d body=%s", response.StatusCode, body)
	}
	var accepted map[string]any
	if err := json.Unmarshal(body, &accepted); err != nil || accepted["accepted"] != float64(1) ||
		accepted["sourceId"] != "webhook-test" || accepted["sourceType"] != ingest.SourceTypeHTTPPush {
		t.Fatalf("unexpected accepted body: %s err=%v", body, err)
	}
	handler.mu.Lock()
	first := handler.events[0]
	handler.mu.Unlock()
	if first.EventID != "evt-wh-1" || first.SourceID != "webhook-test" ||
		first.SourceType != ingest.SourceTypeHTTPPush || first.Protocol != "webhook" ||
		first.TraceID != "trace-1" {
		t.Fatalf("unexpected webhook raw event: %+v", first)
	}

	// 数组与 events 包装；缺省 event_id 时使用确定性幂等键。
	arrayBody := []byte(`[{"source":"a","received_at":"2026-12-24T10:00:00Z"},{"source":"b"}]`)
	response = postWebhook(t, url, token, arrayBody)
	body, _ = io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusAccepted || !strings.Contains(string(body), `"accepted":2`) {
		t.Fatalf("array JSON status=%d body=%s", response.StatusCode, body)
	}
	handler.mu.Lock()
	if len(handler.events) != 3 {
		handler.mu.Unlock()
		t.Fatalf("expected 3 events, got %d", len(handler.events))
	}
	second := handler.events[1]
	third := handler.events[2]
	handler.mu.Unlock()
	if !strings.HasPrefix(second.EventID, "evt-") || len(second.EventID) != 36 || second.EventID == third.EventID {
		t.Fatalf("missing event_id must derive stable key, got %q / %q", second.EventID, third.EventID)
	}
	if !second.ReceivedAt.Equal(time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("received_at not honored: %s", second.ReceivedAt)
	}

	response = postWebhook(t, url, token, []byte(`{"events":[{"event_id":"evt-wrapped-1","source":"wrapped"}]}`))
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusAccepted || handler.count() != 4 {
		t.Fatalf("events wrapper failed: status=%d count=%d", response.StatusCode, handler.count())
	}

	// CEF/LEEF 文本行（X-Webhook-Token 鉴权）。
	cefRequest, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(
		"CEF:0|Vendor|Product|1.0|100|Login|5|rt=1766656800 src=192.0.2.10 shost=PC-01\nLEEF:1.0|V|P|1|sig-1|src=192.0.2.11^devHost=HOST-2"))
	cefRequest.Header.Set("X-Webhook-Token", token)
	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(cefRequest)
	if err != nil {
		t.Fatalf("post CEF/LEEF: %v", err)
	}
	body, _ = io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusAccepted || !strings.Contains(string(body), `"accepted":2`) {
		t.Fatalf("CEF/LEEF status=%d body=%s", response.StatusCode, body)
	}
	handler.mu.Lock()
	cefEvent := handler.events[4]
	leefEvent := handler.events[5]
	handler.mu.Unlock()
	if cefEvent.Metadata["format"] != "cef_leef" || leefEvent.Metadata["format"] != "cef_leef" ||
		!strings.HasPrefix(string(cefEvent.Payload), "CEF:") || !strings.HasPrefix(string(leefEvent.Payload), "LEEF:") {
		t.Fatalf("unexpected CEF/LEEF raw events: %+v %+v", cefEvent, leefEvent)
	}
	if cefEvent.EventID == "" || cefEvent.EventID == leefEvent.EventID {
		t.Fatalf("CEF/LEEF event IDs must be stable and distinct: %q %q", cefEvent.EventID, leefEvent.EventID)
	}

	// 非法正文、空正文与超大正文。
	for _, payload := range [][]byte{[]byte(`not-json-or-cef`), []byte(`   `), []byte(`[1,2]`), []byte(`{"events":[1]}`)} {
		response = postWebhook(t, url, token, payload)
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("payload %q expected 422, got %d", payload, response.StatusCode)
		}
	}
	response = postWebhook(t, url, token, bytes.Repeat([]byte("a"), (1<<20)+1))
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body expected 413, got %d", response.StatusCode)
	}
	getRequest, _ := http.NewRequest(http.MethodGet, url, nil)
	getRequest.Header.Set("Authorization", "Bearer "+token)
	response, err = (&http.Client{Timeout: 2 * time.Second}).Do(getRequest)
	if err != nil {
		t.Fatalf("get webhook: %v", err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET expected 405, got %d", response.StatusCode)
	}

	// 配置热更新：切换 sourceId 重启监听后继续接收。
	if err := instance.UpdateConfig(map[string]any{
		"addr": addr, "sourceId": "webhook-test-v2", "token": token,
	}); err != nil {
		t.Fatalf("update webhook config: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	updated := false
	for time.Now().Before(deadline) && !updated {
		request, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(`{"event_id":"evt-wh-v2","source":"edge-v2"}`))
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := client.Do(request)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		body, _ = io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode == http.StatusAccepted && strings.Contains(string(body), `"sourceId":"webhook-test-v2"`) {
			updated = true
		} else {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !updated {
		t.Fatal("webhook plugin hot update did not apply new sourceId")
	}

	if err := instance.UpdateConfig(map[string]any{"addr": addr, "token": "short"}); err == nil {
		t.Fatal("short token must be rejected on hot update")
	}
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("webhook plugin start returned error: %v", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("webhook plugin did not stop")
	}
}

func TestParseWebhookPluginConfig_STD_ING_03(t *testing.T) {
	for name, cfg := range map[string]map[string]any{
		"missing addr":       {"token": "webhook-secret-token"},
		"missing token":      {"addr": ":0"},
		"short token":        {"addr": ":0", "token": "short"},
		"bad path":           {"addr": ":0", "token": "webhook-secret-token", "path": "no-slash"},
		"bad max body low":   {"addr": ":0", "token": "webhook-secret-token", "maxBodyBytes": 10},
		"bad max body high":  {"addr": ":0", "token": "webhook-secret-token", "maxBodyBytes": 9 << 20},
		"non string source":  {"addr": ":0", "token": "webhook-secret-token", "sourceId": 1},
		"non integer config": {"addr": ":0", "token": "webhook-secret-token", "maxBodyBytes": "abc"},
	} {
		if _, err := parseWebhookPluginConfig(cfg); err == nil {
			t.Fatalf("case %s must fail validation", name)
		}
	}
	parsed, err := parseWebhookPluginConfig(map[string]any{
		"addr": ":0", "token": "webhook-secret-token", "maxBodyBytes": json.Number("2048"),
	})
	if err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	if parsed.Path != "/api/v1/ingest/webhook" || parsed.SourceID != "webhook-default" ||
		parsed.SourceType != ingest.SourceTypeHTTPPush || parsed.MaxBodyBytes != 2048 {
		t.Fatalf("unexpected defaults: %+v", parsed)
	}
}
