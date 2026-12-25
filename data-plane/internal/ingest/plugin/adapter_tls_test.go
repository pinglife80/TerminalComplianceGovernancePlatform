package plugin

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest/beats"
	"github.com/tcgp/data-plane/internal/testpki"
)

func TestParseAdapterTLSConfigValidation_STD_ING_03(t *testing.T) {
	dir := t.TempDir()
	bundle, err := testpki.Generate(dir, "127.0.0.1")
	if err != nil {
		t.Fatalf("generate test pki: %v", err)
	}
	const token = "adapter-tls-token-0123456789"
	parsers := map[string]func(map[string]any) error{
		"webhook": func(cfg map[string]any) error {
			return NewWebhookPlugin(nil).Initialize(cfg)
		},
		"prometheus_write": func(cfg map[string]any) error {
			return NewPrometheusWritePlugin(nil).Initialize(cfg)
		},
		"otel_http": func(cfg map[string]any) error {
			return NewOTelHTTPPlugin(nil).Initialize(cfg)
		},
		"influx_write": func(cfg map[string]any) error {
			return NewInfluxWritePlugin(nil).Initialize(cfg)
		},
		"fluent_forward": func(cfg map[string]any) error {
			return NewFluentForwardPlugin(nil).Initialize(cfg)
		},
		"beats": func(cfg map[string]any) error {
			return NewBeatsPlugin(nil).Initialize(cfg)
		},
	}
	base := map[string]func() map[string]any{
		"webhook": func() map[string]any {
			return map[string]any{"addr": "127.0.0.1:0", "token": token}
		},
		"prometheus_write": func() map[string]any {
			return map[string]any{"addr": "127.0.0.1:0", "token": token}
		},
		"otel_http": func() map[string]any {
			return map[string]any{"addr": "127.0.0.1:0", "token": token}
		},
		"influx_write": func() map[string]any {
			return map[string]any{"addr": "127.0.0.1:0", "token": token}
		},
		"fluent_forward": func() map[string]any {
			return map[string]any{"addr": "127.0.0.1:0"}
		},
		"beats": func() map[string]any {
			return map[string]any{"addr": "127.0.0.1:0"}
		},
	}
	for name, parse := range parsers {
		valid := base[name]()
		valid["tlsCertFile"] = bundle.ServerCertFile
		valid["tlsKeyFile"] = bundle.ServerKeyFile
		valid["tlsClientCAFile"] = bundle.CAFile
		if err := parse(valid); err != nil {
			t.Fatalf("%s: valid TLS config must parse: %v", name, err)
		}
		disabled := base[name]()
		if err := parse(disabled); err != nil {
			t.Fatalf("%s: disabled TLS config must keep working: %v", name, err)
		}
		certOnly := base[name]()
		certOnly["tlsCertFile"] = bundle.ServerCertFile
		if err := parse(certOnly); err == nil {
			t.Fatalf("%s: certificate without key must fail", name)
		}
		caOnly := base[name]()
		caOnly["tlsClientCAFile"] = bundle.CAFile
		if err := parse(caOnly); err == nil {
			t.Fatalf("%s: client CA without certificate must fail", name)
		}
		badCA := base[name]()
		badCA["tlsCertFile"] = bundle.ServerCertFile
		badCA["tlsKeyFile"] = bundle.ServerKeyFile
		badCA["tlsClientCAFile"] = filepath.Join(dir, "missing-ca.pem")
		if err := parse(badCA); err == nil {
			t.Fatalf("%s: missing client CA must fail", name)
		}
	}
}

