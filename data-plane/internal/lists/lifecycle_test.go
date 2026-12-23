package lists

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestEffectiveWindowExpiryReclaim 覆盖 FR-POL-05/06 生效窗口、自动到期与扫描回收。
func TestEffectiveWindowExpiryReclaim(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()

	effectiveFrom := testBaseTime.Add(time.Hour)
	effectiveUntil := testBaseTime.Add(3 * time.Hour)
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{
		Name: "window-list", MatchType: MatchExact,
		EffectiveFrom: &effectiveFrom, EffectiveUntil: &effectiveUntil,
	})
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "198.51.100.10", Source: SourceManual})

	if mustMatch(t, env, scopeA(), "198.51.100.10", list.ID).Matched {
		t.Fatalf("list should not match before effectiveFrom")
	}
	env.clock.Set(effectiveFrom)
	if !mustMatch(t, env, scopeA(), "198.51.100.10", list.ID).Matched {
		t.Fatalf("list should match at effectiveFrom")
	}
	env.clock.Set(effectiveUntil)
	if mustMatch(t, env, scopeA(), "198.51.100.10", list.ID).Matched {
		t.Fatalf("list should not match at effectiveUntil")
	}

	reclaim, err := env.service.ReclaimExpired(ctx, scopeA(), "operator")
	if err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if reclaim.ExpiredEntries != 1 || reclaim.ExpiredLists != 1 || len(reclaim.ListIDs) != 1 || reclaim.ListIDs[0] != list.ID {
		t.Fatalf("reclaim result = %+v", reclaim)
	}
	updatedList, err := env.service.GetList(ctx, scopeA(), list.ID)
	if err != nil || updatedList.State != ListExpired {
		t.Fatalf("list state = %+v err=%v", updatedList, err)
	}
	expiredPage, err := env.service.ListEntries(ctx, scopeA(), list.ID, EntryExpired, Paging{Page: 1, PageSize: 20})
	if err != nil || expiredPage.Total != 1 || expiredPage.Items[0].ExpiredAt == nil {
		t.Fatalf("expired entries = %+v err=%v", expiredPage, err)
	}
	events, _ := env.audit.List(ctx, scopeA(), "lists")
	foundReclaim := false
	for _, event := range events {
		if event.Action == AuditExpiredReclaimed {
			foundReclaim = true
		}
	}
	if !foundReclaim {
		t.Fatalf("reclaim audit event missing")
	}
}

// TestTemporaryAllowEntryExpiryAndScope 验证临时放行到期回收与区域作用域校验。
func TestTemporaryAllowEntryExpiryAndScope(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()
	env.clock.Set(testBaseTime)

	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "temp-allow", MatchType: MatchExact})
	expireAt := testBaseTime.Add(time.Hour)
	entryFrom := testBaseTime.Add(30 * time.Minute)
	entryUntil := testBaseTime.Add(2 * time.Hour)
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "198.51.100.20", Source: SourceTempAllow, Reason: "vendor maintenance", ExpireAt: &expireAt},
		EntryInput{Value: "198.51.100.21", Source: SourceAPI, EffectiveFrom: &entryFrom, EffectiveUntil: &entryUntil},
	)

	if !mustMatch(t, env, scopeA(), "198.51.100.20", list.ID).Matched {
		t.Fatalf("temporary allow should match before expireAt")
	}
	if mustMatch(t, env, scopeA(), "198.51.100.21", list.ID).Matched {
		t.Fatalf("entry should not match before effectiveFrom")
	}
	// 非目标区域不生效。
	scopeB := Scope{TenantID: testTenantA, RegionID: testRegionB}
	if mustMatch(t, env, scopeB, "198.51.100.20").Matched {
		t.Fatalf("non-target region must not match")
	}
	if _, err := env.service.Match(ctx, scopeB, MatchRequest{Value: "198.51.100.20", ListIDs: []string{list.ID}}); !errors.Is(err, ErrOutOfScope) {
		t.Fatalf("non-target explicit match error = %v, want ErrOutOfScope", err)
	}

	env.clock.Set(entryFrom)
	if !mustMatch(t, env, scopeA(), "198.51.100.21", list.ID).Matched {
		t.Fatalf("entry should match at effectiveFrom")
	}
	env.clock.Set(expireAt)
	if mustMatch(t, env, scopeA(), "198.51.100.20", list.ID).Matched {
		t.Fatalf("temporary allow should not match at expireAt")
	}
	if !mustMatch(t, env, scopeA(), "198.51.100.21", list.ID).Matched {
		t.Fatalf("second entry still active")
	}
	reclaim, err := env.service.ReclaimExpired(ctx, scopeA(), "operator")
	if err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if reclaim.ExpiredEntries != 1 || reclaim.ExpiredLists != 0 {
		t.Fatalf("reclaim = %+v", reclaim)
	}
	if mustMatch(t, env, scopeA(), "198.51.100.20", list.ID).Matched {
		t.Fatalf("reclaimed entry must not match")
	}
	expired, _ := env.service.ListEntries(ctx, scopeA(), list.ID, EntryExpired, Paging{Page: 1, PageSize: 20})
	if expired.Total != 1 || expired.Items[0].Source != SourceTempAllow {
		t.Fatalf("expired entries = %+v", expired)
	}

	env.clock.Set(entryUntil)
	if mustMatch(t, env, scopeA(), "198.51.100.21", list.ID).Matched {
		t.Fatalf("entry should not match at effectiveUntil")
	}
	reclaim, err = env.service.ReclaimExpired(ctx, scopeA(), "operator")
	if err != nil || reclaim.ExpiredEntries != 1 {
		t.Fatalf("second reclaim = %+v err=%v", reclaim, err)
	}
}

