package auditarchive

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	// S3ObjectLockModeGovernance 允许具备权限的主体在审批后执行受控删除；
	// S3ObjectLockModeCompliance 在保留期到期前任何主体（含管理员）不可删除或覆盖。
	S3ObjectLockModeGovernance = "GOVERNANCE"
	S3ObjectLockModeCompliance = "COMPLIANCE"

	defaultS3Region  = "us-east-1"
	defaultS3Timeout = 10 * time.Second
	maxS3ObjectSize  = 256 << 20
)

// S3Config 是目标对象存储/WORM 桶（S3 兼容 API，支持 Object Lock 与版本控制）配置。
// AccessKey/SecretKey/SessionToken 仅通过环境变量或 Secret 文件注入，不写入日志或状态。
type S3Config struct {
	Endpoint                  string
	Region                    string
	AccessKey                 string
	SecretKey                 string
	SessionToken              string
	RetentionYears            int
	ObjectLockMode            string
	BypassGovernanceRetention bool
	HTTPClient                *http.Client
	Clock                     func() time.Time
}

// S3WORMStore 是 S3 兼容对象存储的只追加 WORM 实现：
// - 首次写入带 x-amz-bucket-object-lock-enabled 桶中的 Object Lock 保留头；
// - 已存在对象仅在内容校验和一致时幂等返回，不同内容返回 ErrObjectExists；
// - Delete 仅用于已审批到期删除，GOVERNANCE 模式可带 bypass 头，COMPLIANCE 模式由服务端保留策略决定。
type S3WORMStore struct {
	endpoint   string
	host       string
	pathPrefix string
	region     string
	accessKey  string
	secretKey  string
	sessionKey string
	retention  int
	lockMode   string
	bypass     bool
	httpClient *http.Client
	clock      func() time.Time
}

// NewS3WORMStore 校验配置并创建 S3 WORM 存储。
func NewS3WORMStore(config S3Config) (*S3WORMStore, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(config.Endpoint), "/")
	if endpoint == "" {
		return nil, fmt.Errorf("%w: s3 endpoint is required", ErrInvalidConfig)
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("%w: s3 endpoint must be http(s) URL", ErrInvalidConfig)
	}
	if strings.TrimSpace(config.AccessKey) == "" || strings.TrimSpace(config.SecretKey) == "" {
		return nil, fmt.Errorf("%w: s3 access key and secret key are required", ErrInvalidConfig)
	}
	region := strings.TrimSpace(config.Region)
	if region == "" {
		region = defaultS3Region
	}
	retention := config.RetentionYears
	if retention <= 0 {
		retention = DefaultArchiveRetentionYears
	}
	if retention != 1 && retention != 3 {
		return nil, fmt.Errorf("%w: s3 retention years must be 1 or 3", ErrInvalidConfig)
	}
	lockMode := strings.ToUpper(strings.TrimSpace(config.ObjectLockMode))
	if lockMode == "" {
		// 默认 COMPLIANCE，避免默认配置可绕过 WORM 保留期。
		lockMode = S3ObjectLockModeCompliance
	}
	if lockMode != S3ObjectLockModeGovernance && lockMode != S3ObjectLockModeCompliance {
		return nil, fmt.Errorf("%w: unsupported s3 object lock mode %q", ErrInvalidConfig, config.ObjectLockMode)
	}
	client := config.HTTPClient
	if client == nil {
		timeout := defaultS3Timeout
		client = &http.Client{Timeout: timeout}
	}
	clock := config.Clock
	if clock == nil {
		clock = time.Now
	}
	return &S3WORMStore{
		endpoint: endpoint, host: parsed.Host, pathPrefix: strings.Trim(parsed.Path, "/"),
		region: region, accessKey: strings.TrimSpace(config.AccessKey),
		secretKey: strings.TrimSpace(config.SecretKey), sessionKey: strings.TrimSpace(config.SessionToken),
		retention: retention, lockMode: lockMode,
		bypass:     config.BypassGovernanceRetention && lockMode == S3ObjectLockModeGovernance,
		httpClient: client, clock: clock,
	}, nil
}

func (s *S3WORMStore) objectPath(bucket, key string) (string, error) {
	bucket = strings.TrimSpace(bucket)
	key = strings.TrimPrefix(strings.TrimSpace(key), "/")
	if bucket == "" || key == "" {
		return "", errors.New("auditarchive: bucket and key are required")
	}
	for _, part := range []string{bucket, key} {
		if strings.Contains(part, "..") || strings.Contains(part, "\\") {
			return "", fmt.Errorf("auditarchive: invalid object path %q", part)
		}
	}
	if strings.Contains(bucket, "/") {
		return "", fmt.Errorf("auditarchive: invalid bucket %q", bucket)
	}
	segments := strings.Split(key, "/")
	encoded := make([]string, 0, len(segments)+2)
	if s.pathPrefix != "" {
		encoded = append(encoded, awsEncodePath(s.pathPrefix))
	}
	encoded = append(encoded, awsEncodeSegment(bucket))
	for _, segment := range segments {
		if segment == "" {
			continue
		}
		encoded = append(encoded, awsEncodeSegment(segment))
	}
	return "/" + strings.Join(encoded, "/"), nil
}

