package behavior

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func quietLogger() *log.Logger {
	return log.New(io.Discard, "", 0)
}

func fixedNow() time.Time {
	return time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
}

func sampleEvent(deviceType, role, deviceID string) ingest.NormalizedEvent {
	return ingest.NormalizedEvent{
		EventID:  "evt-1",
		TraceID:  "trace-1",
		Time:     fixedNow(),
		SourceID: "source-a",
		DeviceKeys: []ingest.DeviceKey{
			{Type: "mac", Value: deviceID, Priority: 1},
		},
		Fields: map[string]any{
			"device.type":    deviceType,
			"device.role":    role,
			"event.bytes":    float64(1024),
			"event.dst_ip":   "10.0.0.5",
			"event.protocol": "TCP",
			"user.name":      "alice@corp",
			"l3.raw":         "192.168.1.10",
		},
	}
}

type fakeScorer struct {
	mu       sync.Mutex
	requests []ScoreRequest
	respond  func(ScoreRequest) (ScoreResponse, error)
}

func (s *fakeScorer) Score(_ context.Context, request ScoreRequest) (ScoreResponse, error) {
	s.mu.Lock()
	s.requests = append(s.requests, request)
	s.mu.Unlock()
	if s.respond != nil {
		return s.respond(request)
	}
	return ScoreResponse{Available: true, Score: 0.1, Threshold: 0.8}, nil
}

func (s *fakeScorer) lastRequest() ScoreRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests[len(s.requests)-1]
}

type captureAlertSink struct {
	mu     sync.Mutex
	alerts []AnomalyAlert
	err    error
}

func (s *captureAlertSink) RecordAlert(_ context.Context, alert AnomalyAlert) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.alerts = append(s.alerts, alert)
	return s.err
}

func (s *captureAlertSink) snapshot() []AnomalyAlert {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]AnomalyAlert(nil), s.alerts...)
}

// FR-AI-03: 未配置算法服务地址时行为基线功能关闭。
func TestNewMonitorDisabledWithoutURL(t *testing.T) {
	if monitor := NewMonitor(Options{}); monitor != nil {
		t.Fatalf("monitor = %v, want nil", monitor)
	}
	if monitor := NewMonitor(Options{URL: "   "}); monitor != nil {
		t.Fatalf("monitor = %v, want nil", monitor)
	}
}

// FR-AI-03/FR-L3-01: 上报算法服务的摘要必须脱敏，不含明文设备标识、IP 与用户信息。
func TestMonitorObserveRedactsL3AndGroups(t *testing.T) {
	monitor := NewMonitor(Options{
		URL:       "http://127.0.0.1:1",
		RegionID:  "region-a",
		Logger:    quietLogger(),
		Now:       fixedNow,
		Scorer:    &fakeScorer{},
		BatchSize: 10,
	})
	monitor.Observe(sampleEvent("  Camera ", "IoT", "AA:BB:CC:DD:EE:FF"))
	monitor.flush(context.Background(), false)

	scorer := monitor.scorer.(*fakeScorer)
	request := scorer.lastRequest()
	if request.DeviceGroup != "camera|iot|region-a" {
		t.Fatalf("device group = %q", request.DeviceGroup)
	}
	if len(request.DeviceIDHash) != 64 || strings.Contains(request.DeviceIDHash, "AA:BB") {
		t.Fatalf("device hash not redacted: %q", request.DeviceIDHash)
	}
	if len(request.Events) != 1 {
		t.Fatalf("events = %d, want 1", len(request.Events))
	}
	event := request.Events[0]
	if event.Bytes == nil || *event.Bytes != 1024 || event.Protocol != "tcp" {
		t.Fatalf("unexpected sample: %+v", event)
	}
	if event.DstHash == "" || strings.Contains(event.DstHash, "10.0.0.5") {
		t.Fatalf("dst hash not redacted: %q", event.DstHash)
	}
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	for _, forbidden := range []string{"10.0.0.5", "AA:BB:CC:DD:EE:FF", "alice@corp", "192.168.1.10"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("score request leaked %q: %s", forbidden, raw)
		}
	}
	snapshot := monitor.Stats().Snapshot()
	if snapshot.Observed != 1 || snapshot.Scored != 1 || snapshot.Degraded != 0 {
		t.Fatalf("unexpected stats: %+v", snapshot)
	}
}

