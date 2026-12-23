package main

import (
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/config"
)

func fakeKMSConfig() config.Config {
	return config.Config{
		RegionID: "region-local",
		L3: config.L3{
			Provider:        "fake",
			FakeKMSKeyID:    "region-local-l3",
			FakeKMSKEK:      "local-demo-l3-kek-0123456789abcdef",
			HMACTenantKeyID: "tenant-hmac",
		},
		Detection: config.Detection{
			TenantID:       "tenant-local",
			IdentityPepper: "local-demo-pepper-0123456789abcdef",
			HMACKey:        "local-demo-hmac-key-0123456789abcdef",
		},
	}
}

func TestConfigureL3FakeProvider(t *testing.T) {
	cfg := fakeKMSConfig()
	_, service, err := configureL3(cfg)
	if err != nil || service == nil {
		t.Fatalf("fake provider: service=%v err=%v", service, err)
	}
	missingHMAC := fakeKMSConfig()
	missingHMAC.Detection.RulesPath = "rules"
	missingHMAC.Detection.HMACKey = ""
	if _, _, err := configureL3(missingHMAC); err == nil || !strings.Contains(err.Error(), "DETECTION_HMAC_KEY") {
		t.Fatalf("missing fake tenant master key error = %v", err)
	}
	missingFake := fakeKMSConfig()
	missingFake.L3.FakeKMSKeyID = ""
	missingFake.L3.FakeKMSKEK = ""
	if _, _, err := configureL3(missingFake); err == nil || !strings.Contains(err.Error(), "L3_FAKE_KMS_KEY_ID") {
		t.Fatalf("missing fake KEK error = %v", err)
	}
}

func TestConfigureL3VaultProvider(t *testing.T) {
	cfg := fakeKMSConfig()
	cfg.L3 = config.L3{
		Provider:        "vault",
		KeyID:           "region-local-l3",
		HMACTenantKeyID: "tenant-hmac",
		Vault: config.VaultKMS{
			Addr:         "https://vault.example.internal:8200",
			Token:        "test-token",
			TransitMount: "transit",
			KeyPrefix:    "tcgp-",
			Timeout:      time.Second,
		},
	}
	_, service, err := configureL3(cfg)
	if err != nil || service == nil {
		t.Fatalf("vault provider: service=%v err=%v", service, err)
	}
	missingKeyID := cfg
	missingKeyID.L3.KeyID = ""
	if _, _, err := configureL3(missingKeyID); err == nil || !strings.Contains(err.Error(), "L3_KMS_KEY_ID") {
		t.Fatalf("vault provider without key id error = %v", err)
	}
	missingVault := cfg
	missingVault.L3.Vault = config.VaultKMS{}
	if _, _, err := configureL3(missingVault); err == nil {
		t.Fatal("vault provider without addr/token must fail")
	}
}

func TestBuildIdentityDeriverUsesKMSCreatedSalt(t *testing.T) {
	cfg := fakeKMSConfig()
	kms, _, err := configureL3(cfg)
	if err != nil {
		t.Fatalf("configureL3: %v", err)
	}
	deriver, err := buildIdentityDeriver(cfg, kms)
	if err != nil || deriver == nil {
		t.Fatalf("buildIdentityDeriver: deriver=%v err=%v", deriver, err)
	}
	if _, err := deriver.IndexContext(t.Context(), cfg.Detection.TenantID, cfg.RegionID, "mac", "00:00:5e:00:53:01"); err != nil {
		t.Fatalf("index via KMS salt: %v", err)
	}
	unknownKey := cfg
	unknownKey.L3.HMACTenantKeyID = "tenant-master-missing"
	if _, err := buildIdentityDeriver(unknownKey, kms); err == nil {
		t.Fatal("missing KMS tenant master key must fail at startup")
	}
}

func TestConfigureL3RejectsUnsupportedProvider(t *testing.T) {
	cfg := fakeKMSConfig()
	cfg.L3 = config.L3{Provider: "aws-kms", KeyID: "region-local-l3"}
	if _, _, err := configureL3(cfg); err == nil ||
		!strings.Contains(err.Error(), "unsupported L3_KMS_PROVIDER") {
		t.Fatalf("unsupported provider error = %v", err)
	}
}
