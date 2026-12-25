package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/prometheus"
)

const prometheusScrapeMaxBodyBytes = 4 << 20

type prometheusPullPluginConfig struct {
	URL        string
	Target     string
	Interval   time.Duration
	Timeout    time.Duration
	SourceID   string
	SourceType string
}

func parsePrometheusPullPluginConfig(cfg map[string]any) (prometheusPullPluginConfig, error) {
	var config prometheusPullPluginConfig
	var err error
	if config.URL, err = configString(cfg, "url", ""); err != nil {
		return config, err
	}
	if config.URL == "" {
		return config, errors.New("prometheus_pull plugin: url is required")
	}
	target, err := url.Parse(config.URL)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return config, errors.New("prometheus_pull plugin: url must be http(s) with host")
	}
	config.Target = target.Host
	if config.Interval, err = configDuration(cfg, "interval", 30*time.Second); err != nil {
		return config, err
	}
	if config.Interval <= 0 {
		return config, errors.New("prometheus_pull plugin: interval must be positive")
	}
	if config.Timeout, err = configDuration(cfg, "timeout", 10*time.Second); err != nil {
		return config, err
	}
	if config.Timeout <= 0 {
		return config, errors.New("prometheus_pull plugin: timeout must be positive")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "prometheus-pull"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("prometheus_pull plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypePrometheus); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("prometheus_pull plugin: sourceType must be 1-64 characters")
	}
	return config, nil
}

// PrometheusPullPlugin 周期性抓取 Prometheus 文本暴露端点并转换为样本事件（FR-ING-03）。
type PrometheusPullPlugin struct {
	logger      *log.Logger
	mu          sync.Mutex
	cfg         prometheusPullPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewPrometheusPullPlugin(logger *log.Logger) *PrometheusPullPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &PrometheusPullPlugin{logger: logger, status: StatusRegistered}
}

func (p *PrometheusPullPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parsePrometheusPullPluginConfig(cfg)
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

func (p *PrometheusPullPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parsePrometheusPullPluginConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("prometheus_pull plugin: not initialized")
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

func (p *PrometheusPullPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *PrometheusPullPlugin) Stop(context.Context) error { return nil }

func (p *PrometheusPullPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("prometheus_pull plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("prometheus_pull plugin: not initialized")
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
		client := &http.Client{
			Timeout: cfg.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return errors.New("prometheus_pull: redirect not allowed")
			},
		}
		runCtx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			p.run(runCtx, cfg, client, handler)
		}()
		select {
		case <-ctx.Done():
			cancel()
			<-done
			return nil
		case <-updateCh:
			cancel()
			<-done
		}
	}
}

func (p *PrometheusPullPlugin) run(
	ctx context.Context, cfg prometheusPullPluginConfig, client *http.Client, handler ingest.Handler,
) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			p.scrapeOnce(ctx, cfg, client, handler)
			timer.Reset(cfg.Interval)
		}
	}
}

func (p *PrometheusPullPlugin) scrapeOnce(
	ctx context.Context, cfg prometheusPullPluginConfig, client *http.Client, handler ingest.Handler,
) {
	scrapeTime := time.Now().UTC()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.URL, nil)
	if err != nil {
		p.logger.Printf("prometheus_pull: build request failed: %v", err)
		return
	}
	request.Header.Set("Accept", "text/plain;version=0.0.4")
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() == nil {
			p.logger.Printf("prometheus_pull: request failed: %v", err)
		}
		return
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		p.logger.Printf("prometheus_pull: unexpected status %d", response.StatusCode)
		return
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, prometheusScrapeMaxBodyBytes+1))
	if err != nil {
		p.logger.Printf("prometheus_pull: read body failed: %v", err)
		return
	}
	if len(body) > prometheusScrapeMaxBodyBytes {
		p.logger.Printf("prometheus_pull: response exceeds %d bytes", prometheusScrapeMaxBodyBytes)
		return
	}
	samples, err := prometheus.ParseText(body)
	if err != nil {
		p.logger.Printf("prometheus_pull: parse failed: %v", err)
		return
	}
	for _, sample := range samples {
		if ctx.Err() != nil {
			return
		}
		sampleTime := scrapeTime
		if sample.HasTimestamp {
			sampleTime = sample.Timestamp
		}
		record := map[string]any{
			"time":                   sampleTime.UTC().Format(time.RFC3339Nano),
			"source":                 cfg.Target,
			"prometheus.metric":      sample.Metric,
			"prometheus.labels":      sample.Labels,
			"prometheus.scrape_time": scrapeTime.Format(time.RFC3339Nano),
			"prometheus.target":      cfg.Target,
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
			Protocol:   "prometheus-scrape",
			ReceivedAt: scrapeTime,
			Payload:    encoded,
			Metadata:   map[string]string{"format": "prometheus_text", "target": cfg.Target},
		}
		if _, err := handler.Handle(ctx, raw); err != nil && ctx.Err() == nil {
			p.logger.Printf("prometheus_pull: handle event failed: %v", err)
		}
	}
}