// STD-ING-03：TLS 证书/私钥/客户端 CA 路径只能来自启动配置，运行期热更新必须拒绝修改路径，
// 未携带 TLS 字段的合法更新保留原有 TLS 配置。
func TestAdapterUpdateConfigRejectsTLSPathChanges_STD_ING_03(t *testing.T) {
	dir := t.TempDir()
	bundle, err := testpki.Generate(dir, "127.0.0.1")
	if err != nil {
		t.Fatalf("generate test pki: %v", err)
	}
	otherDir := t.TempDir()
	otherBundle, err := testpki.Generate(otherDir, "127.0.0.1")
	if err != nil {
		t.Fatalf("generate other pki: %v", err)
	}
	const token = "adapter-tls-token-0123456789"
	factories := map[string]func() Plugin{
		"webhook":          func() Plugin { return NewWebhookPlugin(nil) },
		"prometheus_write": func() Plugin { return NewPrometheusWritePlugin(nil) },
		"otel_http":        func() Plugin { return NewOTelHTTPPlugin(nil) },
		"influx_write":     func() Plugin { return NewInfluxWritePlugin(nil) },
		"fluent_forward":   func() Plugin { return NewFluentForwardPlugin(nil) },
		"beats":            func() Plugin { return NewBeatsPlugin(nil) },
	}
	base := map[string]func() map[string]any{
		"webhook":          func() map[string]any { return map[string]any{"addr": "127.0.0.1:0", "token": token} },
		"prometheus_write": func() map[string]any { return map[string]any{"addr": "127.0.0.1:0", "token": token} },
		"otel_http":        func() map[string]any { return map[string]any{"addr": "127.0.0.1:0", "token": token} },
		"influx_write":     func() map[string]any { return map[string]any{"addr": "127.0.0.1:0", "token": token} },
		"fluent_forward":   func() map[string]any { return map[string]any{"addr": "127.0.0.1:0"} },
		"beats":            func() map[string]any { return map[string]any{"addr": "127.0.0.1:0"} },
	}
	for name, factory := range factories {
		instance := factory()
		initial := base[name]()
		initial["tlsCertFile"] = bundle.ServerCertFile
		initial["tlsKeyFile"] = bundle.ServerKeyFile
		initial["tlsClientCAFile"] = bundle.CAFile
		if err := instance.Initialize(initial); err != nil {
			t.Fatalf("%s: initialize TLS plugin: %v", name, err)
		}
		attempt := base[name]()
		attempt["tlsCertFile"] = otherBundle.ServerCertFile
		attempt["tlsKeyFile"] = otherBundle.ServerKeyFile
		attempt["tlsClientCAFile"] = otherBundle.CAFile
		if err := instance.UpdateConfig(attempt); err == nil {
			t.Fatalf("%s: runtime TLS path change must be rejected", name)
		}
		if err := instance.UpdateConfig(base[name]()); err != nil {
			t.Fatalf("%s: runtime update without TLS keys must succeed: %v", name, err)
		}
		if got := adapterTLSForTest(instance); got.ClientCAFile != bundle.CAFile || got.CertFile != bundle.ServerCertFile {
			t.Fatalf("%s: runtime update must preserve startup TLS config, got %+v", name, got)
		}
	}
}

func adapterTLSForTest(instance Plugin) adapterTLSConfig {
	switch p := instance.(type) {
	case *WebhookPlugin:
		return p.cfg.TLS
	case *PrometheusWritePlugin:
		return p.cfg.TLS
	case *OTelHTTPPlugin:
		return p.cfg.TLS
	case *InfluxWritePlugin:
		return p.cfg.TLS
	case *FluentForwardPlugin:
		return p.cfg.TLS
	case *BeatsPlugin:
		return p.cfg.TLS
	default:
		return adapterTLSConfig{}
	}
}

func newHTTPClientWithPKI(bundle testpki.Bundle) *http.Client {
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(mustReadFile(bundle.CAFile))
	return &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{
			RootCAs:      pool,
			Certificates: []tls.Certificate{bundle.ClientCert},
			MinVersion:   tls.VersionTLS12,
		}},
	}
}

func mustReadFile(path string) []byte {
	data, _ := os.ReadFile(path)
	return data
}

func TestWebhookPluginTLSMTLSAndHotReload_STD_ING_03(t *testing.T) {
	dir := t.TempDir()
	bundle, err := testpki.Generate(dir, "127.0.0.1")
	if err != nil {
		t.Fatalf("generate test pki: %v", err)
	}
	addr := freeTCPAddr(t)
	const token = "webhook-tls-token-0123456789"
	handler := &capturePluginHandler{}
	instance := NewWebhookPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "token": token, "sourceId": "webhook-tls",
		"tlsCertFile": bundle.ServerCertFile, "tlsKeyFile": bundle.ServerKeyFile,
		"tlsClientCAFile": bundle.CAFile,
	}); err != nil {
		t.Fatalf("initialize webhook TLS plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("webhook plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("webhook plugin did not stop after cancel")
		}
	}()
	url := "https://" + addr + "/api/v1/ingest/webhook"
	client := newHTTPClientWithPKI(bundle)
	post := func(c *http.Client) (*http.Response, []byte) {
		request, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader([]byte(`{"message":"tls event","hostname":"edge-tls"}`)))
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := c.Do(request)
		if err != nil {
			t.Fatalf("post webhook over TLS: %v", err)
		}
		payload, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		return response, payload
	}
	waitForCondition(t, 3*time.Second, func() bool {
		request, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader([]byte(`{"message":"probe"}`)))
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := client.Do(request)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		return response.StatusCode == http.StatusAccepted
	}, "webhook TLS listener did not become ready")
	before := handler.count()
	response, payload := post(client)
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("TLS mTLS post status=%d body=%s", response.StatusCode, payload)
	}
	if handler.count() <= before {
		t.Fatal("TLS mTLS webhook request did not emit event")
	}
	// 无客户端证书必须握手失败。
	noClientCert := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs: bundle.CAPool, MinVersion: tls.VersionTLS12,
	}}}
	request, _ := http.NewRequest(http.MethodPost, url, stringsReader(`{"message":"no cert"}`))
	request.Header.Set("Authorization", "Bearer "+token)
	if _, err := noClientCert.Do(request); err == nil {
		t.Fatal("mTLS listener must reject client without certificate")
	}
	// 明文 HTTP 必须失败。
	plainResponse, err := (&http.Client{Timeout: 2 * time.Second}).Post(url, "application/json", bytes.NewReader([]byte(`{}`)))
	if err == nil {
		_ = plainResponse.Body.Close()
		t.Fatal("TLS listener must reject plaintext HTTP")
	}

	// 证书热更新：替换为新的服务端证书后，握手应呈现新证书字节。
	oldConn, err := tls.Dial("tcp", addr, &tls.Config{
		RootCAs: bundle.CAPool, Certificates: []tls.Certificate{bundle.ClientCert}, MinVersion: tls.VersionTLS12,
	})
	if err != nil {
		t.Fatalf("tls dial before reload: %v", err)
	}
	oldLeaf := append([]byte(nil), oldConn.ConnectionState().PeerCertificates[0].Raw...)
	_ = oldConn.Close()

	reloadDir := t.TempDir()
	reloaded, err := testpki.Generate(reloadDir, "127.0.0.1")
	if err != nil {
		t.Fatalf("generate reloaded pki: %v", err)
	}
	writeFileWithNewMtime(t, bundle.ServerCertFile, mustReadFile(reloaded.ServerCertFile))
	writeFileWithNewMtime(t, bundle.ServerKeyFile, mustReadFile(reloaded.ServerKeyFile))
	writeFileWithNewMtime(t, bundle.CAFile, mustReadFile(reloaded.CAFile))
	newConn, err := tls.Dial("tcp", addr, &tls.Config{
		RootCAs: reloaded.CAPool, Certificates: []tls.Certificate{reloaded.ClientCert}, MinVersion: tls.VersionTLS12,
	})
	if err != nil {
		t.Fatalf("tls dial after reload: %v", err)
	}
	newLeaf := newConn.ConnectionState().PeerCertificates[0].Raw
	_ = newConn.Close()
	if bytes.Equal(oldLeaf, newLeaf) {
		t.Fatal("server certificate was not hot reloaded")
	}
}

