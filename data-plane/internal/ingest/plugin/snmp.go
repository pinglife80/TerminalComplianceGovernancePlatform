package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/snmp"
)

type snmpPluginConfig struct {
	UDPAddr          string
	Community        string
	V3User           string
	V3AuthProtocol   string
	V3AuthPassphrase string
	V3PrivProtocol   string
	V3PrivPassphrase string
	SourceID         string
	SourceType       string
}

func parseSNMPPluginConfig(cfg map[string]any) (snmpPluginConfig, error) {
	var config snmpPluginConfig
	var err error
	if config.UDPAddr, err = configString(cfg, "udpAddr", ""); err != nil {
		return config, err
	}
	if config.UDPAddr == "" {
		return config, errors.New("snmp plugin: udpAddr is required")
	}
	if config.Community, err = configString(cfg, "community", ""); err != nil {
		return config, err
	}
	if len(config.Community) > 64 {
		return config, errors.New("snmp plugin: community must be at most 64 characters")
	}
	if config.V3User, err = configString(cfg, "v3User", ""); err != nil {
		return config, err
	}
	if len([]rune(config.V3User)) > 128 {
		return config, errors.New("snmp plugin: v3User must be at most 128 characters")
	}
	if config.Community == "" && config.V3User == "" {
		return config, errors.New("snmp plugin: community or v3User is required")
	}
	if config.V3AuthProtocol, err = configString(cfg, "v3AuthProtocol", ""); err != nil {
		return config, err
	}
	if config.V3AuthPassphrase, err = configString(cfg, "v3AuthPassphrase", ""); err != nil {
		return config, err
	}
	if config.V3PrivProtocol, err = configString(cfg, "v3PrivProtocol", ""); err != nil {
		return config, err
	}
	if config.V3PrivPassphrase, err = configString(cfg, "v3PrivPassphrase", ""); err != nil {
		return config, err
	}
	if config.V3AuthPassphrase == "" && config.V3AuthProtocol != "" {
		return config, errors.New("snmp plugin: v3AuthProtocol requires v3AuthPassphrase")
	}
	if config.V3PrivPassphrase == "" && config.V3PrivProtocol != "" {
		return config, errors.New("snmp plugin: v3PrivProtocol requires v3PrivPassphrase")
	}
	if config.V3AuthPassphrase != "" {
		if config.V3User == "" {
			return config, errors.New("snmp plugin: v3User is required for v3 authentication")
		}
		if len([]rune(config.V3AuthPassphrase)) < 8 || len([]rune(config.V3AuthPassphrase)) > 128 {
			return config, errors.New("snmp plugin: v3AuthPassphrase must be 8-128 characters")
		}
		if config.V3AuthProtocol, err = snmp.NormalizeAuthProtocol(config.V3AuthProtocol); err != nil {
			return config, fmt.Errorf("snmp plugin: %w", err)
		}
	}
	if config.V3PrivPassphrase != "" {
		if config.V3AuthPassphrase == "" {
			return config, errors.New("snmp plugin: v3PrivPassphrase requires v3AuthPassphrase")
		}
		if len([]rune(config.V3PrivPassphrase)) < 8 || len([]rune(config.V3PrivPassphrase)) > 128 {
			return config, errors.New("snmp plugin: v3PrivPassphrase must be 8-128 characters")
		}
		if config.V3PrivProtocol, err = snmp.NormalizePrivProtocol(config.V3PrivProtocol); err != nil {
			return config, fmt.Errorf("snmp plugin: %w", err)
		}
	}
	if config.SourceID, err = configString(cfg, "sourceId", "snmp-default"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("snmp plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeSNMP); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("snmp plugin: sourceType must be 1-64 characters")
	}
	return config, nil
}

// SNMPTrapPlugin 提供 SNMP Trap/Inform 原生 UDP 接入（FR-ING-01）：按配置校验 v1/v2c 团体字或
// v3 用户名与 USM authNoPriv/authPriv 凭据（HMAC-MD5/SHA/SHA256/SHA512 与 AES-128-CFB），
// 解析为 JSON 事件交给管线，支持配置热更新重启监听。
type SNMPTrapPlugin struct {
	logger      *log.Logger
	lastDrop    atomic.Int64
	usmClock    *snmp.USMClock
	mu          sync.Mutex
	cfg         snmpPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewSNMPTrapPlugin(logger *log.Logger) *SNMPTrapPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &SNMPTrapPlugin{logger: logger, usmClock: snmp.NewUSMClock(), status: StatusRegistered}
}

func (p *SNMPTrapPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseSNMPPluginConfig(cfg)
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

func (p *SNMPTrapPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseSNMPPluginConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("snmp plugin: not initialized")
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

func (p *SNMPTrapPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *SNMPTrapPlugin) Stop(context.Context) error { return nil }

func (p *SNMPTrapPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("snmp plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("snmp plugin: not initialized")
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

func (p *SNMPTrapPlugin) readLoop(
	ctx context.Context, conn net.PacketConn, cfg snmpPluginConfig,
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
		message, parseErr := snmp.ParseTrapSecured(buffer[:n], remoteIP, receivedAt, snmp.Security{
			Community:        cfg.Community,
			V3User:           cfg.V3User,
			V3AuthProtocol:   cfg.V3AuthProtocol,
			V3AuthPassphrase: cfg.V3AuthPassphrase,
			V3PrivProtocol:   cfg.V3PrivProtocol,
			V3PrivPassphrase: cfg.V3PrivPassphrase,
		})
		if parseErr != nil {
			p.logDrop(addr, parseErr)
			continue
		}
		if message.Authenticated && p.usmClock != nil {
			if err := p.usmClock.Check(message.EngineID, message.EngineBoots, message.EngineTime, receivedAt); err != nil {
				p.logDrop(addr, err)
				continue
			}
		}
		encoded, err := json.Marshal(message.Record)
		if err != nil {
			p.logDrop(addr, err)
			continue
		}
		raw := ingest.RawEvent{
			EventID:    ingest.StableEventID(cfg.SourceID, encoded),
			SourceID:   cfg.SourceID,
			SourceType: cfg.SourceType,
			Protocol:   "snmp-udp",
			ReceivedAt: receivedAt,
			Payload:    encoded,
			Metadata: map[string]string{
				"remoteAddr": addr.String(),
				"format":     "snmp_trap",
			},
		}
		if _, err := handler.Handle(ctx, raw); err != nil && ctx.Err() == nil {
			p.logger.Printf("snmp plugin: handle event failed: %v", err)
		}
	}
}

func (p *SNMPTrapPlugin) logDrop(addr net.Addr, err error) {
	now := time.Now().UnixNano()
	last := p.lastDrop.Load()
	if now-last < int64(5*time.Second) || !p.lastDrop.CompareAndSwap(last, now) {
		return
	}
	remote := "unknown"
	if addr != nil {
		remote = addr.String()
	}
	p.logger.Printf("snmp plugin: drop invalid packet from %s: %v", remote, err)
}
