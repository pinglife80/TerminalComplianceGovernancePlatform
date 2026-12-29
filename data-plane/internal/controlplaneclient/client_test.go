package controlplaneclient

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// FR-GOV-03/NFR-SEC-01：机器身份 API Key 从环境变量或 Secret 文件读取，空文件与缺失文件 fail-closed。
func TestLoadAPIKeyFromEnvAndFile(t *testing.T) {
	key, err := LoadAPIKey(Config{APIKey: "tcgp_ak_env", APIKeyFile: "/not/exist"})
	if err != nil || key != "tcgp_ak_env" {
		t.Fatalf("环境变量 API Key 优先: key=%q err=%v", key, err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "api-key")
	if err := os.WriteFile(path, []byte("  tcgp_ak_file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	key, err = LoadAPIKey(Config{APIKeyFile: path})
	if err != nil || key != "tcgp_ak_file" {
		t.Fatalf("文件 API Key 读取错误: key=%q err=%v", key, err)
	}
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAPIKey(Config{APIKeyFile: empty}); err == nil {
		t.Fatalf("空 API Key 文件应失败")
	}
	none, err := LoadAPIKey(Config{})
	if err != nil || none != "" {
		t.Fatalf("未配置 API Key 应返回空串: key=%q err=%v", none, err)
	}
}

// FR-GOV-03/NFR-SEC-01：mTLS 配置不完整必须失败，完整 CA/客户端证书时构造 TLS 客户端。
func TestHTTPClientMTLSConfigAndApplyAPIKey(t *testing.T) {
	client, err := HTTPClient(Config{}, time.Second)
	if err != nil || client == nil || client.Transport != nil {
		t.Fatalf("未配置 TLS 时应返回明文客户端: client=%+v err=%v", client, err)
	}
	if _, err := HTTPClient(Config{CAFile: "ca"}, time.Second); err == nil {
		t.Fatalf("缺少客户端证书/私钥应 fail-closed")
	}
	dir := t.TempDir()
	caFile, certFile, keyFile := writeTestPKI(t, dir)
	client, err = HTTPClient(Config{CAFile: caFile, ClientCertFile: certFile, ClientKeyFile: keyFile}, time.Second)
	if err != nil || client == nil || client.Transport == nil {
		t.Fatalf("完整 mTLS 配置构造失败: err=%v", err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.TLSClientConfig == nil || len(transport.TLSClientConfig.Certificates) != 1 {
		t.Fatalf("mTLS 客户端未加载客户端证书: %+v", client.Transport)
	}
	if transport.TLSClientConfig.MinVersion < 0x0303 {
		t.Fatalf("mTLS 最低版本不得低于 TLS 1.2: %x", transport.TLSClientConfig.MinVersion)
	}
	request, err := http.NewRequest(http.MethodGet, "https://control-plane:8443/api/v1/rules:desired-state", nil)
	if err != nil {
		t.Fatal(err)
	}
	ApplyAPIKey(request, "tcgp_ak_test")
	if got := request.Header.Get("X-Api-Key"); got != "tcgp_ak_test" {
		t.Fatalf("未注入 X-Api-Key: %q", got)
	}
}

func writeTestPKI(t *testing.T, dir string) (string, string, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "control-plane-test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	caFile := filepath.Join(dir, "ca.crt")
	certFile := filepath.Join(dir, "client.crt")
	keyFile := filepath.Join(dir, "client.key")
	for path, data := range map[string][]byte{caFile: certPEM, certFile: certPEM, keyFile: keyPEM} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return caFile, certFile, keyFile
}
