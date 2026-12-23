package l3

import (
	"bytes"
	"errors"
	"testing"
)

func TestLocalFakeKMSDeriveHMACSaltKDFProperties(t *testing.T) {
	masterA := bytes.Repeat([]byte{0x51}, 32)
	masterB := bytes.Repeat([]byte{0x52}, 32)
	kms, err := NewLocalFakeKMSWithHMACKeys(
		map[string][]byte{"region-kek": bytes.Repeat([]byte{0x31}, 32)},
		map[string][]byte{"tenant-a": masterA, "tenant-b": masterB},
	)
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	saltA, err := kms.DeriveHMACSalt(t.Context(), "tenant-a", "region-1")
	if err != nil || len(saltA) != 32 {
		t.Fatalf("saltA len=%d err=%v", len(saltA), err)
	}
	repeated, err := kms.DeriveHMACSalt(t.Context(), "tenant-a", "region-1")
	if err != nil || !bytes.Equal(saltA, repeated) {
		t.Fatalf("salt derivation must be deterministic: err=%v", err)
	}
	otherRegion, err := kms.DeriveHMACSalt(t.Context(), "tenant-a", "region-2")
	if err != nil || bytes.Equal(saltA, otherRegion) {
		t.Fatal("different region must derive different HMAC salt")
	}
	otherTenant, err := kms.DeriveHMACSalt(t.Context(), "tenant-b", "region-1")
	if err != nil || bytes.Equal(saltA, otherTenant) {
		t.Fatal("different tenant master key must derive different HMAC salt")
	}
	if _, err := kms.DeriveHMACSalt(t.Context(), "tenant-missing", "region-1"); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("unknown tenant master key error = %v", err)
	}
	if _, err := kms.DeriveHMACSalt(t.Context(), "tenant-a", ""); err == nil {
		t.Fatal("empty region must fail")
	}
	if _, err := NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{"weak": []byte("short")}); !errors.Is(err, ErrWeakKey) {
		t.Fatalf("weak tenant master key error = %v", err)
	}
	if _, err := NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{" ": masterA}); err == nil {
		t.Fatal("empty tenant master key id must fail")
	}
}

func TestLocalFakeKMSRotateHMACKeyVersionedSalt(t *testing.T) {
	oldMaster := bytes.Repeat([]byte{0x71}, 32)
	newMaster := bytes.Repeat([]byte{0x72}, 32)
	kms, err := NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{"tenant-a": oldMaster})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	before, err := kms.DeriveHMACSalt(t.Context(), "tenant-a", "region-1")
	if err != nil {
		t.Fatalf("before salt: %v", err)
	}
	version, err := kms.RotateHMACKey("tenant-a", newMaster)
	if err != nil || version != "2" {
		t.Fatalf("rotate hmac key version=%q err=%v, want 2", version, err)
	}
	currentVersion, err := kms.CurrentHMACSaltVersion(t.Context(), "tenant-a")
	if err != nil || currentVersion != "2" {
		t.Fatalf("current version=%q err=%v, want 2", currentVersion, err)
	}
	after, err := kms.DeriveHMACSalt(t.Context(), "tenant-a", "region-1")
	if err != nil || bytes.Equal(before, after) {
		t.Fatalf("rotated salt must change: err=%v", err)
	}
	previous, err := kms.DeriveHMACSaltVersion(t.Context(), "tenant-a", "region-1", "1")
	if err != nil || !bytes.Equal(previous, before) {
		t.Fatalf("historical version salt = %x err=%v, want %x", previous, err, before)
	}
	if _, err := kms.DeriveHMACSaltVersion(t.Context(), "tenant-a", "region-1", "9"); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("unknown version error = %v", err)
	}
	if _, err := kms.RotateHMACKey("tenant-missing", newMaster); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("rotate unknown key error = %v", err)
	}
	if _, err := kms.RotateHMACKey("tenant-a", []byte("short")); !errors.Is(err, ErrWeakKey) {
		t.Fatalf("rotate weak key error = %v", err)
	}
}

