package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/radius"
)

type radiusPluginConfig struct {
	UDPAddr    string
	Secret     string
	SourceID   string
	SourceType string
}

func parseRadiusPluginConfig(cfg map[string]any) (radiusPluginConfig, error) {
	var config radiusPluginConfig
	var err error
	if config.UDPAddr, err = configString(cfg, "udpAddr", ""); err != nil {
		return config, err
	}
	if config.UDPAddr == "" {
		return config, errors.New("radius plugin: udpAddr is required")
	}
	if config.Secret, err = configString(cfg, "secret", ""); err != nil {
		return config, err
	}
	if len(config.Secret) < 16 || len(config.Secret) > 128 {
		return config, errors.New("radius plugin: secret is required (16-128 characters)")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "radius-default"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("radius plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeRADIUS); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("radius plugin: sourceType must be 1-64 characters")
	}
	return config, nil
}

// RadiusPlugin 提供 RADIUS 计费请求原生 UDP 接入（FR-ING-01）：校验请求认证字后解析为 JSON 事件，
// 仅接受 Accounting-Request（code=4），支持监听地址与共享密钥热更新重启。
type RadiusPlugin struct {
	logger      *log.Logger
	lastDrop    atomic.Int64
	mu          sync.Mutex
	cfg         radiusPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewRadiusPlugin(logger *log.Logger) *RadiusPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &RadiusPlugin{logger: logger, status: StatusRegistered}
}

func (p *RadiusPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseRadiusPluginConfig(cfg)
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

func (p *RadiusPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseRadiusPluginConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("radius plugin: not initialized")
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

func (p *RadiusPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *RadiusPlugin) Stop(context.Context) error { return nil }

func (p *RadiusPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("radius plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("radius plugin: not initialized")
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
		conn, err := net.ListenPacket("udp", cfg.UDPAddr)
		if err != nil {
			return err
		}
		runCtx, cancel := context.WithCancel(ctx)
		readDone := make(chan error, 1)
		go p.readLoop(runCtx, conn, cfg, handler, readDone)
		stop := func() {
			cancel()
			_ = conn.Close()
			<-readDone
		}
		select {
		case <-ctx.Done():
			stop()
			return nil
		case <-updateCh:
			stop()
		case err := <-readDone:
			cancel()
			_ = conn.Close()
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}

func (p *RadiusPlugin) readLoop(
	ctx context.Context, conn net.PacketConn, cfg radiusPluginConfig,
	handler ingest.Handler, done chan<- error,
) {
	buffer := make([]byte, 65535)
	for {
		n, addr, err := conn.ReadFrom(buffer)
		if err != nil {
			done <- err
			return
		}
		if n == 0 {
			continue
		}
		packet := buffer[:n]
		if packet[0] != radius.AccountingRequestCode {
			p.logDrop(addr, errors.New("radius: only Accounting-Request is accepted"))
			continue
		}
		if !radius.VerifyRequestAuthenticator(packet, cfg.Secret) {
			p.logDrop(addr, errors.New("radius: invalid request authenticator"))
			continue
		}
		receivedAt := time.Now().UTC()
		var remoteIP net.IP
		if udpAddr, ok := addr.(*net.UDPAddr); ok {
			remoteIP = udpAddr.IP
		}
		payload, parseErr := radius.ParsePacket(packet, remoteIP, receivedAt)
		if parseErr != nil {
			p.logDrop(addr, parseErr)
			continue
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			p.logDrop(addr, err)
			continue
		}
		raw := ingest.RawEvent{
			EventID:    ingest.StableEventID(cfg.SourceID, encoded),
			SourceID:   cfg.SourceID,
			SourceType: cfg.SourceType,
			Protocol:   "radius-udp",
			ReceivedAt: receivedAt,
			Payload:    encoded,
			Metadata:   map[string]string{"remoteAddr": addr.String()},
		}
		if _, err := handler.Handle(ctx, raw); err != nil && ctx.Err() == nil {
			p.logger.Printf("radius plugin: handle event failed: %v", err)
		}
	}
}

func (p *RadiusPlugin) logDrop(addr net.Addr, err error) {
	now := time.Now().UnixNano()
	last := p.lastDrop.Load()
	if now-last < int64(5*time.Second) || !p.lastDrop.CompareAndSwap(last, now) {
		return
	}
	remote := "unknown"
	if addr != nil {
		remote = addr.String()
	}
	p.logger.Printf("radius plugin: drop invalid packet from %s: %v", remote, err)
}
