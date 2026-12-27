package plugin

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/fluent"
)

type fluentForwardPluginConfig struct {
	Addr           string
	SourceID       string
	SourceType     string
	MaxFrameBytes  int
	ReadTimeout    time.Duration
	MaxConnections int
	TLS            adapterTLSConfig
}

func parseFluentForwardPluginConfig(cfg map[string]any) (fluentForwardPluginConfig, error) {
	var config fluentForwardPluginConfig
	var err error
	if config.Addr, err = configString(cfg, "addr", ""); err != nil {
		return config, err
	}
	if config.Addr == "" {
		return config, errors.New("fluent_forward plugin: addr is required")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "fluent-forward"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("fluent_forward plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeFluent); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("fluent_forward plugin: sourceType must be 1-64 characters")
	}
	maxFrame, err := configInteger(cfg, "maxFrameBytes", 4<<20)
	if err != nil {
		return config, err
	}
	if maxFrame < 1024 || maxFrame > 16<<20 {
		return config, errors.New("fluent_forward plugin: maxFrameBytes must be between 1024 and 16777216")
	}
	config.MaxFrameBytes = maxFrame
	if config.ReadTimeout, err = configDuration(cfg, "readTimeout", 60*time.Second); err != nil {
		return config, err
	}
	if config.ReadTimeout <= 0 {
		return config, errors.New("fluent_forward plugin: readTimeout must be positive")
	}
	if config.MaxConnections, err = configInteger(cfg, "maxConnections", ingest.DefaultMaxConnections); err != nil {
		return config, err
	}
	if config.MaxConnections < 1 || config.MaxConnections > 100000 {
		return config, errors.New("fluent_forward plugin: maxConnections must be between 1 and 100000")
	}
	return config, nil
}

// FluentForwardPlugin 提供 Fluentd Forward v1 协议 TCP 接入（FR-ING-03）：
// 兼容 Fluentd forward 输出、Vector fluent source 与 Logstash fluent codec，支持 Message/Forward/
// PackedForward/CompressedPackedForward 与 chunk 确认，解析为 JSON 事件交给管线。
type FluentForwardPlugin struct {
	logger      *log.Logger
	lastDrop    atomic.Int64
	mu          sync.Mutex
	cfg         fluentForwardPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewFluentForwardPlugin(logger *log.Logger) *FluentForwardPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &FluentForwardPlugin{logger: logger, status: StatusRegistered}
}

func (p *FluentForwardPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseFluentForwardPluginConfig(cfg)
	if err != nil {
		return err
	}
	if parsed.TLS, err = parseAdapterTLSConfig(cfg, "fluent_forward"); err != nil {
		return err
	}
	p.mu.Lock()
	p.cfg = parsed
	p.initialized = true
	p.status = StatusRegistered
	p.mu.Unlock()
	return nil
}

func (p *FluentForwardPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseFluentForwardPluginConfig(cfg)
	if err != nil {
		return err
	}
	if err := ensureAdapterTLSUpdateAllowed(cfg, "fluent_forward"); err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("fluent_forward plugin: not initialized")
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

func (p *FluentForwardPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *FluentForwardPlugin) Stop(context.Context) error { return nil }

func (p *FluentForwardPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("fluent_forward plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("fluent_forward plugin: not initialized")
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
		listener, err := net.Listen("tcp", cfg.Addr)
		if err != nil {
			return err
		}
		tlsConfig, err := cfg.TLS.ServerConfig(p.logger)
		if err != nil {
			_ = listener.Close()
			return err
		}
		if tlsConfig != nil {
			listener = tls.NewListener(listener, tlsConfig)
		}
		listener = ingest.NewLimitedListener(listener, cfg.MaxConnections)
		runCtx, cancel := context.WithCancel(ctx)
		var connectionsMu sync.Mutex
		connections := map[net.Conn]struct{}{}
		var workers sync.WaitGroup
		acceptErr := make(chan error, 1)
		acceptDone := make(chan struct{})
		go func() {
			defer close(acceptDone)
			for {
				conn, err := listener.Accept()
				if err != nil {
					acceptErr <- err
					return
				}
				connectionsMu.Lock()
				connections[conn] = struct{}{}
				connectionsMu.Unlock()
				workers.Add(1)
				go func(client net.Conn) {
					defer workers.Done()
					defer func() {
						connectionsMu.Lock()
						delete(connections, client)
						connectionsMu.Unlock()
					}()
					p.handleConn(runCtx, client, cfg, handler)
				}(conn)
			}
		}()
		cleanup := func() {
			cancel()
			_ = listener.Close()
			<-acceptDone
			connectionsMu.Lock()
			for conn := range connections {
				_ = conn.Close()
			}
			connectionsMu.Unlock()
			workers.Wait()
		}
		select {
		case <-ctx.Done():
			cleanup()
			return nil
		case <-updateCh:
			cleanup()
		case acceptError := <-acceptErr:
			cleanup()
			if ctx.Err() != nil {
				return nil
			}
			return acceptError
		}
	}
}

func (p *FluentForwardPlugin) handleConn(
	ctx context.Context, conn net.Conn, cfg fluentForwardPluginConfig, handler ingest.Handler,
) {
	defer conn.Close()
	decoder := fluent.NewDecoder(conn, cfg.MaxFrameBytes)
	remoteAddr := fluentRemoteAddress(conn.RemoteAddr())
	for {
		_ = conn.SetReadDeadline(time.Now().Add(cfg.ReadTimeout))
		value, err := decoder.Decode()
		if err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				p.logDrop(remoteAddr, err)
			}
			return
		}
		receivedAt := time.Now().UTC()
		frame, err := fluent.DecodeFrame(value, receivedAt)
		if err != nil {
			p.logDrop(remoteAddr, err)
			return
		}
		for _, entry := range frame.Entries {
			if ctx.Err() != nil {
				return
			}
			payload := make(map[string]any, len(entry.Record)+5)
			for key, item := range entry.Record {
				payload[key] = item
			}
			if existing, exists := payload["time"]; exists {
				payload["fluent.record_time"] = existing
			}
			payload["time"] = entry.Time.UTC().Format(time.RFC3339Nano)
			payload["fluent.tag"] = entry.Tag
			payload["fluent.mode"] = frame.Mode
			source := ""
			for _, key := range []string{"host", "hostname", "sysname", "source"} {
				if text, ok := payload[key].(string); ok && strings.TrimSpace(text) != "" {
					source = strings.TrimSpace(text)
					break
				}
			}
			if host, ok := payload["host"].(string); ok && strings.TrimSpace(host) != "" {
				if _, exists := payload["hostname"]; !exists {
					payload["hostname"] = strings.TrimSpace(host)
				}
			}
			if source == "" && remoteAddr != "" {
				source = remoteAddr
			}
			if source == "" {
				source = frame.Tag
			}
			if source == "" {
				source = cfg.SourceID
			}
			payload["source"] = source
			encoded, err := json.Marshal(payload)
			if err != nil {
				p.logger.Printf("fluent_forward: encode event failed: %v", err)
				continue
			}
			raw := ingest.RawEvent{
				EventID:    ingest.StableEventID(cfg.SourceID, encoded),
				SourceID:   cfg.SourceID,
				SourceType: cfg.SourceType,
				Protocol:   "fluent-forward",
				ReceivedAt: receivedAt,
				Payload:    encoded,
				Metadata: map[string]string{
					"format": "fluent_forward", "tag": frame.Tag, "mode": frame.Mode,
				},
			}
			if _, err := handler.Handle(ctx, raw); err != nil && ctx.Err() == nil {
				p.logger.Printf("fluent_forward: handle event failed: %v", err)
			}
		}
		if frame.Ack != "" {
			if _, err := conn.Write(fluent.EncodeAck(frame.Ack)); err != nil {
				if ctx.Err() == nil {
					p.logDrop(remoteAddr, fmt.Errorf("ack write failed: %w", err))
				}
				return
			}
		}
	}
}

func fluentRemoteAddress(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(addr.String()))
	if err != nil {
		return ""
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsUnspecified() {
		return ""
	}
	return ip.String()
}

func (p *FluentForwardPlugin) logDrop(remote string, err error) {
	now := time.Now().UnixNano()
	last := p.lastDrop.Load()
	if now-last < int64(5*time.Second) || !p.lastDrop.CompareAndSwap(last, now) {
		return
	}
	if remote == "" {
		remote = "unknown"
	}
	p.logger.Printf("fluent_forward plugin: drop invalid frame from %s: %v", remote, err)
}
