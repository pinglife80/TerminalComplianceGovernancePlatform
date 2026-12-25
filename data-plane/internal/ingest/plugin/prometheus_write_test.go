package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/tcgp/data-plane/internal/ingest"
	"google.golang.org/protobuf/encoding/protowire"
)

func testPromProtoLabel(name, value string) []byte {
	message := protowire.AppendTag(nil, 1, protowire.BytesType)
	message = protowire.AppendString(message, name)
	message = protowire.AppendTag(message, 2, protowire.BytesType)
	return protowire.AppendString(message, value)
}

func testPromProtoSample(value float64, timestampMS int64, withTimestamp bool) []byte {
	message := protowire.AppendTag(nil, 1, protowire.Fixed64Type)
	message = protowire.AppendFixed64(message, math.Float64bits(value))
	if withTimestamp {
		message = protowire.AppendTag(message, 2, protowire.VarintType)
		message = protowire.AppendVarint(message, uint64(timestampMS))
	}
	return message
}

func testPromProtoSeries(labels [][]byte, samples ...[]byte) []byte {
	message := make([]byte, 0)
	for _, label := range labels {
		message = protowire.AppendTag(message, 1, protowire.BytesType)
		message = protowire.AppendBytes(message, label)
	}
	for _, sample := range samples {
		message = protowire.AppendTag(message, 2, protowire.BytesType)
		message = protowire.AppendBytes(message, sample)
	}
	return message
}

func testPromProtoWriteRequest(series ...[]byte) []byte {
	message := make([]byte, 0)
	for _, item := range series {
		message = protowire.AppendTag(message, 1, protowire.BytesType)
		message = protowire.AppendBytes(message, item)
	}
	return message
}

func testPromValidBody(t *testing.T) []byte {
	t.Helper()
	series := testPromProtoSeries(
		[][]byte{
			testPromProtoLabel("__name__", "http_requests_total"),
			testPromProtoLabel("job", "api"),
			testPromProtoLabel("method", "GET"),
		},
		testPromProtoSample(42.5, 1766656800000, true),
		testPromProtoSample(math.NaN(), 0, false),
	)
	return snappy.Encode(nil, testPromProtoWriteRequest(series))
}

func TestParsePrometheusWritePluginConfig_STD_ING_03(t *testing.T) {
	const token = "prometheus-remote-write-token-0123456789"
	cfg, err := parsePrometheusWritePluginConfig(map[string]any{"addr": "127.0.0.1:0", "token": token})
	if err != nil {
		t.Fatalf("parse defaults: %v", err)
	}
	if cfg.Path != "/api/v1/prometheus/write" || cfg.SourceID != "prometheus-write" ||
		cfg.SourceType != ingest.SourceTypePrometheus || cfg.MaxBodyBytes != 4<<20 {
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
		if _, err := parsePrometheusWritePluginConfig(raw); err == nil {
			t.Fatalf("invalid config #%d must fail: %+v", index, raw)
		}
	}

	instance := NewPrometheusWritePlugin(nil)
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

func postPromWrite(t *testing.T, url, token, authHeader string, body []byte, contentEncoding string) (*http.Response, []byte) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if token != "" {
		if authHeader != "" {
			request.Header.Set(authHeader, token)
		} else {
			request.Header.Set("Authorization", "Bearer "+token)
		}
	}
	if contentEncoding != "" {
		request.Header.Set("Content-Encoding", contentEncoding)
	}
	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("post remote write: %v", err)
	}
	payload, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	return response, payload
}

func startPromWritePlugin(t *testing.T, instance *PrometheusWritePlugin, handler ingest.Handler) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	return cancel, startErr
}

func waitPromWriteReady(t *testing.T, url string) {
	t.Helper()
	client := &http.Client{Timeout: 2 * time.Second}
	waitForCondition(t, 3*time.Second, func() bool {
		request, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(""))
		response, err := client.Do(request)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		return response.StatusCode == http.StatusUnauthorized
	}, "prometheus_write plugin listener did not become ready")
}

