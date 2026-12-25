package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/dhcp"
)

type dhcpPluginConfig struct {
	UDPAddr    string
	SourceID   string
	SourceType string
}

func parseDHCPPluginConfig(cfg map[string]any) (dhcpPluginConfig, error) {
	var config dhcpPluginConfig
	var err error
	if config.UDPAddr, err = configString(cfg, "udpAddr", ""); err != nil {
		return config, err
	}
	if config.UDPAddr == "" {
		return config, errors.New("dhcp plugin: udpAddr is required")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "dhcp-default"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("dhcp plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeDHCP); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("dhcp plugin: sourceType must be 1-64 characters")
	}
	return config, nil
}

// DHCPPlugin 提供 DHCPv4 原生 UDP 接入（FR-ING-01）：解析报文为 JSON 事件交给管线，
// 支持监听地址与来源配置热更新重启。
type DHCPPlugin struct {
	logger      *log.Logger
	lastDrop    atomic.Int64
	mu          sync.Mutex
	cfg         dhcpPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewDHCPPlugin(logger *log.Logger) *DHCPPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &DHCPPlugin{logger: logger, status: StatusRegistered}
}

func (p *DHCPPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseDHCPPluginConfig(cfg)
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

func (p *DHCPPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseDHCPPluginConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("dhcp plugin: not initialized")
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

func (p *DHCPPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *DHCPPlugin) Stop(context.Context) error { return nil }

func (p *DHCPPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("dhcp plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("dhcp plugin: not initialized")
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
		if udpConn, ok := conn.(*net.UDPConn); ok {
			_ = udpConn.SetReadBuffer(4 * 1024 * 1024)
		}
		readDone := make(chan error, 1)
		go p.readLoop(ctx, conn, cfg, handler, readDone)
		stop := func() error {
			_ = conn.Close()
			return <-readDone
		}
		select {
		case <-ctx.Done():
			_ = stop()
			return nil
		case <-updateCh:
			_ = stop()
		case err := <-readDone:
			_ = conn.Close()
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}

func (p *DHCPPlugin) readLoop(
	ctx context.Context, conn net.PacketConn, cfg dhcpPluginConfig,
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
		receivedAt := time.Now().UTC()
		var remoteIP net.IP
		if udpAddr, ok := addr.(*net.UDPAddr); ok {
			remoteIP = udpAddr.IP
		}
		payload, parseErr := dhcp.ParsePacket(buffer[:n], remoteIP, receivedAt)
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
			Protocol:   "dhcp-udp",
			ReceivedAt: receivedAt,
			Payload:    encoded,
			Metadata:   map[string]string{"remoteAddr": addr.String()},
		}
		if _, err := handler.Handle(ctx, raw); err != nil && ctx.Err() == nil {
			p.logger.Printf("dhcp plugin: handle event failed: %v", err)
		}
	}
}

func (p *DHCPPlugin) logDrop(addr net.Addr, err error) {
	now := time.Now().UnixNano()
	last := p.lastDrop.Load()
	if now-last < int64(5*time.Second) || !p.lastDrop.CompareAndSwap(last, now) {
		return
	}
	remote := "unknown"
	if addr != nil {
		remote = addr.String()
	}
	p.logger.Printf("dhcp plugin: drop invalid packet from %s: %v", remote, strings.TrimSpace(err.Error()))
}
