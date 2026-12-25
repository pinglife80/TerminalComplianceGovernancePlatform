// Package behavior 将标准化事件脱敏摘要按设备类型/角色/区域分组送往算法服务行为基线评分，
// 异常时仅生成告警（FR-AI-04 默认只告警、不直接自动阻断），超时或模型不可用时降级为仅规则判定。
package behavior

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

const (
	maxResponseBytes = 64 * 1024
	maxHistory       = 200
)

// EventObserver 是数据面标准化事件观察者接口，供处理管线解耦调用。
type EventObserver interface {
	Observe(event ingest.NormalizedEvent)
}

// Sample 是发送到算法服务的脱敏事件摘要，不含 L3 明文。
type Sample struct {
	Timestamp time.Time `json:"timestamp"`
	Bytes     *float64  `json:"bytes,omitempty"`
	DstHash   string    `json:"dst_hash,omitempty"`
	Protocol  string    `json:"protocol,omitempty"`
}

// ScoreRequest 是行为基线评分请求。
type ScoreRequest struct {
	ModelName    string   `json:"modelName,omitempty"`
	DeviceGroup  string   `json:"deviceGroup"`
	DeviceIDHash string   `json:"deviceIdHash,omitempty"`
	Events       []Sample `json:"events"`
	History      []Sample `json:"history,omitempty"`
}

// Contribution 是算法侧返回的关键特征贡献（业务可解释）。
type Contribution struct {
	Feature   string  `json:"feature"`
	Deviation float64 `json:"deviation"`
}

// ScoreResponse 是算法服务行为评分响应。
type ScoreResponse struct {
	Available      bool           `json:"available"`
	Degraded       bool           `json:"degraded"`
	Reason         string         `json:"reason,omitempty"`
	ModelName      string         `json:"modelName,omitempty"`
	ModelVersion   int            `json:"modelVersion,omitempty"`
	FeatureVersion string         `json:"featureVersion,omitempty"`
	Score          float64        `json:"score"`
	Threshold      float64        `json:"threshold"`
	Anomaly        bool           `json:"anomaly"`
	Contributions  []Contribution `json:"contributions,omitempty"`
	Action         string         `json:"action,omitempty"`
	ElapsedMs      float64        `json:"elapsedMs,omitempty"`
	ObservedAt     string         `json:"observedAt,omitempty"`
	MissingRatio   float64        `json:"missingRatio,omitempty"`
	Reconstruction float64        `json:"reconstructionError,omitempty"`
	ForestScore    float64        `json:"forestScore,omitempty"`
}

// Scorer 是行为评分客户端接口，便于测试注入。
type Scorer interface {
	Score(ctx context.Context, request ScoreRequest) (ScoreResponse, error)
}

// AnomalyAlert 是行为基线异常告警输入（只告警，不包含自动处置动作）。
type AnomalyAlert struct {
	TenantID      string
	RegionID      string
	DeviceIDHash  string
	DeviceGroup   string
	DeviceKeys    []ingest.DeviceKey
	ModelName     string
	ModelVersion  int
	Score         float64
	Threshold     float64
	Contributions []Contribution
	ObservedAt    time.Time
	TraceID       string
}

// AlertSink 记录行为异常告警（生产由 alerting.Service 实现，仅生成告警与审计）。
type AlertSink interface {
	RecordAlert(ctx context.Context, alert AnomalyAlert) error
}

// Options 是行为基线监控配置。
type Options struct {
	URL           string
	ModelName     string
	Timeout       time.Duration
	BatchSize     int
	FlushInterval time.Duration
	MaxBuffered   int
	Logger        *log.Logger
	Scorer        Scorer
	AlertSink     AlertSink
	Now           func() time.Time
	TenantID      string
	RegionID      string
}

// Stats 是行为基线监控计数（原子访问）。
type Stats struct {
	Observed   atomic.Uint64
	Scored     atomic.Uint64
	Anomalies  atomic.Uint64
	Degraded   atomic.Uint64
	Timeouts   atomic.Uint64
	NoBaseline atomic.Uint64
	Dropped    atomic.Uint64
	AlertError atomic.Uint64
}

// StatsSnapshot 是 Stats 的只读快照。
type StatsSnapshot struct {
	Observed   uint64 `json:"observed"`
	Scored     uint64 `json:"scored"`
	Anomalies  uint64 `json:"anomalies"`
	Degraded   uint64 `json:"degraded"`
	Timeouts   uint64 `json:"timeouts"`
	NoBaseline uint64 `json:"noBaseline"`
	Dropped    uint64 `json:"dropped"`
	AlertError uint64 `json:"alertError"`
}

