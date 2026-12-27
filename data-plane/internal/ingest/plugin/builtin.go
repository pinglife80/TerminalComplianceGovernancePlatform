package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/httppull"
	"github.com/tcgp/data-plane/internal/ingest/syslog"
)

// RegisterBuiltins 注册内置协议处理器插件：syslog、http_pull、webhook（HTTP Push）、dhcp、dns、radius、snmp、flow（NetFlow/IPFIX/sFlow）、tacacs（原生 TCP）、prometheus_pull 与 prometheus_write。
func RegisterBuiltins(m *Manager, stats *ingest.Stats, alerts ingest.Alerter, logger *log.Logger) error {
	if err := m.Register("syslog", func() Plugin {
		return NewSyslogPlugin(stats, alerts, logger)
	}); err != nil {
		return err
	}
	if err := m.Register("http_pull", func() Plugin {
		return NewHTTPPullPlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("webhook", func() Plugin {
		return NewWebhookPlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("dhcp", func() Plugin {
		return NewDHCPPlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("dns", func() Plugin {
		return NewDNSPlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("radius", func() Plugin {
		return NewRadiusPlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("snmp", func() Plugin {
		return NewSNMPTrapPlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("flow", func() Plugin {
		return NewFlowPlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("tacacs", func() Plugin {
		return NewTACACSPlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("prometheus_pull", func() Plugin {
		return NewPrometheusPullPlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("prometheus_write", func() Plugin {
		return NewPrometheusWritePlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("otel_http", func() Plugin {
		return NewOTelHTTPPlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("influx_write", func() Plugin {
		return NewInfluxWritePlugin(logger)
	}); err != nil {
		return err
	}
	if err := m.Register("fluent_forward", func() Plugin {
		return NewFluentForwardPlugin(logger)
	}); err != nil {
		return err
	}
	return m.Register("beats", func() Plugin {
		return NewBeatsPlugin(logger)
	})
}

type syslogPluginConfig struct {
	UDPAddr        string
	TCPAddr        string
	TLSAddr        string
	SourceID       string
	TLSCertFile    string
	TLSKeyFile     string
	TLSClientCA    string
	MaxConnections int
}

func parseSyslogPluginConfig(cfg map[string]any) (syslogPluginConfig, error) {
	var config syslogPluginConfig
	var err error
	if config.UDPAddr, err = configString(cfg, "udpAddr", ""); err != nil {
		return config, err
	}
	if config.TCPAddr, err = configString(cfg, "tcpAddr", ""); err != nil {
		return config, err
	}
	if config.TLSAddr, err = configString(cfg, "tlsAddr", ""); err != nil {
		return config, err
	}
	if config.SourceID, err = configString(cfg, "sourceId", "syslog-default"); err != nil {
		return config, err
	}
	if config.TLSCertFile, err = configString(cfg, "tlsCertFile", ""); err != nil {
		return config, err
	}
	if config.TLSKeyFile, err = configString(cfg, "tlsKeyFile", ""); err != nil {
		return config, err
	}
	if config.TLSClientCA, err = configString(cfg, "tlsClientCAFile", ""); err != nil {
		return config, err
	}
	if config.MaxConnections, err = configInteger(cfg, "maxConnections", ingest.DefaultMaxConnections); err != nil {
		return config, err
	}
	if config.MaxConnections < 1 || config.MaxConnections > 100000 {
		return config, errors.New("syslog plugin: maxConnections must be between 1 and 100000")
	}
	if config.UDPAddr == "" && config.TCPAddr == "" && config.TLSAddr == "" {
		return config, errors.New("syslog plugin: at least one of udpAddr/tcpAddr/tlsAddr is required")
	}
	if config.TLSAddr == "" && (config.TLSCertFile != "" || config.TLSKeyFile != "" || config.TLSClientCA != "") {
		return config, errors.New("syslog plugin: tlsAddr is required when TLS files are configured")
	}
	if config.TLSAddr != "" {
		if _, err := syslog.NewTLSConfig(config.TLSCertFile, config.TLSKeyFile, config.TLSClientCA); err != nil {
			return config, err
		}
	}
	return config, nil
}

// SyslogPlugin 将内置 Syslog UDP/TCP/TLS 监听器封装为可热更新配置的插件。
type SyslogPlugin struct {
	stats  *ingest.Stats
	alerts ingest.Alerter
	logger *log.Logger

	mu          sync.Mutex
	cfg         syslogPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewSyslogPlugin(stats *ingest.Stats, alerts ingest.Alerter, logger *log.Logger) *SyslogPlugin {
	if logger == nil {
		logger = log.Default()
	}
	if alerts == nil {
		alerts = ingest.NopAlerter{}
	}
	return &SyslogPlugin{stats: stats, alerts: alerts, logger: logger, status: StatusRegistered}
}

func (p *SyslogPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseSyslogPluginConfig(cfg)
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

func (p *SyslogPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseSyslogPluginConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("syslog plugin: not initialized")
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

func (p *SyslogPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *SyslogPlugin) Stop(context.Context) error {
	return nil
}

func (p *SyslogPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("syslog plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("syslog plugin: not initialized")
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
		runCtx, cancel := context.WithCancel(ctx)
		errCh := make(chan error, 3)
		var wg sync.WaitGroup
		startServer := func(serve func(context.Context) error) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := serve(runCtx); err != nil && runCtx.Err() == nil {
					select {
					case errCh <- err:
					default:
					}
				}
			}()
		}
		if cfg.UDPAddr != "" {
			server := &syslog.UDPServer{
				Addr: cfg.UDPAddr, SourceID: cfg.SourceID, Handler: handler,
				Logger: p.logger, Stats: p.stats, Alerts: p.alerts,
			}
			startServer(server.ListenAndServe)
		}
		if cfg.TCPAddr != "" {
			server := &syslog.TCPServer{
				Addr: cfg.TCPAddr, SourceID: cfg.SourceID, Handler: handler, Logger: p.logger,
				MaxConnections: cfg.MaxConnections,
			}
			startServer(server.ListenAndServe)
		}
		if cfg.TLSAddr != "" {
			tlsConfig, err := syslog.NewTLSConfig(cfg.TLSCertFile, cfg.TLSKeyFile, cfg.TLSClientCA)
			if err != nil {
				cancel()
				wg.Wait()
				return err
			}
			server := &syslog.TLSServer{
				Addr: cfg.TLSAddr, SourceID: cfg.SourceID, Handler: handler,
				TLSConfig: tlsConfig, Logger: p.logger, MaxConnections: cfg.MaxConnections,
			}
			startServer(server.ListenAndServe)
		}
		stopServers := func() {
			cancel()
			wg.Wait()
		}
		select {
		case <-ctx.Done():
			stopServers()
			return nil
		case <-updateCh:
			stopServers()
			continue
		case err := <-errCh:
			stopServers()
			return err
		}
	}
}

type pullPluginConfig struct {
	ID             string
	URL            string
	Interval       time.Duration
	Timeout        time.Duration
	RequireTLS     bool
	CAFile         string
	ClientCertFile string
	ClientKeyFile  string
	Headers        map[string]string
}

func parsePullPluginConfig(cfg map[string]any) (pullPluginConfig, error) {
	var config pullPluginConfig
	var err error
	if config.ID, err = configString(cfg, "id", "http-pull-default"); err != nil {
		return config, err
	}
	if config.URL, err = configString(cfg, "url", ""); err != nil {
		return config, err
	}
	if strings.TrimSpace(config.URL) == "" {
		return config, errors.New("http_pull plugin: url is required")
	}
	if config.Interval, err = configDuration(cfg, "interval", 30*time.Second); err != nil {
		return config, err
	}
	if config.Timeout, err = configDuration(cfg, "timeout", 10*time.Second); err != nil {
		return config, err
	}
	if config.RequireTLS, err = configBool(cfg, "requireTls", false); err != nil {
		return config, err
	}
	if config.CAFile, err = configString(cfg, "caFile", ""); err != nil {
		return config, err
	}
	if config.ClientCertFile, err = configString(cfg, "clientCertFile", ""); err != nil {
		return config, err
	}
	if config.ClientKeyFile, err = configString(cfg, "clientKeyFile", ""); err != nil {
		return config, err
	}
	if config.Headers, err = configStringMap(cfg, "headers"); err != nil {
		return config, err
	}
	if _, err := httppull.NewClientWithTLS(config.Timeout, httppull.TLSOptions{
		CAFile: config.CAFile, ClientCertFile: config.ClientCertFile, ClientKeyFile: config.ClientKeyFile,
	}); err != nil {
		return config, err
	}
	if (config.CAFile != "" || config.ClientCertFile != "" || config.ClientKeyFile != "") &&
		!strings.HasPrefix(strings.ToLower(config.URL), "https://") {
		return config, errors.New("http_pull plugin: url must use https when TLS files are configured")
	}
	target, err := url.Parse(config.URL)
	if err != nil || target.Host == "" || (target.Scheme != "http" && target.Scheme != "https") {
		return config, errors.New("http_pull plugin: invalid url")
	}
	return config, nil
}

// HTTPPullPlugin 将内置 HTTP Pull 采集器封装为可热更新配置的插件。
type HTTPPullPlugin struct {
	logger *log.Logger

	mu          sync.Mutex
	cfg         pullPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewHTTPPullPlugin(logger *log.Logger) *HTTPPullPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &HTTPPullPlugin{logger: logger, status: StatusRegistered}
}

func (p *HTTPPullPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parsePullPluginConfig(cfg)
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

func (p *HTTPPullPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parsePullPluginConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("http_pull plugin: not initialized")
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

func (p *HTTPPullPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *HTTPPullPlugin) Stop(context.Context) error {
	return nil
}

func (p *HTTPPullPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("http_pull plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("http_pull plugin: not initialized")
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
		client, err := httppull.NewClientWithTLS(cfg.Timeout, httppull.TLSOptions{
			CAFile: cfg.CAFile, ClientCertFile: cfg.ClientCertFile, ClientKeyFile: cfg.ClientKeyFile,
		})
		if err != nil {
			return err
		}
		source := &httppull.Source{
			ID: cfg.ID, URL: cfg.URL, Interval: cfg.Interval, Client: client,
			Headers: cfg.Headers, RequireTLS: cfg.RequireTLS, Handler: handler,
			OnError: func(err error) { p.logger.Printf("http pull failed: %v", err) },
		}
		runCtx, cancel := context.WithCancel(ctx)
		errCh := make(chan error, 1)
		go func() {
			if err := source.Run(runCtx); err != nil && runCtx.Err() == nil {
				errCh <- err
			}
		}()
		select {
		case <-ctx.Done():
			cancel()
			return nil
		case <-updateCh:
			cancel()
			continue
		case err := <-errCh:
			cancel()
			return err
		}
	}
}

func configString(cfg map[string]any, key, fallback string) (string, error) {
	value, exists := cfg[key]
	if !exists || value == nil {
		return fallback, nil
	}
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("plugin: config %s must be string", key)
	}
	return strings.TrimSpace(text), nil
}

func configBool(cfg map[string]any, key string, fallback bool) (bool, error) {
	value, exists := cfg[key]
	if !exists || value == nil {
		return fallback, nil
	}
	switch typed := value.(type) {
	case bool:
		return typed, nil
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(typed))
		if err != nil {
			return false, fmt.Errorf("plugin: config %s must be bool", key)
		}
		return parsed, nil
	default:
		return false, fmt.Errorf("plugin: config %s must be bool", key)
	}
}

func configDuration(cfg map[string]any, key string, fallback time.Duration) (time.Duration, error) {
	value, exists := cfg[key]
	if !exists || value == nil {
		return fallback, nil
	}
	switch typed := value.(type) {
	case string:
		parsed, err := time.ParseDuration(strings.TrimSpace(typed))
		if err != nil || parsed <= 0 {
			return 0, fmt.Errorf("plugin: config %s must be positive duration", key)
		}
		return parsed, nil
	case time.Duration:
		if typed <= 0 {
			return 0, fmt.Errorf("plugin: config %s must be positive duration", key)
		}
		return typed, nil
	case json.Number:
		seconds, err := typed.Float64()
		if err != nil || seconds <= 0 {
			return 0, fmt.Errorf("plugin: config %s must be positive duration", key)
		}
		return time.Duration(seconds * float64(time.Second)), nil
	case float64:
		if typed <= 0 {
			return 0, fmt.Errorf("plugin: config %s must be positive duration", key)
		}
		return time.Duration(typed * float64(time.Second)), nil
	default:
		return 0, fmt.Errorf("plugin: config %s must be duration", key)
	}
}

func configStringMap(cfg map[string]any, key string) (map[string]string, error) {
	value, exists := cfg[key]
	if !exists || value == nil {
		return nil, nil
	}
	raw, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("plugin: config %s must be object", key)
	}
	result := make(map[string]string, len(raw))
	for name, item := range raw {
		text, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("plugin: config %s.%s must be string", key, name)
		}
		result[name] = text
	}
	return result, nil
}
