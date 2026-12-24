package lists

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tcgp/data-plane/internal/l3"
)

// TestParseRegionKeyIDs 覆盖区域 KEK 映射解析、格式校验与 fail-closed 行为。
func TestParseRegionKeyIDs(t *testing.T) {
	mapping, err := ParseRegionKeyIDs(
		" 22222222-2222-4222-8222-222222222222 = kek-sh ; ; 33333333-3333-4333-8333-333333333333=kek.bj_01 ")
	if err != nil {
		t.Fatalf("parse valid mapping: %v", err)
	}
	if mapping[testRegionA] != "kek-sh" || mapping[testRegionB] != "kek.bj_01" || len(mapping) != 2 {
		t.Fatalf("mapping = %+v", mapping)
	}
	empty, err := ParseRegionKeyIDs(" ")
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty mapping = %+v err=%v", empty, err)
	}
	cases := []struct {
		raw  string
		want string
	}{
		{raw: "missing-equals", want: "格式"},
		{raw: "=kek", want: "格式"},
		{raw: "22222222-2222-4222-8222-222222222222=", want: "格式"},
		{raw: "not-a-uuid=kek", want: "UUID"},
		{raw: "22222222-2222-4222-8222-222222222222=bad/key", want: "不支持"},
		{raw: "22222222-2222-4222-8222-222222222222=kek;22222222-2222-4222-8222-222222222222=kek2", want: "重复"},
		{raw: "22222222-2222-4222-8222-222222222222=" + strings.Repeat("k", maxRegionKeyIDLength+1), want: "长度"},
	}
	for _, testCase := range cases {
		if _, err := ParseRegionKeyIDs(testCase.raw); !errors.Is(err, ErrValidation) ||
			!strings.Contains(err.Error(), testCase.want) {
			t.Fatalf("raw=%q err=%v, want ErrValidation containing %q", testCase.raw, err, testCase.want)
		}
	}
}

// TestServiceRegionKeyMappingAndFallback 覆盖多区域 KEK 映射优先、默认 KEK 与 regionId 回退。
func TestServiceRegionKeyMappingAndFallback(t *testing.T) {
	ctx := context.Background()
	clock := &fakeClock{now: testBaseTime}
	keys := map[string][]byte{
		"kek-sh":    repeatByte(0x61, 32),
		"default":   repeatByte(0x62, 32),
		testRegionB: repeatByte(0x22, 32),
		testRegionC: repeatByte(0x33, 32),
	}
	hmacKeys := map[string][]byte{testTenantA: repeatByte(0x44, 32)}
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(keys, hmacKeys)
	if err != nil {
		t.Fatalf("create fake KMS: %v", err)
	}
	mapping, err := ParseRegionKeyIDs(testRegionA + "=kek-sh")
	if err != nil {
		t.Fatalf("parse mapping: %v", err)
	}

	store := NewMemoryStore()
	audit := NewMemoryAuditLog(clock.Now, randomID)
	service, err := NewService(store, kms, Options{
		Now: clock.Now, Audit: audit,
		RegionKeyID: RegionKeyResolver("default", mapping),
	})
	if err != nil {
		t.Fatalf("create service: %v", err)
	}
	env := &testEnv{service: service, store: store, kms: kms, clock: clock, audit: audit}
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{
		Name: "multi-kek-default", MatchType: MatchExact,
		TargetRegions: []string{testRegionA, testRegionB},
	})
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.210", Source: SourceAPI})
	keyA, err := store.GetVersionKey(ctx, testTenantA, list.ID, 1, testRegionA)
	if err != nil || keyA.KeyID != "kek-sh" {
		t.Fatalf("region A key = %+v err=%v", keyA, err)
	}
	keyB, err := store.GetVersionKey(ctx, testTenantA, list.ID, 1, testRegionB)
	if err != nil || keyB.KeyID != "default" {
		t.Fatalf("region B key = %+v err=%v", keyB, err)
	}
	if !mustMatch(t, env, scopeA(), "192.0.2.210", list.ID).Matched ||
		!mustMatch(t, env, Scope{TenantID: testTenantA, RegionID: testRegionB}, "192.0.2.210", list.ID).Matched {
		t.Fatalf("both target regions should match with resolved KEKs")
	}

	fallbackStore := NewMemoryStore()
	fallbackService, err := NewService(fallbackStore, kms, Options{
		Now: clock.Now, Audit: NewMemoryAuditLog(clock.Now, randomID),
		RegionKeyID: RegionKeyResolver("", mapping),
	})
	if err != nil {
		t.Fatalf("create fallback service: %v", err)
	}
	fallbackEnv := &testEnv{service: fallbackService, store: fallbackStore, kms: kms, clock: clock}
	fallbackList := mustCreateList(t, fallbackEnv, scopeA(), "admin", CreateListInput{
		Name: "multi-kek-fallback", MatchType: MatchExact,
		TargetRegions: []string{testRegionA, testRegionC},
	})
	mustBatch(t, fallbackEnv, scopeA(), "admin", fallbackList.ID, ModeCreate,
		EntryInput{Value: "192.0.2.211", Source: SourceAPI})
	keyC, err := fallbackStore.GetVersionKey(ctx, testTenantA, fallbackList.ID, 1, testRegionC)
	if err != nil || keyC.KeyID != testRegionC {
		t.Fatalf("unmapped region C should fall back to regionId key, got %+v err=%v", keyC, err)
	}
	if !mustMatch(t, fallbackEnv, Scope{TenantID: testTenantA, RegionID: testRegionC}, "192.0.2.211", fallbackList.ID).Matched {
		t.Fatalf("fallback region C should match")
	}
}
