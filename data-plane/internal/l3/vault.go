package l3

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultVaultTransitMount   = "transit"
	defaultVaultTimeout        = 5 * time.Second
	maxVaultKeyNameBytes       = 128
	maxVaultResponseBytes      = 1 << 20
	maxVaultErrorMessageBytes  = 256
	maxVaultTokenFileBytes     = 16 << 10
	vaultCiphertextVersionMark = "vault:v"
)

// VaultOptions 配置 HashiCorp Vault Transit 引擎 KMS 适配器。
// KEK 只存在于 Vault，应用仅持有 key 名称与短期令牌；令牌不得写入日志或错误。
type VaultOptions struct {
	Addr           string
	Token          string
	TokenFile      string
	Namespace      string
	TransitMount   string
	KeyPrefix      string
	CAFile         string
	ClientCertFile string
	ClientKeyFile  string
	Timeout        time.Duration
}

// VaultKMS 通过 Vault Transit HTTP API 实现 KMS 接口。
// 密钥版本由 Vault 管理，历史版本在 Vault 保留窗口内可解封以支持懒重加密。
type VaultKMS struct {
	baseURL   string
	token     string
	namespace string
	mount     string
	keyPrefix string
	client    *http.Client
}

var _ KMS = (*VaultKMS)(nil)

// NewVaultKMS 校验配置并构造 Vault Transit KMS 客户端；构造过程不访问网络。
func NewVaultKMS(options VaultOptions) (*VaultKMS, error) {
	addr := strings.TrimSpace(options.Addr)
	if addr == "" {
		return nil, errors.New("l3: L3_VAULT_ADDR is required")
	}
	parsed, err := url.Parse(addr)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, errors.New("l3: L3_VAULT_ADDR must be an absolute URL")
	}
	if parsed.User != nil {
		return nil, errors.New("l3: L3_VAULT_ADDR must not contain credentials")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("l3: L3_VAULT_ADDR must not contain query or fragment")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return nil, fmt.Errorf("l3: unsupported L3_VAULT_ADDR scheme %q", parsed.Scheme)
	}
	if scheme == "http" && !isLoopbackHost(parsed.Hostname()) {
		return nil, errors.New("l3: L3_VAULT_ADDR must use https unless targeting loopback local development")
	}

	token, err := resolveVaultToken(options.Token, options.TokenFile)
	if err != nil {
		return nil, err
	}

	mount := strings.TrimSpace(options.TransitMount)
	if mount == "" {
		mount = defaultVaultTransitMount
	}
	if err := validateVaultName("L3_VAULT_TRANSIT_MOUNT", mount); err != nil {
		return nil, err
	}
	prefix := strings.TrimSpace(options.KeyPrefix)
	if prefix != "" {
		if err := validateVaultName("L3_VAULT_KEY_PREFIX", prefix); err != nil {
			return nil, err
		}
		if len(prefix) >= maxVaultKeyNameBytes {
			return nil, fmt.Errorf("l3: L3_VAULT_KEY_PREFIX must be shorter than %d bytes", maxVaultKeyNameBytes)
		}
	}

	timeout := options.Timeout
	if timeout <= 0 {
		timeout = defaultVaultTimeout
	}
	client, err := newVaultHTTPClient(scheme, options)
	if err != nil {
		return nil, err
	}
	return &VaultKMS{
		baseURL:   strings.TrimRight(parsed.String(), "/"),
		token:     token,
		namespace: strings.TrimSpace(options.Namespace),
		mount:     mount,
		keyPrefix: prefix,
		client:    &http.Client{Timeout: timeout, Transport: client},
	}, nil
}