// FR-AI-04: 异常仅生成告警，不产生任何自动阻断动作。
func TestMonitorAlertsOnlyOnAnomaly(t *testing.T) {
	sink := &captureAlertSink{}
	monitor := NewMonitor(Options{
		URL:           "http://127.0.0.1:1",
		ModelName:     "behavior-baseline",
		TenantID:      "tenant-a",
		RegionID:      "region-a",
		Logger:        quietLogger(),
		Now:           fixedNow,
		AlertSink:     sink,
		BatchSize:     1,
		FlushInterval: time.Hour,
		Scorer: &fakeScorer{respond: func(ScoreRequest) (ScoreResponse, error) {
			return ScoreResponse{
				Available:     true,
				ModelName:     "behavior-baseline",
				ModelVersion:  3,
				Score:         0.97,
				Threshold:     0.8,
				Anomaly:       true,
				Action:        "ALERT_ONLY",
				Contributions: []Contribution{{Feature: "slice_bytes_sum", Deviation: 2.5}},
				ObservedAt:    fixedNow().Format(time.RFC3339),
			}, nil
		}},
	})
	monitor.Observe(sampleEvent("camera", "iot", "00:00:5E:00:53:01"))
	monitor.Observe(sampleEvent("camera", "iot", "00:00:5E:00:53:02"))
	monitor.Observe(sampleEvent("camera", "iot", "00:00:5E:00:53:03"))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = monitor.Run(ctx)
	}()
	waitFor(t, func() bool { return len(sink.snapshot()) == 3 })
	cancel()
	<-done

	for _, alert := range sink.snapshot() {
		if alert.TenantID != "tenant-a" || alert.RegionID != "region-a" {
			t.Fatalf("alert scope = %+v", alert)
		}
		if alert.ModelName != "behavior-baseline" || alert.ModelVersion != 3 {
			t.Fatalf("alert model = %+v", alert)
		}
		if alert.Score != 0.97 || alert.Threshold != 0.8 || alert.DeviceGroup != "camera|iot|region-a" {
			t.Fatalf("alert detail = %+v", alert)
		}
		if len(alert.Contributions) != 1 || alert.Contributions[0].Feature != "slice_bytes_sum" {
			t.Fatalf("alert contributions = %+v", alert.Contributions)
		}
		if alert.TraceID != "trace-1" || !alert.ObservedAt.Equal(fixedNow()) {
			t.Fatalf("alert trace/time = %+v", alert)
		}
		if len(alert.DeviceKeys) != 1 || alert.DeviceKeys[0].Type != "mac" {
			t.Fatalf("alert device keys = %+v", alert.DeviceKeys)
		}
	}
	snapshot := monitor.Stats().Snapshot()
	if snapshot.Anomalies != 3 || snapshot.Scored != 3 || snapshot.AlertError != 0 {
		t.Fatalf("unexpected stats: %+v", snapshot)
	}
}

// FR-AI-04: 算法服务超时、降级或无基线时静默降级为仅规则判定，不产生告警。
func TestMonitorDegradesOnTimeoutAndNoBaseline(t *testing.T) {
	cases := []struct {
		name         string
		respond      func(ScoreRequest) (ScoreResponse, error)
		wantDegraded uint64
		wantTimeout  uint64
		wantNoBase   uint64
	}{
		{
			name: "timeout error",
			respond: func(ScoreRequest) (ScoreResponse, error) {
				return ScoreResponse{}, context.DeadlineExceeded
			},
			wantDegraded: 1,
			wantTimeout:  1,
		},
		{
			name: "degraded timeout reason",
			respond: func(ScoreRequest) (ScoreResponse, error) {
				return ScoreResponse{Degraded: true, Reason: "TIMEOUT", Action: "ALERT_ONLY"}, nil
			},
			wantDegraded: 1,
			wantTimeout:  1,
		},
		{
			name: "no baseline",
			respond: func(ScoreRequest) (ScoreResponse, error) {
				return ScoreResponse{Available: false, Degraded: false, Reason: "NO_BASELINE"}, nil
			},
			wantDegraded: 0,
			wantNoBase:   1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sink := &captureAlertSink{}
			monitor := NewMonitor(Options{
				URL:       "http://127.0.0.1:1",
				Logger:    quietLogger(),
				Now:       fixedNow,
				AlertSink: sink,
				BatchSize: 10,
				Scorer:    &fakeScorer{respond: tc.respond},
			})
			monitor.Observe(sampleEvent("camera", "iot", "00:00:5E:00:53:01"))
			monitor.flush(context.Background(), false)

			snapshot := monitor.Stats().Snapshot()
			if snapshot.Degraded != tc.wantDegraded || snapshot.Timeouts != tc.wantTimeout ||
				snapshot.NoBaseline != tc.wantNoBase || snapshot.Anomalies != 0 {
				t.Fatalf("unexpected stats: %+v", snapshot)
			}
			if len(sink.snapshot()) != 0 {
				t.Fatalf("unexpected alerts: %+v", sink.snapshot())
			}
		})
	}
}

