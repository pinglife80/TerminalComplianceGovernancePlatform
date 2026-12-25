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

const otelLogsBody = `{"resourceLogs":[{"resource":{"attributes":[
	{"key":"service.name","value":{"stringValue":"payments"}},
	{"key":"host.name","value":{"stringValue":"edge-01"}}]},
	"scopeLogs":[{"scope":{"name":"app"},"logRecords":[{
		"timeUnixNano":"1766656800000000000","severityNumber":9,"severityText":"INFO",
		"body":{"stringValue":"login succeeded"},
		"attributes":[{"key":"http.status","value":{"intValue":"200"}}],
		"traceId":"0102","spanId":"0304"}]}]}]}`

const otelMetricsBody = `{"resourceMetrics":[{"resource":{"attributes":[
	{"key":"host.name","value":{"stringValue":"edge-02"}}]},
	"scopeMetrics":[{"scope":{"name":"meter"},"metrics":[{
		"name":"cpu_usage","unit":"1","gauge":{"dataPoints":[{
			"timeUnixNano":"1766656800000000000","asDouble":0.42}]}}]}]}]}`

func TestParseOTelHTTPPluginConfig_STD_ING_03(t *testing.T) {
	const token = "otel-http-token-0123456789abcdef"
	cfg, err := parseOTelHTTPPluginConfig(map[string]any{"addr": "127.0.0.1:0", "token": token})
	if err != nil {
		t.Fatalf("parse defaults: %v", err)
	}
	if cfg.SourceID != "otel-http" || cfg.SourceType != ingest.SourceTypeOTel || cfg.MaxBodyBytes != 4<<20 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	invalid := []map[string]any{
		{},
		{"addr": "127.0.0.1:0"},
		{"addr": "127.0.0.1:0", "token": "short"},
		{"addr": "127.0.0.1:0", "token": strings.Repeat("t", 513)},
		{"addr": "127.0.0.1:0", "token": token, "maxBodyBytes": 1023},
		{"addr": "127.0.0.1:0", "token": token, "maxBodyBytes": 16<<20 + 1},
		{"addr": "127.0.0.1:0", "token": token, "sourceId": strings.Repeat("a", 129)},
		{"addr": "127.0.0.1:0", "token": token, "sourceType": strings.Repeat("b", 65)},
	}
	for index, raw := range invalid {
		if _, err := parseOTelHTTPPluginConfig(raw); err == nil {
			t.Fatalf("invalid config #%d must fail: %+v", index, raw)
		}
	}
	instance := NewOTelHTTPPlugin(nil)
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

func postOTel(
	t *testing.T, url, token, header, contentType string, body []byte,
) (*http.Response, []byte) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if token != "" {
		if header != "" {
			request.Header.Set(header, token)
		} else {
			request.Header.Set("Authorization", "Bearer "+token)
		}
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("post otel: %v", err)
	}
	payload, _ := ioReadAll(response)
	return response, payload
}

func ioReadAll(response *http.Response) ([]byte, error) {
	defer response.Body.Close()
	return io.ReadAll(response.Body)
}

func waitOTelReady(t *testing.T, url string) {
	t.Helper()
	client := &http.Client{Timeout: 2 * time.Second}
	waitForCondition(t, 3*time.Second, func() bool {
		request, _ := http.NewRequest(http.MethodPost, url, strings.NewReader("{}"))
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		_ = response.Body.Close()
		return response.StatusCode == http.StatusUnauthorized
	}, "otel_http plugin listener did not become ready")
}

