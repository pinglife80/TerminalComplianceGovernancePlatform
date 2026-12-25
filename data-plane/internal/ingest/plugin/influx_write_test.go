package plugin

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestParseInfluxWritePluginConfig_STD_ING_03(t *testing.T) {
	const token = "influx-write-token-0123456789"
	cfg, err := parseInfluxWritePluginConfig(map[string]any{"addr": "127.0.0.1:0", "token": token})
	if err != nil {
		t.Fatalf("parse defaults: %v", err)
	}
	if cfg.Path != "/api/v1/ingest/influx" || cfg.SourceID != "influx-write" ||
		cfg.SourceType != ingest.SourceTypeInflux || cfg.MaxBodyBytes != 4<<20 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	invalid := []map[string]any{
		{},
		{"addr": "127.0.0.1:0"},
		{"addr": "127.0.0.1:0", "token": "short"},
		{"addr": "127.0.0.1:0", "token": strings.Repeat("t", 513)},
		{"addr": "127.0.0.1:0", "token": token, "path": "no-slash"},
		{"addr": "127.0.0.1:0", "token": token, "maxBodyBytes": 1023},
		{"addr": "127.0.0.1:0", "token": token, "maxBodyBytes": 16<<20 + 1},
		{"addr": "127.0.0.1:0", "token": token, "sourceId": strings.Repeat("a", 129)},
		{"addr": "127.0.0.1:0", "token": token, "sourceType": strings.Repeat("b", 65)},
	}
	for index, raw := range invalid {
		if _, err := parseInfluxWritePluginConfig(raw); err == nil {
			t.Fatalf("invalid config #%d must fail: %+v", index, raw)
		}
	}
	instance := NewInfluxWritePlugin(nil)
	if err := instance.Initialize(invalid[0]); err == nil {
		t.Fatal("initialize must reject invalid config")
	}
	if err := instance.UpdateConfig(map[string]any{"addr": "127.0.0.1:0", "token": token}); err == nil ||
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

func postInflux(t *testing.T, url, token, authHeader string, body []byte) (*http.Response, []byte) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if token != "" {
		switch authHeader {
		case "":
			request.Header.Set("Authorization", "Bearer "+token)
		case "X-Influx-Token":
			request.Header.Set("X-Influx-Token", token)
		default:
			request.Header.Set("Authorization", authHeader+" "+token)
		}
	}
	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("post influx: %v", err)
	}
	payload, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	return response, payload
}

func waitInfluxReady(t *testing.T, url string) {
	t.Helper()
	client := &http.Client{Timeout: 2 * time.Second}
	waitForCondition(t, 3*time.Second, func() bool {
		request, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(""))
		response, err := client.Do(request)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		_ = response.Body.Close()
		return response.StatusCode == http.StatusUnauthorized
	}, "influx_write plugin listener did not become ready")
}

