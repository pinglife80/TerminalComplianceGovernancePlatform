package lists

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tcgp/data-plane/internal/l3"
)

// TestCrossRegionEnvelopeEncryptionAndRotation 覆盖 TC-SEC-06 跨域信封加密、非目标区域不可解封与 DEK/KEK 轮换。
func TestCrossRegionEnvelopeEncryptionAndRotation(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()
	scopeB := Scope{TenantID: testTenantA, RegionID: testRegionB}
	scopeC := Scope{TenantID: testTenantA, RegionID: testRegionC}

	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{
		Name: "cross-region-list", MatchType: MatchExact,
		TargetRegions: []string{testRegionA, testRegionB},
	})
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.77", Source: SourceAPI})

	if !mustMatch(t, env, scopeA(), "192.0.2.77", list.ID).Matched ||
		!mustMatch(t, env, scopeB, "192.0.2.77", list.ID).Matched {
		t.Fatalf("target regions A/B should match")
	}
	if mustMatch(t, env, scopeC, "192.0.2.77").Matched {
		t.Fatalf("non-target region C must not match")
	}

	pageA, err := env.store.ListEntries(ctx, EntryQuery{
		TenantID: testTenantA, ListID: list.ID, RegionID: testRegionA, State: EntryActive,
	})
	if err != nil || pageA.Total != 1 {
		t.Fatalf("region A entries = %+v err=%v", pageA, err)
	}
	pageB, err := env.store.ListEntries(ctx, EntryQuery{
		TenantID: testTenantA, ListID: list.ID, RegionID: testRegionB, State: EntryActive,
	})
	if err != nil || pageB.Total != 1 {
		t.Fatalf("region B entries = %+v err=%v", pageB, err)
	}
	pageC, err := env.store.ListEntries(ctx, EntryQuery{
		TenantID: testTenantA, ListID: list.ID, RegionID: testRegionC, State: EntryActive,
	})
	if err != nil || pageC.Total != 0 {
		t.Fatalf("region C must not have entries: %+v err=%v", pageC, err)
	}
	entryA := pageA.Items[0]
	entryB := pageB.Items[0]
	if entryA.ID != entryB.ID {
		t.Fatalf("entry id should be same across regions: %s vs %s", entryA.ID, entryB.ID)
	}
	if string(entryA.ValueCipher) == string(entryB.ValueCipher) {
		t.Fatalf("region-bound AAD should produce different ciphertext per region")
	}
	if strings.Contains(string(entryA.ValueCipher), "192.0.2.77") ||
		strings.Contains(string(entryB.ValueCipher), "192.0.2.77") {
		t.Fatalf("ciphertext must not contain plaintext")
	}
	if len(entryA.ValueHMAC) != 32 || len(entryB.ValueHMAC) != 32 ||
		string(entryA.ValueHMAC) == string(entryB.ValueHMAC) {
		t.Fatalf("HMAC index should be region-salted 32 bytes and differ per region")
	}

	keyA, err := env.store.GetVersionKey(ctx, testTenantA, list.ID, 1, testRegionA)
	if err != nil {
		t.Fatalf("get key A: %v", err)
	}
	keyB, err := env.store.GetVersionKey(ctx, testTenantA, list.ID, 1, testRegionB)
	if err != nil {
		t.Fatalf("get key B: %v", err)
	}
	if _, err := env.store.GetVersionKey(ctx, testTenantA, list.ID, 1, testRegionC); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-target region C should not have wrapped DEK: %v", err)
	}

	plainA, err := env.service.envelope.DecryptValue(ctx, testTenantA, list.ID, testRegionA, 1, keyA, entryA.ValueCipher)
	if err != nil || plainA != "192.0.2.77" {
		t.Fatalf("decrypt A = %q err=%v", plainA, err)
	}
	plainB, err := env.service.envelope.DecryptValue(ctx, testTenantA, list.ID, testRegionB, 1, keyB, entryB.ValueCipher)
	if err != nil || plainB != "192.0.2.77" {
		t.Fatalf("decrypt B = %q err=%v", plainB, err)
	}
	if _, err := env.service.envelope.DecryptValue(ctx, testTenantA, list.ID, testRegionB, 1, keyA, entryA.ValueCipher); !errors.Is(err, ErrOutOfScope) {
		t.Fatalf("using region A key in region B error = %v, want ErrOutOfScope", err)
	}
	if _, err := env.service.envelope.UnwrapDEK(ctx, testTenantA, list.ID, testRegionC, keyA); !errors.Is(err, ErrOutOfScope) {
		t.Fatalf("non-target unwrap error = %v, want ErrOutOfScope", err)
	}
	if _, err := env.service.envelope.DecryptValue(ctx, testTenantB, list.ID, testRegionA, 1, keyA, entryA.ValueCipher); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("cross-tenant decrypt error = %v, want ErrDecrypt", err)
	}
	// 即使拿到密文，非目标区域的 KEK 也无法解封 A 的封装 DEK。
	if _, err := env.kms.UnwrapDEK(ctx, testRegionC, keyA.KMSVersion, keyA.WrappedDEK); !errors.Is(err, l3.ErrDecrypt) {
		t.Fatalf("non-target KEK unwrap error = %v, want l3.ErrDecrypt", err)
	}
	tampered := append([]byte(nil), entryA.ValueCipher...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := env.service.envelope.DecryptValue(ctx, testTenantA, list.ID, testRegionA, 1, keyA, tampered); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("tampered ciphertext error = %v, want ErrDecrypt", err)
	}

	// DEK 轮换：新条目使用新版本，历史条目仍可按旧版本解封匹配。
	oldVersion := mustGetList(t, env, list.ID).Version
	rotated, err := env.service.RotateDEK(ctx, scopeA(), "admin", list.ID)
	if err != nil {
		t.Fatalf("rotate DEK: %v", err)
	}
	if rotated.DEKVersion != 2 || rotated.ListVersion != oldVersion+1 || rotated.ListID != list.ID {
		t.Fatalf("rotate result = %+v", rotated)
	}
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.78", Source: SourceAPI})
	for _, value := range []string{"192.0.2.77", "192.0.2.78"} {
		if !mustMatch(t, env, scopeA(), value, list.ID).Matched || !mustMatch(t, env, scopeB, value, list.ID).Matched {
			t.Fatalf("value %s should match after DEK rotation", value)
		}
	}
	allA, err := env.store.ListEntries(ctx, EntryQuery{
		TenantID: testTenantA, ListID: list.ID, RegionID: testRegionA, State: EntryActive,
	})
	if err != nil || allA.Total != 2 {
		t.Fatalf("entries after rotation = %+v err=%v", allA, err)
	}
	dekVersions := map[int]int{}
	for _, entry := range allA.Items {
		dekVersions[entry.DEKVersion]++
	}
	if dekVersions[1] != 1 || dekVersions[2] != 1 {
		t.Fatalf("entry DEK versions = %+v", dekVersions)
	}
	if _, err := env.store.GetVersionKey(ctx, testTenantA, list.ID, 1, testRegionA); err != nil {
		t.Fatalf("old DEK version key should be retained: %v", err)
	}

	// KEK 轮换：区域 KEK 版本升级后新 DEK 使用新版本封装，旧封装仍可解封历史条目。
	newKMSVersion, err := env.kms.Rotate(testRegionA, repeatByte(0x77, 32))
	if err != nil || newKMSVersion != "2" {
		t.Fatalf("rotate KEK version=%s err=%v", newKMSVersion, err)
	}
	if _, err := env.service.RotateDEK(ctx, scopeA(), "admin", list.ID); err != nil {
		t.Fatalf("rotate DEK after KEK rotation: %v", err)
	}
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.79", Source: SourceAPI})
	key3A, err := env.store.GetVersionKey(ctx, testTenantA, list.ID, 3, testRegionA)
	if err != nil {
		t.Fatalf("get key v3 A: %v", err)
	}
	key3B, err := env.store.GetVersionKey(ctx, testTenantA, list.ID, 3, testRegionB)
	if err != nil {
		t.Fatalf("get key v3 B: %v", err)
	}
	if key3A.KMSVersion != "2" || key3B.KMSVersion != "1" {
		t.Fatalf("KMS versions A=%s B=%s, want 2/1", key3A.KMSVersion, key3B.KMSVersion)
	}
	for _, value := range []string{"192.0.2.77", "192.0.2.78", "192.0.2.79"} {
		if !mustMatch(t, env, scopeA(), value, list.ID).Matched || !mustMatch(t, env, scopeB, value, list.ID).Matched {
			t.Fatalf("historical value %s should remain readable after rotations", value)
		}
	}

	// 跨租户不可见。
	otherTenant := Scope{TenantID: testTenantB, RegionID: testRegionA}
	if result := mustMatch(t, env, otherTenant, "192.0.2.77"); result.Matched || result.ListsEvaluated != 0 {
		t.Fatalf("cross-tenant match = %+v", result)
	}
	if _, err := env.service.GetList(ctx, otherTenant, list.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant get error = %v", err)
	}

	events, _ := env.audit.List(ctx, scopeA(), list.ID)
	rotationAudits := 0
	for _, event := range events {
		if event.Action == AuditDEKRotated {
			rotationAudits++
		}
	}
	if rotationAudits != 2 {
		t.Fatalf("DEK rotation audit count = %d, want 2", rotationAudits)
	}
	verification, _ := env.audit.Verify(ctx, scopeA())
	if !verification.Valid {
		t.Fatalf("audit chain invalid: %+v", verification)
	}
}

func mustGetList(t *testing.T, env *testEnv, listID string) List {
	t.Helper()
	list, err := env.service.GetList(context.Background(), scopeA(), listID)
	if err != nil {
		t.Fatalf("get list: %v", err)
	}
	return list
}

// TestServiceWorksWithKEKOnlyFakeKMS 验证仅配置区域 KEK 的 l3.LocalFakeKMS 也可用于本地开发。
func TestServiceWorksWithKEKOnlyFakeKMS(t *testing.T) {
	kms, err := l3.NewLocalFakeKMS(map[string][]byte{testRegionA: repeatByte(0x66, 32)})
	if err != nil {
		t.Fatalf("fake KMS: %v", err)
	}
	clock := &fakeClock{now: testBaseTime}
	service, err := NewService(NewMemoryStore(), kms, Options{Now: clock.Now})
	if err != nil {
		t.Fatalf("service: %v", err)
	}
	env := &testEnv{service: service, clock: clock}
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "kek-only", MatchType: MatchExact})
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate, EntryInput{Value: "192.0.2.123"})
	if !mustMatch(t, env, scopeA(), "192.0.2.123", list.ID).Matched {
		t.Fatalf("entry should match with KEK-only fake KMS")
	}
}
