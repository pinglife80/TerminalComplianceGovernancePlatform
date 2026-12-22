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
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/observability"
)

const (
	defaultMaxDatagramBytes = 64 * 1024
	maxTCPLineBytes         = 64 * 1024
)

// UDPServer 接收 RFC5424 UDP 报文，每个报文按行拆分后交给 Handler。
type UDPServer struct {
	Addr             string
	SourceID         string
	Handler          ingest.Handler
	MaxDatagramBytes int
	Now              func() time.Time
	Logger           *log.Logger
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
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()

	buf := make([]byte, s.maxDatagramBytes())
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("syslog udp read: %w", err)
		}
		for _, line := range strings.Split(string(buf[:n]), "\n") {
			s.handleLine(ctx, strings.TrimSpace(line))
		}
	}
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
	Addr     string
	SourceID string
	Handler  ingest.Handler
	Now      func() time.Time
	Logger   *log.Logger
}

func (s *TCPServer) ListenAndServe(ctx context.Context) error {
	listener, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return fmt.Errorf("syslog tcp listen: %w", err)
	}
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
