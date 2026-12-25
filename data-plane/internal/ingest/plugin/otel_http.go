package plugin

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/otel"
)

type otelHTTPPluginConfig struct {
	Addr         string
	Token        string
	SourceID     string
	SourceType   string
	MaxBodyBytes int64
}

func parseOTelHTTPPluginConfig(cfg map[string]any) (otelHTTPPluginConfig, error) {
	var config otelHTTPPluginConfig
	var err error
	if config.Addr, err = configString(cfg, "addr", ""); err != nil {
		return config, err
	}
	if config.Addr == "" {
		return config, errors.New("otel_http plugin: addr is required")
	}
	if config.Token, err = configString(cfg, "token", ""); err != nil {
		return config, err
	}
	if len(config.Token) < 16 || len(config.Token) > 512 {
		return config, errors.New("otel_http plugin: token is required (16-512 characters)")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "otel-http"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("otel_http plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeOTel); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("otel_http plugin: sourceType must be 1-64 characters")
	}
	maxBody, err := configInteger(cfg, "maxBodyBytes", 4<<20)
	if err != nil {
		return config, err
	}
	if maxBody < 1024 || maxBody > 16<<20 {
		return config, errors.New("otel_http plugin: maxBodyBytes must be between 1024 and 16777216")
	}
	config.MaxBodyBytes = int64(maxBody)
	return config, nil
}

// OTelHTTPPlugin 提供 OpenTelemetry OTLP/HTTP JSON 接收端点（FR-ING-03）：
// 处理 /v1/logs 与 /v1/metrics，校验 Bearer/专属令牌后将日志记录与指标数据点转换为事件交给管线。
type OTelHTTPPlugin struct {
	logger *log.Logger

	mu          sync.Mutex
	cfg         otelHTTPPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewOTelHTTPPlugin(logger *log.Logger) *OTelHTTPPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &OTelHTTPPlugin{logger: logger, status: StatusRegistered}
}

func (p *OTelHTTPPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseOTelHTTPPluginConfig(cfg)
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

func (p *OTelHTTPPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseOTelHTTPPluginConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("otel_http plugin: not initialized")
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

func (p *OTelHTTPPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *OTelHTTPPlugin) Stop(context.Context) error { return nil }

func (p *OTelHTTPPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("otel_http plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("otel_http plugin: not initialized")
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
		mux.HandleFunc("/v1/logs", p.signalHandler(cfg, handler, "logs"))
		mux.HandleFunc("/v1/metrics", p.signalHandler(cfg, handler, "metrics"))
		server := &http.Server{
			Addr:              cfg.Addr,
			Handler:           mux,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      15 * time.Second,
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

func (p *OTelHTTPPlugin) signalHandler(
	cfg otelHTTPPluginConfig, handler ingest.Handler, signal string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		if !otelHTTPAuthorized(r, cfg.Token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "AUTH_401", "OpenTelemetry 写入令牌缺失或无效")
			return
		}
		mediaType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
		if mediaType != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "VAL_415",
				"仅支持 application/json（OTLP/HTTP JSON，Protobuf 暂不支持）")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, cfg.MaxBodyBytes))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "OTLP 请求体超过大小限制")
			return
		}
		receivedAt := time.Now().UTC()
		remoteAddr := remoteAddress(r)
		var records []map[string]any
		switch signal {
		case "logs":
			request, err := otel.DecodeLogs(body)
			if err != nil {
				writeError(w, http.StatusUnprocessableEntity, "VAL_422", "OTLP 日志报文解析失败")
				return
			}
			records = otel.LogEvents(request, receivedAt, remoteAddr)
		case "metrics":
			request, err := otel.DecodeMetrics(body)
			if err != nil {
				writeError(w, http.StatusUnprocessableEntity, "VAL_422", "OTLP 指标报文解析失败")
				return
			}
			records = otel.MetricEvents(request, receivedAt, remoteAddr)
		default:
			writeError(w, http.StatusNotFound, "RES_404", "不支持的 OTLP 信号")
			return
		}
		for _, record := range records {
			if r.Context().Err() != nil {
				return
			}
			if source, ok := record["source"].(string); !ok || strings.TrimSpace(source) == "" {
				if remoteAddr != "" {
					record["source"] = remoteAddr
				} else {
					record["source"] = cfg.SourceID
				}
			}
			if _, exists := record["time"]; !exists {
				record["time"] = receivedAt.Format(time.RFC3339Nano)
			}
			encoded, err := json.Marshal(record)
			if err != nil {
				p.logger.Printf("otel_http: encode %s record failed: %v", signal, err)
				continue
			}
			raw := ingest.RawEvent{
				EventID:    ingest.StableEventID(cfg.SourceID, encoded),
				SourceID:   cfg.SourceID,
				SourceType: cfg.SourceType,
				Protocol:   "otlp-http",
				ReceivedAt: receivedAt,
				Payload:    encoded,
				Metadata:   map[string]string{"format": "otlp_json", "signal": signal},
			}
			if _, err := handler.Handle(r.Context(), raw); err != nil {
				writeError(w, http.StatusServiceUnavailable, "DEP_503", "事件进入接入管线失败")
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{})
	}
}

func otelHTTPAuthorized(r *http.Request, token string) bool {
	provided := ""
	if authorization := strings.TrimSpace(r.Header.Get("Authorization")); authorization != "" {
		if len(authorization) > 7 && strings.EqualFold(authorization[:7], "bearer ") {
			provided = strings.TrimSpace(authorization[7:])
		}
	}
	if provided == "" {
		provided = strings.TrimSpace(r.Header.Get("X-OTel-Token"))
	}
	return provided != "" && subtle.ConstantTimeCompare([]byte(provided), []byte(token)) == 1
}
