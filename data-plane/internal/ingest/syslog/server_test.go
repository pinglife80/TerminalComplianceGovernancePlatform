package syslog

import (
	"context"
	"fmt"
	"net"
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
