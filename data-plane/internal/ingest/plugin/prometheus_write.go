package plugin

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/prometheus"
)

type prometheusWritePluginConfig struct {
	Addr         string
	Path         string
	Token        string
	SourceID     string
	SourceType   string
	MaxBodyBytes int64
	TLS          adapterTLSConfig
}

func parsePrometheusWritePluginConfig(cfg map[string]any) (prometheusWritePluginConfig, error) {
	var config prometheusWritePluginConfig
	var err error
	if config.Addr, err = configString(cfg, "addr", ""); err != nil {
		return config, err
	}
	if config.Addr == "" {
		return config, errors.New("prometheus_write plugin: addr is required")
	}
	if config.Path, err = configString(cfg, "path", "/api/v1/prometheus/write"); err != nil {
		return config, err
	}
	if !strings.HasPrefix(config.Path, "/") || len(config.Path) > 256 {
		return config, errors.New("prometheus_write plugin: path must start with / and be at most 256 characters")
	}
	if config.Token, err = configString(cfg, "token", ""); err != nil {
		return config, err
	}
	if len(config.Token) < 16 || len(config.Token) > 512 {
		return config, errors.New("prometheus_write plugin: token is required (16-512 characters)")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "prometheus-write"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("prometheus_write plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypePrometheus); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("prometheus_write plugin: sourceType must be 1-64 characters")
	}
	maxBody, err := configInteger(cfg, "maxBodyBytes", 4<<20)
	if err != nil {
		return config, err
	}
	if maxBody < 1024 || maxBody > 16<<20 {
		return config, errors.New("prometheus_write plugin: maxBodyBytes must be between 1024 and 16777216")
	}
	config.MaxBodyBytes = int64(maxBody)
	return config, nil
}

// PrometheusWritePlugin 提供 Prometheus Remote Write v1/v2 接收端点（FR-ING-03）：
// 校验 Bearer/专属令牌，解压 Snappy 并解析 WriteRequest（v2 支持符号表与原生直方图），将每个样本转换为事件交给管线。
type PrometheusWritePlugin struct {
	logger *log.Logger

	mu          sync.Mutex
	cfg         prometheusWritePluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewPrometheusWritePlugin(logger *log.Logger) *PrometheusWritePlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &PrometheusWritePlugin{logger: logger, status: StatusRegistered}
}

func (p *PrometheusWritePlugin) Initialize(cfg map[string]any) error {
	parsed, err := parsePrometheusWritePluginConfig(cfg)
	if err != nil {
		return err
	}
	if parsed.TLS, err = parseAdapterTLSConfig(cfg, "prometheus_write"); err != nil {
		return err
	}
	p.mu.Lock()
	p.cfg = parsed
	p.initialized = true
	p.status = StatusRegistered
	p.mu.Unlock()
	return nil
}

func (p *PrometheusWritePlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parsePrometheusWritePluginConfig(cfg)
	if err != nil {
		return err
	}
	if err := ensureAdapterTLSUpdateAllowed(cfg, "prometheus_write"); err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("prometheus_write plugin: not initialized")
	}
	parsed.TLS = p.cfg.TLS
	p.cfg = parsed
	if p.running && p.updateCh != nil {
		select {
		case p.updateCh <- struct{}{}:
		default:
		}
	}
	p.mu.Unlock()
	return nil
}

func (p *PrometheusWritePlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *PrometheusWritePlugin) Stop(context.Context) error { return nil }

