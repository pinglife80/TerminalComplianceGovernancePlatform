// Package kafkaauth 构建数据面 Kafka 客户端 TLS 与 SASL 认证配置。
// 生产跨节点/跨域部署必须使用 SASL_SSL；配置缺失或非法时 fail-closed，错误信息不包含口令或私钥。
package kafkaauth

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/segmentio/kafka-go"
	"github.com/segmentio/kafka-go/sasl"
	"github.com/segmentio/kafka-go/sasl/scram"
)

// Settings 来自数据面环境变量/Secret 注入，不在日志或错误中输出敏感值。
type Settings struct {
	SecurityProtocol  string
	SASLMechanism     string
	SASLUsername      string
	SASLPassword      string
	SASLPasswordFile  string
	TLSCAFile         string
	TLSCAPEM          string
	TLSClientCertFile string
	TLSClientKeyFile  string
	TLSServerName     string
}

// Security 是已校验并构造完成的 Kafka 安全配置；零值表示 PLAINTEXT（仅本地/同机兼容）。
type Security struct {
	Protocol string
	TLS      *tls.Config
	SASL     sasl.Mechanism
}

// Build 校验并构建 TLS/SASL 配置；不输出口令、证书私钥或 token。
func Build(settings Settings) (Security, error) {
	protocol := strings.ToUpper(strings.TrimSpace(settings.SecurityProtocol))
	if protocol == "" {
		protocol = "PLAINTEXT"
	}
	switch protocol {
	case "PLAINTEXT":
		return Security{Protocol: protocol}, nil
	case "SSL", "SASL_SSL", "SASL_PLAINTEXT":
	default:
		return Security{}, fmt.Errorf("unsupported KAFKA_SECURITY_PROTOCOL %q (supported: PLAINTEXT, SSL, SASL_SSL, SASL_PLAINTEXT)", settings.SecurityProtocol)
	}

	security := Security{Protocol: protocol}
	if protocol == "SSL" || protocol == "SASL_SSL" {
		tlsConfig, err := buildTLS(settings)
		if err != nil {
			return Security{}, err
		}
		security.TLS = tlsConfig
	}
	if protocol == "SASL_SSL" || protocol == "SASL_PLAINTEXT" {
		mechanism, err := buildSASL(settings)
		if err != nil {
			return Security{}, err
		}
		security.SASL = mechanism
	}
	return security, nil
}

func buildTLS(settings Settings) (*tls.Config, error) {
	caPEM := []byte(strings.TrimSpace(settings.TLSCAPEM))
	if len(caPEM) == 0 && strings.TrimSpace(settings.TLSCAFile) != "" {
		content, err := os.ReadFile(settings.TLSCAFile)
		if err != nil {
			return nil, fmt.Errorf("read KAFKA_TLS_CA_FILE %q: %w", settings.TLSCAFile, err)
		}
		caPEM = content
	}
	if len(caPEM) == 0 {
		return nil, errors.New("KAFKA_TLS_CA_FILE or KAFKA_TLS_CA_PEM is required when Kafka TLS is enabled")
	}
	if !strings.Contains(string(caPEM), "BEGIN CERTIFICATE") {
		if decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(caPEM))); err == nil &&
			strings.Contains(string(decoded), "BEGIN CERTIFICATE") {
			caPEM = decoded
		}
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("Kafka TLS CA certificate is invalid (expected PEM certificate)")
	}
	config := &tls.Config{
		RootCAs:    pool,
		MinVersion: tls.VersionTLS12,
		ServerName: strings.TrimSpace(settings.TLSServerName),
	}
	certFile := strings.TrimSpace(settings.TLSClientCertFile)
	keyFile := strings.TrimSpace(settings.TLSClientKeyFile)
	if certFile != "" || keyFile != "" {
		if certFile == "" || keyFile == "" {
			return nil, errors.New("KAFKA_TLS_CLIENT_CERT_FILE and KAFKA_TLS_CLIENT_KEY_FILE must be set together")
		}
		certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, fmt.Errorf("load Kafka TLS client certificate/key: %w", err)
		}
		config.Certificates = []tls.Certificate{certificate}
	}
	return config, nil
}

func buildSASL(settings Settings) (sasl.Mechanism, error) {
	username := strings.TrimSpace(settings.SASLUsername)
	if username == "" {
		return nil, errors.New("KAFKA_SASL_USERNAME is required when Kafka SASL is enabled")
	}
	password := settings.SASLPassword
	if file := strings.TrimSpace(settings.SASLPasswordFile); file != "" {
		content, err := os.ReadFile(file)
		if err != nil {
			// 不把底层读取错误/文件内容拼入返回错误，避免敏感数据进入日志（CodeQL）。
			return nil, errors.New("read KAFKA_SASL_PASSWORD_FILE failed")
		}
		password = strings.TrimSpace(string(content))
	}
	if password == "" {
		return nil, errors.New("Kafka SASL password is required (KAFKA_SASL_PASSWORD_FILE or KAFKA_SASL_PASSWORD)")
	}
	mechanism := strings.ToUpper(strings.TrimSpace(settings.SASLMechanism))
	if mechanism == "" {
		mechanism = "SCRAM-SHA-256"
	}
	switch mechanism {
	case "SCRAM-SHA-256":
		built, err := scram.Mechanism(scram.SHA256, username, password)
		if err != nil {
			// 使用固定错误，避免 SASL 凭据通过错误链进入日志。
			return nil, errors.New("failed to build Kafka SCRAM-SHA-256 mechanism")
		}
		return built, nil
	case "SCRAM-SHA-512":
		built, err := scram.Mechanism(scram.SHA512, username, password)
		if err != nil {
			return nil, errors.New("failed to build Kafka SCRAM-SHA-512 mechanism")
		}
		return built, nil
	default:
		return nil, fmt.Errorf("unsupported KAFKA_SASL_MECHANISM %q (supported: SCRAM-SHA-256, SCRAM-SHA-512)", settings.SASLMechanism)
	}
}

// Transport 返回 kafka-go Writer 使用的 Transport；PLAINTEXT 返回 nil 使用默认配置。
func (s Security) Transport() *kafka.Transport {
	if s.TLS == nil && s.SASL == nil {
		return nil
	}
	return &kafka.Transport{TLS: s.TLS, SASL: s.SASL}
}

// Dialer 返回 kafka-go Reader 使用的 Dialer；PLAINTEXT 返回 nil 使用默认配置。
func (s Security) Dialer() *kafka.Dialer {
	if s.TLS == nil && s.SASL == nil {
		return nil
	}
	return &kafka.Dialer{TLS: s.TLS, SASLMechanism: s.SASL}
}

// String 用于日志/诊断，不包含任何凭据。
func (s Security) String() string {
	if s.SASL != nil {
		return s.Protocol
	}
	if s.TLS != nil {
		return s.Protocol
	}
	return "PLAINTEXT"
}
