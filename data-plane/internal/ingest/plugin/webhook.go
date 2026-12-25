package plugin

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

type webhookPluginConfig struct {
	Addr         string
	Path         string
	SourceID     string
	SourceType   string
	Token        string
	MaxBodyBytes int64
	TLS          adapterTLSConfig
}

func parseWebhookPluginConfig(cfg map[string]any) (webhookPluginConfig, error) {
	var config webhookPluginConfig
	var err error
	if config.Addr, err = configString(cfg, "addr", ""); err != nil {
		return config, err
	}
	if config.Addr == "" {
		return config, errors.New("webhook plugin: addr is required")
	}
	if config.Path, err = configString(cfg, "path", "/api/v1/ingest/webhook"); err != nil {
		return config, err
	}
	if !strings.HasPrefix(config.Path, "/") || len(config.Path) > 256 {
		return config, errors.New("webhook plugin: path must start with / and be at most 256 characters")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "webhook-default"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("webhook plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeHTTPPush); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("webhook plugin: sourceType must be 1-64 characters")
	}
	if config.Token, err = configString(cfg, "token", ""); err != nil {
		return config, err
	}
	if len(config.Token) < 16 || len(config.Token) > 512 {
		return config, errors.New("webhook plugin: token is required (16-512 characters)")
	}
	maxBody, err := configInteger(cfg, "maxBodyBytes", 1<<20)
	if err != nil {
		return config, err
	}
	if maxBody < 1024 || maxBody > 8<<20 {
		return config, errors.New("webhook plugin: maxBodyBytes must be between 1024 and 8388608")
	}
	config.MaxBodyBytes = int64(maxBody)
	return config, nil
}

// WebhookPlugin 提供 HTTP Push/Webhook 兼容接入（FR-ING-03）：POST JSON 事件或 CEF/LEEF 文本行，
// 校验 Bearer Token 后转换为 ingest.RawEvent 并交由管线处理，支持配置热更新重启监听。
type WebhookPlugin struct {
	logger *log.Logger

	mu          sync.Mutex
	cfg         webhookPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewWebhookPlugin(logger *log.Logger) *WebhookPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &WebhookPlugin{logger: logger, status: StatusRegistered}
}

func (p *WebhookPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseWebhookPluginConfig(cfg)
	if err != nil {
		return err
	}
	if parsed.TLS, err = parseAdapterTLSConfig(cfg, "webhook"); err != nil {
		return err
	}
	p.mu.Lock()
	p.cfg = parsed
	p.initialized = true
	p.status = StatusRegistered
	p.mu.Unlock()
	return nil
}

func (p *WebhookPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseWebhookPluginConfig(cfg)
	if err != nil {
		return err
	}
	if err := ensureAdapterTLSUpdateAllowed(cfg, "webhook"); err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("webhook plugin: not initialized")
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

func (p *WebhookPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *WebhookPlugin) Stop(context.Context) error { return nil }

func (p *WebhookPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("webhook plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("webhook plugin: not initialized")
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
		mux.HandleFunc(cfg.Path, p.webhookHandler(cfg, handler))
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

func (p *WebhookPlugin) webhookHandler(cfg webhookPluginConfig, handler ingest.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		if !webhookAuthorized(r, cfg.Token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "AUTH_401", "Webhook 令牌缺失或无效")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, cfg.MaxBodyBytes))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Webhook 请求体超过大小限制")
			return
		}
		events, err := webhookRawEvents(cfg, body)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "VAL_422", err.Error())
			return
		}
		if len(events) == 0 {
			writeError(w, http.StatusUnprocessableEntity, "VAL_422", "Webhook 请求不包含可接入事件")
			return
		}
		if len(events) > 1000 {
			writeError(w, http.StatusUnprocessableEntity, "VAL_422", "Webhook 单次请求最多 1000 条事件")
			return
		}
		for _, raw := range events {
			if _, err := handler.Handle(r.Context(), raw); err != nil {
				writeError(w, http.StatusServiceUnavailable, "DEP_503", "事件进入接入管线失败")
				return
			}
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"accepted": len(events), "sourceId": cfg.SourceID, "sourceType": cfg.SourceType,
		})
	}
}

