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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/beats"
)

type beatsPluginConfig struct {
	Addr             string
	SourceID         string
	SourceType       string
	MaxFrameBytes    int
	ReadTimeout      time.Duration
	AckFlushInterval time.Duration
	MaxUnackedFrames int
	MaxConnections   int
	TLS              adapterTLSConfig
}

func parseBeatsPluginConfig(cfg map[string]any) (beatsPluginConfig, error) {
	var config beatsPluginConfig
	var err error
	if config.Addr, err = configString(cfg, "addr", ""); err != nil {
		return config, err
	}
	if config.Addr == "" {
		return config, errors.New("beats plugin: addr is required")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "beats"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("beats plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeBeats); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("beats plugin: sourceType must be 1-64 characters")
	}
	maxFrame, err := configInteger(cfg, "maxFrameBytes", 4<<20)
	if err != nil {
		return config, err
	}
	if maxFrame < 1024 || maxFrame > 16<<20 {
		return config, errors.New("beats plugin: maxFrameBytes must be between 1024 and 16777216")
	}
	config.MaxFrameBytes = maxFrame
	if config.ReadTimeout, err = configDuration(cfg, "readTimeout", 60*time.Second); err != nil {
		return config, err
	}
	if config.ReadTimeout <= 0 {
		return config, errors.New("beats plugin: readTimeout must be positive")
	}
	if config.AckFlushInterval, err = configDuration(cfg, "ackFlushInterval", 100*time.Millisecond); err != nil {
		return config, err
	}
	if config.AckFlushInterval <= 0 {
		return config, errors.New("beats plugin: ackFlushInterval must be positive")
	}
	maxUnacked, err := configInteger(cfg, "maxUnackedFrames", 1024)
	if err != nil {
		return config, err
	}
	if maxUnacked < 1 || maxUnacked > 65536 {
		return config, errors.New("beats plugin: maxUnackedFrames must be between 1 and 65536")
	}
	config.MaxUnackedFrames = maxUnacked
	if config.MaxConnections, err = configInteger(cfg, "maxConnections", ingest.DefaultMaxConnections); err != nil {
		return config, err
	}
	if config.MaxConnections < 1 || config.MaxConnections > 100000 {
		return config, errors.New("beats plugin: maxConnections must be between 1 and 100000")
	}
	return config, nil
}

// BeatsPlugin 提供 Beats/Lumberjack v2 协议 TCP 接入（FR-ING-05/03）：
// 兼容 Filebeat 与 Logstash beats 输入，解析 D/J/C 数据帧、回写 ACK 并转换为事件交给管线。
type BeatsPlugin struct {
	logger      *log.Logger
	lastDrop    atomic.Int64
	mu          sync.Mutex
	cfg         beatsPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewBeatsPlugin(logger *log.Logger) *BeatsPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &BeatsPlugin{logger: logger, status: StatusRegistered}
}

func (p *BeatsPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseBeatsPluginConfig(cfg)
	if err != nil {
		return err
	}
	if parsed.TLS, err = parseAdapterTLSConfig(cfg, "beats"); err != nil {
		return err
	}
	p.mu.Lock()
	p.cfg = parsed
	p.initialized = true
	p.status = StatusRegistered
	p.mu.Unlock()
	return nil
}

func (p *BeatsPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseBeatsPluginConfig(cfg)
	if err != nil {
		return err
	}
	if err := ensureAdapterTLSUpdateAllowed(cfg, "beats"); err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("beats plugin: not initialized")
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

func (p *BeatsPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *BeatsPlugin) Stop(context.Context) error { return nil }

func (p *BeatsPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("beats plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("beats plugin: not initialized")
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

func (p *BeatsPlugin) handleConn(
	ctx context.Context, conn net.Conn, cfg beatsPluginConfig, handler ingest.Handler,
) {
	defer conn.Close()
	decoder := beats.NewDecoder(conn, cfg.MaxFrameBytes)
	remoteAddr := fluentRemoteAddress(conn.RemoteAddr())
	var (
		windowSize     uint32
		pendingCount   int
		pendingLastSeq uint32
	)
	flushAck := func() error {
		if pendingCount == 0 {
			return nil
		}
		if _, err := conn.Write(beats.EncodeAck(pendingLastSeq)); err != nil {
			return fmt.Errorf("ack write failed: %w", err)
		}
		pendingCount = 0
		pendingLastSeq = 0
		return nil
	}
	for {
		readTimeout := cfg.ReadTimeout
		if pendingCount > 0 && cfg.AckFlushInterval < readTimeout {
			readTimeout = cfg.AckFlushInterval
		}
		_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
		frame, err := decoder.Next()
		if err != nil {
			if isTimeoutError(err) && pendingCount > 0 {
				if flushErr := flushAck(); flushErr != nil {
					if ctx.Err() == nil {
						p.logDrop(remoteAddr, flushErr)
					}
					return
				}
				continue
			}
			if !errors.Is(err, io.EOF) && ctx.Err() == nil && !isTimeoutError(err) {
				p.logDrop(remoteAddr, err)
			}
			return
		}
		if frame.Type == beats.FrameWindow {
			windowSize = frame.WindowSize
			continue
		}
		receivedAt := time.Now().UTC()
		payload := make(map[string]any, len(frame.Record)+6)
		for key, value := range frame.Record {
			payload[key] = value
		}
		eventTime := beatsEventTime(frame.Record, receivedAt)
		payload["time"] = eventTime.Format(time.RFC3339Nano)
		payload["beats.frame"] = string(frame.Type)
		hostname := beatsLookupString(frame.Record, "host.name", "hostname", "host.hostname")
		if hostname != "" {
			payload["hostname"] = hostname
		}
		sysname := beatsLookupString(frame.Record, "device.sysname", "sysname")
		if sysname != "" {
			payload["sysname"] = sysname
		}
		if ipValue := beatsLookupString(frame.Record, "host.ip", "source.ip", "client.ip", "ip"); ipValue != "" {
			if ip := net.ParseIP(ipValue); ip != nil {
				payload["ip"] = ip.String()
			}
		}
		if mac := beatsLookupString(frame.Record, "host.mac", "mac"); mac != "" {
			payload["mac"] = mac
		}
		if account := beatsLookupString(frame.Record, "user.name", "user", "account"); account != "" {
			payload["account"] = account
		}
		source := hostname
		if source == "" {
			source = sysname
		}
		if source == "" {
			source = beatsLookupString(frame.Record, "source", "agent.name", "observer.name")
		}
		if source == "" && remoteAddr != "" {
			source = remoteAddr
		}
		if source == "" {
			source = cfg.SourceID
		}
		payload["source"] = source
		encoded, err := json.Marshal(payload)
		if err != nil {
			p.logger.Printf("beats: encode event failed: %v", err)
		} else if ctx.Err() == nil {
			raw := ingest.RawEvent{
				EventID:    ingest.StableEventID(cfg.SourceID, encoded),
				SourceID:   cfg.SourceID,
				SourceType: cfg.SourceType,
				Protocol:   "beats-tcp",
				ReceivedAt: receivedAt,
				Payload:    encoded,
				Metadata: map[string]string{
					"format":   "beats_v2",
					"frame":    string(frame.Type),
					"sequence": strconv.FormatUint(uint64(frame.Sequence), 10),
				},
			}
			if _, err := handler.Handle(ctx, raw); err != nil && ctx.Err() == nil {
				p.logger.Printf("beats: handle event failed: %v", err)
			}
		}
		pendingLastSeq = frame.Sequence
		pendingCount++
		// 未收到 W 窗口帧时保持逐帧 ACK；收到窗口后按窗口批量 ACK，
		// 达到窗口大小或未确认积压上限时立即刷新确认。
		if windowSize == 0 || pendingCount >= int(windowSize) || pendingCount >= cfg.MaxUnackedFrames {
			if err := flushAck(); err != nil {
				if ctx.Err() == nil {
					p.logDrop(remoteAddr, err)
				}
				return
			}
		}
	}
}

func isTimeoutError(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func beatsEventTime(record map[string]any, fallback time.Time) time.Time {
	for _, key := range []string{"@timestamp", "time"} {
		value := beatsLookup(record, key)
		text, ok := value.(string)
		if !ok {
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if parsed, err := time.Parse(time.RFC3339Nano, text); err == nil {
			return parsed.UTC()
		}
		if parsed, err := time.Parse(time.RFC3339, text); err == nil {
			return parsed.UTC()
		}
	}
	return fallback.UTC()
}

func beatsLookup(record map[string]any, key string) any {
	if value, exists := record[key]; exists {
		return value
	}
	if !strings.Contains(key, ".") {
		return nil
	}
	var current any = record
	for _, part := range strings.Split(key, ".") {
		mapping, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		value, exists := mapping[part]
		if !exists {
			return nil
		}
		current = value
	}
	return current
}

func beatsLookupString(record map[string]any, keys ...string) string {
	for _, key := range keys {
		value := beatsLookup(record, key)
		switch typed := value.(type) {
		case string:
			if trimmed := strings.TrimSpace(typed); trimmed != "" {
				return trimmed
			}
		case []any:
			for _, item := range typed {
				if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
					return strings.TrimSpace(text)
				}
			}
		}
	}
	return ""
}

func (p *BeatsPlugin) logDrop(remote string, err error) {
	now := time.Now().UnixNano()
	last := p.lastDrop.Load()
	if now-last < int64(5*time.Second) || !p.lastDrop.CompareAndSwap(last, now) {
		return
	}
	if remote == "" {
		remote = "unknown"
	}
	p.logger.Printf("beats plugin: drop invalid frame from %s: %v", remote, err)
}
