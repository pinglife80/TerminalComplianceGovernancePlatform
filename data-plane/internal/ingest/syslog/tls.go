package syslog

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

// TLSServer 接收 RFC5424 over TLS 报文（换行分隔）。证书与私钥只能通过文件注入，
// 不接受跳过证书校验；配置 client CA 时强制验证客户端证书（mTLS）。
type TLSServer struct {
	Addr           string
	SourceID       string
	Handler        ingest.Handler
	TLSConfig      *tls.Config
	Now            func() time.Time
	Logger         *log.Logger
	MaxConnections int
}

// NewTLSConfig 从文件加载服务端证书与私钥；clientCAFile 非空时要求客户端 mTLS。
func NewTLSConfig(certFile, keyFile, clientCAFile string) (*tls.Config, error) {
	if certFile == "" || keyFile == "" {
		return nil, fmt.Errorf("syslog tls: certFile and keyFile are required")
	}
	certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("syslog tls: load server certificate: %w", err)
	}
	config := &tls.Config{
		// NFR-SEC-01 / G-11：Syslog TLS 输入最低 TLS 1.3。
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{certificate},
	}
	if clientCAFile != "" {
		// lgtm[go/path-injection] CA 路径来自受信任的运维配置，不来自请求输入。
		caPEM, err := os.ReadFile(clientCAFile)
		if err != nil {
			return nil, fmt.Errorf("syslog tls: read client CA: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf("syslog tls: client CA contains no valid certificates")
		}
		config.ClientCAs = pool
		config.ClientAuth = tls.RequireAndVerifyClientCert
	}
	return config, nil
}

func (s *TLSServer) ListenAndServe(ctx context.Context) error {
	if s.TLSConfig == nil {
		return fmt.Errorf("syslog tls: TLSConfig is required")
	}
	rawListener, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return fmt.Errorf("syslog tls listen: %w", err)
	}
	limited := ingest.NewLimitedListener(rawListener, s.MaxConnections)
	listener := tls.NewListener(limited, s.TLSConfig.Clone())
	return s.Serve(ctx, listener)
}

func (s *TLSServer) Serve(ctx context.Context, listener net.Listener) error {
	if s.TLSConfig == nil {
		return fmt.Errorf("syslog tls: TLSConfig is required")
	}
	return serveLineListener(ctx, listener, s.SourceID, "rfc5424-tls", s.Handler, s.Now, s.Logger)
}
