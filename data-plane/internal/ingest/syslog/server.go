package syslog

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/observability"
)

const (
	defaultMaxDatagramBytes = 64 * 1024
	maxTCPLineBytes         = 64 * 1024
	// UDP 读取与处理解耦：单条事件同步落库偶发变慢时继续排空内核接收队列，避免突发期丢包。
	udpReadBufferBytes    = 4 * 1024 * 1024
	udpQueueLength        = 4096
	udpQueueAlertRatio    = 3
	udpQueueAlertDiv      = 4
	udpQueueAlertInterval = 5 * time.Second
)

// UDPServer 接收 RFC5424 UDP 报文，每个报文按行拆分后交给 Handler。
type UDPServer struct {
	Addr             string
	SourceID         string
	Handler          ingest.Handler
	MaxDatagramBytes int
	Now              func() time.Time
	Logger           *log.Logger
	Stats            *ingest.Stats
	Alerts           ingest.Alerter
	lastQueueAlert   atomic.Int64
}

func (s *UDPServer) ListenAndServe(ctx context.Context) error {
	conn, err := net.ListenPacket("udp", s.Addr)
	if err != nil {
		return fmt.Errorf("syslog udp listen: %w", err)
	}
	return s.Serve(ctx, conn)
}

func (s *UDPServer) Serve(ctx context.Context, conn net.PacketConn) error {
	defer conn.Close()
	if udpConn, ok := conn.(*net.UDPConn); ok {
		_ = udpConn.SetReadBuffer(udpReadBufferBytes)
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()

	queue := make(chan []byte, udpQueueLength)
	var worker sync.WaitGroup
	worker.Add(1)
	go func() {
		defer worker.Done()
		for payload := range queue {
			if s.Stats != nil {
				s.Stats.MarkSyslogProcessed(len(queue))
			}
			if ctx.Err() != nil {
				continue
			}
			for _, line := range strings.Split(string(payload), "\n") {
				s.handleLine(ctx, strings.TrimSpace(line))
			}
		}
	}()
	shutdown := func() {
		close(queue)
		worker.Wait()
	}

	buf := make([]byte, s.maxDatagramBytes())
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			shutdown()
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("syslog udp read: %w", err)
		}
		payload := make([]byte, n)
		copy(payload, buf[:n])
		select {
		case queue <- payload:
			if s.Stats != nil {
				s.Stats.MarkSyslogEnqueued(len(queue), cap(queue))
			}
			s.maybeAlertQueue(ctx, len(queue), cap(queue))
		case <-ctx.Done():
			if s.Stats != nil {
				s.Stats.MarkSyslogDropped()
			}
			shutdown()
			return nil
		}
	}
}

// maybeAlertQueue 在队列深度达到容量 3/4 时限频告警，不携带原始报文内容。
func (s *UDPServer) maybeAlertQueue(ctx context.Context, depth, capacity int) {
	if s.Alerts == nil || capacity <= 0 || depth*udpQueueAlertDiv < capacity*udpQueueAlertRatio {
		return
	}
	now := time.Now().UnixMilli()
	last := s.lastQueueAlert.Load()
	if now-last < udpQueueAlertInterval.Milliseconds() {
		return
	}
	if !s.lastQueueAlert.CompareAndSwap(last, now) {
		return
	}
	s.Alerts.Alert(ctx, ingest.Alert{
		SourceID: s.SourceID,
		Kind:     "SYSLOG_QUEUE_PRESSURE",
		Message:  fmt.Sprintf("syslog udp queue depth=%d/%d", depth, capacity),
		At:       time.Now().UTC(),
	})
}

func (s *UDPServer) handleLine(ctx context.Context, line string) {
	if line == "" {
		return
	}
	raw := newRawEvent(s.SourceID, "rfc5424-udp", s.Now, []byte(line))
	if _, err := s.Handler.Handle(ctx, raw); err != nil {
		s.logError(err)
	}
}

func (s *UDPServer) logError(err error) {
	if s.Logger != nil {
		s.Logger.Printf("syslog udp handler failed: %v", err)
	}
}

func (s *UDPServer) maxDatagramBytes() int {
	if s.MaxDatagramBytes > 0 {
		return s.MaxDatagramBytes
	}
	return defaultMaxDatagramBytes
}

// TCPServer 接收换行分隔的 RFC5424 TCP 报文。
type TCPServer struct {
	Addr           string
	SourceID       string
	Handler        ingest.Handler
	Now            func() time.Time
	Logger         *log.Logger
	MaxConnections int
}

func (s *TCPServer) ListenAndServe(ctx context.Context) error {
	listener, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return fmt.Errorf("syslog tcp listen: %w", err)
	}
	listener = ingest.NewLimitedListener(listener, s.MaxConnections)
	return s.Serve(ctx, listener)
}

func (s *TCPServer) Serve(ctx context.Context, listener net.Listener) error {
	return serveLineListener(ctx, listener, s.SourceID, "rfc5424-tcp", s.Handler, s.Now, s.Logger)
}

func serveLineListener(
	ctx context.Context,
	listener net.Listener,
	sourceID, protocol string,
	handler ingest.Handler,
	now func() time.Time,
	logger *log.Logger,
) error {
	defer listener.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = listener.Close()
		case <-done:
		}
	}()

	var wg sync.WaitGroup
	for {
		conn, err := listener.Accept()
		if err != nil {
			wg.Wait()
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("syslog %s accept: %w", protocol, err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			serveLineConn(ctx, conn, sourceID, protocol, handler, now, logger)
		}()
	}
}

func serveLineConn(
	ctx context.Context,
	conn net.Conn,
	sourceID, protocol string,
	handler ingest.Handler,
	now func() time.Time,
	logger *log.Logger,
) {
	defer conn.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 4096), maxTCPLineBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		raw := newRawEvent(sourceID, protocol, now, []byte(line))
		if _, err := handler.Handle(ctx, raw); err != nil {
			if logger != nil {
				logger.Printf("syslog %s handler failed: %v", protocol, err)
			}
		}
	}
	if err := scanner.Err(); err != nil && ctx.Err() == nil && logger != nil {
		logger.Printf("syslog %s read failed: %v", protocol, err)
	}
}

func newRawEvent(sourceID, protocol string, now func() time.Time, payload []byte) ingest.RawEvent {
	if now == nil {
		now = time.Now
	}
	eventID := ingest.StableEventID(sourceID, payload)
	if message, err := ParseRFC5424(payload); err == nil {
		ids := make([]string, 0, len(message.StructuredData))
		for id := range message.StructuredData {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			for name, value := range message.StructuredData[id] {
				if strings.EqualFold(name, "event_id") || strings.EqualFold(name, "eventid") {
					if candidate := strings.TrimSpace(value); candidate != "" && len(candidate) <= 128 {
						eventID = candidate
					}
				}
			}
		}
	}
	return ingest.RawEvent{
		EventID:    eventID,
		SourceID:   sourceID,
		SourceType: ingest.SourceTypeSyslog,
		Protocol:   protocol,
		ReceivedAt: now().UTC(),
		TraceID:    observability.NewTraceID(),
		Payload:    payload,
	}
}