func TestOTelHTTPPluginLogsMetricsAndAuth_STD_ING_03(t *testing.T) {
	addr := freeTCPAddr(t)
	const token = "otel-http-token-0123456789abcdef"
	handler := &capturePluginHandler{}
	instance := NewOTelHTTPPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "token": token, "sourceId": "otel-main",
	}); err != nil {
		t.Fatalf("initialize otel plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("otel plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("otel plugin did not stop after cancel")
		}
	}()
	logsURL := "http://" + addr + "/v1/logs"
	metricsURL := "http://" + addr + "/v1/metrics"
	waitOTelReady(t, logsURL)

	response, err := (&http.Client{Timeout: 2 * time.Second}).Get(logsURL)
	if err != nil {
		t.Fatalf("get otel: %v", err)
	}
	_, _ = ioReadAll(response)
	if response.StatusCode != http.StatusMethodNotAllowed || response.Header.Get("Allow") != http.MethodPost {
		t.Fatalf("GET status=%d allow=%q", response.StatusCode, response.Header.Get("Allow"))
	}

	response, _ = postOTel(t, logsURL, "", "", "application/json", []byte(otelLogsBody))
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token status=%d, want 401", response.StatusCode)
	}
	response, _ = postOTel(t, logsURL, "wrong-token-0123456789", "", "application/json", []byte(otelLogsBody))
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token status=%d, want 401", response.StatusCode)
	}
	response, _ = postOTel(t, logsURL, token, "", "", []byte(otelLogsBody))
	if response.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("missing content-type status=%d, want 415", response.StatusCode)
	}
	response, _ = postOTel(t, logsURL, token, "", "application/x-protobuf", []byte{0x0a, 0x00})
	if response.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("protobuf content-type status=%d, want 415", response.StatusCode)
	}
	response, _ = postOTel(t, logsURL, token, "", "application/json", []byte(`{"resourceLogs":[`))
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid JSON status=%d, want 422", response.StatusCode)
	}
	response, _ = postOTel(t, "http://"+addr+"/v1/traces", token, "", "application/json", []byte(`{}`))
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("traces endpoint status=%d, want 404", response.StatusCode)
	}
	if handler.count() != 0 {
		t.Fatalf("rejected requests must not emit events, got %d", handler.count())
	}

	response, payload := postOTel(t, logsURL, token, "", "application/json; charset=utf-8", []byte(otelLogsBody))
	if response.StatusCode != http.StatusOK || strings.TrimSpace(string(payload)) != "{}" {
		t.Fatalf("valid logs status=%d body=%s", response.StatusCode, payload)
	}
	if handler.count() != 1 {
		t.Fatalf("expected 1 log event, got %d", handler.count())
	}
	logEvent := snapshotEvents(handler)[0]
	if logEvent.SourceID != "otel-main" || logEvent.SourceType != ingest.SourceTypeOTel ||
		logEvent.Protocol != "otlp-http" || logEvent.Metadata["format"] != "otlp_json" ||
		logEvent.Metadata["signal"] != "logs" {
		t.Fatalf("unexpected otel raw event: %+v", logEvent)
	}
	logPayload := decodeEventPayload(t, logEvent)
	if logPayload["time"] != "2025-12-25T10:00:00Z" || logPayload["source"] != "edge-01" ||
		logPayload["hostname"] != "edge-01" || logPayload["message"] != "login succeeded" ||
		logPayload["otel.signal"] != "logs" || logPayload["otel.severity_text"] != "INFO" {
		t.Fatalf("unexpected otel log payload: %+v", logPayload)
	}
	logAttributes, _ := logPayload["otel.attributes"].(map[string]any)
	if logAttributes["http.status"] != float64(200) {
		t.Fatalf("unexpected otel log attributes: %+v", logAttributes)
	}

	// 使用专属头鉴权提交指标。
	response, payload = postOTel(t, metricsURL, token, "X-OTel-Token", "application/json", []byte(otelMetricsBody))
	if response.StatusCode != http.StatusOK || strings.TrimSpace(string(payload)) != "{}" {
		t.Fatalf("valid metrics status=%d body=%s", response.StatusCode, payload)
	}
	if handler.count() != 2 {
		t.Fatalf("expected 2 events after metrics, got %d", handler.count())
	}
	metricEvent := snapshotEvents(handler)[1]
	if metricEvent.Metadata["signal"] != "metrics" || metricEvent.Protocol != "otlp-http" {
		t.Fatalf("unexpected metric raw event: %+v", metricEvent)
	}
	metricPayload := decodeEventPayload(t, metricEvent)
	if metricPayload["otel.signal"] != "metrics" || metricPayload["otel.metric"] != "cpu_usage" ||
		metricPayload["otel.kind"] != "gauge" || metricPayload["otel.value"] != 0.42 ||
		metricPayload["source"] != "edge-02" || metricPayload["hostname"] != "edge-02" ||
		metricPayload["time"] != "2025-12-25T10:00:00Z" {
		t.Fatalf("unexpected otel metric payload: %+v", metricPayload)
	}
	// 事件幂等键确定性。
	if logEvent.EventID == "" || metricEvent.EventID == "" {
		t.Fatal("otel event id must not be empty")
	}

	// 热更新监听地址、令牌与来源 ID。
	updatedAddr := freeTCPAddr(t)
	const newToken = "otel-http-token-new-0123456789"
	if err := instance.UpdateConfig(map[string]any{
		"addr": updatedAddr, "token": newToken, "sourceId": "otel-hot",
	}); err != nil {
		t.Fatalf("hot update otel plugin: %v", err)
	}
	updatedLogsURL := "http://" + updatedAddr + "/v1/logs"
	waitForCondition(t, 3*time.Second, func() bool {
		request, _ := http.NewRequest(http.MethodPost, updatedLogsURL, strings.NewReader(otelLogsBody))
		request.Header.Set("Authorization", "Bearer "+newToken)
		request.Header.Set("Content-Type", "application/json")
		response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		_, _ = ioReadAll(response)
		return response.StatusCode == http.StatusOK
	}, "hot updated otel listener did not accept request")
	response, _ = postOTel(t, updatedLogsURL, token, "", "application/json", []byte(otelLogsBody))
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old token on updated listener status=%d, want 401", response.StatusCode)
	}
	foundHot := false
	for _, event := range snapshotEvents(handler) {
		if event.SourceID == "otel-hot" && event.Metadata["signal"] == "logs" {
			foundHot = true
		}
	}
	if !foundHot {
		t.Fatal("hot update events not emitted with new sourceId")
	}
	if err := instance.UpdateConfig(map[string]any{
		"addr": updatedAddr, "token": "short", "sourceId": "otel-hot",
	}); err == nil {
		t.Fatal("invalid hot update config must fail")
	}
}

func TestOTelHTTPPluginBodyLimitAndPipelineFailure_STD_ING_03(t *testing.T) {
	addr := freeTCPAddr(t)
	const token = "otel-http-token-0123456789abcdef"
	instance := NewOTelHTTPPlugin(nil)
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
				t.Fatalf("otel plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("otel plugin did not stop after cancel")
		}
	}()
	logsURL := "http://" + addr + "/v1/logs"
	waitOTelReady(t, logsURL)

	oversized := append([]byte(`{"resourceLogs":[]}`), bytes.Repeat([]byte(" "), 2048)...)
	response, _ := postOTel(t, logsURL, token, "", "application/json", oversized)
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status=%d, want 413", response.StatusCode)
	}
	response, _ = postOTel(t, logsURL, token, "", "application/json", []byte(otelLogsBody))
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("pipeline failure status=%d, want 503", response.StatusCode)
	}
}
