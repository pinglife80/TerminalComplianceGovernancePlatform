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
	"github.com/tcgp/data-plane/internal/ingest/tacacs"
)

type tacacsPluginConfig struct {
	TCPAddr        string
	Secret         string
	SourceID       string
	SourceType     string
	MaxConnections int
}

func parseTacacsPluginConfig(cfg map[string]any) (tacacsPluginConfig, error) {
	var config tacacsPluginConfig
	var err error
	if config.TCPAddr, err = configString(cfg, "tcpAddr", ""); err != nil {
		return config, err
	}
	if config.TCPAddr == "" {
		return config, errors.New("tacacs plugin: tcpAddr is required")
	}
	if config.Secret, err = configString(cfg, "secret", ""); err != nil {
		return config, err
	}
	if len(config.Secret) < 16 || len(config.Secret) > 128 {
		return config, errors.New("tacacs plugin: secret is required (16-128 characters)")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "tacacs-default"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("tacacs plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeTACACS); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("tacacs plugin: sourceType must be 1-64 characters")
	}
	if config.MaxConnections, err = configInteger(cfg, "maxConnections", ingest.DefaultMaxConnections); err != nil {
		return config, err
	}
	if config.MaxConnections < 1 || config.MaxConnections > 100000 {
		return config, errors.New("tacacs plugin: maxConnections must be between 1 and 100000")
	}
	return config, nil
}

// TACACSPlugin 提供 TACACS+ 计费请求 TCP 接入（FR-ING-01）：按 12 字节头长度分帧读取，
// 使用共享密钥解密与解析后交给管线，支持监听地址与密钥热更新重启。
type TACACSPlugin struct {
	logger      *log.Logger
	lastDrop    atomic.Int64
	mu          sync.Mutex
	cfg         tacacsPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewTACACSPlugin(logger *log.Logger) *TACACSPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &TACACSPlugin{logger: logger, status: StatusRegistered}
}

func (p *TACACSPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseTacacsPluginConfig(cfg)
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

func (p *TACACSPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseTacacsPluginConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("tacacs plugin: not initialized")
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

func (p *TACACSPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *TACACSPlugin) Stop(context.Context) error { return nil }

func (p *TACACSPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("tacacs plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("tacacs plugin: not initialized")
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
		listener, err := net.Listen("tcp", cfg.TCPAddr)
		if err != nil {
			return err
		}
		limited := ingest.NewLimitedListener(listener, cfg.MaxConnections)
		runCtx, cancel := context.WithCancel(ctx)
		errCh := make(chan error, 1)
		var wg sync.WaitGroup
		var activeMu sync.Mutex
		activeConns := make(map[net.Conn]struct{})
		wg.Add(1)
		go func() {
			defer wg.Done()
			p.acceptLoop(runCtx, limited, cfg, handler, errCh, &wg, &activeMu, activeConns)
		}()
		shutdown := func() {
			cancel()
			_ = listener.Close()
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

func (p *TACACSPlugin) acceptLoop(
	ctx context.Context, listener net.Listener, cfg tacacsPluginConfig,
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
			p.serveConn(ctx, conn, cfg, handler)
		}()
	}
}

func (p *TACACSPlugin) serveConn(
	ctx context.Context, conn net.Conn, cfg tacacsPluginConfig, handler ingest.Handler,
) {
	remoteIP := remoteIPFromAddr(conn.RemoteAddr())
	header := make([]byte, 12)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
		if _, err := io.ReadFull(conn, header); err != nil {
			return
		}
		dataLength := binary.BigEndian.Uint32(header[8:12])
		if dataLength == 0 || dataLength > 65535 {
			p.logDrop(conn.RemoteAddr(), errors.New("tacacs: invalid body length"))
			return
		}
		packet := make([]byte, 12+int(dataLength))
		copy(packet[:12], header)
		if _, err := io.ReadFull(conn, packet[12:]); err != nil {
			return
		}
		receivedAt := time.Now().UTC()
		payload, parseErr := tacacs.ParseAccountingRequest(packet, cfg.Secret, remoteIP, receivedAt)
		if parseErr != nil {
			p.logDrop(conn.RemoteAddr(), parseErr)
			continue
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			p.logDrop(conn.RemoteAddr(), err)
			continue
		}
		raw := ingest.RawEvent{
			EventID:    ingest.StableEventID(cfg.SourceID, encoded),
			SourceID:   cfg.SourceID,
			SourceType: cfg.SourceType,
			Protocol:   "tacacs",
			ReceivedAt: receivedAt,
			Payload:    encoded,
			Metadata:   map[string]string{"remoteAddr": addrString(conn.RemoteAddr()), "format": "tacacs_accounting"},
		}
		if _, err := handler.Handle(ctx, raw); err != nil && ctx.Err() == nil {
			p.logger.Printf("tacacs plugin: handle event failed: %v", err)
		}
	}
}

func (p *TACACSPlugin) logDrop(addr net.Addr, err error) {
	now := time.Now().UnixNano()
	last := p.lastDrop.Load()
	if now-last < int64(5*time.Second) || !p.lastDrop.CompareAndSwap(last, now) {
		return
	}
	p.logger.Printf("tacacs plugin: drop invalid packet from %s: %v", addrString(addr), err)
}
