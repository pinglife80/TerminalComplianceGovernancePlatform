package identityconflict

import (
	"context"
	"testing"

	"github.com/tcgp/data-plane/internal/l3"
)

func TestPostgresStoreMaskValuePolicy_STD_DATA_06(t *testing.T) {
	kms, err := l3.NewLocalFakeKMS(map[string][]byte{"conflict-mask": []byte("conflict-mask-kek-0123456789abcdef")})
	if err != nil {
		t.Fatalf("new fake kms: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "conflict-mask", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	ctx := context.Background()
	hostnameCipher, err := cipher.Encrypt(ctx, "finance-ws-014-01")
	if err != nil {
		t.Fatalf("encrypt hostname: %v", err)
	}

	defaultStore := NewPostgresStore(nil, cipher)
	if got := defaultStore.maskValue(ctx, "hostname", hostnameCipher); got != "fi***01" {
		t.Fatalf("default mask value = %q", got)
	}
	if got := defaultStore.maskValue(ctx, "hostname", nil); got != "***" {
		t.Fatalf("default empty mask value = %q", got)
	}

	policy, err := l3.ParseMaskPolicy("#", 1, 1, 0, 0, 1, 0)
	if err != nil {
		t.Fatalf("parse policy: %v", err)
	}
	store := NewPostgresStore(nil, cipher, WithMaskPolicy(policy))
	if got := store.maskValue(ctx, "hostname", hostnameCipher); got != "f#1" {
		t.Fatalf("custom mask value = %q", got)
	}
	if got := store.maskValue(ctx, "other", hostnameCipher); got != "#" {
		t.Fatalf("unknown field mask value = %q", got)
	}
	if got := store.maskValue(ctx, "hostname", nil); got != "#" {
		t.Fatalf("custom empty mask value = %q", got)
	}
}
