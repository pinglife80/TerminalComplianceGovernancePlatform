package l3

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeVaultArtifact struct {
	key       string
	version   int
	plaintext []byte
}

type fakeVaultServer struct {
	mu                sync.Mutex
	expectedToken     string
	expectedNamespace string
	mount             string
	keys              map[string]int
	hmacKeys          map[string]map[int][]byte
	artifacts         map[string]fakeVaultArtifact
	failStatus        map[string]int
	requests          int
}

func newFakeVaultServer(token, namespace, mount string, keys map[string]int) *fakeVaultServer {
	return &fakeVaultServer{
		expectedToken:     token,
		expectedNamespace: namespace,
		mount:             mount,
		keys:              keys,
		hmacKeys:          make(map[string]map[int][]byte),
		artifacts:         make(map[string]fakeVaultArtifact),
		failStatus:        make(map[string]int),
	}
}

func (f *fakeVaultServer) setHMACKey(name string, key []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.keys[name]; !ok {
		f.keys[name] = 1
	}
	f.hmacKeys[name] = map[int][]byte{f.keys[name]: append([]byte(nil), key...)}
}

func (f *fakeVaultServer) rotateHMACKey(name string, key []byte) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	version := f.keys[name] + 1
	f.keys[name] = version
	if f.hmacKeys[name] == nil {
		f.hmacKeys[name] = make(map[int][]byte)
	}
	f.hmacKeys[name][version] = append([]byte(nil), key...)
	return version
}

func (f *fakeVaultServer) rotate(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys[key]++
	return f.keys[key]
}

func (f *fakeVaultServer) fail(operation string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failStatus[operation] = status
}

func (f *fakeVaultServer) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests
}