func (s *Stats) Snapshot() StatsSnapshot {
	if s == nil {
		return StatsSnapshot{}
	}
	return StatsSnapshot{
		Observed:   s.Observed.Load(),
		Scored:     s.Scored.Load(),
		Anomalies:  s.Anomalies.Load(),
		Degraded:   s.Degraded.Load(),
		Timeouts:   s.Timeouts.Load(),
		NoBaseline: s.NoBaseline.Load(),
		Dropped:    s.Dropped.Load(),
		AlertError: s.AlertError.Load(),
	}
}

type deviceKey struct {
	group      string
	deviceHash string
}

type deviceBuffer struct {
	events  []Sample
	history []Sample
	keys    []ingest.DeviceKey
	traceID string
}

// Monitor 缓冲脱敏摘要并周期调用算法服务评分。
type Monitor struct {
	url           string
	modelName     string
	tenantID      string
	regionID      string
	timeout       time.Duration
	batchSize     int
	flushInterval time.Duration
	maxBuffered   int
	logger        *log.Logger
	scorer        Scorer
	now           func() time.Time

	mu          sync.Mutex
	alertSink   AlertSink
	buffers     map[deviceKey]*deviceBuffer
	stats       Stats
	wake        chan struct{}
	lastLogMu   sync.Mutex
	lastLogUnix int64
}

// NewMonitor 创建行为基线监控；URL 为空时返回 nil（功能关闭）。
func NewMonitor(options Options) *Monitor {
	if strings.TrimSpace(options.URL) == "" {
		return nil
	}
	if options.Timeout <= 0 {
		options.Timeout = 100 * time.Millisecond
	}
	if options.BatchSize <= 0 {
		options.BatchSize = 20
	}
	if options.FlushInterval <= 0 {
		options.FlushInterval = 30 * time.Second
	}
	if options.MaxBuffered <= 0 {
		options.MaxBuffered = 500
	}
	if options.Logger == nil {
		options.Logger = log.Default()
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	scorer := options.Scorer
	if scorer == nil {
		scorer = NewHTTPClient(options.URL, options.Timeout)
	}
	modelName := strings.TrimSpace(options.ModelName)
	if modelName == "" {
		modelName = "behavior-baseline"
	}
	return &Monitor{
		url:           strings.TrimSpace(options.URL),
		modelName:     modelName,
		tenantID:      options.TenantID,
		regionID:      options.RegionID,
		timeout:       options.Timeout,
		batchSize:     options.BatchSize,
		flushInterval: options.FlushInterval,
		maxBuffered:   options.MaxBuffered,
		logger:        options.Logger,
		scorer:        scorer,
		now:           options.Now,
		alertSink:     options.AlertSink,
		buffers:       make(map[deviceKey]*deviceBuffer),
		wake:          make(chan struct{}, 1),
	}
}

// SetAlertSink 在告警服务构建完成后注入告警记录器。
func (m *Monitor) SetAlertSink(sink AlertSink) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.alertSink = sink
	m.mu.Unlock()
}

// Stats 返回监控统计。
func (m *Monitor) Stats() *Stats {
	if m == nil {
		return nil
	}
	return &m.stats
}

// Observe 接收标准化事件，仅非阻塞入队脱敏摘要，不影响采集/检测主链路。
func (m *Monitor) Observe(event ingest.NormalizedEvent) {
	if m == nil {
		return
	}
	m.stats.Observed.Add(1)
	fields := event.Fields
	deviceType := firstFieldString(fields, "device.type", "device_type", "device.type_candidate")
	role := firstFieldString(fields, "device.role", "role", "user.role")
	group := groupKey(deviceType, role, m.regionID)
	deviceHash := deviceHashOf(event.DeviceKeys)
	sample := sampleOf(event, fields, m.now())
	key := deviceKey{group: group, deviceHash: deviceHash}
	m.mu.Lock()
	buffer := m.buffers[key]
	if buffer == nil {
		buffer = &deviceBuffer{}
		m.buffers[key] = buffer
	}
	buffer.events = append(buffer.events, sample)
	if len(buffer.events) > m.maxBuffered {
		dropped := len(buffer.events) - m.maxBuffered
		buffer.events = append([]Sample(nil), buffer.events[dropped:]...)
		m.stats.Dropped.Add(uint64(dropped))
	}
	if len(event.DeviceKeys) > 0 {
		buffer.keys = append(buffer.keys[:0], event.DeviceKeys...)
	}
	if event.TraceID != "" {
		buffer.traceID = event.TraceID
	}
	ready := len(buffer.events) >= m.batchSize
	m.mu.Unlock()
	if ready {
		select {
		case m.wake <- struct{}{}:
		default:
		}
	}
}

