package lists

import (
	"context"
	"testing"
	"time"
)

// FR-POL-05：自动拉黑条目写入、重复触发幂等更新、到期回收与区域审计。
func TestAutoBlockEntryUpsertExpiryAndAuditFR_POL_05(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "auto-block-list", MatchType: MatchExact})
	expireAt := testBaseTime.Add(time.Hour)

	result, err := env.service.AutoBlockEntry(ctx, scopeA(), "auto-block", list.ID, EntryInput{
		Value: "198.51.100.30", Source: SourceCompliance,
		Reason: "auto-block: trigger=COMPLIANCE rule=R-USB-001", ExpireAt: &expireAt,
	})
	if err != nil {
		t.Fatalf("auto block: %v", err)
	}
	if result.Created != 1 || result.Updated != 0 || result.Failed != 0 {
		t.Fatalf("result=%+v", result)
	}
	if !mustMatch(t, env, scopeA(), "198.51.100.30", list.ID).Matched {
		t.Fatal("auto-blocked value should match")
	}
	entries, err := env.service.ListEntries(ctx, scopeA(), list.ID, "", Paging{Page: 1, PageSize: 20})
	if err != nil || entries.Total != 1 || entries.Items[0].Source != SourceCompliance ||
		entries.Items[0].State != EntryActive {
		t.Fatalf("entries=%+v err=%v", entries, err)
	}

	// 重复触发按 UPSERT 更新到期时间且不产生重复条目。
	extended := testBaseTime.Add(3 * time.Hour)
	second, err := env.service.AutoBlockEntry(ctx, scopeA(), "auto-block", list.ID, EntryInput{
		Value: "198.51.100.30", Source: SourceThreat,
		Reason: "auto-block: trigger=THREAT rule=R-IDS-001", ExpireAt: &extended,
	})
	if err != nil {
		t.Fatalf("second auto block: %v", err)
	}
	if second.Created != 0 || second.Updated != 1 {
		t.Fatalf("second result=%+v", second)
	}
	entries, _ = env.service.ListEntries(ctx, scopeA(), list.ID, "", Paging{Page: 1, PageSize: 20})
	if entries.Total != 1 || entries.Items[0].Source != SourceThreat {
		t.Fatalf("updated entries=%+v", entries)
	}
	events, _ := env.audit.List(ctx, scopeA(), list.ID)
	found := false
	for _, event := range events {
		if event.Action == AuditEntriesAutoBlock {
			found = true
			if _, leaked := event.Detail["value"]; leaked {
				t.Fatalf("auto-block audit must not include plaintext value: %+v", event.Detail)
			}
		}
	}
	if !found {
		t.Fatal("auto-block audit event missing")
	}
	env.clock.Set(testBaseTime.Add(2 * time.Hour))
	if !mustMatch(t, env, scopeA(), "198.51.100.30", list.ID).Matched {
		t.Fatal("entry should remain active before extended expiry")
	}
	env.clock.Set(extended)
	if mustMatch(t, env, scopeA(), "198.51.100.30", list.ID).Matched {
		t.Fatal("entry should expire at expireAt")
	}
	if _, err := env.service.AutoBlockEntry(ctx, Scope{TenantID: testTenantA, RegionID: testRegionB},
		"auto-block", list.ID, EntryInput{Value: "198.51.100.31"}); err == nil {
		t.Fatal("non-target region auto-block must fail")
	}
}
