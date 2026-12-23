package lists

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// TestMatchingExactWildcardRegexCIDR 覆盖 FR-POL-03 四种匹配类型与区域隔离。
func TestMatchingExactWildcardRegexCIDR(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()

	exactList := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "exact-list", MatchType: MatchExact})
	mustBatch(t, env, scopeA(), "admin", exactList.ID, ModeCreate,
		EntryInput{Value: "192.0.2.10", Source: SourceAPI},
		EntryInput{Value: "host-001", Source: SourceManual},
	)

	wildcardList := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "wildcard-list", MatchType: MatchWildcard})
	mustBatch(t, env, scopeA(), "admin", wildcardList.ID, ModeCreate,
		EntryInput{Value: "*.vendor.example", Source: SourceTempAllow},
		EntryInput{Value: "host-00?", Source: SourceManual},
	)

	regexList := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "regex-list", MatchType: MatchRegex})
	mustBatch(t, env, scopeA(), "admin", regexList.ID, ModeCreate,
		EntryInput{Value: `^db-[0-9]+\.internal$`, Source: SourceThreat},
	)

	cidrList := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "cidr-list", MatchType: MatchCIDR})
	mustBatch(t, env, scopeA(), "admin", cidrList.ID, ModeCreate,
		EntryInput{Value: "192.0.2.0/24", Source: SourceAutoBlock},
		EntryInput{Value: "2001:db8::/32", Source: SourceAutoBlock},
	)

	cases := []struct {
		value  string
		listID string
		want   bool
	}{
		{value: "192.0.2.10", listID: exactList.ID, want: true},
		{value: "host-001", listID: exactList.ID, want: true},
		{value: "192.0.2.11", listID: exactList.ID, want: false},
		{value: "api.vendor.example", listID: wildcardList.ID, want: true},
		{value: "vendor.example", listID: wildcardList.ID, want: false},
		{value: "host-009", listID: wildcardList.ID, want: true},
		{value: "db-42.internal", listID: regexList.ID, want: true},
		{value: "db-x.internal", listID: regexList.ID, want: false},
		{value: "192.0.2.200", listID: cidrList.ID, want: true},
		{value: "192.0.3.1", listID: cidrList.ID, want: false},
		{value: "2001:db8::1", listID: cidrList.ID, want: true},
		{value: "2001:db9::1", listID: cidrList.ID, want: false},
	}
	for _, testCase := range cases {
		result := mustMatch(t, env, scopeA(), testCase.value, testCase.listID)
		if result.Matched != testCase.want {
			t.Fatalf("value=%q list=%s matched=%v want=%v result=%+v",
				testCase.value, testCase.listID, result.Matched, testCase.want, result)
		}
		if testCase.want {
			if len(result.Matches) != 1 || result.Matches[0].ListID != testCase.listID {
				t.Fatalf("value=%q matches=%+v", testCase.value, result.Matches)
			}
		}
	}

	// 匹配只在区域内进行：未将名单下发到 regionB 时，regionB 不命中且显式引用返回越域。
	if result := mustMatch(t, env, Scope{TenantID: testTenantA, RegionID: testRegionB}, "192.0.2.10"); result.Matched || result.ListsEvaluated != 0 {
		t.Fatalf("regionB should not evaluate regionA list: %+v", result)
	}
	if _, err := env.service.Match(ctx, Scope{TenantID: testTenantA, RegionID: testRegionB}, MatchRequest{
		Value: "192.0.2.10", ListIDs: []string{exactList.ID},
	}); err != ErrOutOfScope {
		t.Fatalf("explicit cross-region match error = %v, want ErrOutOfScope", err)
	}
}

// TestValidateMatchValueRejectsInvalidPatterns 覆盖非法正则/通配/CIDR 在写入前被拒绝。
func TestValidateMatchValueRejectsInvalidPatterns(t *testing.T) {
	cases := []struct {
		matchType MatchType
		value     string
		invalid   bool
	}{
		{matchType: MatchExact, value: "192.0.2.1"},
		{matchType: MatchWildcard, value: "*.example.com"},
		{matchType: MatchWildcard, value: "[", invalid: true},
		{matchType: MatchRegex, value: `^host-[0-9]+$`},
		{matchType: MatchRegex, value: "[", invalid: true},
		{matchType: MatchCIDR, value: "192.0.2.0/24"},
		{matchType: MatchCIDR, value: "2001:db8::/32"},
		{matchType: MatchCIDR, value: "not-a-cidr", invalid: true},
		{matchType: MatchExact, value: "   ", invalid: true},
		{matchType: MatchType("NOPE"), value: "x", invalid: true},
	}
	for _, testCase := range cases {
		_, err := ValidateMatchValue(testCase.matchType, testCase.value)
		if testCase.invalid && err == nil {
			t.Fatalf("%s %q should be invalid", testCase.matchType, testCase.value)
		}
		if !testCase.invalid && err != nil {
			t.Fatalf("%s %q should be valid: %v", testCase.matchType, testCase.value, err)
		}
	}

	env := newTestEnv(t, Options{})
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "validate-list", MatchType: MatchExact})
	result := mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{MatchType: MatchRegex, Value: "[bad", Source: SourceImport},
		EntryInput{MatchType: MatchCIDR, Value: "10.0.0.0/99", Source: SourceImport},
		EntryInput{Value: "ok-value", Source: SourceImport},
	)
	if result.Created != 1 || result.Failed != 2 || len(result.Errors) != 2 {
		t.Fatalf("result = %+v", result)
	}
	if result.Errors[0].Row != 1 || result.Errors[0].Field != "value" ||
		!strings.Contains(result.Errors[0].Reason, "正则") {
		t.Fatalf("error 0 = %+v", result.Errors[0])
	}
	if result.Errors[1].Row != 2 || result.Errors[1].Field != "value" {
		t.Fatalf("error 1 = %+v", result.Errors[1])
	}
}

