package httppull

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/testpki"
)

func startTLSServer(t *testing.T, body string, requireClientCert bool) (*httptest.Server, testpki.Bundle) {
	t.Helper()
	bundle, err := testpki.Generate(t.TempDir(), "127.0.0.1", "localhost")
	if err != nil {
		t.Fatalf("generate pki: %v", err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	serverConfig := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{bundle.ServerCert},
	}
	if requireClientCert {
		serverConfig.ClientCAs = bundle.CAPool
		serverConfig.ClientAuth = tls.RequireAndVerifyClientCert
	}
	server.TLS = serverConfig
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, bundle
}

func TestPullWithCustomCA(t *testing.T) {
	server, pki := startTLSServer(t, `{"time":"2026-12-18T10:00:00Z","source":"host-001"}`, false)
	client, err := NewClientWithTLS(2*time.Second, TLSOptions{CAFile: pki.CAFile})
	if err != nil {
		t.Fatalf("new tls client: %v", err)
	}
	handler := &captureHandler{}
	source := &Source{
		ID:         "pull-tls",
		URL:        server.URL,
		Client:     client,
		RequireTLS: true,
		Handler:    handler,
	}
	count, err := source.PullOnce(context.Background())
	if err != nil {
		t.Fatalf("pull over tls: %v", err)
	}
	if count != 1 || len(handler.payloads()) != 1 {
		t.Fatalf("count=%d payloads=%v", count, handler.payloads())
	}

	// 未配置自定义 CA 的客户端不得信任自签证书（禁止 InsecureSkipVerify）。
	untrusted, err := NewClientWithTLS(2*time.Second, TLSOptions{})
	if err != nil {
		t.Fatalf("new default tls client: %v", err)
	}
	if _, err := (&Source{
		ID:      "pull-untrusted",
		URL:     server.URL,
		Client:  untrusted,
		Handler: &captureHandler{},
	}).PullOnce(context.Background()); err == nil {
		t.Fatal("expected TLS verification failure without trusted CA")
	}
}

func TestPullMutualTLS(t *testing.T) {
	server, pki := startTLSServer(t, `{"time":"2026-12-18T10:00:00Z","source":"host-001"}`, true)

	withoutCert, err := NewClientWithTLS(2*time.Second, TLSOptions{CAFile: pki.CAFile})
	if err != nil {
		t.Fatalf("new mtls client without cert: %v", err)
	}
	if _, err := (&Source{
		ID:      "pull-no-client-cert",
		URL:     server.URL,
		Client:  withoutCert,
		Handler: &captureHandler{},
	}).PullOnce(context.Background()); err == nil {
		t.Fatal("expected mTLS failure without client certificate")
	}

	withCert, err := NewClientWithTLS(2*time.Second, TLSOptions{
		CAFile:         pki.CAFile,
		ClientCertFile: pki.ClientCertFile,
		ClientKeyFile:  pki.ClientKeyFile,
	})
	if err != nil {
		t.Fatalf("new mtls client: %v", err)
	}
	handler := &captureHandler{}
	count, err := (&Source{
		ID:         "pull-mtls",
		URL:        server.URL,
		Client:     withCert,
		RequireTLS: true,
		Handler:    handler,
	}).PullOnce(context.Background())
	if err != nil {
		t.Fatalf("pull over mtls: %v", err)
	}
	if count != 1 || len(handler.payloads()) != 1 {
		t.Fatalf("count=%d payloads=%v", count, handler.payloads())
	}
}

func TestNewClientWithTLSRejectsInvalidFiles(t *testing.T) {
	dir := t.TempDir()
	pki, err := testpki.Generate(dir, "127.0.0.1")
	if err != nil {
		t.Fatalf("generate pki: %v", err)
	}
	if _, err := NewClientWithTLS(time.Second, TLSOptions{CAFile: filepath.Join(dir, "missing-ca.pem")}); err == nil {
		t.Fatal("expected missing CA error")
	}
	if _, err := NewClientWithTLS(time.Second, TLSOptions{CAFile: pki.CAFile, ClientCertFile: pki.ClientCertFile}); err == nil {
		t.Fatal("expected client cert/key pair error")
	}
	if _, err := NewClientWithTLS(time.Second, TLSOptions{
		ClientCertFile: filepath.Join(dir, "missing-client.pem"),
		ClientKeyFile:  pki.ClientKeyFile,
	}); err == nil {
		t.Fatal("expected invalid client cert error")
	}
}

func TestValidateRequiresHTTPSWhenTLSMandatory(t *testing.T) {
	httpSource := &Source{ID: "pull-http", URL: "http://example.test/records", Handler: &captureHandler{}, RequireTLS: true}
	if err := httpSource.Validate(); err == nil {
		t.Fatal("expected error for http URL when RequireTLS=true")
	}
	httpsSource := &Source{ID: "pull-https", URL: "https://example.test/records", Handler: &captureHandler{}, RequireTLS: true}
	if err := httpsSource.Validate(); err != nil {
		t.Fatalf("https URL should validate: %v", err)
	}
}