// Run 周期刷新缓冲并调用算法服务评分，直至 ctx 取消。
func (m *Monitor) Run(ctx context.Context) error {
	if m == nil {
		return nil
	}
	ticker := time.NewTicker(m.flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			m.flush(ctx, false)
		case <-m.wake:
			m.flush(ctx, true)
		}
	}
}

func (m *Monitor) flush(ctx context.Context, onlyReady bool) {
	type batch struct {
		groupKey   string
		deviceHash string
		events     []Sample
		history    []Sample
		keys       []ingest.DeviceKey
		traceID    string
	}
	m.mu.Lock()
	keys := make([]deviceKey, 0, len(m.buffers))
	for key := range m.buffers {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].group != keys[j].group {
			return keys[i].group < keys[j].group
		}
		return keys[i].deviceHash < keys[j].deviceHash
	})
	batches := make([]batch, 0, len(keys))
	for _, key := range keys {
		buf := m.buffers[key]
		if buf == nil || len(buf.events) == 0 {
			continue
		}
		if onlyReady && len(buf.events) < m.batchSize {
			continue
		}
		events := append([]Sample(nil), buf.events...)
		history := append([]Sample(nil), buf.history...)
		keys := append([]ingest.DeviceKey(nil), buf.keys...)
		buf.history = append(buf.history, events...)
		if len(buf.history) > maxHistory {
			buf.history = append([]Sample(nil), buf.history[len(buf.history)-maxHistory:]...)
		}
		buf.events = nil
		batches = append(batches, batch{key.group, key.deviceHash, events, history, keys, buf.traceID})
		buf.traceID = ""
	}
	m.mu.Unlock()

	for _, item := range batches {
		m.scoreBatch(ctx, item.groupKey, item.deviceHash, item.events, item.history, item.keys, item.traceID)
	}
}

func (m *Monitor) scoreBatch(
	ctx context.Context,
	group, deviceHash string,
	events, history []Sample,
	keys []ingest.DeviceKey,
	traceID string,
) {
	requestCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	started := m.now()
	response, err := m.scorer.Score(requestCtx, ScoreRequest{
		ModelName:    m.modelName,
		DeviceGroup:  group,
		DeviceIDHash: deviceHash,
		Events:       events,
		History:      history,
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || requestCtx.Err() == context.DeadlineExceeded {
			m.stats.Timeouts.Add(1)
		}
		m.stats.Degraded.Add(1)
		m.logRateLimited("behavior baseline scoring degraded (rules-only fallback): %v", err)
		return
	}
	if response.Degraded {
		if response.Reason == "TIMEOUT" {
			m.stats.Timeouts.Add(1)
		}
		m.stats.Degraded.Add(1)
		return
	}
	if !response.Available {
		m.stats.NoBaseline.Add(1)
		return
	}
	m.stats.Scored.Add(1)
	if !response.Anomaly {
		return
	}
	m.stats.Anomalies.Add(1)
	observed := started
	if parsed, parseErr := time.Parse(time.RFC3339, response.ObservedAt); parseErr == nil {
		observed = parsed
	}
	alert := AnomalyAlert{
		TenantID:      m.tenantID,
		RegionID:      m.regionID,
		DeviceIDHash:  deviceHash,
		DeviceGroup:   group,
		DeviceKeys:    append([]ingest.DeviceKey(nil), keys...),
		ModelName:     response.ModelName,
		ModelVersion:  response.ModelVersion,
		Score:         response.Score,
		Threshold:     response.Threshold,
		Contributions: response.Contributions,
		ObservedAt:    observed.UTC(),
		TraceID:       traceID,
	}
	if alert.ModelName == "" {
		alert.ModelName = m.modelName
	}
	m.mu.Lock()
	sink := m.alertSink
	m.mu.Unlock()
	if sink == nil {
		return
	}
	if err := sink.RecordAlert(ctx, alert); err != nil {
		m.stats.AlertError.Add(1)
		m.logRateLimited("behavior anomaly alert record failed: %v", err)
	}
}

func (m *Monitor) logRateLimited(format string, args ...any) {
	// 控制日志频率：按 30 秒节流，避免算法不可用时刷屏。
	now := m.now().Unix() / 30
	m.lastLogMu.Lock()
	shouldLog := m.lastLogUnix != now
	if shouldLog {
		m.lastLogUnix = now
	}
	m.lastLogMu.Unlock()
	if shouldLog {
		m.logger.Printf(format, args...)
	}
}

// HTTPClient 调用算法服务 /api/v1/behavior/score。
type HTTPClient struct {
	baseURL string
	client  *http.Client
}

// NewHTTPClient 创建带超时的行为评分客户端。
func NewHTTPClient(baseURL string, timeout time.Duration) *HTTPClient {
	if timeout <= 0 {
		timeout = 100 * time.Millisecond
	}
	return &HTTPClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		client:  &http.Client{Timeout: timeout},
	}
}

