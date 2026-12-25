package plugin

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/dns"
)

type dnsPluginConfig struct {
	UDPAddr    string
	TCPAddr    string
	SourceID   string
	SourceType string
}

func parseDNSPluginConfig(cfg map[string]any) (dnsPluginConfig, error) {
	var config dnsPluginConfig
	var err error
	if config.UDPAddr, err = configString(cfg, "udpAddr", ""); err != nil {
		return config, err
	}
	if config.TCPAddr, err = configString(cfg, "tcpAddr", ""); err != nil {
		return config, err
	}
	if config.UDPAddr == "" && config.TCPAddr == "" {
		return config, errors.New("dns plugin: at least one of udpAddr/tcpAddr is required")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "dns-default"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("dns plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeDNS); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("dns plugin: sourceType must be 1-64 characters")
	}
	return config, nil
}

// DNSPlugin 提供 DNS 原生 UDP/TCP 接入（FR-ING-01）：解析查询/响应报文为 JSON 事件交给管线，
// 支持监听地址与来源配置热更新重启。
type DNSPlugin struct {
	logger      *log.Logger
	lastDrop    atomic.Int64
	mu          sync.Mutex
	cfg         dnsPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewDNSPlugin(logger *log.Logger) *DNSPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &DNSPlugin{logger: logger, status: StatusRegistered}
}

func (p *DNSPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseDNSPluginConfig(cfg)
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

func (p *DNSPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseDNSPluginConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("dns plugin: not initialized")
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

func (p *DNSPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *DNSPlugin) Stop(context.Context) error { return nil }

func (p *DNSPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("dns plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("dns plugin: not initialized")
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
		var packetConn net.PacketConn
		var tcpListener net.Listener
		var err error
		if cfg.UDPAddr != "" {
			packetConn, err = net.ListenPacket("udp", cfg.UDPAddr)
			if err != nil {
				cancel()
				return err
			}
			if udpConn, ok := packetConn.(*net.UDPConn); ok {
				_ = udpConn.SetReadBuffer(4 * 1024 * 1024)
			}
		}
		if cfg.TCPAddr != "" {
			tcpListener, err = net.Listen("tcp", cfg.TCPAddr)
			if err != nil {
				if packetConn != nil {
					_ = packetConn.Close()
				}
				cancel()
				return err
			}
		}
		errCh := make(chan error, 2)
		var wg sync.WaitGroup
		var activeMu sync.Mutex
		activeConns := make(map[net.Conn]struct{})
		if packetConn != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				p.serveUDP(runCtx, packetConn, cfg, handler, errCh)
			}()
		}
		if tcpListener != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				p.serveTCP(runCtx, tcpListener, cfg, handler, errCh, &wg, &activeMu, activeConns)
			}()
		}
		shutdown := func() {
			cancel()
			if packetConn != nil {
				_ = packetConn.Close()
			}
			if tcpListener != nil {
				_ = tcpListener.Close()
			}
			activeMu.Lock()
			for conn := range activeConns {
				_ = conn.Close()
			}
			activeMu.Unlock()
			wg.Wait()
		}
		select {
		case <-ctx.Done():
			shutdown()
			return nil
		case <-updateCh:
			shutdown()
		case err := <-errCh:
			shutdown()
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}

func (p *DNSPlugin) serveUDP(
	ctx context.Context, conn net.PacketConn, cfg dnsPluginConfig,
	handler ingest.Handler, errCh chan<- error,
) {
	buffer := make([]byte, 65535)
	for {
		n, addr, err := conn.ReadFrom(buffer)
		if err != nil {
			if ctx.Err() == nil {
				select {
				case errCh <- err:
				default:
				}
			}
			return
		}
		if n == 0 {
			continue
		}
		var remote net.IP
		if udpAddr, ok := addr.(*net.UDPAddr); ok && udpAddr != nil {
			remote = udpAddr.IP
		}
		p.handleDatagram(ctx, cfg, buffer[:n], addr, remote, "dns-udp", handler)
	}
}

func (p *DNSPlugin) serveTCP(
	ctx context.Context, listener net.Listener, cfg dnsPluginConfig,
	handler ingest.Handler, errCh chan<- error,
	wg *sync.WaitGroup, activeMu *sync.Mutex, activeConns map[net.Conn]struct{},
) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() == nil {
				select {
				case errCh <- err:
				default:
				}
			}
			return
		}
		activeMu.Lock()
		activeConns[conn] = struct{}{}
		activeMu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				activeMu.Lock()
				delete(activeConns, conn)
				activeMu.Unlock()
				_ = conn.Close()
			}()
			p.serveDNSConn(ctx, conn, cfg, handler)
		}()
	}
}

func (p *DNSPlugin) serveDNSConn(
	ctx context.Context, conn net.Conn, cfg dnsPluginConfig, handler ingest.Handler,
) {
	var lengthPrefix [2]byte
	remote := remoteIPFromAddr(conn.RemoteAddr())
	for {
		_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
		if _, err := io.ReadFull(conn, lengthPrefix[:]); err != nil {
			return
		}
		length := int(binary.BigEndian.Uint16(lengthPrefix[:]))
		if length <= 0 {
			return
		}
		message := make([]byte, length)
		if _, err := io.ReadFull(conn, message); err != nil {
			return
		}
		p.handleDatagram(ctx, cfg, message, conn.RemoteAddr(), remote, "dns-tcp", handler)
	}
}

func (p *DNSPlugin) handleDatagram(
	ctx context.Context, cfg dnsPluginConfig, message []byte, addr net.Addr,
	remote net.IP, protocol string, handler ingest.Handler,
) {
	receivedAt := time.Now().UTC()
	payload, err := dns.ParseMessage(message, remote, receivedAt)
	if err != nil {
		p.logDrop(addr, err)
		return
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		p.logDrop(addr, err)
		return
	}
	raw := ingest.RawEvent{
		EventID:    ingest.StableEventID(cfg.SourceID, encoded),
		SourceID:   cfg.SourceID,
		SourceType: cfg.SourceType,
		Protocol:   protocol,
		ReceivedAt: receivedAt,
		Payload:    encoded,
		Metadata:   map[string]string{"remoteAddr": addrString(addr)},
	}
	if _, err := handler.Handle(ctx, raw); err != nil && ctx.Err() == nil {
		p.logger.Printf("dns plugin: handle event failed: %v", err)
	}
}

func (p *DNSPlugin) logDrop(addr net.Addr, err error) {
	now := time.Now().UnixNano()
	last := p.lastDrop.Load()
	if now-last < int64(5*time.Second) || !p.lastDrop.CompareAndSwap(last, now) {
		return
	}
	p.logger.Printf("dns plugin: drop invalid packet from %s: %v", addrString(addr), err)
}

func remoteIPFromAddr(addr net.Addr) net.IP {
	if addr == nil {
		return nil
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return nil
	}
	return net.ParseIP(host)
}

func addrString(addr net.Addr) string {
	if addr == nil {
		return "unknown"
	}
	return addr.String()
}
