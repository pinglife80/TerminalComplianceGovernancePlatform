package plugin

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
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

// PrometheusWritePlugin 提供 Prometheus Remote Write v1 接收端点（FR-ING-03）：
// 校验 Bearer/专属令牌，解压 Snappy 并解析 WriteRequest，将每个样本转换为事件交给管线。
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
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("prometheus_write plugin: not initialized")
	}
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
			if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
		samples, err := prometheus.DecodeWriteRequest(body)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "VAL_422", "Remote Write 报文解析失败")
			return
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
			if sample.SpecialValue() {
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
				Metadata:   map[string]string{"format": "prometheus_remote_write"},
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
