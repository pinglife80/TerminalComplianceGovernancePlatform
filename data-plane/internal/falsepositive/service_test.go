package falsepositive

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const (
	testTenantA = "11111111-1111-4111-8111-111111111111"
	testRegionA = "22222222-2222-4222-8222-222222222222"
	testTenantB = "44444444-4444-4444-8444-444444444444"
	testRegionB = "55555555-5555-4555-8555-555555555555"
	testHash    = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

var testNow = time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)

func scopeA() Scope { return Scope{TenantID: testTenantA, RegionID: testRegionA} }

func newTestService(t *testing.T) (*Service, *MemoryStore, *MemoryAuditSink, *fakeUnblocker) {
	t.Helper()
	store := NewMemoryStore()
	audit := NewMemoryAuditSink()
	unblocker := &fakeUnblocker{updated: 2}
	counter := 0
	service, err := NewService(store, Options{
		Now:   func() time.Time { return testNow },
		Audit: audit,
		IDGenerator: func(prefix string) string {
			counter++
			return prefix + "-" + strings.Repeat("x", 4) + string(rune('0'+counter))
		},
		Unblocker: unblocker,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return service, store, audit, unblocker
}

func seedResult(store *MemoryStore, scope Scope, resultID, verdict string) {
	store.PutResult(scope, ResultSnapshot{
		ResultID: resultID, TenantID: scope.TenantID, RegionID: scope.RegionID,
		DeviceIDHash: testHash, EventID: "evt-1", RuleID: "R-USB-001", RuleVersion: "v1",
		Verdict: verdict, MatchedEvidence: []string{"device.mac in_list bad-usb"},
	})
}

type fakeUnblocker struct {
	called  bool
	scope   Scope
	actor   string
	listID  string
	entryID string
	reason  string
	updated int
	err     error
}

func (f *fakeUnblocker) UnblockEntry(
	_ context.Context, scope Scope, actor, listID, entryID, reason string) (int, error) {
	f.called = true
	f.scope = scope
	f.actor = actor
	f.listID = listID
	f.entryID = entryID
	f.reason = reason
	if f.err != nil {
		return 0, f.err
	}
	return f.updated, nil
}

// TestMarkFalsePositiveClosesLoopAndIsIdempotent 验证 UC-05 主链路：
// 标记误报 → 复核记录 → 样例反馈 → 改进项 → 审计；重复标记幂等。
func TestMarkFalsePositiveClosesLoopAndIsIdempotent(t *testing.T) {
	service, store, audit, _ := newTestService(t)
	seedResult(store, scopeA(), "res-1", "FAIL")
	ctx := context.Background()

	result, err := service.Mark(ctx, scopeA(), "analyst-1", MarkRequest{
		ResultID: "res-1", Reason: "规则误命中合法设备",
	})
	if err != nil {
		t.Fatalf("mark: %v", err)
	}
	if result.AlreadyMarked {
		t.Fatalf("first mark should not be alreadyMarked")
	}
	if result.Review.ResultID != "res-1" || result.Review.Category != CategoryRule ||
		result.Review.MarkedBy != "analyst-1" || result.Review.RuleID != "R-USB-001" {
		t.Fatalf("review = %+v", result.Review)
	}
	if result.Sample.ExpectedVerdict != "PASS" || result.Sample.Source != SampleSourceFalsePositive ||
		len(result.Sample.MatchedEvidence) != 1 {
		t.Fatalf("sample = %+v", result.Sample)
	}
	if result.Improvement.Status != ImprovementStatusOpen ||
		result.Improvement.SourceReviewID != result.Review.ReviewID ||
		!strings.Contains(result.Improvement.Summary, "R-USB-001@v1") {
		t.Fatalf("improvement = %+v", result.Improvement)
	}
	events := audit.Events()
	if len(events) != 1 || events[0].Action != AuditActionMarked ||
		events[0].Resource != "compliance_result:res-1" || events[0].Reason != "规则误命中合法设备" {
		t.Fatalf("audit = %+v", events)
	}
	if events[0].Detail["sampleId"] != result.Review.SampleID ||
		events[0].Detail["improvementId"] != result.Review.ImprovementID {
		t.Fatalf("audit detail = %+v", events[0].Detail)
	}
	snapshot, err := store.FindResult(ctx, scopeA(), "res-1")
	if err != nil || !snapshot.FalsePositive {
		t.Fatalf("result should be marked false positive: %+v err=%v", snapshot, err)
	}

	duplicate, err := service.Mark(ctx, scopeA(), "analyst-2", MarkRequest{
		ResultID: "res-1", Reason: "重复提交",
	})
	if err != nil {
		t.Fatalf("duplicate mark: %v", err)
	}
	if !duplicate.AlreadyMarked || duplicate.Review.ReviewID != result.Review.ReviewID {
		t.Fatalf("duplicate = %+v", duplicate)
	}
	if len(audit.Events()) != 1 {
		t.Fatalf("duplicate should not append audit, got %d", len(audit.Events()))
	}
	reviews, err := service.ListReviews(ctx, scopeA(), ReviewFilter{}, Paging{Page: 1, PageSize: 20})
	if err != nil || reviews.Total != 1 {
		t.Fatalf("reviews = %+v err=%v", reviews, err)
	}
	samples, err := service.ListSamples(ctx, scopeA(), SampleFilter{}, Paging{Page: 1, PageSize: 20})
	if err != nil || samples.Total != 1 || samples.Items[0].SampleID != result.Sample.SampleID {
		t.Fatalf("samples = %+v err=%v", samples, err)
	}
	improvements, err := service.ListImprovements(ctx, scopeA(), ImprovementFilter{}, Paging{Page: 1, PageSize: 20})
	if err != nil || improvements.Total != 1 || improvements.Items[0].ImprovementID != result.Improvement.ImprovementID {
		t.Fatalf("improvements = %+v err=%v", improvements, err)
	}
}

func TestMarkFalsePositiveValidatesVerdictScopeAndReason(t *testing.T) {
	service, store, audit, _ := newTestService(t)
	seedResult(store, scopeA(), "res-pass", "PASS")
	seedResult(store, scopeA(), "res-unknown", "UNKNOWN")
	seedResult(store, scopeA(), "res-fail", "FAIL")
	ctx := context.Background()

	cases := []struct {
		name   string
		scope  Scope
		actor  string
		req    MarkRequest
		target error
	}{
		{"pass", scopeA(), "analyst", MarkRequest{ResultID: "res-pass", Reason: "x"}, ErrValidation},
		{"unknown", scopeA(), "analyst", MarkRequest{ResultID: "res-unknown", Reason: "x"}, ErrValidation},
		{"empty reason", scopeA(), "analyst", MarkRequest{ResultID: "res-fail", Reason: "  "}, ErrValidation},
		{"long reason", scopeA(), "analyst", MarkRequest{ResultID: "res-fail", Reason: strings.Repeat("误", 501)}, ErrValidation},
		{"bad category", scopeA(), "analyst", MarkRequest{ResultID: "res-fail", Reason: "x", Category: "NOPE"}, ErrValidation},
		{"unknown result", scopeA(), "analyst", MarkRequest{ResultID: "res-missing", Reason: "x"}, ErrNotFound},
		{"cross tenant", Scope{TenantID: testTenantB, RegionID: testRegionB}, "analyst",
			MarkRequest{ResultID: "res-fail", Reason: "x"}, ErrNotFound},
		{"missing scope", Scope{}, "analyst", MarkRequest{ResultID: "res-fail", Reason: "x"}, ErrValidation},
		{"list without entry", scopeA(), "analyst",
			MarkRequest{ResultID: "res-fail", Reason: "x", ListID: "lst-1"}, ErrValidation},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := service.Mark(ctx, testCase.scope, testCase.actor, testCase.req)
			if !errors.Is(err, testCase.target) {
				t.Fatalf("err = %v, want %v", err, testCase.target)
			}
		})
	}
	if len(audit.Events()) != 0 {
		t.Fatalf("invalid marks must not write audit: %+v", audit.Events())
	}
	snapshot, _ := store.FindResult(ctx, scopeA(), "res-fail")
	if snapshot.FalsePositive {
		t.Fatalf("failed validation must not mark result")
	}
}