func resolveVaultToken(token, tokenFile string) (string, error) {
	value := strings.TrimSpace(token)
	if value == "" {
		path := strings.TrimSpace(tokenFile)
		if path == "" {
			return "", errors.New("l3: L3_VAULT_TOKEN or L3_VAULT_TOKEN_FILE is required")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("l3: read L3_VAULT_TOKEN_FILE: %w", err)
		}
		if len(data) > maxVaultTokenFileBytes {
			return "", errors.New("l3: L3_VAULT_TOKEN_FILE is too large")
		}
		value = strings.TrimSpace(string(data))
	}
	if value == "" {
		return "", errors.New("l3: Vault token is empty")
	}
	if len(value) > maxVaultTokenFileBytes {
		return "", errors.New("l3: Vault token is too large")
	}
	return value, nil
}

func newVaultHTTPClient(scheme string, options VaultOptions) (*http.Transport, error) {
	if scheme != "https" {
		if options.CAFile != "" || options.ClientCertFile != "" || options.ClientKeyFile != "" {
			return nil, errors.New("l3: Vault TLS options require an https L3_VAULT_ADDR")
		}
		return http.DefaultTransport.(*http.Transport).Clone(), nil
	}
	// NFR-SEC-01 / G-11：Vault HTTPS 链路最低 TLS 1.3。
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS13}
	if options.CAFile != "" {
		pemData, err := os.ReadFile(options.CAFile)
		if err != nil {
			return nil, fmt.Errorf("l3: read L3_VAULT_TLS_CA_FILE: %w", err)
		}
		roots, err := x509.SystemCertPool()
		if err != nil || roots == nil {
			roots = x509.NewCertPool()
		}
		if !roots.AppendCertsFromPEM(pemData) {
			return nil, errors.New("l3: L3_VAULT_TLS_CA_FILE contains no valid certificate")
		}
		tlsConfig.RootCAs = roots
	}
	if (options.ClientCertFile == "") != (options.ClientKeyFile == "") {
		return nil, errors.New("l3: L3_VAULT_CLIENT_CERT_FILE and L3_VAULT_CLIENT_KEY_FILE must be set together")
	}
	if options.ClientCertFile != "" {
		certificate, err := tls.LoadX509KeyPair(options.ClientCertFile, options.ClientKeyFile)
		if err != nil {
			return nil, fmt.Errorf("l3: load Vault client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{certificate}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = tlsConfig
	return transport, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validateVaultName(field, value string) error {
	if value == "" || len(value) > maxVaultKeyNameBytes {
		return fmt.Errorf("l3: %s must be 1-%d bytes", field, maxVaultKeyNameBytes)
	}
	for _, ch := range value {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.' {
			continue
		}
		return fmt.Errorf("l3: %s contains unsupported character %q", field, ch)
	}
	return nil
}

func (v *VaultKMS) keyName(keyID string) (string, error) {
	keyID = strings.TrimSpace(keyID)
	if keyID == "" {
		return "", errors.New("l3: KMS key id is required")
	}
	name := v.keyPrefix + keyID
	if err := validateVaultName("KMS key name", name); err != nil {
		return "", err
	}
	return name, nil
}

// WrapDEK 调用 Vault Transit encrypt 使用当前 KEK 版本封装一次性 DEK。
func (v *VaultKMS) WrapDEK(ctx context.Context, keyID string, dek []byte) (WrappedDEK, error) {
	if len(dek) != 32 {
		return WrappedDEK{}, errors.New("l3: DEK must be 32 bytes")
	}
	name, err := v.keyName(keyID)
	if err != nil {
		return WrappedDEK{}, err
	}
	payload := struct {
		Plaintext string `json:"plaintext"`
	}{Plaintext: base64.StdEncoding.EncodeToString(dek)}
	var response struct {
		Data struct {
			Ciphertext string `json:"ciphertext"`
			KeyVersion int    `json:"key_version"`
		} `json:"data"`
	}
	path := fmt.Sprintf("/v1/%s/encrypt/%s", url.PathEscape(v.mount), url.PathEscape(name))
	if err := v.doJSON(ctx, http.MethodPost, path, payload, &response); err != nil {
		return WrappedDEK{}, mapVaultWriteError("encrypt", err)
	}
	if response.Data.Ciphertext == "" {
		return WrappedDEK{}, fmt.Errorf("%w: vault encrypt response missing ciphertext", ErrKMSUnavailable)
	}
	version, err := parseVaultCiphertextVersion(response.Data.Ciphertext)
	if err != nil {
		return WrappedDEK{}, fmt.Errorf("%w: vault encrypt response has invalid ciphertext", ErrKMSUnavailable)
	}
	if response.Data.KeyVersion > 0 && response.Data.KeyVersion != version {
		return WrappedDEK{}, fmt.Errorf("%w: vault encrypt response key version mismatch", ErrKMSUnavailable)
	}
	ciphertext := []byte(response.Data.Ciphertext)
	if len(ciphertext) > maxWrappedDEKLen {
		return WrappedDEK{}, fmt.Errorf("%w: vault encrypt response too large", ErrKMSUnavailable)
	}
	return WrappedDEK{Version: strconv.Itoa(version), Ciphertext: ciphertext}, nil
}

// UnwrapDEK 调用 Vault Transit decrypt 解封 DEK，并校验密文版本与信封元数据一致。
func (v *VaultKMS) UnwrapDEK(ctx context.Context, keyID, version string, ciphertext []byte) ([]byte, error) {
	name, err := v.keyName(keyID)
	if err != nil {
		return nil, err
	}
	requestedVersion, err := strconv.Atoi(strings.TrimSpace(version))
	if err != nil || requestedVersion <= 0 || len(ciphertext) == 0 {
		return nil, ErrDecrypt
	}
	ciphertextVersion, err := parseVaultCiphertextVersion(string(ciphertext))
	if err != nil || ciphertextVersion != requestedVersion {
		return nil, ErrDecrypt
	}
	payload := struct {
		Ciphertext string `json:"ciphertext"`
	}{Ciphertext: string(ciphertext)}
	var response struct {
		Data struct {
			Plaintext  string `json:"plaintext"`
			KeyVersion int    `json:"key_version"`
		} `json:"data"`
	}
	path := fmt.Sprintf("/v1/%s/decrypt/%s", url.PathEscape(v.mount), url.PathEscape(name))
	if err := v.doJSON(ctx, http.MethodPost, path, payload, &response); err != nil {
		return nil, mapVaultDecryptError(err)
	}
	if response.Data.KeyVersion > 0 && response.Data.KeyVersion != requestedVersion {
		return nil, ErrDecrypt
	}
	dek, err := base64.StdEncoding.DecodeString(response.Data.Plaintext)
	if err != nil || len(dek) != 32 {
		return nil, ErrDecrypt
	}
	return dek, nil
}

// DeriveHMACSalt 通过 Vault Transit hmac 接口以租户主密钥当前版本计算 KDF 盐；
// 租户主密钥不离开 Vault，返回的盐仅在调用方内存中用于索引派生。
func (v *VaultKMS) DeriveHMACSalt(ctx context.Context, tenantMasterKeyID, regionID string) ([]byte, error) {
	return v.DeriveHMACSaltVersion(ctx, tenantMasterKeyID, regionID, "")
}

// DeriveHMACSaltVersion 通过 Vault Transit hmac 接口的 key_version 选项以指定版本计算 KDF 盐；
// version 为空时使用最新版本。轮换双写窗口内旧版本盐仍由 Vault 保留派生，不落库、不导出。
func (v *VaultKMS) DeriveHMACSaltVersion(
	ctx context.Context, tenantMasterKeyID, regionID, version string,
) ([]byte, error) {
	name, err := v.keyName(tenantMasterKeyID)
	if err != nil {
		return nil, err
	}
	region := strings.TrimSpace(regionID)
	if region == "" {
		return nil, errors.New("l3: region id is required")
	}
	requestedVersion := 0
	if raw := strings.TrimSpace(version); raw != "" {
		requestedVersion, err = strconv.Atoi(raw)
		if err != nil || requestedVersion <= 0 {
			return nil, fmt.Errorf("l3: invalid HMAC key version %q", version)
		}
	}
	input := make([]byte, 0, len(hmacSaltLabel)+1+len(region))
	input = append(input, hmacSaltLabel...)
	input = append(input, 0)
	input = append(input, region...)
	payload := struct {
		Input      string `json:"input"`
		Algorithm  string `json:"algorithm"`
		KeyVersion int    `json:"key_version,omitempty"`
	}{
		Input:      base64.StdEncoding.EncodeToString(input),
		Algorithm:  "sha2-256",
		KeyVersion: requestedVersion,
	}
	var response struct {
		Data struct {
			HMAC string `json:"hmac"`
		} `json:"data"`
	}
	path := fmt.Sprintf("/v1/%s/hmac/%s", url.PathEscape(v.mount), url.PathEscape(name))
	if err := v.doJSON(ctx, http.MethodPost, path, payload, &response); err != nil {
		return nil, mapVaultWriteError("hmac", err)
	}
	salt, digestVersion, err := parseVaultHMACValue(response.Data.HMAC)
	if err != nil {
		return nil, fmt.Errorf("%w: vault hmac response invalid", ErrKMSUnavailable)
	}
	if requestedVersion > 0 && digestVersion != requestedVersion {
		return nil, fmt.Errorf("%w: vault hmac response key version mismatch", ErrKMSUnavailable)
	}
	if len(salt) != hmacSaltBytes {
		return nil, fmt.Errorf("%w: vault hmac response has unexpected length", ErrKMSUnavailable)
	}
	return salt, nil
}

// CurrentHMACSaltVersion 查询租户主密钥在 Vault Transit 中的最新版本。
func (v *VaultKMS) CurrentHMACSaltVersion(ctx context.Context, tenantMasterKeyID string) (string, error) {
	return v.CurrentVersion(ctx, tenantMasterKeyID)
}

func parseVaultHMACValue(value string) ([]byte, int, error) {
	parts := strings.SplitN(strings.TrimSpace(value), ":", 3)
	if len(parts) != 3 || parts[0] != "vault" || !strings.HasPrefix(parts[1], "v") || parts[2] == "" {
		return nil, 0, errors.New("invalid vault hmac format")
	}
	version, err := strconv.Atoi(strings.TrimPrefix(parts[1], "v"))
	if err != nil || version <= 0 {
		return nil, 0, errors.New("invalid vault hmac version")
	}
	digest, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil || len(digest) != hmacSaltBytes {
		return nil, 0, errors.New("invalid vault hmac digest")
	}
	return digest, version, nil
}

func parseVaultHMACDigest(value string) ([]byte, error) {
	digest, _, err := parseVaultHMACValue(value)
	return digest, err
}

// CurrentVersion 查询 Vault Transit 密钥的 latest_version。
func (v *VaultKMS) CurrentVersion(ctx context.Context, keyID string) (string, error) {
	name, err := v.keyName(keyID)
	if err != nil {
		return "", err
	}
	var response struct {
		Data struct {
			LatestVersion int `json:"latest_version"`
		} `json:"data"`
	}
	path := fmt.Sprintf("/v1/%s/keys/%s", url.PathEscape(v.mount), url.PathEscape(name))
	if err := v.doJSON(ctx, http.MethodGet, path, nil, &response); err != nil {
		return "", mapVaultWriteError("read key", err)
	}
	if response.Data.LatestVersion <= 0 {
		return "", fmt.Errorf("%w: vault key response missing latest_version", ErrKMSUnavailable)
	}
	return strconv.Itoa(response.Data.LatestVersion), nil
}

func parseVaultCiphertextVersion(ciphertext string) (int, error) {
	if !strings.HasPrefix(ciphertext, vaultCiphertextVersionMark) {
		return 0, errors.New("invalid vault ciphertext prefix")
	}
	rest := ciphertext[len(vaultCiphertextVersionMark):]
	separator := strings.IndexByte(rest, ':')
	if separator <= 0 || separator == len(rest)-1 {
		return 0, errors.New("invalid vault ciphertext format")
	}
	version, err := strconv.Atoi(rest[:separator])
	if err != nil || version <= 0 {
		return 0, errors.New("invalid vault ciphertext version")
	}
	if rest[separator+1:] == "" {
		return 0, errors.New("empty vault ciphertext body")
	}
	return version, nil
}

type vaultAPIError struct {
	StatusCode int
	Message    string
}

func (e *vaultAPIError) Error() string {
	return fmt.Sprintf("vault status %d: %s", e.StatusCode, e.Message)
}

func mapVaultWriteError(operation string, err error) error {
	var apiErr *vaultAPIError
	if errors.As(err, &apiErr) {
		if apiErr.StatusCode == http.StatusNotFound {
			return ErrUnknownKey
		}
		return fmt.Errorf("%w: vault %s failed: %s", ErrKMSUnavailable, operation, apiErr.Error())
	}
	if errors.Is(err, ErrKMSUnavailable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("%w: vault %s failed", ErrKMSUnavailable, operation)
}

func mapVaultDecryptError(err error) error {
	var apiErr *vaultAPIError
	if errors.As(err, &apiErr) {
		if apiErr.StatusCode == http.StatusBadRequest ||
			apiErr.StatusCode == http.StatusNotFound ||
			apiErr.StatusCode == http.StatusUnprocessableEntity {
			return ErrDecrypt
		}
		return fmt.Errorf("%w: vault decrypt failed: %s", ErrKMSUnavailable, apiErr.Error())
	}
	if errors.Is(err, ErrKMSUnavailable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("%w: vault decrypt failed", ErrKMSUnavailable)
}

func (v *VaultKMS) doJSON(ctx context.Context, method, path string, payload any, out any) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("l3: encode vault request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, v.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("%w: build vault request: %v", ErrKMSUnavailable, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Vault-Token", v.token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if v.namespace != "" {
		req.Header.Set("X-Vault-Namespace", v.namespace)
	}
	resp, err := v.client.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("%w: vault request failed: %s", ErrKMSUnavailable, sanitizeVaultMessage(err.Error()))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxVaultResponseBytes+1))
	if err != nil {
		return fmt.Errorf("%w: read vault response: %s", ErrKMSUnavailable, sanitizeVaultMessage(err.Error()))
	}
	if len(data) > maxVaultResponseBytes {
		return fmt.Errorf("%w: vault response too large", ErrKMSUnavailable)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return &vaultAPIError{StatusCode: resp.StatusCode, Message: parseVaultErrorBody(data)}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: decode vault response: %s", ErrKMSUnavailable, sanitizeVaultMessage(err.Error()))
	}
	return nil
}

func parseVaultErrorBody(data []byte) string {
	var payload struct {
		Errors []string `json:"errors"`
	}
	if err := json.Unmarshal(data, &payload); err == nil {
		if joined := strings.TrimSpace(strings.Join(payload.Errors, "; ")); joined != "" {
			return sanitizeVaultMessage(joined)
		}
	}
	if text := strings.TrimSpace(string(data)); text != "" {
		return sanitizeVaultMessage(text)
	}
	return "empty error response"
}

func sanitizeVaultMessage(message string) string {
	replacer := strings.NewReplacer("\r", " ", "\n", " ", "\t", " ")
	message = strings.Join(strings.Fields(replacer.Replace(message)), " ")
	if len(message) > maxVaultErrorMessageBytes {
		message = message[:maxVaultErrorMessageBytes] + "..."
	}
	return message
}