func webhookAuthorized(r *http.Request, token string) bool {
	provided := ""
	if authorization := strings.TrimSpace(r.Header.Get("Authorization")); authorization != "" {
		if len(authorization) > 7 && strings.EqualFold(authorization[:7], "bearer ") {
			provided = strings.TrimSpace(authorization[7:])
		}
	}
	if provided == "" {
		provided = strings.TrimSpace(r.Header.Get("X-Webhook-Token"))
	}
	return provided != "" && subtle.ConstantTimeCompare([]byte(provided), []byte(token)) == 1
}

func webhookRawEvents(cfg webhookPluginConfig, body []byte) ([]ingest.RawEvent, error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, errors.New("Webhook 请求正文不能为空")
	}
	now := time.Now().UTC()
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		return webhookJSONEvents(cfg, []byte(trimmed), now)
	}
	if strings.HasPrefix(strings.ToUpper(trimmed), "CEF:") || strings.HasPrefix(strings.ToUpper(trimmed), "LEEF:") {
		events := make([]ingest.RawEvent, 0)
		for _, line := range strings.Split(trimmed, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			payload := []byte(line)
			events = append(events, ingest.RawEvent{
				EventID:    ingest.StableEventID(cfg.SourceID, payload),
				SourceID:   cfg.SourceID,
				SourceType: cfg.SourceType,
				Protocol:   "webhook",
				ReceivedAt: now,
				Payload:    payload,
				Metadata:   map[string]string{"format": "cef_leef"},
			})
		}
		return events, nil
	}
	return nil, errors.New("Webhook 仅支持 JSON 事件或 CEF/LEEF 文本行")
}

func webhookJSONEvents(cfg webhookPluginConfig, body []byte, now time.Time) ([]ingest.RawEvent, error) {
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("Webhook JSON 解析失败")
	}
	var items []map[string]any
	switch typed := decoded.(type) {
	case map[string]any:
		if rawEvents, ok := typed["events"].([]any); ok {
			for _, item := range rawEvents {
				object, ok := item.(map[string]any)
				if !ok {
					return nil, errors.New("Webhook events 数组元素必须为 JSON 对象")
				}
				items = append(items, object)
			}
		} else {
			items = append(items, typed)
		}
	case []any:
		for _, item := range typed {
			object, ok := item.(map[string]any)
			if !ok {
				return nil, errors.New("Webhook JSON 数组元素必须为 JSON 对象")
			}
			items = append(items, object)
		}
	default:
		return nil, errors.New("Webhook JSON 正文必须为对象或数组")
	}
	events := make([]ingest.RawEvent, 0, len(items))
	for _, item := range items {
		payload, err := json.Marshal(item)
		if err != nil {
			return nil, errors.New("Webhook JSON 事件序列化失败")
		}
		eventID := firstString(item, "event_id", "eventId")
		sourceID := firstString(item, "source_id", "sourceId")
		if sourceID == "" {
			sourceID = cfg.SourceID
		}
		if eventID == "" {
			eventID = ingest.StableEventID(sourceID, payload)
		}
		receivedAt := now
		if rawTime := firstString(item, "received_at", "receivedAt"); rawTime != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, rawTime); err == nil {
				receivedAt = parsed.UTC()
			}
		}
		events = append(events, ingest.RawEvent{
			EventID:    eventID,
			SourceID:   sourceID,
			SourceType: cfg.SourceType,
			Protocol:   "webhook",
			ReceivedAt: receivedAt,
			TraceID:    firstString(item, "trace_id", "traceId"),
			Payload:    payload,
		})
	}
	return events, nil
}

func firstString(object map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := object[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func configInteger(cfg map[string]any, key string, fallback int) (int, error) {
	value, exists := cfg[key]
	if !exists || value == nil {
		return fallback, nil
	}
	switch typed := value.(type) {
	case int:
		return typed, nil
	case int64:
		return int(typed), nil
	case float64:
		return int(typed), nil
	case json.Number:
		parsed, err := typed.Int64()
		if err != nil {
			return 0, fmt.Errorf("plugin: config %s must be integer", key)
		}
		return int(parsed), nil
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return 0, fmt.Errorf("plugin: config %s must be integer", key)
		}
		return parsed, nil
	default:
		return 0, fmt.Errorf("plugin: config %s must be integer", key)
	}
}
