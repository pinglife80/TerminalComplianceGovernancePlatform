package syslog

import (
	"context"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

type captureHandler struct {
	events chan ingest.RawEvent
}

func newCaptureHandler() *captureHandler {
	return &captureHandler{events: make(chan ingest.RawEvent, 4)}
}

func (h *captureHandler) Handle(_ context.Context, raw ingest.RawEvent) (ingest.Outcome, error) {
	h.events <- raw
	return ingest.OutcomeEmitted, nil
}

func TestUDPServerDispatchesRFC5424(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	handler := newCaptureHandler()
	server := &UDPServer{SourceID: "udp-test", Handler: handler}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(ctx, conn) }()

	client, err := net.Dial("udp", conn.LocalAddr().String())
	if err != nil {
		t.Fatalf("dial udp: %v", err)
	}
	defer client.Close()
	if _, err := fmt.Fprint(client, "<13>1 2026-12-18T10:00:00Z host app - - - hello\n"); err != nil {
		t.Fatalf("write udp: %v", err)
	}

	select {
	case raw := <-handler.events:
		if raw.SourceType != ingest.SourceTypeSyslog || raw.Protocol != "rfc5424-udp" || raw.SourceID != "udp-test" {
			t.Fatalf("unexpected raw event: %+v", raw)
		}
		if string(raw.Payload) != "<13>1 2026-12-18T10:00:00Z host app - - - hello" {
			t.Fatalf("payload = %q", raw.Payload)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for udp event")
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("server returned error: %v", err)
	}
}

type burstHandler struct {
	gate  chan struct{}
	done  chan struct{}
	total int
	mu    sync.Mutex
	count int
}

func (h *burstHandler) Handle(_ context.Context, _ ingest.RawEvent) (ingest.Outcome, error) {
	<-h.gate
	h.mu.Lock()
	h.count++
	if h.count == h.total {
		close(h.done)
	}
	h.mu.Unlock()
	return ingest.OutcomeEmitted, nil
}

// TestUDPServerQueuesBurstWhileHandlerBlocked 覆盖 #253：单条事件处理短暂阻塞时，
// UDP 读取循环继续排空内核队列，突发报文不因同步处理而丢弃。
func TestUDPServerQueuesBurstWhileHandlerBlocked(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	const total = 1000
	handler := &burstHandler{gate: make(chan struct{}), done: make(chan struct{}), total: total}
	stats := ingest.NewStats()
	server := &UDPServer{SourceID: "udp-burst", Handler: handler, Stats: stats}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(ctx, conn) }()

	client, err := net.Dial("udp", conn.LocalAddr().String())
	if err != nil {
		t.Fatalf("dial udp: %v", err)
	}
	defer client.Close()
	payload := []byte("<13>1 2026-12-18T10:00:00Z host app - - - burst\n")
	timer := time.AfterFunc(500*time.Millisecond, func() { close(handler.gate) })
	defer timer.Stop()
	for index := 0; index < total; index++ {
		if _, err := client.Write(payload); err != nil {
			t.Fatalf("write udp %d: %v", index, err)
		}
		time.Sleep(time.Millisecond)
	}

	select {
	case <-handler.done:
	case <-time.After(5 * time.Second):
		handler.mu.Lock()
		delivered := handler.count
		handler.mu.Unlock()
		t.Fatalf("timed out waiting for burst events: delivered=%d total=%d", delivered, total)
	}

	snapshot := stats.Snapshot()
	if snapshot.SyslogEnqueued != total || snapshot.SyslogProcessed != total ||
		snapshot.SyslogDropped != 0 || snapshot.SyslogQueuePeak == 0 ||
		snapshot.SyslogQueueCapacity != udpQueueLength {
		t.Fatalf("unexpected syslog queue stats: %+v", snapshot)
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("server returned error: %v", err)
	}
}

type captureAlerter struct {
	mu     sync.Mutex
	alerts []ingest.Alert
}

func (a *captureAlerter) Alert(_ context.Context, alert ingest.Alert) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.alerts = append(a.alerts, alert)
}

func TestUDPServerAlertsWhenQueuePressureHigh(t *testing.T) {
	alerter := &captureAlerter{}
	server := &UDPServer{SourceID: "udp-alert", Alerts: alerter}
	threshold := udpQueueLength * udpQueueAlertRatio / udpQueueAlertDiv
	server.maybeAlertQueue(context.Background(), threshold, udpQueueLength)
	server.maybeAlertQueue(context.Background(), udpQueueLength, udpQueueLength)

	alerter.mu.Lock()
	defer alerter.mu.Unlock()
	if len(alerter.alerts) != 1 {
		t.Fatalf("alerts=%d, want 1 (rate limited)", len(alerter.alerts))
	}
	if alerter.alerts[0].SourceID != "udp-alert" || alerter.alerts[0].Kind != "SYSLOG_QUEUE_PRESSURE" {
		t.Fatalf("unexpected alert: %+v", alerter.alerts[0])
	}
}

func TestTCPServerDispatchesRFC5424(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	handler := newCaptureHandler()
	server := &TCPServer{SourceID: "tcp-test", Handler: handler}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(ctx, listener) }()

	client, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatalf("dial tcp: %v", err)
	}
	if _, err := fmt.Fprintln(client, "<13>1 2026-12-18T10:00:00Z host app - - - hello"); err != nil {
		t.Fatalf("write tcp: %v", err)
	}

	select {
	case raw := <-handler.events:
		if raw.Protocol != "rfc5424-tcp" || raw.SourceID != "tcp-test" {
			t.Fatalf("unexpected raw event: %+v", raw)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for tcp event")
	}
	client.Close()

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("server returned error: %v", err)
	}
}
