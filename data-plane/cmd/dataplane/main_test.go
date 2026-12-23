package main

import (
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/config"
)

func TestConfigureL3FakeProvider(t *testing.T) {
	service, err := configureL3(config.L3{
		FakeKMSKeyID: "region-local-l3",
		FakeKMSKEK:   "local-demo-l3-kek-0123456789abcdef",
	})
	if err != nil || service == nil {
		t.Fatalf("fake provider: service=%v err=%v", service, err)
	}
	if _, err := configureL3(config.L3{}); err == nil {
		t.Fatal("fake provider without key id must fail")
	}
}

func TestConfigureL3VaultProvider(t *testing.T) {
	service, err := configureL3(config.L3{
		Provider: "vault",
		KeyID:    "region-local-l3",
		Vault: config.VaultKMS{
			Addr:         "https://vault.example.internal:8200",
			Token:        "test-token",
			TransitMount: "transit",
			KeyPrefix:    "tcgp-",
			Timeout:      time.Second,
		},
	})
	if err != nil || service == nil {
		t.Fatalf("vault provider: service=%v err=%v", service, err)
	}
	if _, err := configureL3(config.L3{
		Provider: "vault",
		Vault:    config.VaultKMS{Addr: "https://vault.example.internal:8200", Token: "test-token"},
	}); err == nil || !strings.Contains(err.Error(), "L3_KMS_KEY_ID") {
		t.Fatalf("vault provider without key id error = %v", err)
	}
	if _, err := configureL3(config.L3{
		Provider: "vault",
		KeyID:    "region-local-l3",
	}); err == nil {
		t.Fatal("vault provider without addr/token must fail")
	}
}

func TestConfigureL3RejectsUnsupportedProvider(t *testing.T) {
	if _, err := configureL3(config.L3{Provider: "aws-kms", KeyID: "region-local-l3"}); err == nil ||
		!strings.Contains(err.Error(), "unsupported L3_KMS_PROVIDER") {
		t.Fatalf("unsupported provider error = %v", err)
	}
}