func (s *S3WORMStore) bucketPath(bucket string) (string, error) {
	bucket = strings.TrimSpace(bucket)
	if bucket == "" {
		return "", errors.New("auditarchive: bucket is required")
	}
	if strings.Contains(bucket, "/") || strings.Contains(bucket, "..") || strings.Contains(bucket, "\\") {
		return "", fmt.Errorf("auditarchive: invalid bucket %q", bucket)
	}
	encoded := make([]string, 0, 2)
	if s.pathPrefix != "" {
		encoded = append(encoded, awsEncodePath(s.pathPrefix))
	}
	encoded = append(encoded, awsEncodeSegment(bucket))
	return "/" + strings.Join(encoded, "/"), nil
}

// EnsureBucket 创建开启 Object Lock 的桶（幂等）；仅用于初始化或本地对象存储验证。
func (s *S3WORMStore) EnsureBucket(ctx context.Context, bucket string) error {
	bucketPath, err := s.bucketPath(bucket)
	if err != nil {
		return err
	}
	response, err := s.do(ctx, http.MethodPut, bucketPath, nil, map[string]string{
		"x-amz-bucket-object-lock-enabled": "true",
	})
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusConflict {
		// BucketAlreadyOwnedByYou：已存在则按已初始化处理，后续对象锁由桶策略保证。
		return nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("auditarchive: ensure bucket %s returned HTTP %d: %s",
			bucket, response.StatusCode, sanitizeS3Body(body))
	}
	return nil
}

// Put 写入不可变对象；已存在同校验和对象幂等返回，不同内容返回 ErrObjectExists。
func (s *S3WORMStore) Put(ctx context.Context, bucket, key string, data []byte) (Object, error) {
	if err := ctx.Err(); err != nil {
		return Object{}, err
	}
	path, err := s.objectPath(bucket, key)
	if err != nil {
		return Object{}, err
	}
	checksum := sha256Hex(data)
	now := s.clock().UTC()
	if existing, found, err := s.existing(ctx, bucket, key, path, checksum); err != nil {
		return Object{}, err
	} else if found {
		return existing, nil
	}
	retainUntil := now.AddDate(s.retention, 0, 0).Format("20060102T150405Z")
	headers := map[string]string{
		"Content-Type":                        "application/octet-stream",
		"If-None-Match":                       "*",
		"x-amz-object-lock-mode":              s.lockMode,
		"x-amz-object-lock-retain-until-date": retainUntil,
	}
	response, err := s.do(ctx, http.MethodPut, path, data, headers)
	if err != nil {
		return Object{}, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusPreconditionFailed || response.StatusCode == http.StatusConflict {
		if existing, found, err := s.existing(ctx, bucket, key, path, checksum); err != nil {
			return Object{}, err
		} else if found {
			return existing, nil
		}
		return Object{}, fmt.Errorf("%w: %s/%s", ErrObjectExists, bucket, key)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return Object{}, fmt.Errorf("auditarchive: put object %s/%s returned HTTP %d: %s",
			bucket, key, response.StatusCode, sanitizeS3Body(body))
	}
	return Object{
		Bucket: bucket, Key: key, Checksum: checksum, Size: int64(len(data)), WrittenAt: now,
	}, nil
}

func (s *S3WORMStore) existing(
	ctx context.Context, bucket, key, path, checksum string,
) (Object, bool, error) {
	response, err := s.do(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return Object{}, false, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return Object{}, false, nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return Object{}, false, fmt.Errorf("auditarchive: read existing %s/%s returned HTTP %d: %s",
			bucket, key, response.StatusCode, sanitizeS3Body(body))
	}
	hasher := sha256.New()
	written, err := io.Copy(hasher, io.LimitReader(response.Body, maxS3ObjectSize+1))
	if err != nil {
		return Object{}, false, fmt.Errorf("auditarchive: hash existing %s/%s: %w", bucket, key, err)
	}
	if written > maxS3ObjectSize {
		return Object{}, false, errors.New("auditarchive: existing object exceeds verification limit")
	}
	actual := hex.EncodeToString(hasher.Sum(nil))
	if actual != checksum {
		return Object{}, false, fmt.Errorf("%w: %s/%s existing=%s new=%s",
			ErrObjectExists, bucket, key, actual, checksum)
	}
	return Object{
		Bucket: bucket, Key: key, Checksum: actual, Size: written, WrittenAt: s.clock().UTC(),
	}, true, nil
}

// Get 读取不可变对象。
func (s *S3WORMStore) Get(ctx context.Context, bucket, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := s.objectPath(bucket, key)
	if err != nil {
		return nil, err
	}
	response, err := s.do(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("auditarchive: object %s/%s not found", bucket, key)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return nil, fmt.Errorf("auditarchive: get object %s/%s returned HTTP %d: %s",
			bucket, key, response.StatusCode, sanitizeS3Body(body))
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxS3ObjectSize+1))
	if err != nil {
		return nil, fmt.Errorf("auditarchive: read object %s/%s: %w", bucket, key, err)
	}
	if len(data) > maxS3ObjectSize {
		return nil, errors.New("auditarchive: object exceeds read limit")
	}
	return data, nil
}

