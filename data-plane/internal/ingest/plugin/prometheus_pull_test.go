package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestParsePrometheusPullPluginConfig_STD_ING_03(t *testing.T) {
	cfg, err := parsePrometheusPullPluginConfig(map[string]any{"url": "http://127.0.0.1:19090/metrics"})
	if err != nil {
		t.Fatalf("parse defaults: %v", err)
	}
	if cfg.URL != "http://127.0.0.1:19090/metrics" || cfg.Target != "127.0.0.1:19090" ||
		cfg.Interval != 30*time.Second || cfg.Timeout != 10*time.Second ||
		cfg.SourceID != "prometheus-pull" || cfg.SourceType != ingest.SourceTypePrometheus {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	invalid := []map[string]any{
		{},
		{"url": "ftp://example.test/metrics"},
		{"url": "http:///metrics"},
		{"url": "http://127.0.0.1/metrics", "interval": "0s"},
		{"url": "http://127.0.0.1/metrics", "timeout": "-1s"},
		{"url": "http://127.0.0.1/metrics", "sourceId": strings.Repeat("a", 129)},
		{"url": "http://127.0.0.1/metrics", "sourceType": strings.Repeat("b", 65)},
	}
	for index, raw := range invalid {
		if _, err := parsePrometheusPullPluginConfig(raw); err == nil {
			t.Fatalf("invalid config #%d must fail: %+v", index, raw)
		}
	}

	instance := NewPrometheusPullPlugin(nil)
	if err := instance.Initialize(invalid[0]); err == nil {
		t.Fatal("initialize must reject invalid config")
	}
	if err := instance.UpdateConfig(map[string]any{"url": "http://127.0.0.1/metrics"}); err == nil ||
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

func waitForCondition(t *testing.T, timeout time.Duration, check func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(message)
}

func snapshotEvents(handler *capturePluginHandler) []ingest.RawEvent {
	handler.mu.Lock()
	defer handler.mu.Unlock()
	return append([]ingest.RawEvent(nil), handler.events...)
}

func decodeEventPayload(t *testing.T, event ingest.RawEvent) map[string]any {
	t.Helper()
	decoded := map[string]any{}
	if err := json.Unmarshal(event.Payload, &decoded); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	return decoded
}

func TestPrometheusPullPluginScrapeAndHotUpdate_STD_ING_03(t *testing.T) {
	const scrapeText = `# TYPE http_requests_total counter
http_requests_total{job="api",method="GET"} 42 1766656800000
up 0
`
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "text/plain;version=0.0.4" {
			t.Errorf("unexpected Accept header: %q", r.Header.Get("Accept"))
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = w.Write([]byte(scrapeText))
	}))
	defer server.Close()
	target := strings.TrimPrefix(server.URL, "http://")

	handler := &capturePluginHandler{}
	instance := NewPrometheusPullPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"url": server.URL + "/metrics", "interval": "30ms", "timeout": "2s", "sourceId": "pull-main",
	}); err != nil {
		t.Fatalf("initialize pull plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("pull plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("pull plugin did not stop after cancel")
		}
	}()
	waitForCondition(t, 3*time.Second, func() bool {
		return handler.count() >= 2
	}, "pull plugin did not emit expected samples")
	if instance.Status() != StatusRunning {
		t.Fatalf("plugin status=%s, want running", instance.Status())
	}
	events := snapshotEvents(handler)
	first := events[0]
	if first.SourceID != "pull-main" || first.SourceType != ingest.SourceTypePrometheus ||
		first.Protocol != "prometheus-scrape" || first.Metadata["format"] != "prometheus_text" ||
		first.Metadata["target"] != target {
		t.Fatalf("unexpected raw event metadata: %+v", first)
	}
	payload := decodeEventPayload(t, first)
	if payload["prometheus.metric"] != "http_requests_total" || payload["prometheus.value"] != float64(42) ||
		payload["source"] != target || payload["prometheus.target"] != target ||
		payload["time"] != "2025-12-25T10:00:00Z" || payload["prometheus.timestamp_ms"] != float64(1766656800000) {
		t.Fatalf("unexpected scrape payload: %+v", payload)
	}
	labels, ok := payload["prometheus.labels"].(map[string]any)
	if !ok || labels["job"] != "api" || labels["method"] != "GET" {
		t.Fatalf("unexpected labels payload: %+v", payload["prometheus.labels"])
	}
	if payload["prometheus.scrape_time"] == "" || payload["prometheus.scrape_time"] == nil {
		t.Fatalf("missing scrape_time: %+v", payload)
	}
	second := decodeEventPayload(t, events[1])
	if second["prometheus.metric"] != "up" || second["prometheus.value"] != float64(0) ||
		second["prometheus.timestamp_ms"] != nil {
		t.Fatalf("unexpected untimestamped sample: %+v", second)
	}

	// 热更新：切换目标端点与来源 ID 后应停止旧抓取并产生新来源事件。
	var secondHits atomic.Int32
	secondServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondHits.Add(1)
		_, _ = w.Write([]byte("process_cpu_seconds_total{instance=\"edge-2\"} 7.5\n"))
	}))
	defer secondServer.Close()
	if err := instance.UpdateConfig(map[string]any{
		"url": secondServer.URL, "interval": "30ms", "timeout": "2s", "sourceId": "pull-hot",
	}); err != nil {
		t.Fatalf("hot update pull plugin: %v", err)
	}
	waitForCondition(t, 3*time.Second, func() bool {
		for _, event := range snapshotEvents(handler) {
			if event.SourceID != "pull-hot" {
				continue
			}
			payload := decodeEventPayload(t, event)
			if payload["prometheus.metric"] == "process_cpu_seconds_total" {
				return true
			}
		}
		return false
	}, "hot updated pull config did not emit new metric")
	if secondHits.Load() == 0 {
		t.Fatal("hot update must target new endpoint")
	}
	found := false
	for _, event := range snapshotEvents(handler) {
		if event.SourceID != "pull-hot" {
			continue
		}
		payload := decodeEventPayload(t, event)
		if payload["prometheus.metric"] != "process_cpu_seconds_total" {
			continue
		}
		found = true
		if payload["source"] != strings.TrimPrefix(secondServer.URL, "http://") ||
			payload["prometheus.value"] != 7.5 {
			t.Fatalf("unexpected hot update payload: %+v", payload)
		}
		break
	}
	if !found {
		t.Fatal("hot update event not found")
	}
}

