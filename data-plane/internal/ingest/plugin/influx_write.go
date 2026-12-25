package plugin

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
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
	"github.com/tcgp/data-plane/internal/ingest/influx"
)

type influxWritePluginConfig struct {
	Addr         string
	Path         string
	Token        string
	SourceID     string
	SourceType   string
	MaxBodyBytes int64
	TLS          adapterTLSConfig
}

func parseInfluxWritePluginConfig(cfg map[string]any) (influxWritePluginConfig, error) {
	var config influxWritePluginConfig
	var err error
	if config.Addr, err = configString(cfg, "addr", ""); err != nil {
		return config, err
	}
	if config.Addr == "" {
		return config, errors.New("influx_write plugin: addr is required")
	}
	if config.Path, err = configString(cfg, "path", "/api/v1/ingest/influx"); err != nil {
		return config, err
	}
	if !strings.HasPrefix(config.Path, "/") || len(config.Path) > 256 {
		return config, errors.New("influx_write plugin: path must start with / and be at most 256 characters")
	}
	if config.Token, err = configString(cfg, "token", ""); err != nil {
		return config, err
	}
	if len(config.Token) < 16 || len(config.Token) > 512 {
		return config, errors.New("influx_write plugin: token is required (16-512 characters)")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "influx-write"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("influx_write plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeInflux); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("influx_write plugin: sourceType must be 1-64 characters")
	}
	maxBody, err := configInteger(cfg, "maxBodyBytes", 4<<20)
	if err != nil {
		return config, err
	}
	if maxBody < 1024 || maxBody > 16<<20 {
		return config, errors.New("influx_write plugin: maxBodyBytes must be between 1024 and 16777216")
	}
	config.MaxBodyBytes = int64(maxBody)
	return config, nil
}

// InfluxWritePlugin 提供 InfluxDB 行协议 HTTP 接收端点（FR-ING-03）：
// 兼容 Telegraf/Vector/自定义 SDK 的行协议写入，校验令牌后按行转换为事件交给管线。
type InfluxWritePlugin struct {
	logger *log.Logger

	mu          sync.Mutex
	cfg         influxWritePluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewInfluxWritePlugin(logger *log.Logger) *InfluxWritePlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &InfluxWritePlugin{logger: logger, status: StatusRegistered}
}

func (p *InfluxWritePlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseInfluxWritePluginConfig(cfg)
	if err != nil {
		return err
	}
	if parsed.TLS, err = parseAdapterTLSConfig(cfg, "influx_write"); err != nil {
		return err
	}
	p.mu.Lock()
	p.cfg = parsed
	p.initialized = true
	p.status = StatusRegistered
	p.mu.Unlock()
	return nil
}

func (p *InfluxWritePlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseInfluxWritePluginConfig(cfg)
	if err != nil {
		return err
	}
	if err := ensureAdapterTLSUpdateAllowed(cfg, "influx_write"); err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("influx_write plugin: not initialized")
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

func (p *InfluxWritePlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *InfluxWritePlugin) Stop(context.Context) error { return nil }

func (p *InfluxWritePlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("influx_write plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("influx_write plugin: not initialized")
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
		handlerFunc := p.writeHandler(cfg, handler)
		registered := map[string]bool{}
		for _, path := range []string{cfg.Path, "/write", "/api/v2/write"} {
			if registered[path] {
				continue
			}
			registered[path] = true
			mux.HandleFunc(path, handlerFunc)
		}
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
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      15 * time.Second,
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

func (p *InfluxWritePlugin) writeHandler(
	cfg influxWritePluginConfig, handler ingest.Handler,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		if !influxWriteAuthorized(r, cfg.Token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "AUTH_401", "Influx 写入令牌缺失或无效")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, cfg.MaxBodyBytes))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Influx 写入请求体超过大小限制")
			return
		}
		query := r.URL.Query()
		precision, _, err := influx.NormalizePrecision(query.Get("precision"))
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "VAL_422", "不支持的 precision 参数")
			return
		}
		receivedAt := time.Now().UTC()
		points, err := influx.Parse(body, receivedAt, precision)
		if err != nil {
			p.logger.Printf("influx_write: parse failed: %v", err)
			writeError(w, http.StatusUnprocessableEntity, "VAL_422", "Influx 行协议报文解析失败")
			return
		}
		remoteAddr := remoteAddress(r)
		for _, point := range points {
			if r.Context().Err() != nil {
				return
			}
			record := map[string]any{
				"time":               point.Time.UTC().Format(time.RFC3339Nano),
				"influx.measurement": point.Measurement,
				"influx.fields":      point.Fields,
			}
			if len(point.Tags) > 0 {
				record["influx.tags"] = point.Tags
			}
			if bucket := strings.TrimSpace(query.Get("bucket")); bucket != "" {
				record["influx.bucket"] = bucket
			}
			if org := strings.TrimSpace(query.Get("org")); org != "" {
				record["influx.org"] = org
			}
			if database := strings.TrimSpace(query.Get("db")); database != "" {
				record["influx.database"] = database
			}
			source := applyInfluxIdentity(record, point.Tags)
			if source == "" {
				if tagSource := influxTagValue(point.Tags, "source"); tagSource != "" {
					source = tagSource
				}
			}
			if source == "" && remoteAddr != "" {
				source = remoteAddr
			}
			if source == "" {
				source = cfg.SourceID
			}
			record["source"] = source
			encoded, err := json.Marshal(record)
			if err != nil {
				p.logger.Printf("influx_write: encode point failed: %v", err)
				continue
			}
			raw := ingest.RawEvent{
				EventID:    ingest.StableEventID(cfg.SourceID, encoded),
				SourceID:   cfg.SourceID,
				SourceType: cfg.SourceType,
				Protocol:   "influx-http",
				ReceivedAt: receivedAt,
				Payload:    encoded,
				Metadata:   map[string]string{"format": "influx_line", "precision": precision},
			}
			if _, err := handler.Handle(r.Context(), raw); err != nil {
				writeError(w, http.StatusServiceUnavailable, "DEP_503", "事件进入接入管线失败")
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func influxWriteAuthorized(r *http.Request, token string) bool {
	provided := ""
	if authorization := strings.TrimSpace(r.Header.Get("Authorization")); authorization != "" {
		lower := strings.ToLower(authorization)
		for _, prefix := range []string{"bearer ", "token "} {
			if strings.HasPrefix(lower, prefix) {
				provided = strings.TrimSpace(authorization[len(prefix):])
				break
			}
		}
	}
	if provided == "" {
		provided = strings.TrimSpace(r.Header.Get("X-Influx-Token"))
	}
	return provided != "" && subtle.ConstantTimeCompare([]byte(provided), []byte(token)) == 1
}

func influxTagValue(tags map[string]string, keys ...string) string {
	for _, key := range keys {
		for actual, value := range tags {
			if strings.EqualFold(actual, key) && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}

func applyInfluxIdentity(record map[string]any, tags map[string]string) string {
	if len(tags) == 0 {
		return ""
	}
	source := ""
	if hostname := influxTagValue(tags, "hostname", "host_name", "host", "device.hostname"); hostname != "" {
		record["hostname"] = hostname
		source = hostname
	}
	if sysname := influxTagValue(tags, "sysname"); sysname != "" {
		record["sysname"] = sysname
		if source == "" {
			source = sysname
		}
	}
	if ipValue := influxTagValue(tags, "ip", "host_ip", "ip_address", "host.ip"); ipValue != "" {
		if ip := net.ParseIP(ipValue); ip != nil {
			record["ip"] = ip.String()
		}
	}
	if mac := influxTagValue(tags, "mac", "mac_address", "host.mac"); mac != "" {
		record["mac"] = mac
	}
	if account := influxTagValue(tags, "account", "user", "username"); account != "" {
		record["account"] = account
	}
	return source
}