func TestInfluxWritePluginLineProtocolAndAuth_STD_ING_03(t *testing.T) {
	addr := freeTCPAddr(t)
	const token = "influx-write-token-0123456789"
	handler := &capturePluginHandler{}
	instance := NewInfluxWritePlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "token": token, "sourceId": "influx-main",
	}); err != nil {
		t.Fatalf("initialize influx plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("influx plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("influx plugin did not stop after cancel")
		}
	}()
	base := "http://" + addr
	writeURL := base + "/api/v1/ingest/influx"
	waitInfluxReady(t, writeURL)

	response, err := (&http.Client{Timeout: 2 * time.Second}).Get(writeURL)
	if err != nil {
		t.Fatalf("get influx: %v", err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed || response.Header.Get("Allow") != http.MethodPost {
		t.Fatalf("GET status=%d allow=%q", response.StatusCode, response.Header.Get("Allow"))
	}

	body := []byte("cpu,host=edge-01,region=us usage=42.5,cores=8i 1766656800\ncpu,host=edge-02 usage=1.5\n")
	response, _ = postInflux(t, writeURL+"?precision=s&bucket=ops&org=tcgp", "", "", body)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token status=%d, want 401", response.StatusCode)
	}
	response, _ = postInflux(t, writeURL, "wrong-token-0123456789", "", body)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token status=%d, want 401", response.StatusCode)
	}
	if handler.count() != 0 {
		t.Fatalf("unauthorized requests must not emit events, got %d", handler.count())
	}

	response, payload := postInflux(t, writeURL+"?precision=s&bucket=ops&org=tcgp", token, "Token", body)
	if response.StatusCode != http.StatusNoContent || len(payload) != 0 {
		t.Fatalf("valid write status=%d body=%q", response.StatusCode, payload)
	}
	if handler.count() != 2 {
		t.Fatalf("expected 2 events, got %d", handler.count())
	}
	events := snapshotEvents(handler)
	first := events[0]
	if first.SourceID != "influx-main" || first.SourceType != ingest.SourceTypeInflux ||
		first.Protocol != "influx-http" || first.Metadata["format"] != "influx_line" ||
		first.Metadata["precision"] != "s" {
		t.Fatalf("unexpected influx raw event: %+v", first)
	}
	firstPayload := decodeEventPayload(t, first)
	if firstPayload["time"] != "2025-12-25T10:00:00Z" || firstPayload["source"] != "edge-01" ||
		firstPayload["hostname"] != "edge-01" || firstPayload["influx.measurement"] != "cpu" ||
		firstPayload["influx.bucket"] != "ops" || firstPayload["influx.org"] != "tcgp" {
		t.Fatalf("unexpected influx payload: %+v", firstPayload)
	}
	tags, ok := firstPayload["influx.tags"].(map[string]any)
	if !ok || tags["host"] != "edge-01" || tags["region"] != "us" {
		t.Fatalf("unexpected influx tags: %+v", firstPayload["influx.tags"])
	}
	fields, ok := firstPayload["influx.fields"].(map[string]any)
	if !ok || fields["usage"] != 42.5 || fields["cores"] != float64(8) {
		t.Fatalf("unexpected influx fields: %+v", firstPayload["influx.fields"])
	}
	secondPayload := decodeEventPayload(t, events[1])
	if secondPayload["source"] != "edge-02" || secondPayload["time"] == "" {
		t.Fatalf("unexpected second influx event: %+v", secondPayload)
	}

	// 兼容 Telegraf/Vector 标准路径与多种令牌头。
	response, _ = postInflux(t, base+"/write?db=telegraf", token, "", []byte("mem,host=edge-03 used=50i 1766656800000000000"))
	if response.StatusCode != http.StatusNoContent || handler.count() != 3 {
		t.Fatalf("v1 write failed: status=%d count=%d", response.StatusCode, handler.count())
	}
	v1Payload := decodeEventPayload(t, snapshotEvents(handler)[2])
	if v1Payload["influx.database"] != "telegraf" || v1Payload["source"] != "edge-03" {
		t.Fatalf("unexpected v1 write payload: %+v", v1Payload)
	}
	response, _ = postInflux(t, base+"/api/v2/write?bucket=b&org=o&precision=ms", token, "X-Influx-Token",
		[]byte("mem,host=edge-04 used=60i 1766656800000"))
	if response.StatusCode != http.StatusNoContent || handler.count() != 4 {
		t.Fatalf("v2 write failed: status=%d count=%d", response.StatusCode, handler.count())
	}
	v2Payload := decodeEventPayload(t, snapshotEvents(handler)[3])
	if v2Payload["time"] != "2025-12-25T10:00:00Z" || v2Payload["influx.bucket"] != "b" ||
		v2Payload["source"] != "edge-04" {
		t.Fatalf("unexpected v2 write payload: %+v", v2Payload)
	}

	// 标签身份映射与非法行/精度拒绝。
	response, _ = postInflux(t, base+"/write", token, "", []byte(
		"login,host=edge-05,ip=192.0.2.10,mac=00:00:5e:00:53:01,user=alice attempts=1i 1766656800000000000",
	))
	if response.StatusCode != http.StatusNoContent || handler.count() != 5 {
		t.Fatalf("identity write failed: status=%d count=%d", response.StatusCode, handler.count())
	}
	identityPayload := decodeEventPayload(t, snapshotEvents(handler)[4])
	if identityPayload["ip"] != "192.0.2.10" || identityPayload["mac"] != "00:00:5e:00:53:01" ||
		identityPayload["account"] != "alice" || identityPayload["hostname"] != "edge-05" {
		t.Fatalf("unexpected identity payload: %+v", identityPayload)
	}
	response, _ = postInflux(t, writeURL+"?precision=day", token, "", body)
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid precision status=%d, want 422", response.StatusCode)
	}
	response, _ = postInflux(t, writeURL, token, "", []byte("broken line"))
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid line status=%d, want 422", response.StatusCode)
	}
	if handler.count() != 5 {
		t.Fatalf("rejected writes must not emit events, got %d", handler.count())
	}

	// 热更新监听地址、令牌与来源 ID。
	updatedAddr := freeTCPAddr(t)
	const newToken = "influx-write-token-new-0123456789"
	if err := instance.UpdateConfig(map[string]any{
		"addr": updatedAddr, "token": newToken, "sourceId": "influx-hot",
	}); err != nil {
		t.Fatalf("hot update influx plugin: %v", err)
	}
	updatedURL := "http://" + updatedAddr + "/api/v1/ingest/influx"
	waitForCondition(t, 3*time.Second, func() bool {
		request, _ := http.NewRequest(http.MethodPost, updatedURL, strings.NewReader("cpu,host=edge-06 usage=1"))
		request.Header.Set("Authorization", "Bearer "+newToken)
		response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		return response.StatusCode == http.StatusNoContent
	}, "hot updated influx listener did not accept request")
	response, _ = postInflux(t, updatedURL, token, "", []byte("cpu,host=edge-06 usage=1"))
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old token on updated listener status=%d, want 401", response.StatusCode)
	}
	foundHot := false
	for _, event := range snapshotEvents(handler) {
		if event.SourceID == "influx-hot" {
			foundHot = true
		}
	}
	if !foundHot {
		t.Fatal("hot update events not emitted with new sourceId")
	}
	if err := instance.UpdateConfig(map[string]any{
		"addr": updatedAddr, "token": "short", "sourceId": "influx-hot",
	}); err == nil {
		t.Fatal("invalid hot update config must fail")
	}
}

func TestInfluxWritePluginBodyLimitAndPipelineFailure_STD_ING_03(t *testing.T) {
	addr := freeTCPAddr(t)
	const token = "influx-write-token-0123456789"
	instance := NewInfluxWritePlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "token": token, "maxBodyBytes": 1024,
	}); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, erroringPluginHandler{}) }()
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("influx plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("influx plugin did not stop after cancel")
		}
	}()
	writeURL := "http://" + addr + "/api/v1/ingest/influx"
	waitInfluxReady(t, writeURL)

	response, _ := postInflux(t, writeURL, token, "", bytes.Repeat([]byte(" "), 2048))
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status=%d, want 413", response.StatusCode)
	}
	response, _ = postInflux(t, writeURL, token, "", []byte("cpu,host=edge-01 usage=1"))
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("pipeline failure status=%d, want 503", response.StatusCode)
	}
}