func TestPrometheusPullPluginSkipsBadResponsesAndSpecialValues_STD_ING_03(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(http.StatusInternalServerError)
		case 2:
			_, _ = w.Write([]byte("broken metric line here\n"))
		default:
			_, _ = w.Write([]byte("up NaN\nsaturation +Inf\n"))
		}
	}))
	defer server.Close()

	handler := &capturePluginHandler{}
	instance := NewPrometheusPullPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"url": server.URL, "interval": "20ms", "timeout": "2s", "sourceId": "pull-resilient",
	}); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = instance.Start(ctx, handler) }()
	waitForCondition(t, 3*time.Second, func() bool {
		return handler.count() >= 2
	}, "plugin must recover after 5xx and malformed body")
	if calls.Load() < 3 {
		t.Fatalf("expected retries after failures, calls=%d", calls.Load())
	}
	special := map[string]any{}
	for _, event := range snapshotEvents(handler) {
		payload := decodeEventPayload(t, event)
		metric, _ := payload["prometheus.metric"].(string)
		special[metric] = payload["prometheus.value"]
	}
	if special["up"] != "NaN" || special["saturation"] != "+Inf" {
		t.Fatalf("non-finite values must be emitted as text, got %+v", special)
	}
}

func TestPrometheusPullPluginRejectsRedirect_STD_ING_03(t *testing.T) {
	var redirectHits, targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		_, _ = w.Write([]byte("up 1\n"))
	}))
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectHits.Add(1)
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redirector.Close()

	handler := &capturePluginHandler{}
	instance := NewPrometheusPullPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"url": redirector.URL, "interval": "20ms", "timeout": "2s",
	}); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = instance.Start(ctx, handler) }()
	waitForCondition(t, 3*time.Second, func() bool {
		return redirectHits.Load() >= 2
	}, "redirector was not scraped")
	time.Sleep(80 * time.Millisecond)
	if targetHits.Load() != 0 || handler.count() != 0 {
		t.Fatalf("redirect must not be followed: targetHits=%d events=%d", targetHits.Load(), handler.count())
	}
}

func TestPrometheusPullPluginOversizedBody_STD_ING_03(t *testing.T) {
	// 通过直接调用 scrapeOnce 验证 4MiB 正文上限，避免在测试中等待网络轮询。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(fmt.Sprintf("%s 1\n", strings.Repeat("#", prometheusScrapeMaxBodyBytes))))
	}))
	defer server.Close()
	handler := &capturePluginHandler{}
	instance := NewPrometheusPullPlugin(nil)
	if err := instance.Initialize(map[string]any{"url": server.URL, "sourceId": "pull-large"}); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	instance.scrapeOnce(context.Background(), instance.cfg, server.Client(), handler)
	if handler.count() != 0 {
		t.Fatalf("oversized body must be dropped, got %d events", handler.count())
	}
}
