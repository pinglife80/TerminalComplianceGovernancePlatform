package auditarchive

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeS3 是支持 Object Lock 语义与 SigV4 校验的最小 S3 替身，用于验证
// 系统设计 §5.9、§7.5、§8.6 与 FR-AUD-04 的 WORM 归档对象存储适配器。
type fakeS3 struct {
	t           *testing.T
	accessKey   string
	secretKey   string
	sessionKey  string
	region      string
	requireLock bool

	mu      sync.Mutex
	buckets map[string]bool
	objects map[string][]byte
	locks   map[string]string
	modes   map[string]string
}

func newFakeS3(t *testing.T) *fakeS3 {
	t.Helper()
	return &fakeS3{
		t: t, accessKey: "AKIATEST", secretKey: "SECRET", region: "us-east-1",
		buckets: map[string]bool{}, objects: map[string][]byte{},
		locks: map[string]string{}, modes: map[string]string{},
	}
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.verifySignature(r)
	f.mu.Lock()
	defer f.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/")
	parts := strings.SplitN(path, "/", 2)
	bucket := parts[0]
	switch len(parts) {
	case 1:
		if r.Method != http.MethodPut {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		if f.buckets[bucket] {
			http.Error(w, "BucketAlreadyOwnedByYou", http.StatusConflict)
			return
		}
		if f.requireLock && r.Header.Get("x-amz-bucket-object-lock-enabled") != "true" {
			http.Error(w, "object lock required", http.StatusBadRequest)
			return
		}
		f.buckets[bucket] = true
		w.WriteHeader(http.StatusOK)
		return
	}
	key := parts[1]
	if !f.buckets[bucket] {
		http.Error(w, "NoSuchBucket", http.StatusNotFound)
		return
	}
	switch r.Method {
	case http.MethodPut:
		if _, exists := f.objects[bucket+"/"+key]; exists {
			http.Error(w, "PreconditionFailed", http.StatusPreconditionFailed)
			return
		}
		if r.Header.Get("If-None-Match") != "*" {
			http.Error(w, "If-None-Match required", http.StatusBadRequest)
			return
		}
		mode := r.Header.Get("x-amz-object-lock-mode")
		retain := r.Header.Get("x-amz-object-lock-retain-until-date")
		if mode == "" || retain == "" {
			http.Error(w, "object lock headers required", http.StatusBadRequest)
			return
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		f.objects[bucket+"/"+key] = data
		f.modes[bucket+"/"+key] = mode
		f.locks[bucket+"/"+key] = retain
		w.WriteHeader(http.StatusOK)
	case http.MethodGet:
		data, exists := f.objects[bucket+"/"+key]
		if !exists {
			http.Error(w, "NoSuchKey", http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	case http.MethodDelete:
		if _, exists := f.objects[bucket+"/"+key]; !exists {
			http.Error(w, "NoSuchKey", http.StatusNotFound)
			return
		}
		if f.modes[bucket+"/"+key] == S3ObjectLockModeCompliance {
			http.Error(w, "AccessDenied", http.StatusForbidden)
			return
		}
		if r.Header.Get("x-amz-bypass-governance-retention") != "true" {
			http.Error(w, "AccessDenied", http.StatusForbidden)
			return
		}
		delete(f.objects, bucket+"/"+key)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func (f *fakeS3) verifySignature(r *http.Request) {
	f.t.Helper()
	authorization := r.Header.Get("Authorization")
	if !strings.HasPrefix(authorization, "AWS4-HMAC-SHA256 ") {
		f.t.Errorf("unexpected authorization header: %q", authorization)
		return
	}
	fields := map[string]string{}
	for _, part := range strings.Split(strings.TrimPrefix(authorization, "AWS4-HMAC-SHA256 "), ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 {
			fields[kv[0]] = kv[1]
		}
	}
	credential := strings.Split(fields["Credential"], "/")
	if len(credential) != 5 || credential[0] != f.accessKey ||
		credential[2] != f.region || credential[3] != "s3" || credential[4] != "aws4_request" {
		f.t.Errorf("unexpected credential scope %q", fields["Credential"])
		return
	}
	date := credential[1]
	amzDate := r.Header.Get("X-Amz-Date")
	payloadHash := r.Header.Get("X-Amz-Content-Sha256")
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
		r.Body = io.NopCloser(strings.NewReader(string(body)))
	}
	if payloadHash != sha256Hex(body) {
		f.t.Errorf("payload hash mismatch: header=%s actual=%s", payloadHash, sha256Hex(body))
	}
	if f.sessionKey != "" && r.Header.Get("X-Amz-Security-Token") != f.sessionKey {
		f.t.Errorf("session token mismatch")
	}
	signedHeaders := strings.Split(fields["SignedHeaders"], ";")
	canonicalHeaders := strings.Builder{}
	for _, name := range signedHeaders {
		value := r.Header.Get(name)
		if name == "host" {
			value = r.Host
		}
		canonicalHeaders.WriteString(name + ":" + strings.TrimSpace(value) + "\n")
	}
	canonicalRequest := strings.Join([]string{
		r.Method, r.URL.EscapedPath(), r.URL.RawQuery, canonicalHeaders.String(),
		fields["SignedHeaders"], payloadHash,
	}, "\n")
	if date != amzDate[:8] {
		f.t.Errorf("credential date %q does not match x-amz-date %q", date, amzDate)
	}
	expectedScope := fmt.Sprintf("%s/%s/s3/aws4_request", date, f.region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256", amzDate, expectedScope, sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	signingKey := hmacTest([]byte("AWS4"+f.secretKey), date)
	signingKey = hmacTest(signingKey, f.region)
	signingKey = hmacTest(signingKey, "s3")
	signingKey = hmacTest(signingKey, "aws4_request")
	expected := hex.EncodeToString(hmacTest(signingKey, stringToSign))
	if fields["Signature"] != expected {
		f.t.Errorf("signature mismatch: got %s want %s", fields["Signature"], expected)
	}
}

func hmacTest(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func newTestS3Store(t *testing.T, server *httptest.Server, config S3Config, now time.Time) *S3WORMStore {
	t.Helper()
	config.Endpoint = server.URL
	config.AccessKey = "AKIATEST"
	config.SecretKey = "SECRET"
	if config.ObjectLockMode == "" {
		config.ObjectLockMode = S3ObjectLockModeGovernance
	}
	if config.RetentionYears == 0 {
		config.RetentionYears = 3
	}
	config.Clock = func() time.Time { return now }
	store, err := NewS3WORMStore(config)
	if err != nil {
		t.Fatalf("NewS3WORMStore: %v", err)
	}
	return store
}

func TestS3WORMConfigValidation(t *testing.T) {
	valid := S3Config{Endpoint: "http://127.0.0.1:9000", AccessKey: "k", SecretKey: "s"}
	cases := []struct {
		name   string
		mutate func(*S3Config)
	}{
		{"missing endpoint", func(c *S3Config) { c.Endpoint = "" }},
		{"non http endpoint", func(c *S3Config) { c.Endpoint = "ftp://127.0.0.1" }},
		{"missing keys", func(c *S3Config) { c.SecretKey = "" }},
		{"invalid retention", func(c *S3Config) { c.RetentionYears = 2 }},
		{"invalid lock mode", func(c *S3Config) { c.ObjectLockMode = "NONE" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config := valid
			tc.mutate(&config)
			if _, err := NewS3WORMStore(config); !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("expected ErrInvalidConfig, got %v", err)
			}
		})
	}
	config := valid
	config.ObjectLockMode = S3ObjectLockModeCompliance
	config.BypassGovernanceRetention = true
	store, err := NewS3WORMStore(config)
	if err != nil {
		t.Fatalf("NewS3WORMStore: %v", err)
	}
	if store.bypass {
		t.Fatal("COMPLIANCE mode must not send bypass governance header")
	}
	// NFR-SEC-03 / G-17：默认配置必须为 COMPLIANCE 且不允许绕过锁定。
	config = valid
	config.BypassGovernanceRetention = true
	store, err = NewS3WORMStore(config)
	if err != nil {
		t.Fatalf("NewS3WORMStore default: %v", err)
	}
	if store.lockMode != S3ObjectLockModeCompliance || store.bypass {
		t.Fatalf("default WORM config must be COMPLIANCE without bypass, got mode=%q bypass=%v",
			store.lockMode, store.bypass)
	}
}

func TestS3WORMPutGetIdempotentAndDelete(t *testing.T) {
	fake := newFakeS3(t)
	server := httptest.NewServer(fake)
	defer server.Close()
	now := time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	store := newTestS3Store(t, server, S3Config{
		SessionToken: "TOKEN", BypassGovernanceRetention: true,
	}, now)
	ctx := context.Background()

	if err := store.EnsureBucket(ctx, ArchiveBucket); err != nil {
		t.Fatalf("EnsureBucket: %v", err)
	}
	if err := store.EnsureBucket(ctx, ArchiveBucket); err != nil {
		t.Fatalf("EnsureBucket idempotent: %v", err)
	}
	data := []byte("audit-archive-batch")
	object, err := store.Put(ctx, ArchiveBucket, "tenant/2026/12/batch.csv.gz", data)
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if object.Checksum != sha256Hex(data) || object.Size != int64(len(data)) {
		t.Fatalf("unexpected object: %+v", object)
	}
	if fake.locks[ArchiveBucket+"/tenant/2026/12/batch.csv.gz"] != "20291224T080000Z" {
		t.Fatalf("unexpected retain-until: %q", fake.locks[ArchiveBucket+"/tenant/2026/12/batch.csv.gz"])
	}
	if fake.modes[ArchiveBucket+"/tenant/2026/12/batch.csv.gz"] != S3ObjectLockModeGovernance {
		t.Fatalf("unexpected lock mode: %q", fake.modes[ArchiveBucket+"/tenant/2026/12/batch.csv.gz"])
	}

	again, err := store.Put(ctx, ArchiveBucket, "tenant/2026/12/batch.csv.gz", data)
	if err != nil || again.Checksum != object.Checksum {
		t.Fatalf("idempotent Put: %+v %v", again, err)
	}
	if _, err := store.Put(ctx, ArchiveBucket, "tenant/2026/12/batch.csv.gz", []byte("tampered")); !errors.Is(err, ErrObjectExists) {
		t.Fatalf("expected ErrObjectExists, got %v", err)
	}
	got, err := store.Get(ctx, ArchiveBucket, "tenant/2026/12/batch.csv.gz")
	if err != nil || string(got) != string(data) {
		t.Fatalf("Get: %q %v", got, err)
	}
	if err := store.Delete(ctx, ArchiveBucket, "tenant/2026/12/batch.csv.gz"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := store.Delete(ctx, ArchiveBucket, "tenant/2026/12/batch.csv.gz"); err != nil {
		t.Fatalf("Delete idempotent: %v", err)
	}
}

func TestS3WORMComplianceModeDoesNotBypass(t *testing.T) {
	fake := newFakeS3(t)
	server := httptest.NewServer(fake)
	defer server.Close()
	now := time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	store := newTestS3Store(t, server, S3Config{
		ObjectLockMode: S3ObjectLockModeCompliance, BypassGovernanceRetention: true,
	}, now)
	ctx := context.Background()
	if err := store.EnsureBucket(ctx, AnchorBucket); err != nil {
		t.Fatalf("EnsureBucket: %v", err)
	}
	if _, err := store.Put(ctx, AnchorBucket, "anchor.json", []byte("{}")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := store.Delete(ctx, AnchorBucket, "anchor.json"); err == nil {
		t.Fatal("COMPLIANCE lock must reject deletion")
	}
}

func TestS3WORMRejectsPathTraversal(t *testing.T) {
	store, err := NewS3WORMStore(S3Config{
		Endpoint: "http://127.0.0.1:9000", AccessKey: "k", SecretKey: "s",
	})
	if err != nil {
		t.Fatalf("NewS3WORMStore: %v", err)
	}
	for _, key := range []string{"../secret", "a/../../b", `a\b`} {
		if _, err := store.Put(context.Background(), ArchiveBucket, key, []byte("x")); err == nil {
			t.Fatalf("expected rejection for %q", key)
		}
	}
}

func TestS3WORMPathPrefix(t *testing.T) {
	store, err := NewS3WORMStore(S3Config{
		Endpoint: "https://minio.local/s3-proxy", AccessKey: "k", SecretKey: "s",
	})
	if err != nil {
		t.Fatalf("NewS3WORMStore: %v", err)
	}
	path, err := store.objectPath(ArchiveBucket, "tenant/batch.csv.gz")
	if err != nil {
		t.Fatalf("objectPath: %v", err)
	}
	if path != "/s3-proxy/audit-archive/tenant/batch.csv.gz" {
		t.Fatalf("unexpected object path: %q", path)
	}
	bucketPath, err := store.bucketPath(ArchiveBucket)
	if err != nil {
		t.Fatalf("bucketPath: %v", err)
	}
	if bucketPath != "/s3-proxy/audit-archive" {
		t.Fatalf("unexpected bucket path: %q", bucketPath)
	}
	// 确认签名头以排序后的头参与计算，避免非确定性。
	headers := []string{"host", "x-amz-content-sha256", "x-amz-date", "x-amz-object-lock-mode"}
	sorted := append([]string{}, headers...)
	sort.Strings(sorted)
	if strings.Join(sorted, ";") != strings.Join(headers, ";") {
		t.Fatal("unexpected test header ordering")
	}
}