func (f *fakeVaultServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests++
	if f.expectedToken != "" && r.Header.Get("X-Vault-Token") != f.expectedToken {
		writeVaultTestError(w, http.StatusForbidden, "permission denied")
		return
	}
	if f.expectedNamespace != "" && r.Header.Get("X-Vault-Namespace") != f.expectedNamespace {
		writeVaultTestError(w, http.StatusForbidden, "namespace permission denied")
		return
	}
	prefix := "/v1/" + f.mount + "/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		writeVaultTestError(w, http.StatusNotFound, "unsupported path")
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix), "/")
	if len(parts) != 2 {
		writeVaultTestError(w, http.StatusNotFound, "unsupported path")
		return
	}
	operation, key := parts[0], parts[1]
	if status := f.failStatus[operation]; status > 0 {
		writeVaultTestError(w, status, "injected "+operation+" failure")
		return
	}
	switch operation {
	case "encrypt":
		if r.Method != http.MethodPost {
			writeVaultTestError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		latest, ok := f.keys[key]
		if !ok {
			writeVaultTestError(w, http.StatusBadRequest, "encryption key not found")
			return
		}
		var payload struct {
			Plaintext string `json:"plaintext"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeVaultTestError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		plaintext, err := base64.StdEncoding.DecodeString(payload.Plaintext)
		if err != nil {
			writeVaultTestError(w, http.StatusBadRequest, "invalid plaintext encoding")
			return
		}
		random := make([]byte, 16)
		if _, err := rand.Read(random); err != nil {
			writeVaultTestError(w, http.StatusInternalServerError, "random failure")
			return
		}
		ciphertext := fmt.Sprintf("vault:v%d:%s", latest, base64.StdEncoding.EncodeToString(random))
		f.artifacts[key+"|"+ciphertext] = fakeVaultArtifact{
			key: key, version: latest, plaintext: append([]byte(nil), plaintext...),
		}
		writeVaultTestJSON(w, map[string]any{
			"data": map[string]any{"ciphertext": ciphertext, "key_version": latest},
		})
	case "decrypt":
		if r.Method != http.MethodPost {
			writeVaultTestError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var payload struct {
			Ciphertext string `json:"ciphertext"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeVaultTestError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		artifact, ok := f.artifacts[key+"|"+payload.Ciphertext]
		if !ok {
			writeVaultTestError(w, http.StatusBadRequest, "invalid ciphertext")
			return
		}
		writeVaultTestJSON(w, map[string]any{
			"data": map[string]any{
				"plaintext":   base64.StdEncoding.EncodeToString(artifact.plaintext),
				"key_version": artifact.version,
			},
		})
	case "keys":
		if r.Method != http.MethodGet {
			writeVaultTestError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		latest, ok := f.keys[key]
		if !ok {
			writeVaultTestError(w, http.StatusNotFound, "No key named "+key)
			return
		}
		writeVaultTestJSON(w, map[string]any{"data": map[string]any{"latest_version": latest}})
	case "hmac":
		if r.Method != http.MethodPost {
			writeVaultTestError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		versions, ok := f.hmacKeys[key]
		if !ok {
			writeVaultTestError(w, http.StatusNotFound, "No key named "+key)
			return
		}
		var payload struct {
			Input      string `json:"input"`
			Algorithm  string `json:"algorithm"`
			KeyVersion int    `json:"key_version"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeVaultTestError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if payload.Algorithm != "" && payload.Algorithm != "sha2-256" {
			writeVaultTestError(w, http.StatusBadRequest, "unsupported algorithm")
			return
		}
		input, err := base64.StdEncoding.DecodeString(payload.Input)
		if err != nil {
			writeVaultTestError(w, http.StatusBadRequest, "invalid input encoding")
			return
		}
		version := f.keys[key]
		if payload.KeyVersion > 0 {
			version = payload.KeyVersion
		}
		masterKey, ok := versions[version]
		if !ok {
			writeVaultTestError(w, http.StatusBadRequest, "invalid key version")
			return
		}
		mac := hmac.New(sha256.New, masterKey)
		mac.Write(input)
		writeVaultTestJSON(w, map[string]any{
			"data": map[string]any{
				"hmac": fmt.Sprintf("vault:v%d:%s", version, base64.StdEncoding.EncodeToString(mac.Sum(nil))),
			},
		})
	default:
		writeVaultTestError(w, http.StatusNotFound, "unsupported operation")
	}
}

func writeVaultTestError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"errors": []string{message}})
}

func writeVaultTestJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

func newVaultTLSServer(t *testing.T, mock *fakeVaultServer) (*httptest.Server, string) {
	t.Helper()
	server := httptest.NewTLSServer(mock)
	t.Cleanup(server.Close)
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	caFile := filepath.Join(t.TempDir(), "vault-ca.pem")
	if err := os.WriteFile(caFile, certificate, 0o600); err != nil {
		t.Fatalf("write CA file: %v", err)
	}
	return server, caFile
}

func newVaultTestKMS(t *testing.T, server *httptest.Server, caFile string) *VaultKMS {
	t.Helper()
	kms, err := NewVaultKMS(VaultOptions{
		Addr:         server.URL,
		Token:        "test-vault-token",
		Namespace:    "tenant-a",
		TransitMount: "transit",
		KeyPrefix:    "tcgp-",
		CAFile:       caFile,
		Timeout:      2 * time.Second,
	})
	if err != nil {
		t.Fatalf("new Vault KMS: %v", err)
	}
	return kms
}

// ADR-0004、STD-DATA-001 §6：Vault Transit 适配器完成信封加密、版本化封装、历史读取与懒重加密。
func TestVaultKMSRoundTripRotationAndLazyReencryption(t *testing.T) {
	mock := newFakeVaultServer("test-vault-token", "tenant-a", "transit", map[string]int{"tcgp-region-a": 1})
	server, caFile := newVaultTLSServer(t, mock)
	kms := newVaultTestKMS(t, server, caFile)
	service, err := NewEnvelopeService(kms, "region-a", nil)
	if err != nil {
		t.Fatalf("new envelope service: %v", err)
	}

	historical, err := service.Encrypt(t.Context(), "finance-ws-014-01")
	if err != nil {
		t.Fatalf("encrypt via Vault KMS: %v", err)
	}
	if bytes.Contains(historical, []byte("finance-ws-014-01")) {
		t.Fatal("ciphertext must not contain plaintext")
	}
	metadata, err := decodeEnvelope(historical)
	if err != nil || metadata.keyID != "region-a" || metadata.version != "1" {
		t.Fatalf("unexpected envelope metadata: %+v err=%v", metadata, err)
	}
	if !strings.HasPrefix(string(metadata.wrappedDEK), "vault:v1:") {
		t.Fatalf("wrapped DEK is not Vault v1 ciphertext: %q", metadata.wrappedDEK)
	}
	if plaintext, err := service.Decrypt(t.Context(), historical); err != nil || plaintext != "finance-ws-014-01" {
		t.Fatalf("decrypt via Vault KMS = %q err=%v", plaintext, err)
	}

	if version := mock.rotate("tcgp-region-a"); version != 2 {
		t.Fatalf("mock rotation version = %d", version)
	}
	plaintext, rotated, changed, err := service.DecryptAndRotate(t.Context(), historical)
	if err != nil || !changed || plaintext != "finance-ws-014-01" {
		t.Fatalf("lazy rotation: plaintext=%q changed=%t err=%v", plaintext, changed, err)
	}
	rotatedMetadata, err := decodeEnvelope(rotated)
	if err != nil || rotatedMetadata.version != "2" {
		t.Fatalf("rotated envelope version = %q err=%v", rotatedMetadata.version, err)
	}
	if !strings.HasPrefix(string(rotatedMetadata.wrappedDEK), "vault:v2:") {
		t.Fatalf("rotated wrapped DEK is not Vault v2 ciphertext: %q", rotatedMetadata.wrappedDEK)
	}
	if plaintext, err := service.Decrypt(t.Context(), historical); err != nil || plaintext != "finance-ws-014-01" {
		t.Fatalf("historical ciphertext must remain readable: plaintext=%q err=%v", plaintext, err)
	}
	if plaintext, err := service.Decrypt(t.Context(), rotated); err != nil || plaintext != "finance-ws-014-01" {
		t.Fatalf("rotated ciphertext decrypt = %q err=%v", plaintext, err)
	}
	_, again, changed, err := service.DecryptAndRotate(t.Context(), rotated)
	if err != nil || changed || again != nil {
		t.Fatalf("current envelope must not be rewritten: changed=%t err=%v", changed, err)
	}
	if mock.requestCount() == 0 {
		t.Fatal("Vault KMS was not called")
	}
}

func TestVaultKMSRejectsVersionMismatchTamperingAndMissingKey(t *testing.T) {
	mock := newFakeVaultServer("test-vault-token", "tenant-a", "transit", map[string]int{"tcgp-region-a": 1})
	server, caFile := newVaultTLSServer(t, mock)
	kms := newVaultTestKMS(t, server, caFile)

	wrapped, err := kms.WrapDEK(t.Context(), "region-a", bytes.Repeat([]byte{0x11}, 32))
	if err != nil {
		t.Fatalf("wrap DEK: %v", err)
	}
	if wrapped.Version != "1" || !strings.HasPrefix(string(wrapped.Ciphertext), "vault:v1:") {
		t.Fatalf("unexpected wrapped DEK: %+v", wrapped)
	}
	if _, err := kms.UnwrapDEK(t.Context(), "region-a", "2", wrapped.Ciphertext); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("version mismatch error = %v", err)
	}
	tampered := append([]byte(nil), wrapped.Ciphertext...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := kms.UnwrapDEK(t.Context(), "region-a", wrapped.Version, tampered); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("tampered ciphertext error = %v", err)
	}
	if _, err := kms.CurrentVersion(t.Context(), "region-missing"); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("missing key error = %v", err)
	}
	if _, err := kms.WrapDEK(t.Context(), "region-missing", bytes.Repeat([]byte{0x11}, 32)); err == nil {
		t.Fatal("wrap with missing key must fail")
	}
	if _, err := kms.WrapDEK(t.Context(), "../escape", bytes.Repeat([]byte{0x11}, 32)); err == nil {
		t.Fatal("unsafe key id must be rejected before request")
	}
	for _, invalid := range []string{"", "vault:v0:abc", "vault:v1:", "vault:v1", "vault:x1:abc", "other:v1:abc"} {
		if _, err := parseVaultCiphertextVersion(invalid); err == nil {
			t.Fatalf("invalid vault ciphertext %q must fail", invalid)
		}
	}
}

// STD-DATA-001 §6：外部 KMS 故障时 fail-closed，禁止回落 fake KMS，并保留可识别的不可用错误。
func TestVaultKMSFailClosedOnOutageAuthAndTimeout(t *testing.T) {
	mock := newFakeVaultServer("test-vault-token", "tenant-a", "transit", map[string]int{"tcgp-region-a": 1})
	server, caFile := newVaultTLSServer(t, mock)
	kms := newVaultTestKMS(t, server, caFile)
	service, err := NewEnvelopeService(kms, "region-a", nil)
	if err != nil {
		t.Fatalf("new envelope service: %v", err)
	}
	healthy, err := service.Encrypt(t.Context(), "192.0.2.23")
	if err != nil {
		t.Fatalf("healthy encrypt: %v", err)
	}

	mock.fail("encrypt", http.StatusServiceUnavailable)
	if _, err := service.Encrypt(t.Context(), "192.0.2.24"); !errors.Is(err, ErrKMSUnavailable) {
		t.Fatalf("encrypt during outage error = %v", err)
	}
	mock.fail("encrypt", 0)
	mock.fail("decrypt", http.StatusServiceUnavailable)
	if _, err := service.Decrypt(t.Context(), healthy); !errors.Is(err, ErrKMSUnavailable) {
		t.Fatalf("decrypt during outage error = %v", err)
	}
	mock.fail("decrypt", 0)
	mock.fail("keys", http.StatusForbidden)
	if _, _, _, err := service.DecryptAndRotate(t.Context(), healthy); !errors.Is(err, ErrKMSUnavailable) {
		t.Fatalf("current version during auth failure error = %v", err)
	}
	mock.fail("keys", 0)

	wrongToken, err := NewVaultKMS(VaultOptions{
		Addr: server.URL, Token: "super-secret-wrong-token", TransitMount: "transit", CAFile: caFile,
	})
	if err != nil {
		t.Fatalf("new wrong-token Vault KMS: %v", err)
	}
	_, err = wrongToken.CurrentVersion(t.Context(), "region-a")
	if !errors.Is(err, ErrKMSUnavailable) {
		t.Fatalf("auth failure error = %v", err)
	}
	if err != nil && strings.Contains(err.Error(), "super-secret-wrong-token") {
		t.Fatalf("token leaked in error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := kms.CurrentVersion(ctx, "region-a"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled context error = %v", err)
	}
}

func TestVaultKMSTransitHMACSaltMatchesLocalFakeKDF(t *testing.T) {
	master := bytes.Repeat([]byte{0x5a}, 32)
	mock := newFakeVaultServer("test-vault-token", "tenant-a", "transit", map[string]int{})
	mock.setHMACKey("tcgp-tenant-hmac", master)
	server, caFile := newVaultTLSServer(t, mock)
	vault := newVaultTestKMS(t, server, caFile)

	saltVault, err := vault.DeriveHMACSalt(t.Context(), "tenant-hmac", "region-1")
	if err != nil || len(saltVault) != 32 {
		t.Fatalf("vault salt len=%d err=%v", len(saltVault), err)
	}
	fake, err := NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{"tenant-hmac": master})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	saltFake, err := fake.DeriveHMACSalt(t.Context(), "tenant-hmac", "region-1")
	if err != nil {
		t.Fatalf("fake salt: %v", err)
	}
	if !bytes.Equal(saltVault, saltFake) {
		t.Fatal("Vault Transit HMAC KDF salt must match local fake KDF for the same tenant master key")
	}
	otherRegion, err := vault.DeriveHMACSalt(t.Context(), "tenant-hmac", "region-2")
	if err != nil || bytes.Equal(saltVault, otherRegion) {
		t.Fatal("different region must derive different Vault HMAC salt")
	}
	source, err := NewKMSHMACSaltSource(vault, map[string]string{"tenant-a": "tenant-hmac"})
	if err != nil {
		t.Fatalf("new salt source: %v", err)
	}
	if derived, err := source.HMACSalt(t.Context(), "tenant-a", "region-1"); err != nil || !bytes.Equal(derived, saltVault) {
		t.Fatalf("source salt = %x err=%v", derived, err)
	}
	if _, err := source.HMACSalt(t.Context(), "tenant-other", "region-1"); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("unmapped tenant error = %v", err)
	}
}

func TestVaultKMSTransitHMACSaltFailClosed(t *testing.T) {
	mock := newFakeVaultServer("test-vault-token", "tenant-a", "transit", map[string]int{})
	mock.setHMACKey("tcgp-tenant-hmac", bytes.Repeat([]byte{0x5a}, 32))
	server, caFile := newVaultTLSServer(t, mock)
	vault := newVaultTestKMS(t, server, caFile)

	mock.fail("hmac", http.StatusServiceUnavailable)
	if _, err := vault.DeriveHMACSalt(t.Context(), "tenant-hmac", "region-1"); !errors.Is(err, ErrKMSUnavailable) {
		t.Fatalf("vault hmac outage error = %v", err)
	}
	mock.fail("hmac", 0)
	if _, err := vault.DeriveHMACSalt(t.Context(), "tenant-missing", "region-1"); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("unknown tenant master key error = %v", err)
	}
	if _, err := vault.DeriveHMACSalt(t.Context(), "tenant-hmac", ""); err == nil {
		t.Fatal("empty region must fail before request")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := vault.DeriveHMACSalt(ctx, "tenant-hmac", "region-1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled context error = %v", err)
	}
	for _, invalid := range []string{"", "vault:v1:", "vault:v0:AAAA", "vault:v1:not-base64", "other:v1:AAAA"} {
		if _, err := parseVaultHMACDigest(invalid); err == nil {
			t.Fatalf("invalid HMAC digest %q must fail", invalid)
		}
	}
}

func TestVaultKMSTransitHMACSaltVersionedRotation(t *testing.T) {
	oldMaster := bytes.Repeat([]byte{0x5a}, 32)
	newMaster := bytes.Repeat([]byte{0x5b}, 32)
	mock := newFakeVaultServer("test-vault-token", "tenant-a", "transit", map[string]int{})
	mock.setHMACKey("tcgp-tenant-hmac", oldMaster)
	server, caFile := newVaultTLSServer(t, mock)
	vault := newVaultTestKMS(t, server, caFile)

	before, err := vault.DeriveHMACSalt(t.Context(), "tenant-hmac", "region-1")
	if err != nil {
		t.Fatalf("before rotate salt: %v", err)
	}
	if version := mock.rotateHMACKey("tcgp-tenant-hmac", newMaster); version != 2 {
		t.Fatalf("rotate hmac key version = %d, want 2", version)
	}
	current, err := vault.CurrentHMACSaltVersion(t.Context(), "tenant-hmac")
	if err != nil || current != "2" {
		t.Fatalf("current hmac version = %q err=%v, want 2", current, err)
	}
	after, err := vault.DeriveHMACSalt(t.Context(), "tenant-hmac", "region-1")
	if err != nil || len(after) != 32 || bytes.Equal(before, after) {
		t.Fatalf("after rotate salt len=%d reused=%t err=%v", len(after), bytes.Equal(before, after), err)
	}
	previous, err := vault.DeriveHMACSaltVersion(t.Context(), "tenant-hmac", "region-1", "1")
	if err != nil || !bytes.Equal(previous, before) {
		t.Fatalf("previous version salt mismatch: err=%v", err)
	}
	fake, err := NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{"tenant-hmac": newMaster})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	fakeCurrent, err := fake.DeriveHMACSalt(t.Context(), "tenant-hmac", "region-1")
	if err != nil || !bytes.Equal(after, fakeCurrent) {
		t.Fatal("versioned Vault salt must match fake KDF for the current master key")
	}
	if _, err := vault.DeriveHMACSaltVersion(t.Context(), "tenant-hmac", "region-1", "9"); !errors.Is(err, ErrKMSUnavailable) {
		t.Fatalf("unknown version error = %v", err)
	}
	if _, err := vault.DeriveHMACSaltVersion(t.Context(), "tenant-hmac", "region-1", "abc"); err == nil {
		t.Fatal("invalid version must fail before request")
	}
}

func TestVaultKMSTLSRejectsUntrustedCA(t *testing.T) {
	mock := newFakeVaultServer("test-vault-token", "", "transit", map[string]int{"tcgp-region-a": 1})
	server := httptest.NewTLSServer(mock)
	defer server.Close()
	kms, err := NewVaultKMS(VaultOptions{
		Addr: server.URL, Token: "test-vault-token", TransitMount: "transit", KeyPrefix: "tcgp-",
	})
	if err != nil {
		t.Fatalf("new Vault KMS: %v", err)
	}
	if _, err := kms.CurrentVersion(t.Context(), "region-a"); !errors.Is(err, ErrKMSUnavailable) {
		t.Fatalf("untrusted TLS certificate error = %v", err)
	}
}

func TestVaultKMSOptionsAndTokenFile(t *testing.T) {
	if _, err := NewVaultKMS(VaultOptions{Token: "token"}); err == nil {
		t.Fatal("missing address must fail")
	}
	if _, err := NewVaultKMS(VaultOptions{Addr: "https://vault.example.internal:8200"}); err == nil {
		t.Fatal("missing token must fail")
	}
	if _, err := NewVaultKMS(VaultOptions{Addr: "http://vault.example.internal:8200", Token: "token"}); err == nil {
		t.Fatal("remote plaintext http must fail")
	}
	if _, err := NewVaultKMS(VaultOptions{Addr: "http://127.0.0.1:8200", Token: "token", TransitMount: "transit"}); err != nil {
		t.Fatalf("loopback http for local development must be accepted: %v", err)
	}
	if _, err := NewVaultKMS(VaultOptions{Addr: "https://127.0.0.1:8200", Token: "token", TransitMount: "transit", ClientCertFile: "/tmp/cert.pem"}); err == nil {
		t.Fatal("client cert without key must fail")
	}
	if _, err := NewVaultKMS(VaultOptions{Addr: "https://127.0.0.1:8200", Token: "token", TransitMount: "bad/mount"}); err == nil {
		t.Fatal("invalid transit mount must fail")
	}
	if _, err := NewVaultKMS(VaultOptions{Addr: "https://127.0.0.1:8200", Token: "token", TransitMount: "transit", KeyPrefix: "bad/prefix"}); err == nil {
		t.Fatal("invalid key prefix must fail")
	}
	if _, err := NewVaultKMS(VaultOptions{Addr: "https://127.0.0.1:8200", Token: "token", TransitMount: "transit", CAFile: filepath.Join(t.TempDir(), "missing.pem")}); err == nil {
		t.Fatal("missing CA file must fail")
	}
	if _, err := NewVaultKMS(VaultOptions{Addr: "http://127.0.0.1:8200", Token: "token", TransitMount: "transit", CAFile: "/tmp/ca.pem"}); err == nil {
		t.Fatal("TLS options with plaintext http must fail")
	}

	tokenFile := filepath.Join(t.TempDir(), "vault-token")
	if err := os.WriteFile(tokenFile, []byte("file-vault-token\n"), 0o600); err != nil {
		t.Fatalf("write token file: %v", err)
	}
	mock := newFakeVaultServer("file-vault-token", "", "transit", map[string]int{"tcgp-region-a": 3})
	server, caFile := newVaultTLSServer(t, mock)
	kms, err := NewVaultKMS(VaultOptions{
		Addr: server.URL, TokenFile: tokenFile, TransitMount: "transit", KeyPrefix: "tcgp-", CAFile: caFile,
	})
	if err != nil {
		t.Fatalf("new Vault KMS with token file: %v", err)
	}
	version, err := kms.CurrentVersion(t.Context(), "region-a")
	if err != nil || version != "3" {
		t.Fatalf("current version = %q err=%v", version, err)
	}
}