func TestMarkWithListUnblockRecordsReasonAndFailure(t *testing.T) {
	service, store, audit, unblocker := newTestService(t)
	seedResult(store, scopeA(), "res-1", "FAIL")
	ctx := context.Background()

	result, err := service.Mark(ctx, scopeA(), "analyst-1", MarkRequest{
		ResultID: "res-1", Reason: "名单误命中供应商设备",
		ListID: "lst-1", EntryID: "ent-1",
	})
	if err != nil {
		t.Fatalf("mark with unblock: %v", err)
	}
	if !unblocker.called || unblocker.listID != "lst-1" || unblocker.entryID != "ent-1" {
		t.Fatalf("unblocker = %+v", unblocker)
	}
	if !strings.Contains(unblocker.reason, "名单误命中供应商设备") || !strings.Contains(unblocker.reason, result.Review.ReviewID) {
		t.Fatalf("unblock reason = %q", unblocker.reason)
	}
	if result.Review.Category != CategoryList || !result.Review.ListUnblocked ||
		result.Review.ListUnblockCount != 2 {
		t.Fatalf("review = %+v", result.Review)
	}
	if audit.Events()[0].Detail["listUnblocked"] != true {
		t.Fatalf("audit detail = %+v", audit.Events()[0].Detail)
	}

	seedResult(store, scopeA(), "res-2", "FAIL")
	unblocker.err = errors.New("名单条目不存在")
	_, err = service.Mark(ctx, scopeA(), "analyst-1", MarkRequest{
		ResultID: "res-2", Reason: "名单误命中", ListID: "lst-1", EntryID: "ent-missing",
	})
	if !errors.Is(err, ErrUnblock) {
		t.Fatalf("unblock failure err = %v", err)
	}
	snapshot, _ := store.FindResult(ctx, scopeA(), "res-2")
	if snapshot.FalsePositive {
		t.Fatalf("unblock failure must abort mark")
	}
	if len(audit.Events()) != 1 {
		t.Fatalf("unblock failure must not write audit")
	}
}

