package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/config"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/l3"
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

func TestAutonomyAuditResultMapsToRegionAuditEnum(t *testing.T) {
	// 区域审计表 ck_audit_record_result 仅允许 SUCCESS/FAILURE/DENIED；
	// 自治状态与确认结果必须映射，原始值保留在 after_state JSON 中。
	cases := map[string]string{
		"ONLINE":       "SUCCESS",
		"OFFLINE":      "SUCCESS",
		"OUT_OF_SYNC":  "SUCCESS",
		"CONFIRMED":    "SUCCESS",
		"SUCCESS":      "SUCCESS",
		"DENY":         "DENIED",
		"denied":       "DENIED",
		"ERROR":        "FAILURE",
		"NOT_FOUND":    "FAILURE",
		"UNRECOGNIZED": "SUCCESS",
	}
	for input, want := range cases {
		if got := autonomyAuditResult(input); got != want {
			t.Fatalf("autonomyAuditResult(%q) = %q, want %q", input, got, want)
		}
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

func TestBuildIdentityDeriverRotationWindow(t *testing.T) {
	cfg := fakeKMSConfig()
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(
		map[string][]byte{cfg.L3.FakeKMSKeyID: []byte(cfg.L3.FakeKMSKEK)},
		map[string][]byte{cfg.L3.HMACTenantKeyID: []byte(cfg.Detection.HMACKey)},
	)
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	if _, err := kms.RotateHMACKey(cfg.L3.HMACTenantKeyID, []byte("rotated-hmac-key-0123456789abcdef")); err != nil {
		t.Fatalf("rotate hmac key: %v", err)
	}
	cfg.L3.HMACPreviousKeyVersion = "1"
	deriver, err := buildIdentityDeriver(cfg, kms)
	if err != nil || deriver == nil || !deriver.RotationActive() {
		t.Fatalf("rotation deriver active=%v err=%v", deriver != nil && deriver.RotationActive(), err)
	}
	pair, err := deriver.IndexPairContext(t.Context(), cfg.Detection.TenantID, cfg.RegionID, "mac", "00:00:5e:00:53:01")
	if err != nil || len(pair.Active) != 32 || len(pair.Previous) != 32 || bytes.Equal(pair.Active, pair.Previous) {
		t.Fatalf("rotation pair active=%d previous=%d err=%v", len(pair.Active), len(pair.Previous), err)
	}
	cfg.L3.HMACPreviousKeyVersion = "2"
	if _, err := buildIdentityDeriver(cfg, kms); !errors.Is(err, identity.ErrSameHMACSalt) {
		t.Fatalf("same previous/active salt error = %v, want ErrSameHMACSalt", err)
	}
	cfg.L3.HMACPreviousKeyVersion = "9"
	if _, err := buildIdentityDeriver(cfg, kms); err == nil {
		t.Fatal("missing previous salt version must fail closed at startup")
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
