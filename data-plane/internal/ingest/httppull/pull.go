// Package httppull 实现基于 HTTP 的 Pull 采集。
package httppull

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/observability"
)

const defaultMaxBodyBytes = 4 << 20

// TLSOptions 配置 HTTP Pull 传输加密；证书与私钥通过文件（Secret 挂载）注入。
// 不支持跳过证书校验；ClientCertFile/ClientKeyFile 必须成对提供以启用 mTLS。
type TLSOptions struct {
	CAFile         string
	ClientCertFile string
	ClientKeyFile  string
}

// Source 周期性拉取一个 HTTP 端点并逐条投递原始记录。
type Source struct {
	ID           string
	URL          string
	Interval     time.Duration
	Client       *http.Client
	Headers      map[string]string
	Handler      ingest.Handler
	MaxBodyBytes int64
	RequireTLS   bool
	Now          func() time.Time
	OnError      func(error)
}

// NewClient 构造禁止重定向的客户端，避免把采集请求引向未授权地址。
func NewClient(timeout time.Duration) *http.Client {
	client, _ := NewClientWithTLS(timeout, TLSOptions{})
	return client
}

// NewClientWithTLS 构造带自定义 CA / 可选 mTLS 的客户端；证书配置错误时返回错误。
func NewClientWithTLS(timeout time.Duration, options TLSOptions) (*http.Client, error) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	tlsConfig, err := buildTLSConfig(options)
	if err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if tlsConfig != nil {
		transport.TLSClientConfig = tlsConfig
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("http pull: redirect not allowed")
		},
	}, nil
}

func buildTLSConfig(options TLSOptions) (*tls.Config, error) {
	if options.CAFile == "" && options.ClientCertFile == "" && options.ClientKeyFile == "" {
		return nil, nil
	}
	// NFR-SEC-01 / G-11：外部链路最低 TLS 1.3，不再默认允许 TLS 1.2 降级。
	config := &tls.Config{MinVersion: tls.VersionTLS13}
	if options.CAFile != "" {
		// lgtm[go/path-injection] CA 路径来自受信任的运维配置，不来自请求输入。
		caPEM, err := os.ReadFile(options.CAFile)
		if err != nil {
			return nil, fmt.Errorf("http pull tls: read CA: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf("http pull tls: CA contains no valid certificates")
		}
		config.RootCAs = pool
	}
	if (options.ClientCertFile == "") != (options.ClientKeyFile == "") {
		return nil, fmt.Errorf("http pull tls: client cert and key must be provided together")
	}
	if options.ClientCertFile != "" {
		certificate, err := tls.LoadX509KeyPair(options.ClientCertFile, options.ClientKeyFile)
		if err != nil {
			return nil, fmt.Errorf("http pull tls: load client certificate: %w", err)
		}
		config.Certificates = []tls.Certificate{certificate}
	}
	return config, nil
}

func (s *Source) Validate() error {
	if s.Handler == nil {
		return errors.New("http pull: handler is nil")
	}
	if strings.TrimSpace(s.URL) == "" {
		return errors.New("http pull: url is empty")
	}
	target, err := url.Parse(s.URL)
	if err != nil {
		return fmt.Errorf("http pull: invalid url: %w", err)
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return fmt.Errorf("http pull: unsupported scheme %q", target.Scheme)
	}
	if s.RequireTLS && target.Scheme != "https" {
		return errors.New("http pull: https is required when TLS is mandatory")
	}
	if target.Host == "" {
		return errors.New("http pull: url host is empty")
	}
	return nil
}

// Run 立即拉取一次，随后按 Interval 周期执行；单次失败通过 OnError 上报并继续。
func (s *Source) Run(ctx context.Context) error {
	if err := s.Validate(); err != nil {
		return err
	}
	interval := s.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			if _, err := s.PullOnce(ctx); err != nil && ctx.Err() == nil && s.OnError != nil {
				s.OnError(err)
			}
			timer.Reset(interval)
		}
	}
}