func TestPrometheusWritePluginRemoteWriteAndAuth_STD_ING_03(t *testing.T) {
	addr := freeTCPAddr(t)
	const token = "prometheus-remote-write-token-0123456789"
	handler := &capturePluginHandler{}
	instance := NewPrometheusWritePlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "token": token, "sourceId": "prom-write-test",
	}); err != nil {
		t.Fatalf("initialize write plugin: %v", err)
	}
	cancel, startErr := startPromWritePlugin(t, instance, handler)
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("write plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("write plugin did not stop after cancel")
		}
	}()
	url := "http://" + addr + "/api/v1/prometheus/write"
	waitPromWriteReady(t, url)

	// 非 POST 返回 405 且声明 Allow。
	response, err := (&http.Client{Timeout: 2 * time.Second}).Get(url)
	if err != nil {
		t.Fatalf("get remote write: %v", err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed || response.Header.Get("Allow") != http.MethodPost {
		t.Fatalf("GET status=%d allow=%q", response.StatusCode, response.Header.Get("Allow"))
	}

	body := testPromValidBody(t)
	response, _ = postPromWrite(t, url, "", "", body, "snappy")
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token status=%d, want 401", response.StatusCode)
	}
	response, _ = postPromWrite(t, url, "wrong-token-value-0123456789", "", body, "snappy")
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token status=%d, want 401", response.StatusCode)
	}
	response, _ = postPromWrite(t, url, token, "X-Prometheus-Token", body, "")
	if response.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("missing content-encoding status=%d, want 415", response.StatusCode)
	}
	response, _ = postPromWrite(t, url, token, "", []byte("not-snappy"), "snappy")
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid snappy status=%d, want 422", response.StatusCode)
	}
	if handler.count() != 0 {
		t.Fatalf("rejected requests must not emit events, got %d", handler.count())
	}

	response, payload := postPromWrite(t, url, token, "", body, "snappy")
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("valid write status=%d body=%s", response.StatusCode, payload)
	}
	accepted := map[string]any{}
	if err := json.Unmarshal(payload, &accepted); err != nil ||
		accepted["accepted"] != float64(2) || accepted["sourceId"] != "prom-write-test" ||
		accepted["sourceType"] != ingest.SourceTypePrometheus {
		t.Fatalf("unexpected accepted response: %s err=%v", payload, err)
	}
	if handler.count() != 2 {
		t.Fatalf("expected 2 events, got %d", handler.count())
	}
	events := snapshotEvents(handler)
	first := events[0]
	if first.SourceID != "prom-write-test" || first.SourceType != ingest.SourceTypePrometheus ||
		first.Protocol != "prometheus-remote-write" ||
		first.Metadata["format"] != "prometheus_remote_write" {
		t.Fatalf("unexpected raw event: %+v", first)
	}
	firstPayload := decodeEventPayload(t, first)
	if firstPayload["prometheus.metric"] != "http_requests_total" ||
		firstPayload["prometheus.value"] != float64(42.5) ||
		firstPayload["time"] != "2025-12-25T10:00:00Z" ||
		firstPayload["prometheus.timestamp_ms"] != float64(1766656800000) ||
		firstPayload["source"] != "127.0.0.1" ||
		firstPayload["prometheus.remote_addr"] != "127.0.0.1" ||
		firstPayload["prometheus.write_time"] == nil {
		t.Fatalf("unexpected write payload: %+v", firstPayload)
	}
	labels, ok := firstPayload["prometheus.labels"].(map[string]any)
	if !ok || labels["job"] != "api" || labels["method"] != "GET" {
		t.Fatalf("unexpected labels: %+v", firstPayload["prometheus.labels"])
	}
	secondPayload := decodeEventPayload(t, events[1])
	if secondPayload["prometheus.value"] != "NaN" || secondPayload["prometheus.timestamp_ms"] != nil {
		t.Fatalf("unexpected NaN payload: %+v", secondPayload)
	}

	// 专属头鉴权同样有效。
	response, _ = postPromWrite(t, url, token, "X-Prometheus-Token", body, "snappy")
	if response.StatusCode != http.StatusAccepted || handler.count() != 4 {
		t.Fatalf("X-Prometheus-Token write failed: status=%d count=%d", response.StatusCode, handler.count())
	}

	// 配置热更新：切换监听地址与来源 ID 后新配置生效。
	updatedAddr := freeTCPAddr(t)
	if err := instance.UpdateConfig(map[string]any{
		"addr": updatedAddr, "token": token, "sourceId": "prom-write-hot",
	}); err != nil {
		t.Fatalf("hot update write plugin: %v", err)
	}
	updatedURL := "http://" + updatedAddr + "/api/v1/prometheus/write"
	var hotResponse *http.Response
	var hotBody []byte
	waitForCondition(t, 3*time.Second, func() bool {
		request, _ := http.NewRequest(http.MethodPost, updatedURL, bytes.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Encoding", "snappy")
		response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		hotBody, _ = io.ReadAll(response.Body)
		_ = response.Body.Close()
		hotResponse = response
		return response.StatusCode == http.StatusAccepted
	}, "hot updated write listener did not accept request")
	if !strings.Contains(string(hotBody), `"sourceId":"prom-write-hot"`) {
		t.Fatalf("hot update sourceId not applied: %s", hotBody)
	}
	_ = hotResponse
	foundHot := false
	for _, event := range snapshotEvents(handler) {
		if event.SourceID == "prom-write-hot" {
			foundHot = true
		}
	}
	if !foundHot {
		t.Fatal("hot update events not emitted with new sourceId")
	}
	if err := instance.UpdateConfig(map[string]any{
		"addr": updatedAddr, "token": "short", "sourceId": "prom-write-hot",
	}); err == nil {
		t.Fatal("invalid hot update config must fail")
	}
}

type erroringPluginHandler struct{}

func (erroringPluginHandler) Handle(context.Context, ingest.RawEvent) (ingest.Outcome, error) {
	return ingest.OutcomeDropped, errors.New("pipeline unavailable")
}

func TestPrometheusWritePluginBodyLimitAndPipelineFailure_STD_ING_03(t *testing.T) {
	addr := freeTCPAddr(t)
	const token = "prometheus-remote-write-token-0123456789"
	instance := NewPrometheusWritePlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "token": token, "maxBodyBytes": 1024,
	}); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	cancel, startErr := startPromWritePlugin(t, instance, erroringPluginHandler{})
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("write plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("write plugin did not stop after cancel")
		}
	}()
	url := "http://" + addr + "/api/v1/prometheus/write"
	waitPromWriteReady(t, url)

	response, _ := postPromWrite(t, url, token, "", bytes.Repeat([]byte("x"), 2048), "snappy")
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status=%d, want 413", response.StatusCode)
	}
	response, _ = postPromWrite(t, url, token, "", testPromValidBody(t), "snappy")
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("pipeline failure status=%d, want 503", response.StatusCode)
	}
}
