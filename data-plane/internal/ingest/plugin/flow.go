package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/flow"
)

type flowPluginConfig struct {
	UDPAddr    string
	SourceID   string
	SourceType string
}

func parseFlowPluginConfig(cfg map[string]any) (flowPluginConfig, error) {
	var config flowPluginConfig
	var err error
	if config.UDPAddr, err = configString(cfg, "udpAddr", ""); err != nil {
		return config, err
	}
	if config.UDPAddr == "" {
		return config, errors.New("flow plugin: udpAddr is required")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "flow-default"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("flow plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeFlow); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("flow plugin: sourceType must be 1-64 characters")
	}
	return config, nil
}

// FlowPlugin 提供 NetFlow v5/v9 与 IPFIX 原生 UDP 接入（FR-ING-01）：解析流记录为 JSON 事件，
// 维护按导出器/观察域隔离的模板缓存，支持监听地址与来源配置热更新重启。
type FlowPlugin struct {
	logger      *log.Logger
	lastDrop    atomic.Int64
	decoder     *flow.Decoder
	mu          sync.Mutex
	cfg         flowPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewFlowPlugin(logger *log.Logger) *FlowPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &FlowPlugin{logger: logger, decoder: flow.NewDecoder(), status: StatusRegistered}
}

func (p *FlowPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseFlowPluginConfig(cfg)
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

func (p *FlowPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseFlowPluginConfig(cfg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("flow plugin: not initialized")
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

func (p *FlowPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *FlowPlugin) Stop(context.Context) error { return nil }

func (p *FlowPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("flow plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("flow plugin: not initialized")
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

func (p *FlowPlugin) readLoop(
	ctx context.Context, conn net.PacketConn, cfg flowPluginConfig,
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
		records, decodeErr := p.decoder.Decode(buffer[:n], remoteIP, receivedAt)
		if decodeErr != nil {
			p.logDrop(addr, decodeErr)
			continue
		}
		for index, record := range records {
			encoded, err := json.Marshal(record)
			if err != nil {
				p.logDrop(addr, err)
				continue
			}
			version, _ := record["flow.version"].(string)
			protocol := "flow"
			switch version {
			case "v5":
				protocol = "netflow-v5"
			case "v9":
				protocol = "netflow-v9"
			case "ipfix":
				protocol = "ipfix"
			case "sflow5":
				protocol = "sflow"
			}
			raw := ingest.RawEvent{
				EventID:    ingest.StableEventID(cfg.SourceID+"#"+strconv.Itoa(index), encoded),
				SourceID:   cfg.SourceID,
				SourceType: cfg.SourceType,
				Protocol:   protocol,
				ReceivedAt: receivedAt,
				Payload:    encoded,
				Metadata:   map[string]string{"remoteAddr": addrString(addr), "format": "flow"},
			}
			if _, err := handler.Handle(ctx, raw); err != nil && ctx.Err() == nil {
				p.logger.Printf("flow plugin: handle event failed: %v", err)
			}
		}
	}
}

func (p *FlowPlugin) logDrop(addr net.Addr, err error) {
	now := time.Now().UnixNano()
	last := p.lastDrop.Load()
	if now-last < int64(5*time.Second) || !p.lastDrop.CompareAndSwap(last, now) {
		return
	}
	p.logger.Printf("flow plugin: drop invalid packet from %s: %v", addrString(addr), err)
}