func (p *PrometheusWritePlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("prometheus_write plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("prometheus_write plugin: not initialized")
	}
	p.running = true
	p.status = StatusRunning
	p.updateCh = make(chan struct{}, 1)
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.running = false
		p.status = StatusStopped
		p.mu.Unlock()
	}()
	for {
		p.mu.Lock()
		cfg := p.cfg
		updateCh := p.updateCh
		p.mu.Unlock()
		mux := http.NewServeMux()
		mux.HandleFunc(cfg.Path, p.writeHandler(cfg, handler))
		tlsConfig, err := cfg.TLS.ServerConfig(p.logger)
		if err != nil {
			return err
		}
		listener, err := net.Listen("tcp", cfg.Addr)
		if err != nil {
			return err
		}
		if tlsConfig != nil {
			listener = tls.NewListener(listener, tlsConfig)
		}
		server := &http.Server{
			Addr:              cfg.Addr,
			Handler:           mux,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      10 * time.Second,
			IdleTimeout:       30 * time.Second,
		}
		errCh := make(chan error, 1)
		go func() {
			if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
		}()
		stopServer := func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = server.Shutdown(shutdownCtx)
		}
		select {
		case <-ctx.Done():
			stopServer()
			return nil
		case <-updateCh:
			stopServer()
			continue
		case err := <-errCh:
			stopServer()
			return err
		}
	}
}

func (p *PrometheusWritePlugin) writeHandler(
	cfg prometheusWritePluginConfig, handler ingest.Handler,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		if !prometheusWriteAuthorized(r, cfg.Token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "AUTH_401", "Prometheus 写入令牌缺失或无效")
			return
		}
		if !strings.Contains(strings.ToLower(r.Header.Get("Content-Encoding")), "snappy") {
			writeError(w, http.StatusUnsupportedMediaType, "VAL_415", "仅支持 Content-Encoding: snappy")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, cfg.MaxBodyBytes))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Remote Write 请求体超过大小限制")
			return
		}
		v2 := isPrometheusRemoteWriteV2(r)
		var samples []prometheus.Sample
		if v2 {
			samples, err = prometheus.DecodeWriteRequestV2(body)
		} else {
			samples, err = prometheus.DecodeWriteRequest(body)
		}
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "VAL_422", "Remote Write 报文解析失败")
			return
		}
		format := "prometheus_remote_write"
		if v2 {
			format = "prometheus_remote_write_v2"
		}
		receivedAt := time.Now().UTC()
		remoteAddr := remoteAddress(r)
		source := remoteAddr
		if source == "" {
			source = cfg.SourceID
		}
		for _, sample := range samples {
			if r.Context().Err() != nil {
				return
			}
			sampleTime := receivedAt
			if sample.HasTimestamp {
				sampleTime = sample.Timestamp
			}
			record := map[string]any{
				"time":                   sampleTime.UTC().Format(time.RFC3339Nano),
				"source":                 source,
				"prometheus.metric":      sample.Metric,
				"prometheus.labels":      sample.Labels,
				"prometheus.write_time":  receivedAt.Format(time.RFC3339Nano),
				"prometheus.remote_addr": remoteAddr,
			}
			if sample.Help != "" {
				record["prometheus.help"] = sample.Help
			}
			if sample.Unit != "" {
				record["prometheus.unit"] = sample.Unit
			}
			if sample.MetricType != "" {
				record["prometheus.metric_type"] = sample.MetricType
			}
			if sample.HasStartTimestamp {
				record["prometheus.start_timestamp_ms"] = sample.StartTimestamp.UnixMilli()
			}
			if sample.Histogram != nil {
				record["prometheus.histogram"] = promHistogramPayload(sample.Histogram)
			} else if sample.SpecialValue() {
				record["prometheus.value"] = sample.ValueText
			} else {
				record["prometheus.value"] = sample.Value
			}
			if sample.HasTimestamp {
				record["prometheus.timestamp_ms"] = sample.Timestamp.UnixMilli()
			}
			encoded, err := json.Marshal(record)
			if err != nil {
				continue
			}
			raw := ingest.RawEvent{
				EventID:    ingest.StableEventID(cfg.SourceID, encoded),
				SourceID:   cfg.SourceID,
				SourceType: cfg.SourceType,
				Protocol:   "prometheus-remote-write",
				ReceivedAt: receivedAt,
				Payload:    encoded,
				Metadata:   map[string]string{"format": format},
			}
			if _, err := handler.Handle(r.Context(), raw); err != nil {
				writeError(w, http.StatusServiceUnavailable, "DEP_503", "事件进入接入管线失败")
				return
			}
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"accepted": len(samples), "sourceId": cfg.SourceID, "sourceType": cfg.SourceType,
		})
	}
}