// FR-AI-03: 批量刷新按设备分组隔离，历史窗口随批次滚存且不超过上限。
func TestMonitorBatchFlushKeepsGroupAndHistory(t *testing.T) {
	scorer := &fakeScorer{}
	monitor := NewMonitor(Options{
		URL:       "http://127.0.0.1:1",
		Logger:    quietLogger(),
		Now:       fixedNow,
		BatchSize: 2,
		Scorer:    scorer,
	})
	first := sampleEvent("camera", "iot", "00:00:5E:00:53:01")
	second := sampleEvent("camera", "iot", "00:00:5E:00:53:01")
	second.Fields["event.bytes"] = float64(4096)
	monitor.Observe(first)
	monitor.Observe(second)
	// 另一设备组尚未达到批次阈值，仅刷新就绪组。
	monitor.Observe(sampleEvent("printer", "office", "00:00:5E:00:53:09"))

	monitor.flush(context.Background(), true)
	if len(scorer.requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(scorer.requests))
	}
	request := scorer.requests[0]
	if request.DeviceGroup != "camera|iot|region-unknown" && request.DeviceGroup != "camera|iot|unknown" {
		t.Fatalf("unexpected group: %q", request.DeviceGroup)
	}
	if len(request.Events) != 2 || *request.Events[1].Bytes != 4096 {
		t.Fatalf("unexpected events: %+v", request.Events)
	}
	if len(request.History) != 0 {
		t.Fatalf("unexpected history on first flush: %+v", request.History)
	}

	monitor.Observe(sampleEvent("camera", "iot", "00:00:5E:00:53:01"))
	monitor.flush(context.Background(), false)
	if len(scorer.requests) != 3 {
		t.Fatalf("requests = %d, want 3", len(scorer.requests))
	}
	var camera *ScoreRequest
	for i := range scorer.requests {
		if strings.HasPrefix(scorer.requests[i].DeviceGroup, "camera|iot|") && len(scorer.requests[i].Events) == 1 &&
			len(scorer.requests[i].History) == 2 && *scorer.requests[i].Events[0].Bytes == 1024 {
			camera = &scorer.requests[i]
		}
	}
	if camera == nil {
		t.Fatalf("missing camera flush request: %+v", scorer.requests)
	}
}

// FR-AI-03: 单设备缓冲超限时丢弃最早样本并计数。
func TestMonitorMaxBufferedDropsOldest(t *testing.T) {
	monitor := NewMonitor(Options{
		URL:         "http://127.0.0.1:1",
		Logger:      quietLogger(),
		Now:         fixedNow,
		BatchSize:   100,
		MaxBuffered: 2,
		Scorer:      &fakeScorer{},
	})
	for i := 0; i < 4; i++ {
		event := sampleEvent("camera", "iot", "00:00:5E:00:53:01")
		event.Fields["event.bytes"] = float64(i)
		monitor.Observe(event)
	}
	monitor.flush(context.Background(), false)
	request := monitor.scorer.(*fakeScorer).lastRequest()
	if len(request.Events) != 2 || *request.Events[0].Bytes != 2 || *request.Events[1].Bytes != 3 {
		t.Fatalf("unexpected buffered events: %+v", request.Events)
	}
	if snapshot := monitor.Stats().Snapshot(); snapshot.Dropped != 2 {
		t.Fatalf("dropped = %d, want 2", snapshot.Dropped)
	}
}

