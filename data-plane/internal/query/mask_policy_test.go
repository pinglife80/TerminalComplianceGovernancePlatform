package query

import (
	"context"
	"testing"

	"github.com/tcgp/data-plane/internal/l3"
)

func TestPostgresStoreMaskPolicy_STD_DATA_06(t *testing.T) {
	kms, err := l3.NewLocalFakeKMS(map[string][]byte{"query-mask": []byte("query-mask-kek-0123456789abcdefgh")})
	if err != nil {
		t.Fatalf("new fake kms: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "query-mask", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	ctx := context.Background()
	hostnameCipher, err := cipher.Encrypt(ctx, "finance-ws-014-01")
	if err != nil {
		t.Fatalf("encrypt hostname: %v", err)
	}
	ipCipher, err := cipher.Encrypt(ctx, "192.0.2.23")
	if err != nil {
		t.Fatalf("encrypt ip: %v", err)
	}
	macCipher, err := cipher.Encrypt(ctx, "00:00:5e:00:53:01")
	if err != nil {
		t.Fatalf("encrypt mac: %v", err)
	}

	defaultStore := NewPostgresStore(nil, cipher)
	if got := defaultStore.maskHostname(ctx, hostnameCipher); got != "fi***01" {
		t.Fatalf("default mask hostname = %q", got)
	}
	if got := defaultStore.maskIdentityValue(ctx, "mac", macCipher); got != "00:00:5e:**:**:**" {
		t.Fatalf("default mask mac = %q", got)
	}

	policy, err := l3.ParseMaskPolicy("#", 1, 1, 0, 0, 1, 0)
	if err != nil {
		t.Fatalf("parse policy: %v", err)
	}
	store := NewPostgresStore(nil, cipher, WithMaskPolicy(policy))
	if got := store.maskHostname(ctx, hostnameCipher); got != "f#1" {
		t.Fatalf("custom mask hostname = %q", got)
	}
	if got := store.maskIP(ctx, ipCipher); got != "#.#.#.#" {
		t.Fatalf("custom mask ip = %q", got)
	}
	if got := store.maskIdentityValue(ctx, "mac", macCipher); got != "00:**:**:**:**:**" {
		t.Fatalf("custom mask mac = %q", got)
	}
	if got := store.maskIdentityValue(ctx, "unknown", macCipher); got != "#" {
		t.Fatalf("unknown field mask = %q", got)
	}
	if got := store.maskIP(ctx, nil); got != "#" {
		t.Fatalf("empty ciphertext mask = %q", got)
	}
}