func prometheusWriteAuthorized(r *http.Request, token string) bool {
	provided := ""
	if authorization := strings.TrimSpace(r.Header.Get("Authorization")); authorization != "" {
		if len(authorization) > 7 && strings.EqualFold(authorization[:7], "bearer ") {
			provided = strings.TrimSpace(authorization[7:])
		}
	}
	if provided == "" {
		provided = strings.TrimSpace(r.Header.Get("X-Prometheus-Token"))
	}
	return provided != "" && subtle.ConstantTimeCompare([]byte(provided), []byte(token)) == 1
}

func isPrometheusRemoteWriteV2(r *http.Request) bool {
	contentType := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.Contains(contentType, "io.prometheus.write.v2.request") {
		return true
	}
	version := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Prometheus-Remote-Write-Version")))
	return strings.HasPrefix(version, "2")
}

func promSampleNumber(value float64) any {
	switch {
	case math.IsNaN(value):
		return "NaN"
	case math.IsInf(value, 1):
		return "+Inf"
	case math.IsInf(value, -1):
		return "-Inf"
	default:
		return value
	}
}

func promHistogramPayload(histogram *prometheus.HistogramSample) map[string]any {
	if histogram == nil {
		return nil
	}
	payload := map[string]any{
		"sum":            promSampleNumber(histogram.Sum),
		"schema":         histogram.Schema,
		"zero_threshold": histogram.ZeroThreshold,
		"reset_hint":     histogram.ResetHint,
	}
	if histogram.CountIsFloat {
		payload["count"] = promSampleNumber(histogram.CountFloat)
	} else {
		payload["count"] = histogram.Count
	}
	if histogram.ZeroIsFloat {
		payload["zero_count"] = promSampleNumber(histogram.ZeroCountFloat)
	} else {
		payload["zero_count"] = histogram.ZeroCount
	}
	payload["negative_spans"] = histogramSpansPayload(histogram.NegativeSpans)
	payload["positive_spans"] = histogramSpansPayload(histogram.PositiveSpans)
	if len(histogram.NegativeDeltas) > 0 {
		payload["negative_deltas"] = histogram.NegativeDeltas
	}
	if len(histogram.NegativeCounts) > 0 {
		values := make([]any, 0, len(histogram.NegativeCounts))
		for _, value := range histogram.NegativeCounts {
			values = append(values, promSampleNumber(value))
		}
		payload["negative_counts"] = values
	}
	if len(histogram.PositiveDeltas) > 0 {
		payload["positive_deltas"] = histogram.PositiveDeltas
	}
	if len(histogram.PositiveCounts) > 0 {
		values := make([]any, 0, len(histogram.PositiveCounts))
		for _, value := range histogram.PositiveCounts {
			values = append(values, promSampleNumber(value))
		}
		payload["positive_counts"] = values
	}
	if len(histogram.CustomValues) > 0 {
		values := make([]any, 0, len(histogram.CustomValues))
		for _, value := range histogram.CustomValues {
			values = append(values, promSampleNumber(value))
		}
		payload["custom_values"] = values
	}
	if histogram.HasTimestamp {
		payload["timestamp_ms"] = histogram.Timestamp.UnixMilli()
	}
	return payload
}

func histogramSpansPayload(spans []prometheus.BucketSpan) []map[string]any {
	payload := make([]map[string]any, 0, len(spans))
	for _, span := range spans {
		payload = append(payload, map[string]any{"offset": span.Offset, "length": span.Length})
	}
	return payload
}

func remoteAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		return ""
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsUnspecified() {
		return ""
	}
	return ip.String()
}