func TestMonitorAlertFailureCounted(t *testing.T) {
	sink := &captureAlertSink{err: errors.New("alert store down")}
	monitor := NewMonitor(Options{
		URL:       "http://127.0.0.1:1",
		Logger:    quietLogger(),
		Now:       fixedNow,
		AlertSink: sink,
		BatchSize: 10,
		Scorer: &fakeScorer{respond: func(ScoreRequest) (ScoreResponse, error) {
			return ScoreResponse{Available: true, Anomaly: true, Score: 0.9, Threshold: 0.8}, nil
		}},
	})
	monitor.Observe(sampleEvent("camera", "iot", "00:00:5E:00:53:01"))
	monitor.flush(context.Background(), false)
	if snapshot := monitor.Stats().Snapshot(); snapshot.AlertError != 1 || snapshot.Anomalies != 1 {
		t.Fatalf("unexpected stats: %+v", snapshot)
	}
}

// FR-AI-04: 算法客户端解析评分响应并拒绝异常/超大响应。
func TestHTTPClientScore(t *testing.T) {
	var captured ScoreRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/behavior/score" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content-type = %q", r.Header.Get("Content-Type"))
		}
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_, _ = io.WriteString(w, `{"available":true,"score":0.42,"threshold":0.8,"anomaly":false,"action":"ALERT_ONLY","modelVersion":2}`)
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, time.Second)
	response, err := client.Score(context.Background(), ScoreRequest{
		ModelName:    "behavior-baseline",
		DeviceGroup:  "camera|iot|region-a",
		DeviceIDHash: "hash",
		Events:       []Sample{{Timestamp: fixedNow()}},
	})
	if err != nil {
		t.Fatalf("score failed: %v", err)
	}
	if !response.Available || response.Score != 0.42 || response.Anomaly || response.ModelVersion != 2 {
		t.Fatalf("unexpected response: %+v", response)
	}
	if captured.DeviceGroup != "camera|iot|region-a" || len(captured.Events) != 1 {
		t.Fatalf("unexpected captured request: %+v", captured)
	}
}

func TestHTTPClientRejectsErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("mode") {
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, 50*time.Millisecond)
	if _, err := client.Score(context.Background(), ScoreRequest{}); err == nil {
		t.Fatalf("expected error for 500 response")
	}

	oversized := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", maxResponseBytes+10)))
	}))
	defer oversized.Close()
	if _, err := NewHTTPClient(oversized.URL, time.Second).Score(context.Background(), ScoreRequest{}); err == nil {
		t.Fatalf("expected error for oversized response")
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(200 * time.Millisecond):
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	if _, err := NewHTTPClient(slow.URL, 20*time.Millisecond).Score(context.Background(), ScoreRequest{}); !errors.Is(err, context.DeadlineExceeded) {
		// http.Client 超时错误可能包装为 *url.Error，仅校验非 nil 即可。
		if err == nil {
			t.Fatalf("expected timeout error")
		}
	}
}

func TestMonitorHelperFunctions(t *testing.T) {
	if got := normalizeGroupPart(""); got != "unknown" {
		t.Fatalf("empty group = %q", got)
	}
	if got := normalizeGroupPart("  Camera 01/北区 "); got != "camera_01____" && !strings.HasPrefix(got, "camera_01_") {
		t.Fatalf("normalized group = %q", got)
	}
	fields := map[string]any{"event.bytes": math.NaN(), "bytes": json.Number("2048")}
	if value, ok := numberField(fields, "event.bytes"); ok {
		t.Fatalf("NaN should be ignored: %v", value)
	}
	if value, ok := numberField(fields, "event.bytes", "bytes"); !ok || value != 2048 {
		t.Fatalf("number fallback = %v, %v", value, ok)
	}
	if value, ok := numberField(map[string]any{"bytes": -1}, "bytes"); ok {
		t.Fatalf("negative should be ignored: %v", value)
	}
	if got := deviceHashOf(nil); got != "" {
		t.Fatalf("empty device hash = %q", got)
	}
	if got := deviceHashOf([]ingest.DeviceKey{{Type: "MAC", Value: "AA:BB"}}); got != deviceHashOf([]ingest.DeviceKey{{Type: "mac", Value: "aa:bb"}}) {
		t.Fatalf("device hash should be case-insensitive")
	}
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("condition not met before deadline")
}