// Score 发送脱敏摘要并解析评分响应。
func (c *HTTPClient) Score(ctx context.Context, request ScoreRequest) (ScoreResponse, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return ScoreResponse{}, fmt.Errorf("behavior: encode score request: %w", err)
	}
	httpRequest, err := http.NewRequestWithContext(
		ctx, http.MethodPost, c.baseURL+"/api/v1/behavior/score", bytes.NewReader(body))
	if err != nil {
		return ScoreResponse{}, fmt.Errorf("behavior: build score request: %w", err)
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	response, err := c.client.Do(httpRequest)
	if err != nil {
		return ScoreResponse{}, err
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return ScoreResponse{}, fmt.Errorf("behavior: read score response: %w", err)
	}
	if len(payload) > maxResponseBytes {
		return ScoreResponse{}, errors.New("behavior: score response too large")
	}
	if response.StatusCode != http.StatusOK {
		return ScoreResponse{}, fmt.Errorf("behavior: algorithm returned status %d", response.StatusCode)
	}
	var parsed ScoreResponse
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return ScoreResponse{}, fmt.Errorf("behavior: decode score response: %w", err)
	}
	return parsed, nil
}

func sampleOf(event ingest.NormalizedEvent, fields map[string]any, now time.Time) Sample {
	observed := event.Time
	if observed.IsZero() {
		observed = now
	}
	sample := Sample{Timestamp: observed.UTC()}
	if value, ok := numberField(fields, "event.bytes", "bytes"); ok {
		sample.Bytes = &value
	}
	if raw := firstFieldString(fields, "event.dst_ip", "dst_ip", "destination.ip", "remote_ip"); raw != "" {
		digest := sha256.Sum256([]byte(strings.ToLower(raw)))
		sample.DstHash = hex.EncodeToString(digest[:16])
	}
	if protocol := firstFieldString(fields, "event.protocol", "protocol", "network.transport"); protocol != "" {
		sample.Protocol = strings.ToLower(protocol)
	}
	return sample
}

func deviceHashOf(keys []ingest.DeviceKey) string {
	for _, key := range keys {
		value := strings.TrimSpace(key.Value)
		if value == "" {
			continue
		}
		digest := sha256.Sum256([]byte(strings.ToLower(key.Type) + "|" + strings.ToLower(value)))
		return hex.EncodeToString(digest[:])
	}
	return ""
}

func groupKey(deviceType, role, region string) string {
	return strings.Join([]string{normalizeGroupPart(deviceType), normalizeGroupPart(role), normalizeGroupPart(region)}, "|")
}

func normalizeGroupPart(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "unknown"
	}
	var builder strings.Builder
	for _, ch := range value {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '.' || ch == '_' || ch == '-' {
			builder.WriteRune(ch)
		} else {
			builder.WriteRune('_')
		}
		if builder.Len() >= 64 {
			break
		}
	}
	if builder.Len() == 0 {
		return "unknown"
	}
	return builder.String()
}

func firstFieldString(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key]; ok && value != nil {
			if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
				return strings.TrimSpace(text)
			}
		}
	}
	return ""
}

func numberField(fields map[string]any, keys ...string) (float64, bool) {
	for _, key := range keys {
		value, ok := fields[key]
		if !ok || value == nil {
			continue
		}
		switch typed := value.(type) {
		case float64:
			if !math.IsNaN(typed) && !math.IsInf(typed, 0) && typed >= 0 {
				return typed, true
			}
		case float32:
			if !math.IsNaN(float64(typed)) && !math.IsInf(float64(typed), 0) && typed >= 0 {
				return float64(typed), true
			}
		case int:
			if typed >= 0 {
				return float64(typed), true
			}
		case int64:
			if typed >= 0 {
				return float64(typed), true
			}
		case json.Number:
			if parsed, err := typed.Float64(); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) && parsed >= 0 {
				return parsed, true
			}
		}
	}
	return 0, false
}