// Delete 执行到期归档受控删除；不存在视为幂等成功。
func (s *S3WORMStore) Delete(ctx context.Context, bucket, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := s.objectPath(bucket, key)
	if err != nil {
		return err
	}
	headers := map[string]string{}
	if s.bypass {
		headers["x-amz-bypass-governance-retention"] = "true"
	}
	response, err := s.do(ctx, http.MethodDelete, path, nil, headers)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("auditarchive: delete object %s/%s returned HTTP %d: %s",
			bucket, key, response.StatusCode, sanitizeS3Body(body))
	}
	return nil
}

func (s *S3WORMStore) do(
	ctx context.Context, method, encodedPath string, payload []byte, extraHeaders map[string]string,
) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, s.endpoint+encodedPath, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("auditarchive: build s3 request: %w", err)
	}
	if payload == nil {
		request.Body = nil
	}
	if err := s.sign(request, encodedPath, payload, extraHeaders); err != nil {
		return nil, err
	}
	for name, value := range extraHeaders {
		request.Header.Set(name, value)
	}
	response, err := s.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("auditarchive: s3 %s %s: %w", method, encodedPath, err)
	}
	return response, nil
}

// sign 实现 AWS Signature Version 4（S3 服务），仅签必要头，不把密钥写入日志。
func (s *S3WORMStore) sign(
	request *http.Request, canonicalURI string, payload []byte, extraHeaders map[string]string,
) error {
	now := s.clock().UTC()
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	payloadHash := sha256Hex(payload)
	headers := map[string]string{
		"host":                 s.host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	if s.sessionKey != "" {
		headers["x-amz-security-token"] = s.sessionKey
	}
	for name, value := range extraHeaders {
		headers[strings.ToLower(name)] = strings.TrimSpace(value)
	}
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	var canonicalHeaders strings.Builder
	for _, name := range names {
		canonicalHeaders.WriteString(name)
		canonicalHeaders.WriteString(":")
		canonicalHeaders.WriteString(headers[name])
		canonicalHeaders.WriteString("\n")
	}
	signedHeaders := strings.Join(names, ";")
	canonicalRequest := strings.Join([]string{
		request.Method, canonicalURI, "", canonicalHeaders.String(), signedHeaders, payloadHash,
	}, "\n")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", date, s.region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256", amzDate, scope, sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	signingKey := hmacSHA256([]byte("AWS4"+s.secretKey), date)
	signingKey = hmacSHA256(signingKey, s.region)
	signingKey = hmacSHA256(signingKey, "s3")
	signingKey = hmacSHA256(signingKey, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))
	request.Header.Set("X-Amz-Date", amzDate)
	request.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if s.sessionKey != "" {
		request.Header.Set("X-Amz-Security-Token", s.sessionKey)
	}
	request.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.accessKey, scope, signedHeaders, signature))
	return nil
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

// awsEncodePath 按 S3 SigV4 规则编码路径段（保留 / 分隔符）。
func awsEncodePath(value string) string {
	segments := strings.Split(value, "/")
	encoded := make([]string, 0, len(segments))
	for _, segment := range segments {
		encoded = append(encoded, awsEncodeSegment(segment))
	}
	return strings.Join(encoded, "/")
}

func awsEncodeSegment(segment string) string {
	var builder strings.Builder
	for index := 0; index < len(segment); index++ {
		ch := segment[index]
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') ||
			ch == '-' || ch == '_' || ch == '.' || ch == '~' {
			builder.WriteByte(ch)
			continue
		}
		builder.WriteString(fmt.Sprintf("%%%02X", ch))
	}
	return builder.String()
}

func sanitizeS3Body(body []byte) string {
	value := strings.Join(strings.Fields(string(body)), " ")
	if len(value) > 200 {
		value = value[:200]
	}
	return value
}
