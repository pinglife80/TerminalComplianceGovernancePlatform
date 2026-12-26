package syslog

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/testpki"
)

func TestNewTLSConfigValidatesAndLoadsFiles(t *testing.T) {
	dir := t.TempDir()
	pki, err := testpki.Generate(dir, "127.0.0.1", "localhost")
	if err != nil {
		t.Fatalf("generate pki: %v", err)
	}
	if _, err := NewTLSConfig("", pki.ServerKeyFile, ""); err == nil {
		t.Fatal("expected error when cert file missing")
	}
	if _, err := NewTLSConfig(filepath.Join(dir, "missing.pem"), pki.ServerKeyFile, ""); err == nil {
		t.Fatal("expected error when cert file invalid")
	}
	if _, err := NewTLSConfig(pki.ServerCertFile, pki.ServerKeyFile, filepath.Join(dir, "missing-ca.pem")); err == nil {
		t.Fatal("expected error when client CA invalid")
	}

	serverOnly, err := NewTLSConfig(pki.ServerCertFile, pki.ServerKeyFile, "")
	if err != nil {
		t.Fatalf("server-only tls config: %v", err)
	}
	if serverOnly.MinVersion != tls.VersionTLS13 || len(serverOnly.Certificates) != 1 {
		t.Fatalf("unexpected server tls config: %+v", serverOnly)
	}
	if serverOnly.ClientAuth != tls.NoClientCert {
		t.Fatalf("client auth = %v, want NoClientCert", serverOnly.ClientAuth)
	}

	mutual, err := NewTLSConfig(pki.ServerCertFile, pki.ServerKeyFile, pki.CAFile)
	if err != nil {
		t.Fatalf("mtls config: %v", err)
	}
	if mutual.ClientAuth != tls.RequireAndVerifyClientCert || mutual.ClientCAs == nil {
		t.Fatalf("unexpected mtls config: %+v", mutual)
	}
}

func TestTLSServerDispatchesAndReconnects(t *testing.T) {
	pki, err := testpki.Generate(t.TempDir(), "127.0.0.1", "localhost")
	if err != nil {
		t.Fatalf("generate pki: %v", err)
	}
	serverConfig, err := NewTLSConfig(pki.ServerCertFile, pki.ServerKeyFile, "")
	if err != nil {
		t.Fatalf("server tls config: %v", err)
	}
	listener, err := tls.Listen("tcp", "127.0.0.1:0", serverConfig.Clone())
	if err != nil {
		t.Fatalf("tls listen: %v", err)
	}
	handler := newCaptureHandler()
	server := &TLSServer{SourceID: "tls-test", Handler: handler, TLSConfig: serverConfig}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(ctx, listener) }()

	clientConfig := &tls.Config{RootCAs: pki.CAPool, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12}
	client, err := tls.Dial("tcp", listener.Addr().String(), clientConfig)
	if err != nil {
		t.Fatalf("dial tls: %v", err)
	}
	for index := 0; index < 2; index++ {
		line := fmt.Sprintf("<13>1 2026-12-18T10:00:0%dZ host app - - - hello-%d\n", index, index)
		if _, err := fmt.Fprint(client, line); err != nil {
			t.Fatalf("write tls: %v", err)
		}
	}
	client.Close()

	reconnected, err := tls.Dial("tcp", listener.Addr().String(), clientConfig)
	if err != nil {
		t.Fatalf("reconnect tls: %v", err)
	}
	if _, err := fmt.Fprintln(reconnected, "<13>1 2026-12-18T10:00:02Z host app - - - hello-2"); err != nil {
		t.Fatalf("write reconnect tls: %v", err)
	}
	reconnected.Close()

	for index := 0; index < 3; index++ {
		select {
		case raw := <-handler.events:
			if raw.Protocol != "rfc5424-tls" || raw.SourceID != "tls-test" || raw.SourceType != ingest.SourceTypeSyslog {
				t.Fatalf("unexpected raw event: %+v", raw)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for tls event %d", index)
		}
	}

	untrusted := &tls.Config{RootCAs: x509.NewCertPool(), ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12}
	if conn, err := tls.Dial("tcp", listener.Addr().String(), untrusted); err == nil {
		_ = conn.Close()
		t.Fatal("expected handshake failure with untrusted CA")
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("server returned error: %v", err)
	}
}

func TestTLSServerRequiresClientCertificateWhenCAConfigured(t *testing.T) {
	pki, err := testpki.Generate(t.TempDir(), "127.0.0.1", "localhost")
	if err != nil {
		t.Fatalf("generate pki: %v", err)
	}
	serverConfig, err := NewTLSConfig(pki.ServerCertFile, pki.ServerKeyFile, pki.CAFile)
	if err != nil {
		t.Fatalf("server tls config: %v", err)
	}
	listener, err := tls.Listen("tcp", "127.0.0.1:0", serverConfig.Clone())
	if err != nil {
		t.Fatalf("tls listen: %v", err)
	}
	handler := newCaptureHandler()
	server := &TLSServer{SourceID: "mtls-test", Handler: handler, TLSConfig: serverConfig}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(ctx, listener) }()

	withoutClientCert := &tls.Config{RootCAs: pki.CAPool, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12}
	if conn, err := tls.Dial("tcp", listener.Addr().String(), withoutClientCert); err == nil {
		_, _ = fmt.Fprintln(conn, "<13>1 2026-12-18T10:00:00Z host app - - - should-not-arrive")
		_ = conn.Close()
		select {
		case raw := <-handler.events:
			t.Fatalf("mTLS server accepted event without client certificate: %+v", raw)
		case <-time.After(300 * time.Millisecond):
		}
	}

	clientCert, err := tls.LoadX509KeyPair(pki.ClientCertFile, pki.ClientKeyFile)
	if err != nil {
		t.Fatalf("load client cert: %v", err)
	}
	withClientCert := &tls.Config{
		RootCAs:      pki.CAPool,
		ServerName:   "127.0.0.1",
		Certificates: []tls.Certificate{clientCert},
		MinVersion:   tls.VersionTLS12,
	}
	client, err := tls.Dial("tcp", listener.Addr().String(), withClientCert)
	if err != nil {
		t.Fatalf("dial mtls: %v", err)
	}
	if _, err := fmt.Fprintln(client, "<13>1 2026-12-18T10:00:01Z host app - - - accepted"); err != nil {
		t.Fatalf("write mtls: %v", err)
	}
	client.Close()

	select {
	case raw := <-handler.events:
		if string(raw.Payload) != "<13>1 2026-12-18T10:00:01Z host app - - - accepted" {
			t.Fatalf("payload = %q", raw.Payload)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for mtls event")
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("server returned error: %v", err)
	}
}

func TestTLSServerRequiresTLSConfig(t *testing.T) {
	server := &TLSServer{SourceID: "missing-config", Handler: newCaptureHandler()}
	if err := server.ListenAndServe(context.Background()); err == nil {
		t.Fatal("expected error for missing TLSConfig")
	}
}
