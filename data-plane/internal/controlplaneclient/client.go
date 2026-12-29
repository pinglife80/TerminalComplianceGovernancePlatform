// Package controlplaneclient 统一构造访问控制面的内部客户端：
// 机器身份 API Key（X-Api-Key）+ mTLS 客户端证书（FR-GOV-03、NFR-SEC-01、系统设计 §6.1/§8.2/§8.3）。
package controlplaneclient

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// Config 是控制面内部调用的认证与 TLS 配置；APIKey 优先于 APIKeyFile。
type Config struct {
	APIKey         string
	APIKeyFile     string
	CAFile         string
	ClientCertFile string
	ClientKeyFile  string
}

// LoadAPIKey 读取机器身份 API Key（环境变量或 Secret 文件）；未配置时返回空串（仅开发/测试受信头模式）。
func LoadAPIKey(cfg Config) (string, error) {
	if key := strings.TrimSpace(cfg.APIKey); key != "" {
		return key, nil
	}
	path := strings.TrimSpace(cfg.APIKeyFile)
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("control-plane api key file: %w", err)
	}
	key := strings.TrimSpace(string(data))
	if key == "" {
		return "", errors.New("control-plane api key file is empty")
	}
	return key, nil
}

// HTTPClient 构造带 mTLS 传输配置的控制面客户端；配置了任一 TLS 路径时必须完整提供 CA 与客户端证书。
func HTTPClient(cfg Config, timeout time.Duration) (*http.Client, error) {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	caFile := strings.TrimSpace(cfg.CAFile)
	certFile := strings.TrimSpace(cfg.ClientCertFile)
	keyFile := strings.TrimSpace(cfg.ClientKeyFile)
	if caFile == "" && certFile == "" && keyFile == "" {
		return &http.Client{Timeout: timeout}, nil
	}
	if caFile == "" || certFile == "" || keyFile == "" {
		return nil, errors.New("control-plane mTLS requires CA, client certificate and client key files")
	}
	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read control-plane CA: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("control-plane CA file has no valid certificate: %s", caFile)
	}
	certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("load control-plane client certificate: %w", err)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{
		MinVersion:   tls.VersionTLS12,
		RootCAs:      roots,
		Certificates: []tls.Certificate{certificate},
	}
	return &http.Client{Timeout: timeout, Transport: transport}, nil
}

// ApplyAPIKey 在请求上注入 X-Api-Key；未配置密钥时保持开发/测试受信头模式不变。
func ApplyAPIKey(request *http.Request, apiKey string) {
	if key := strings.TrimSpace(apiKey); key != "" {
		request.Header.Set("X-Api-Key", key)
	}
}