// TestDynamicUnblockAndDisableList 验证动态解封记录原因/审计与禁用名单。
func TestDynamicUnblockAndDisableList(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "unblock-list", MatchType: MatchExact})
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "198.51.100.30", Source: SourceAutoBlock},
		EntryInput{Value: "198.51.100.31", Source: SourceAutoBlock},
	)

	firstMatch := mustMatch(t, env, scopeA(), "198.51.100.30", list.ID)
	if !firstMatch.Matched {
		t.Fatalf("entry should match before unblock")
	}
	result, err := env.service.UnblockEntry(ctx, scopeA(), "analyst", UnblockRequest{
		ListID: list.ID, Value: "198.51.100.30", Reason: "false positive confirmed",
	})
	if err != nil {
		t.Fatalf("unblock by value: %v", err)
	}
	if result.Updated != 1 || result.State != EntryDisabled || result.Reason != "false positive confirmed" {
		t.Fatalf("unblock result = %+v", result)
	}
	if mustMatch(t, env, scopeA(), "198.51.100.30", list.ID).Matched {
		t.Fatalf("disabled entry must not match")
	}

	secondMatch := mustMatch(t, env, scopeA(), "198.51.100.31", list.ID)
	if !secondMatch.Matched || len(secondMatch.Matches) != 1 {
		t.Fatalf("second entry match = %+v", secondMatch)
	}
	entryID := secondMatch.Matches[0].EntryID
	byID, err := env.service.UnblockEntry(ctx, scopeA(), "analyst", UnblockRequest{
		ListID: list.ID, EntryID: entryID, Reason: "ticket-123",
	})
	if err != nil || byID.Updated != 1 || byID.EntryID != entryID {
		t.Fatalf("unblock by id = %+v err=%v", byID, err)
	}
	if mustMatch(t, env, scopeA(), "198.51.100.31", list.ID).Matched {
		t.Fatalf("entry disabled by id must not match")
	}

	if _, err := env.service.UnblockEntry(ctx, scopeA(), "analyst", UnblockRequest{
		ListID: list.ID, Value: "198.51.100.99", Reason: "missing",
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unblock missing error = %v", err)
	}
	if _, err := env.service.UnblockEntry(ctx, scopeA(), "analyst", UnblockRequest{
		ListID: list.ID, Value: "198.51.100.30",
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("unblock without reason error = %v", err)
	}
	if _, err := env.service.UnblockEntry(ctx, Scope{TenantID: testTenantA, RegionID: testRegionB}, "analyst", UnblockRequest{
		ListID: list.ID, Value: "198.51.100.30", Reason: "cross-region",
	}); !errors.Is(err, ErrOutOfScope) {
		t.Fatalf("cross-region unblock error = %v", err)
	}

	// 审计记录包含原因且哈希链有效。
	events, _ := env.audit.List(ctx, scopeA(), list.ID)
	revoked := 0
	for _, event := range events {
		if event.Action == AuditEntryRevoked {
			revoked++
			if event.Reason == "" || event.Actor != "analyst" {
				t.Fatalf("revoke audit = %+v", event)
			}
		}
	}
	if revoked != 2 {
		t.Fatalf("revoke audit count = %d", revoked)
	}
	verification, _ := env.audit.Verify(ctx, scopeA())
	if !verification.Valid {
		t.Fatalf("audit chain invalid: %+v", verification)
	}

	disabled, err := env.service.DisableList(ctx, scopeA(), "admin", list.ID)
	if err != nil || disabled.State != ListDisabled {
		t.Fatalf("disable list = %+v err=%v", disabled, err)
	}
	if mustMatch(t, env, scopeA(), "198.51.100.31", list.ID).Matched {
		t.Fatalf("disabled list must not match")
	}
	if _, err := env.service.AddEntries(ctx, scopeA(), "admin", BatchRequest{
		ListID: list.ID, Entries: []EntryInput{{Value: "198.51.100.40"}},
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("batch on disabled list error = %v, want ErrConflict", err)
	}
}

// TestAuditChainVerifyDetectsTamper 覆盖 STD-DATA-001 §9 审计哈希链防篡改校验。
func TestAuditChainVerifyDetectsTamper(t *testing.T) {
	clock := &fakeClock{now: testBaseTime}
	log := NewMemoryAuditLog(clock.Now, randomID)
	ctx := context.Background()
	if _, err := log.Append(ctx, AuditEvent{
		TenantID: testTenantA, RegionID: testRegionA, Actor: "admin",
		Action: AuditListCreated, Resource: "lst-1", Detail: map[string]any{"version": 1},
	}); err != nil {
		t.Fatalf("append 1: %v", err)
	}
	if _, err := log.Append(ctx, AuditEvent{
		TenantID: testTenantA, RegionID: testRegionA, Actor: "admin",
		Action: AuditListUpdated, Resource: "lst-1", Detail: map[string]any{"version": 2},
	}); err != nil {
		t.Fatalf("append 2: %v", err)
	}
	verification, err := log.Verify(ctx, scopeA())
	if err != nil || !verification.Valid || verification.Length != 2 {
		t.Fatalf("verification = %+v err=%v", verification, err)
	}

	key := testTenantA + "\x00" + testRegionA
	log.chains[key].events[0].Detail["version"] = 99
	tampered, err := log.Verify(ctx, scopeA())
	if err != nil {
		t.Fatalf("verify tampered: %v", err)
	}
	if tampered.Valid || len(tampered.Problems) == 0 || tampered.Problems[0] == "" {
		t.Fatalf("tampered verification = %+v", tampered)
	}
}
