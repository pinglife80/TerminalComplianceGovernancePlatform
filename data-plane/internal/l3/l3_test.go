package l3

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"sync"
	"testing"
)

func newTestService(t *testing.T, keyID string, legacyKey []byte) (*EnvelopeService, *LocalFakeKMS) {
	t.Helper()
	kms, err := NewLocalFakeKMS(map[string][]byte{keyID: bytes.Repeat([]byte{0x31}, 32)})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	service, err := NewEnvelopeService(kms, keyID, legacyKey)
	if err != nil {
		t.Fatalf("new envelope service: %v", err)
	}
	return service, kms
}

func TestEnvelopeRoundTripDoesNotExposePlaintext(t *testing.T) {
	service, _ := newTestService(t, "region-a", nil)
	ciphertext, err := service.Encrypt(t.Context(), "finance-ws-014-01")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if bytes.Contains(ciphertext, []byte("finance-ws-014-01")) {
		t.Fatal("ciphertext must not contain plaintext")
	}
	envelope, err := decodeEnvelope(ciphertext)
	if err != nil || envelope.version != "1" || envelope.keyID != "region-a" {
		t.Fatalf("unexpected envelope metadata: %+v, err=%v", envelope, err)
	}
	plaintext, err := service.Decrypt(t.Context(), ciphertext)
	if err != nil || plaintext != "finance-ws-014-01" {
		t.Fatalf("decrypt = %q, err=%v", plaintext, err)
	}
}

// ADR-0004、STD-DATA-001 §6：轮换后历史密文可读，读取时可返回当前 KEK 版本密文。
func TestEnvelopeRotationReadsHistoryAndLazilyReencrypts(t *testing.T) {
	service, kms := newTestService(t, "region-a", nil)
	historical, err := service.Encrypt(t.Context(), "192.0.2.23")
	if err != nil {
		t.Fatalf("encrypt historical value: %v", err)
	}
	if version, err := kms.Rotate("region-a", bytes.Repeat([]byte{0x42}, 32)); err != nil || version != "2" {
		t.Fatalf("rotate KEK: version=%q err=%v", version, err)
	}
	plaintext, rotated, changed, err := service.DecryptAndRotate(t.Context(), historical)
	if err != nil || !changed || plaintext != "192.0.2.23" {
		t.Fatalf("lazy rotation: plaintext=%q changed=%t err=%v", plaintext, changed, err)
	}
	if bytes.Equal(historical, rotated) {
		t.Fatal("lazy re-encryption must produce a new envelope")
	}
	metadata, err := decodeEnvelope(rotated)
	if err != nil || metadata.version != "2" {
		t.Fatalf("rotated envelope version = %q, err=%v", metadata.version, err)
	}
	if _, err := service.Decrypt(t.Context(), historical); err != nil {
		t.Fatalf("historical ciphertext must remain readable: %v", err)
	}
	if plaintext, err := service.Decrypt(t.Context(), rotated); err != nil || plaintext != "192.0.2.23" {
		t.Fatalf("decrypt rotated ciphertext = %q, err=%v", plaintext, err)
	}
	_, again, changed, err := service.DecryptAndRotate(t.Context(), rotated)
	if err != nil || changed || again != nil {
		t.Fatalf("current envelope must not be rewritten: changed=%t err=%v", changed, err)
	}
}

func TestLegacyCiphertextReadsAndLazilyMigratesWithoutSharedPepper(t *testing.T) {
	legacyKey := bytes.Repeat([]byte{0x53}, 32)
	service, _ := newTestService(t, "region-a", legacyKey)
	aead, err := legacyAEAD(legacyKey)
	if err != nil {
		t.Fatalf("legacy cipher: %v", err)
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		t.Fatalf("legacy nonce: %v", err)
	}
	legacyCiphertext := aead.Seal(nonce, nonce, []byte("00:00:5e:00:53:01"), nil)

	plaintext, rotated, changed, err := service.DecryptAndRotate(t.Context(), legacyCiphertext)
	if err != nil || !changed || plaintext != "00:00:5e:00:53:01" {
		t.Fatalf("legacy migration: plaintext=%q changed=%t err=%v", plaintext, changed, err)
	}
	if !bytes.HasPrefix(rotated, []byte(envelopeMagic)) {
		t.Fatal("legacy value was not migrated to an envelope")
	}
	withoutLegacy, _ := newTestService(t, "region-a", nil)
	if _, err := withoutLegacy.Decrypt(t.Context(), legacyCiphertext); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("legacy ciphertext without an independent key: err=%v", err)
	}
}

func TestEnvelopeRejectsTamperingAndWrongKeyDomain(t *testing.T) {
	service, _ := newTestService(t, "region-a", nil)
	ciphertext, err := service.Encrypt(t.Context(), "192.0.2.23")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	tampered := append([]byte(nil), ciphertext...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := service.Decrypt(t.Context(), tampered); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("tampered ciphertext error = %v", err)
	}
	otherKMS, err := NewLocalFakeKMS(map[string][]byte{"region-b": bytes.Repeat([]byte{0x64}, 32)})
	if err != nil {
		t.Fatalf("other KMS: %v", err)
	}
	other, err := NewEnvelopeService(otherKMS, "region-b", nil)
	if err != nil {
		t.Fatalf("other service: %v", err)
	}
	if _, err := other.Decrypt(t.Context(), ciphertext); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("cross-region decrypt error = %v", err)
	}
}

func TestFakeKMSConcurrentRotationAndRoundTrips(t *testing.T) {
	service, kms := newTestService(t, "region-a", nil)
	var wg sync.WaitGroup
	errorsCh := make(chan error, 8)
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := 0; index < 25; index++ {
				ciphertext, err := service.Encrypt(context.Background(), "host-a")
				if err == nil {
					var plaintext string
					plaintext, err = service.Decrypt(context.Background(), ciphertext)
					if plaintext != "host-a" && err == nil {
						err = errors.New("round trip mismatch")
					}
				}
				if err != nil {
					errorsCh <- err
					return
				}
			}
		}()
	}
	for version := 0; version < 5; version++ {
		if _, err := kms.Rotate("region-a", bytes.Repeat([]byte{byte(version + 2)}, 32)); err != nil {
			t.Fatalf("rotate: %v", err)
		}
	}
	wg.Wait()
	close(errorsCh)
	for err := range errorsCh {
		t.Errorf("concurrent round trip: %v", err)
	}
}

func TestEnvelopeRejectsWeakOrMissingKeys(t *testing.T) {
	if _, err := NewLocalFakeKMS(map[string][]byte{"region-a": []byte("short")}); !errors.Is(err, ErrWeakKey) {
		t.Fatalf("weak KEK error = %v", err)
	}
	if _, err := NewEnvelopeService(nil, "region-a", nil); err == nil {
		t.Fatal("missing KMS must fail")
	}
}

func TestMasks(t *testing.T) {
	if got := MaskHostname("finance-ws-014-01"); got != "fi***01" {
		t.Fatalf("MaskHostname = %q", got)
	}
	if got := MaskHostname(""); got != "***" {
		t.Fatalf("MaskHostname(empty) = %q", got)
	}
	if got := MaskIP("192.0.2.23"); got != "192.0.***.***" {
		t.Fatalf("MaskIP = %q", got)
	}
	if got := MaskMAC("00:00:5E:00:53:01"); got != "00:00:5e:**:**:**" {
		t.Fatalf("MaskMAC = %q", got)
	}
}