type fakeAlertCloser struct {
	called       bool
	tenantID     string
	regionID     string
	deviceIDHash string
	ruleID       string
	actor        string
	note         string
	closed       int
	err          error
}

func (f *fakeAlertCloser) CloseRelatedByDeviceRule(
	_ context.Context, tenantID, regionID, deviceIDHash, ruleID, actor, note string) (int, error) {
	f.called = true
	f.tenantID = tenantID
	f.regionID = regionID
	f.deviceIDHash = deviceIDHash
	f.ruleID = ruleID
	f.actor = actor
	f.note = note
	if f.err != nil {
		return 0, f.err
	}
	return f.closed, nil
}

func TestMarkWithListUnblockClosesRelatedAlerts(t *testing.T) {
	store := NewMemoryStore()
	audit := NewMemoryAuditSink()
	unblocker := &fakeUnblocker{updated: 1}
	closer := &fakeAlertCloser{closed: 2}
	counter := 0
	service, err := NewService(store, Options{
		Now:         func() time.Time { return testNow },
		Audit:       audit,
		Unblocker:   unblocker,
		AlertCloser: closer,
		IDGenerator: func(prefix string) string {
			counter++
			return prefix + "-" + strings.Repeat("x", 4) + string(rune('0'+counter))
		},
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	seedResult(store, scopeA(), "res-1", "FAIL")
	ctx := context.Background()
	result, err := service.Mark(ctx, scopeA(), "analyst-1", MarkRequest{
		ResultID: "res-1", Reason: "名单误命中供应商设备",
		ListID: "lst-1", EntryID: "ent-1",
	})
	if err != nil {
		t.Fatalf("mark with unblock: %v", err)
	}
	if !closer.called || closer.tenantID != testTenantA || closer.regionID != testRegionA ||
		closer.deviceIDHash != testHash || closer.ruleID != "R-USB-001" ||
		closer.actor != "analyst-1" || !strings.Contains(closer.note, result.Review.ReviewID) ||
		!strings.Contains(closer.note, "名单误命中供应商设备") {
		t.Fatalf("alert closer = %+v", closer)
	}
	if audit.Events()[0].Detail["alertsClosed"] != 2 {
		t.Fatalf("audit detail = %+v", audit.Events()[0].Detail)
	}

	seedResult(store, scopeA(), "res-error", "FAIL")
	closer.err = errors.New("告警存储不可用")
	_, err = service.Mark(ctx, scopeA(), "analyst-1", MarkRequest{
		ResultID: "res-error", Reason: "名单误命中", ListID: "lst-1", EntryID: "ent-1",
	})
	if !errors.Is(err, ErrAlertClose) {
		t.Fatalf("alert close failure err = %v", err)
	}
	snapshot, _ := store.FindResult(ctx, scopeA(), "res-error")
	if snapshot.FalsePositive {
		t.Fatalf("alert close failure must abort mark")
	}
}

func TestListFiltersCategoryStatusAndPaging(t *testing.T) {
	service, store, _, _ := newTestService(t)
	seedResult(store, scopeA(), "res-1", "FAIL")
	seedResult(store, scopeA(), "res-2", "FAIL")
	ctx := context.Background()
	if _, err := service.Mark(ctx, scopeA(), "analyst", MarkRequest{ResultID: "res-1", Reason: "规则误报"}); err != nil {
		t.Fatalf("mark res-1: %v", err)
	}
	if _, err := service.Mark(ctx, scopeA(), "analyst", MarkRequest{
		ResultID: "res-2", Reason: "名单误报", ListID: "lst-1", EntryID: "ent-1",
	}); err != nil {
		t.Fatalf("mark res-2: %v", err)
	}
	filtered, err := service.ListReviews(ctx, scopeA(), ReviewFilter{Category: "list"}, Paging{Page: 1, PageSize: 20})
	if err != nil || filtered.Total != 1 || filtered.Items[0].ResultID != "res-2" {
		t.Fatalf("filtered = %+v err=%v", filtered, err)
	}
	paged, err := service.ListReviews(ctx, scopeA(), ReviewFilter{}, Paging{Page: 1, PageSize: 1})
	if err != nil || paged.Total != 2 || len(paged.Items) != 1 {
		t.Fatalf("paged = %+v err=%v", paged, err)
	}
	if _, err := service.ListReviews(ctx, scopeA(), ReviewFilter{Category: "BAD"}, Paging{Page: 1, PageSize: 20}); !errors.Is(err, ErrValidation) {
		t.Fatalf("bad category err = %v", err)
	}
	if _, err := service.ListImprovements(ctx, scopeA(), ImprovementFilter{Status: "BAD"}, Paging{Page: 1, PageSize: 20}); !errors.Is(err, ErrValidation) {
		t.Fatalf("bad status err = %v", err)
	}
	if _, err := service.ListReviews(ctx, scopeA(), ReviewFilter{}, Paging{Page: 0, PageSize: 20}); !errors.Is(err, ErrValidation) {
		t.Fatalf("bad paging err = %v", err)
	}
	other, err := service.ListReviews(ctx, Scope{TenantID: testTenantB, RegionID: testRegionB}, ReviewFilter{}, Paging{Page: 1, PageSize: 20})
	if err != nil || other.Total != 0 {
		t.Fatalf("cross scope = %+v err=%v", other, err)
	}
}

func TestAuditFailureIsReturned(t *testing.T) {
	service, store, audit, _ := newTestService(t)
	seedResult(store, scopeA(), "res-1", "FAIL")
	audit.SetFailure(errors.New("audit unavailable"))
	_, err := service.Mark(context.Background(), scopeA(), "analyst", MarkRequest{ResultID: "res-1", Reason: "x"})
	if err == nil || !strings.Contains(err.Error(), "audit unavailable") {
		t.Fatalf("mark err = %v", err)
	}
}
