package plugin

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
)

// adapterTLSConfig 是 HTTP/TCP 采集适配器可选的进程内 TLS/mTLS 配置。
// 默认关闭；启用时必须同时提供证书与私钥，配置 client CA 时强制校验客户端证书（mTLS）。
type adapterTLSConfig struct {
	CertFile     string
	KeyFile      string
	ClientCAFile string
}

func parseAdapterTLSConfig(cfg map[string]any, pluginName string) (adapterTLSConfig, error) {
	var config adapterTLSConfig
	var err error
	if config.CertFile, err = configString(cfg, "tlsCertFile", ""); err != nil {
		return config, fmt.Errorf("%s plugin: %w", pluginName, err)
	}
	if config.KeyFile, err = configString(cfg, "tlsKeyFile", ""); err != nil {
		return config, fmt.Errorf("%s plugin: %w", pluginName, err)
	}
	if config.ClientCAFile, err = configString(cfg, "tlsClientCAFile", ""); err != nil {
		return config, fmt.Errorf("%s plugin: %w", pluginName, err)
	}
	if config.Enabled() {
		if err := config.Validate(); err != nil {
			return config, fmt.Errorf("%s plugin: %w", pluginName, err)
		}
	}
	return config, nil
}

func (config adapterTLSConfig) Enabled() bool {
	return config.CertFile != "" || config.KeyFile != "" || config.ClientCAFile != ""
}

func (config adapterTLSConfig) Validate() error {
	if config.CertFile == "" || config.KeyFile == "" {
		return errors.New("tlsCertFile and tlsKeyFile are required together")
	}
	// lgtm[go/path-injection] 证书路径来自受信任的运维配置，不来自请求输入。
	if _, err := tls.LoadX509KeyPair(config.CertFile, config.KeyFile); err != nil {
		return fmt.Errorf("load TLS server certificate: %w", err)
	}
	if config.ClientCAFile != "" {
		// lgtm[go/path-injection] CA 路径来自受信任的运维配置，不来自请求输入。
		caPEM, err := os.ReadFile(config.ClientCAFile)
		if err != nil {
			return fmt.Errorf("read TLS client CA: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return errors.New("TLS client CA contains no valid certificates")
		}
	}
	return nil
}

type tlsSnapshot struct {
	signature string
	cert      tls.Certificate
	clientCA  *x509.CertPool
}

type tlsReloader struct {
	config adapterTLSConfig
	logger *log.Logger

	mu       sync.Mutex
	snapshot tlsSnapshot
}

func (config adapterTLSConfig) ServerConfig(logger *log.Logger) (*tls.Config, error) {
	if !config.Enabled() {
		return nil, nil
	}
	if logger == nil {
		logger = log.Default()
	}
	reloader := &tlsReloader{config: config, logger: logger}
	snapshot, err := reloader.load()
	if err != nil {
		return nil, err
	}
	reloader.snapshot = snapshot
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			return reloader.clientConfig()
		},
	}, nil
}

func (reloader *tlsReloader) load() (tlsSnapshot, error) {
	// lgtm[go/path-injection] 证书路径来自受信任的运维配置，不来自请求输入。
	certFileInfo, err := os.Stat(reloader.config.CertFile)
	if err != nil {
		return tlsSnapshot{}, fmt.Errorf("stat TLS certificate: %w", err)
	}
	// lgtm[go/path-injection] 证书路径来自受信任的运维配置，不来自请求输入。
	keyFileInfo, err := os.Stat(reloader.config.KeyFile)
	if err != nil {
		return tlsSnapshot{}, fmt.Errorf("stat TLS key: %w", err)
	}
	// lgtm[go/path-injection] 证书路径来自受信任的运维配置，不来自请求输入。
	certificate, err := tls.LoadX509KeyPair(reloader.config.CertFile, reloader.config.KeyFile)
	if err != nil {
		return tlsSnapshot{}, fmt.Errorf("load TLS server certificate: %w", err)
	}
	signature := fmt.Sprintf("%d:%d|%d:%d", certFileInfo.ModTime().UnixNano(), certFileInfo.Size(),
		keyFileInfo.ModTime().UnixNano(), keyFileInfo.Size())
	var pool *x509.CertPool
	if reloader.config.ClientCAFile != "" {
		// lgtm[go/path-injection] CA 路径来自受信任的运维配置，不来自请求输入。
		caInfo, err := os.Stat(reloader.config.ClientCAFile)
		if err != nil {
			return tlsSnapshot{}, fmt.Errorf("stat TLS client CA: %w", err)
		}
		// lgtm[go/path-injection] CA 路径来自受信任的运维配置，不来自请求输入。
		caPEM, err := os.ReadFile(reloader.config.ClientCAFile)
		if err != nil {
			return tlsSnapshot{}, fmt.Errorf("read TLS client CA: %w", err)
		}
		pool = x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return tlsSnapshot{}, errors.New("TLS client CA contains no valid certificates")
		}
		signature += fmt.Sprintf("|%d:%d", caInfo.ModTime().UnixNano(), caInfo.Size())
	}
	return tlsSnapshot{signature: signature, cert: certificate, clientCA: pool}, nil
}

func (reloader *tlsReloader) clientConfig() (*tls.Config, error) {
	reloader.mu.Lock()
	defer reloader.mu.Unlock()
	// lgtm[go/path-injection] 证书路径来自受信任的运维配置，不来自请求输入。
	certInfo, err := os.Stat(reloader.config.CertFile)
	if err != nil {
		return nil, fmt.Errorf("stat TLS certificate: %w", err)
	}
	// lgtm[go/path-injection] 证书路径来自受信任的运维配置，不来自请求输入。
	keyInfo, err := os.Stat(reloader.config.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("stat TLS key: %w", err)
	}
	signature := fmt.Sprintf("%d:%d|%d:%d", certInfo.ModTime().UnixNano(), certInfo.Size(),
		keyInfo.ModTime().UnixNano(), keyInfo.Size())
	if reloader.config.ClientCAFile != "" {
		// lgtm[go/path-injection] CA 路径来自受信任的运维配置，不来自请求输入。
		caInfo, err := os.Stat(reloader.config.ClientCAFile)
		if err != nil {
			return nil, fmt.Errorf("stat TLS client CA: %w", err)
		}
		signature += fmt.Sprintf("|%d:%d", caInfo.ModTime().UnixNano(), caInfo.Size())
	}
	if signature != reloader.snapshot.signature {
		snapshot, err := reloader.load()
		if err != nil {
			if reloader.logger != nil {
				reloader.logger.Printf("adapter TLS reload failed (keeping previous certificate): %v", err)
			}
			// 运行期新证书非法时保留上一份有效证书，避免误配置中断已配置客户端；
			// 启动期非法证书仍由 Validate/ServerConfig 直接 fail-closed 拒绝。
		} else {
			reloader.snapshot = snapshot
		}
	}
	config := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{reloader.snapshot.cert},
	}
	if reloader.snapshot.clientCA != nil {
		config.ClientCAs = reloader.snapshot.clientCA
		config.ClientAuth = tls.RequireAndVerifyClientCert
	}
	return config, nil
}