// PullOnce 执行一次拉取并返回投递的记录数。
func (s *Source) PullOnce(ctx context.Context) (int, error) {
	if err := s.Validate(); err != nil {
		return 0, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return 0, fmt.Errorf("http pull: build request: %w", err)
	}
	for key, value := range s.Headers {
		request.Header.Set(key, value)
	}
	traceID := observability.TraceID(ctx)
	if traceID == "" {
		traceID = observability.NewTraceID()
	}
	observability.InjectHTTP(request.Header, traceID)
	client := s.Client
	if client == nil {
		client = NewClient(10 * time.Second)
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, fmt.Errorf("http pull: request failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return 0, fmt.Errorf("http pull: unexpected status %d", response.StatusCode)
	}
	body, err := readLimited(response.Body, s.maxBodyBytes())
	if err != nil {
		return 0, err
	}
	return s.dispatch(ctx, body, traceID)
}

func (s *Source) dispatch(ctx context.Context, body []byte, traceID string) (int, error) {
	delivered := 0
	for _, record := range splitRecords(body) {
		if len(bytes.TrimSpace(record)) == 0 {
			continue
		}
		raw := ingest.RawEvent{
			EventID:    recordEventID(s.ID, record),
			SourceID:   s.ID,
			SourceType: ingest.SourceTypeHTTPPull,
			Protocol:   "http",
			ReceivedAt: s.now(),
			TraceID:    traceID,
			Payload:    record,
		}
		if _, err := s.Handler.Handle(ctx, raw); err != nil {
			if ctx.Err() != nil {
				return delivered, ctx.Err()
			}
			// 单条失败已由管道写入死信，继续处理同一批次的其余记录。
		}
		delivered++
	}
	return delivered, nil
}

func recordEventID(sourceID string, record []byte) string {
	var object map[string]json.RawMessage
	if json.Unmarshal(record, &object) == nil {
		for _, key := range []string{"event_id", "eventId"} {
			var eventID string
			if raw, ok := object[key]; ok && json.Unmarshal(raw, &eventID) == nil {
				if eventID = strings.TrimSpace(eventID); eventID != "" && len(eventID) <= 128 {
					return eventID
				}
			}
		}
	}
	return ingest.StableEventID(sourceID, record)
}

// splitRecords 兼容 JSON 数组、{records|events|data: []} 包装、单对象与 NDJSON。
func splitRecords(body []byte) [][]byte {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil
	}
	var array []json.RawMessage
	if json.Unmarshal(trimmed, &array) == nil {
		return copyRecords(array)
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(trimmed, &object) == nil {
		for _, key := range []string{"records", "events", "data"} {
			if raw, ok := object[key]; ok {
				var nested []json.RawMessage
				if json.Unmarshal(raw, &nested) == nil {
					return copyRecords(nested)
				}
			}
		}
		return [][]byte{append([]byte(nil), trimmed...)}
	}
	lines := bytes.Split(trimmed, []byte("\n"))
	records := make([][]byte, 0, len(lines))
	for _, line := range lines {
		if line = bytes.TrimSpace(line); len(line) > 0 {
			records = append(records, append([]byte(nil), line...))
		}
	}
	return records
}

func copyRecords(messages []json.RawMessage) [][]byte {
	records := make([][]byte, 0, len(messages))
	for _, message := range messages {
		records = append(records, append([]byte(nil), message...))
	}
	return records
}

func readLimited(reader io.Reader, maxBytes int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("http pull: read body: %w", err)
	}
	if int64(len(body)) > maxBytes {
		return nil, fmt.Errorf("http pull: body exceeds %d bytes", maxBytes)
	}
	return body, nil
}

func (s *Source) maxBodyBytes() int64 {
	if s.MaxBodyBytes > 0 {
		return s.MaxBodyBytes
	}
	return defaultMaxBodyBytes
}

func (s *Source) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}