// M3-04/FR-POL-03：默认 10 万条目阈值构建布隆过滤器，成员零漏判、缺席值可快速否定。
func TestBloomFilterHundredThousandEntries(t *testing.T) {
	if DefaultBloomThreshold != 100000 {
		t.Fatalf("默认布隆阈值应为 100000，实际 %d", DefaultBloomThreshold)
	}
	bloom := NewBloomFilter(DefaultBloomThreshold, BloomConfig{}, 42)
	for i := 0; i < DefaultBloomThreshold; i++ {
		bloom.Add([]byte(fmt.Sprintf("bulk-member-%06d", i)))
	}
	if bloom.Count() != DefaultBloomThreshold || bloom.Version() != 42 {
		t.Fatalf("bloom count=%d version=%d", bloom.Count(), bloom.Version())
	}
	for i := 0; i < DefaultBloomThreshold; i += 997 {
		if !bloom.MayContain([]byte(fmt.Sprintf("bulk-member-%06d", i))) {
			t.Fatalf("member %d missing from 100k bloom filter", i)
		}
	}
	if bloom.MayContain([]byte("bulk-absent-value-not-in-list")) {
		t.Fatalf("absent value should be negated")
	}
}

// TestBloomFilterUnitAndFalsePositive 覆盖 stdlib 布隆过滤器、版本与误判性质。
func TestBloomFilterUnitAndFalsePositive(t *testing.T) {
	bloom := NewBloomFilter(100, BloomConfig{BitsPerItem: 10, Hashes: 7}, 7)
	if bloom.Version() != 7 || bloom.HashCount() != 7 || bloom.BitCount() < 1000 {
		t.Fatalf("bloom metadata version=%d hashes=%d bits=%d",
			bloom.Version(), bloom.HashCount(), bloom.BitCount())
	}
	for i := 0; i < 100; i++ {
		bloom.Add([]byte(fmt.Sprintf("member-%03d", i)))
	}
	if bloom.Count() != 100 {
		t.Fatalf("count = %d", bloom.Count())
	}
	for i := 0; i < 100; i++ {
		if !bloom.MayContain([]byte(fmt.Sprintf("member-%03d", i))) {
			t.Fatalf("member-%03d should be present", i)
		}
	}
	if bloom.MayContain([]byte("definitely-absent-value")) {
		t.Fatalf("absent value should be negated with 10 bits/item")
	}

	// 极小位图会产生误判，验证谓词只做快速否定，不能作为命中依据。
	tiny := NewBloomFilterWithBits(8, 1, 3)
	for i := 0; i < 40; i++ {
		tiny.Add([]byte(fmt.Sprintf("seed-%d", i)))
	}
	if !tiny.MayContain([]byte("not-in-the-set")) {
		t.Fatalf("tiny saturated bloom should produce a false positive")
	}
}

// TestServiceBloomThresholdRebuildAndFalsePositiveRecheck 验证大名单加速阈值、版本重建与命中后精确复核。
func TestServiceBloomThresholdRebuildAndFalsePositiveRecheck(t *testing.T) {
	env := newTestEnv(t, Options{BloomThreshold: 1})
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "bloom-list", MatchType: MatchExact})
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.10", Source: SourceAutoBlock},
		EntryInput{Value: "192.0.2.11", Source: SourceAutoBlock},
	)
	result := mustMatch(t, env, scopeA(), "192.0.2.10", list.ID)
	if !result.Matched || !result.BloomBuilt || result.BloomVersion != 2 {
		t.Fatalf("member match result = %+v", result)
	}
	absent := mustMatch(t, env, scopeA(), "absent-not-in-list", list.ID)
	if absent.Matched || !absent.BloomBuilt || !absent.BloomNegated {
		t.Fatalf("absent should be bloom-negated: %+v", absent)
	}

	// 条目变更后版本递增，布隆过滤器应随名单版本重建。
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.12", Source: SourceAutoBlock})
	rebuilt := mustMatch(t, env, scopeA(), "192.0.2.12", list.ID)
	if !rebuilt.Matched || !rebuilt.BloomBuilt || rebuilt.BloomVersion != 3 {
		t.Fatalf("rebuilt bloom result = %+v", rebuilt)
	}
}

// TestServiceBloomFalsePositiveIsRecheckedExact 用极小过滤器强制误判，验证命中后仍走精确校验。
func TestServiceBloomFalsePositiveIsRecheckedExact(t *testing.T) {
	env := newTestEnv(t, Options{
		BloomThreshold: 1,
		BloomConfig:    BloomConfig{BitsPerItem: 1, Hashes: 1},
	})
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "tiny-bloom", MatchType: MatchExact})
	entries := make([]EntryInput, 0, 40)
	for i := 0; i < 40; i++ {
		entries = append(entries, EntryInput{Value: fmt.Sprintf("member-%03d", i), Source: SourceAutoBlock})
	}
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate, entries...)

	sawFalsePositive := false
	for i := 0; i < 500; i++ {
		candidate := fmt.Sprintf("absent-%03d", i)
		result := mustMatch(t, env, scopeA(), candidate, list.ID)
		if result.Matched {
			t.Fatalf("false positive leaked as match: %+v", result)
		}
		if result.BloomFalsePositive && !result.BloomNegated {
			sawFalsePositive = true
			break
		}
	}
	if !sawFalsePositive {
		t.Fatalf("expected at least one false positive to be rechecked exactly")
	}
}