func writeFileWithNewMtime(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func stringsReader(value string) io.Reader { return bytes.NewReader([]byte(value)) }

func TestBeatsPluginTLSMTLS_STD_ING_05(t *testing.T) {
	dir := t.TempDir()
	bundle, err := testpki.Generate(dir, "127.0.0.1")
	if err != nil {
		t.Fatalf("generate test pki: %v", err)
	}
	addr := freeTCPAddr(t)
	handler := &capturePluginHandler{}
	instance := NewBeatsPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "sourceId": "beats-tls", "readTimeout": "2s",
		"tlsCertFile": bundle.ServerCertFile, "tlsKeyFile": bundle.ServerKeyFile,
		"tlsClientCAFile": bundle.CAFile,
	}); err != nil {
		t.Fatalf("initialize beats TLS plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("beats plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("beats plugin did not stop after cancel")
		}
	}()
	waitForCondition(t, 3*time.Second, func() bool {
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		_ = conn.Close()
		return true
	}, "beats TLS listener did not become ready")
	payload := beatsJSON(t, map[string]any{"@timestamp": "2026-12-25T10:00:00Z", "message": "tls beats", "host.name": "edge-tls"})
	var conn *tls.Conn
	waitForCondition(t, 3*time.Second, func() bool {
		client, err := tls.Dial("tcp", addr, &tls.Config{
			RootCAs: bundle.CAPool, Certificates: []tls.Certificate{bundle.ClientCert}, MinVersion: tls.VersionTLS12,
		})
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		conn = client
		return true
	}, "beats TLS dial did not succeed")
	if _, err := conn.Write(append(beatsWindow(0), beatsFrame('J', 1, payload)...)); err != nil {
		t.Fatalf("write beats TLS frame: %v", err)
	}
	expected := beats.EncodeAck(1)
	ack := make([]byte, len(expected))
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.ReadFull(conn, ack); err != nil || !bytes.Equal(ack, expected) {
		t.Fatalf("beats TLS ack mismatch: ack=%x err=%v", ack, err)
	}
	_ = conn.Close()
	waitForCondition(t, 3*time.Second, func() bool { return handler.count() >= 1 }, "beats TLS event not delivered")
	// 无客户端证书必须握手/读取失败（TLS 1.3 下服务端拒绝可能延迟到首次读写）。
	if badConn, err := tls.Dial("tcp", addr, &tls.Config{RootCAs: bundle.CAPool, MinVersion: tls.VersionTLS12}); err == nil {
		_ = badConn.SetDeadline(time.Now().Add(2 * time.Second))
		_, writeErr := badConn.Write(append(beatsWindow(0), beatsFrame('J', 1, payload)...))
		buffer := make([]byte, 1)
		_, readErr := badConn.Read(buffer)
		_ = badConn.Close()
		if writeErr == nil && readErr == nil {
			t.Fatal("beats mTLS listener must reject client without certificate")
		}
	}
}