func TestRotatingKMSHMACSaltSourceWindow(t *testing.T) {
	kms, err := NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{
		"tenant-a": bytes.Repeat([]byte{0x81}, 32),
		"tenant-b": bytes.Repeat([]byte{0x82}, 32),
	})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	if _, err := kms.RotateHMACKey("tenant-a", bytes.Repeat([]byte{0x83}, 32)); err != nil {
		t.Fatalf("rotate tenant-a: %v", err)
	}
	source, err := NewRotatingKMSHMACSaltSource(kms, map[string]TenantSaltConfig{
		"tenant-a": {ActiveKeyID: "tenant-a", PreviousVersion: "1"},
		"tenant-b": {ActiveKeyID: "tenant-b", PreviousKeyID: "tenant-a", PreviousVersion: "1"},
	})
	if err != nil {
		t.Fatalf("new rotating source: %v", err)
	}
	if !source.RotationActive() {
		t.Fatal("configured previous salt must activate rotation window")
	}
	activeA, err := source.HMACSalt(t.Context(), "tenant-a", "region-1")
	if err != nil {
		t.Fatalf("tenant-a active salt: %v", err)
	}
	previousA, err := source.PreviousHMACSalt(t.Context(), "tenant-a", "region-1")
	if err != nil || bytes.Equal(activeA, previousA) {
		t.Fatalf("tenant-a previous salt must differ: err=%v", err)
	}
	oldFromVersion, err := kms.DeriveHMACSaltVersion(t.Context(), "tenant-a", "region-1", "1")
	if err != nil || !bytes.Equal(previousA, oldFromVersion) {
		t.Fatalf("previous salt must match explicit version salt: err=%v", err)
	}
	activeB, err := source.HMACSalt(t.Context(), "tenant-b", "region-1")
	if err != nil {
		t.Fatalf("tenant-b active salt: %v", err)
	}
	previousB, err := source.PreviousHMACSalt(t.Context(), "tenant-b", "region-1")
	if err != nil || bytes.Equal(previousB, activeB) || !bytes.Equal(previousB, oldFromVersion) {
		t.Fatalf("tenant-b previous key salt mismatch: err=%v", err)
	}
	if _, err := NewRotatingKMSHMACSaltSource(kms, map[string]TenantSaltConfig{
		"": {ActiveKeyID: "tenant-a"},
	}); err == nil {
		t.Fatal("empty tenant id must fail")
	}
	staticSource, err := NewKMSHMACSaltSource(kms, map[string]string{"tenant-a": "tenant-a"})
	if err != nil {
		t.Fatalf("new static source: %v", err)
	}
	if staticSource.RotationActive() {
		t.Fatal("static source must not activate rotation window")
	}
	if _, err := staticSource.PreviousHMACSalt(t.Context(), "tenant-a", "region-1"); !errors.Is(err, ErrNoPreviousSalt) {
		t.Fatalf("static source previous salt error = %v", err)
	}
}

func TestKMSHMACSaltSourceTenantIsolationAndFailClosed(t *testing.T) {
	kms, err := NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{
		"master-a": bytes.Repeat([]byte{0x61}, 32),
		"master-b": bytes.Repeat([]byte{0x62}, 32),
	})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	source, err := NewKMSHMACSaltSource(kms, map[string]string{
		"tenant-a": "master-a",
		"tenant-b": "master-b",
	})
	if err != nil {
		t.Fatalf("new salt source: %v", err)
	}
	saltA, err := source.HMACSalt(t.Context(), "tenant-a", "region-1")
	if err != nil {
		t.Fatalf("tenant-a salt: %v", err)
	}
	saltB, err := source.HMACSalt(t.Context(), "tenant-b", "region-1")
	if err != nil {
		t.Fatalf("tenant-b salt: %v", err)
	}
	if bytes.Equal(saltA, saltB) {
		t.Fatal("tenant master key isolation must produce different salts")
	}
	if _, err := source.HMACSalt(t.Context(), "tenant-c", "region-1"); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("unmapped tenant error = %v", err)
	}
	if _, err := source.HMACSalt(t.Context(), "", "region-1"); err == nil {
		t.Fatal("empty tenant must fail")
	}
	if _, err := NewKMSHMACSaltSource(nil, map[string]string{"tenant-a": "master-a"}); err == nil {
		t.Fatal("nil KMS must fail")
	}
	if _, err := NewKMSHMACSaltSource(kms, nil); err == nil {
		t.Fatal("empty tenant mapping must fail")
	}
}
