package fingerprint_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/fingerprint"
)

const (
	testTenant = "11111111-1111-4111-8111-111111111111"
	testRegion = "22222222-2222-4222-8222-222222222222"
	testDevice = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

var testScope = fingerprint.Scope{TenantID: testTenant, RegionID: testRegion}

type recordingAudit struct {
	mu      sync.Mutex
	actions []string
	before  []map[string]any
	after   []map[string]any
}

func (r *recordingAudit) Record(
	_ context.Context, _ fingerprint.Scope, _ string, action, _ string,
	before, after map[string]any, _ string, _ time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.actions = append(r.actions, action)
	r.before = append(r.before, before)
	r.after = append(r.after, after)
	return nil
}

func fixedClock() time.Time {
	return time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
}

func boolPtr(value bool) *bool { return &value }

func newTestService(audit fingerprint.AuditWriter, options ...fingerprint.ServiceOption) *fingerprint.Service {
	base := []fingerprint.ServiceOption{fingerprint.WithClock(fixedClock)}
	return fingerprint.NewService(fingerprint.NewMemoryStore(), audit, append(base, options...)...)
}

func TestFingerprintClassifyUpsertAndAccuracy(t *testing.T) {
	ctx := context.Background()
	audit := &recordingAudit{}
	service := newTestService(audit)

	uaRule, err := service.UpsertRule(ctx, testScope, fingerprint.UpsertRuleInput{
		Name: "Windows 10 工作站", SignalType: fingerprint.SignalUA,
		MatchType: fingerprint.MatchContains, Pattern: "Windows NT 10.0",
		DeviceType: "WORKSTATION", Vendor: "Microsoft", OSType: "Windows",
		Confidence: 0.55, Priority: 100, Actor: "operator-a",
	})
	if err != nil {
		t.Fatalf("upsert ua rule: %v", err)
	}
	if !strings.HasPrefix(uaRule.FingerprintID, "fp-") || uaRule.Version != 1 || !uaRule.Enabled {
		t.Fatalf("unexpected rule: %+v", uaRule)
	}
	_, err = service.UpsertRule(ctx, testScope, fingerprint.UpsertRuleInput{
		Name: "通用 Windows", SignalType: fingerprint.SignalUA,
		MatchType: fingerprint.MatchContains, Pattern: "Windows NT",
		DeviceType: "PC", Confidence: 0.4, Priority: 50, Actor: "operator-a",
	})
	if err != nil {
		t.Fatalf("upsert fallback rule: %v", err)
	}
	ja3Rule, err := service.UpsertRule(ctx, testScope, fingerprint.UpsertRuleInput{
		Name: "摄像头 JA3", SignalType: fingerprint.SignalJA3,
		MatchType: fingerprint.MatchExact, Pattern: "abc,1,2",
		DeviceType: "IOT_CAMERA", Confidence: 0.95, Priority: 10, Actor: "operator-a",
	})
	if err != nil {
		t.Fatalf("upsert ja3 rule: %v", err)
	}
	if _, err := service.UpsertRule(ctx, testScope, fingerprint.UpsertRuleInput{
		Name: "打印机 DHCP", SignalType: fingerprint.SignalDHCPOption55,
		MatchType: fingerprint.MatchExact, Pattern: "1, 3, 6, 15",
		DeviceType: "PRINTER", Confidence: 0.8, Priority: 20, Actor: "operator-a",
	}); err != nil {
		t.Fatalf("upsert dhcp rule: %v", err)
	}
	if _, err := service.UpsertRule(ctx, testScope, fingerprint.UpsertRuleInput{
		Name: "Cisco 交换机", SignalType: fingerprint.SignalSNMPDesc,
		MatchType: fingerprint.MatchContains, Pattern: "Cisco IOS",
		DeviceType: "SWITCH", Vendor: "Cisco", OSType: "IOS",
		Confidence: 0.9, Priority: 30, Actor: "operator-a",
	}); err != nil {
		t.Fatalf("upsert snmp rule: %v", err)
	}

	updated, err := service.UpsertRule(ctx, testScope, fingerprint.UpsertRuleInput{
		FingerprintID: uaRule.FingerprintID,
		Name:          "Windows 10 工作站（修订）", SignalType: fingerprint.SignalUA,
		MatchType: fingerprint.MatchContains, Pattern: "Windows NT 10.0",
		DeviceType: "WORKSTATION", Vendor: "Microsoft", OSType: "Windows",
		Confidence: 0.58, Priority: 100, Enabled: boolPtr(true), Actor: "operator-b",
	})
	if err != nil {
		t.Fatalf("update ua rule: %v", err)
	}
	if updated.Version != 2 || updated.CreatedBy != "operator-a" || updated.UpdatedBy != "operator-b" ||
		updated.Confidence != 0.58 {
		t.Fatalf("unexpected updated rule: %+v", updated)
	}
	if _, err := service.UpsertRule(ctx, testScope, fingerprint.UpsertRuleInput{
		Name: "重复规则", SignalType: fingerprint.SignalUA,
		MatchType: fingerprint.MatchContains, Pattern: "windows nt 10.0",
		DeviceType: "DUP", Confidence: 0.7, Actor: "operator-a",
	}); !errors.Is(err, fingerprint.ErrConflict) {
		t.Fatalf("duplicate pattern err = %v, want ErrConflict", err)
	}
	if _, err := service.UpsertRule(ctx, testScope, fingerprint.UpsertRuleInput{
		FingerprintID: "fp-0000000000000000", Name: "不存在", SignalType: fingerprint.SignalUA,
		MatchType: fingerprint.MatchExact, Pattern: "x", DeviceType: "X",
		Confidence: 0.7, Actor: "operator-a",
	}); !errors.Is(err, fingerprint.ErrNotFound) {
		t.Fatalf("missing rule err = %v, want ErrNotFound", err)
	}

	classification, matched, err := service.Classify(ctx, testScope, map[string]any{
		"http.user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64)",
	})
	if err != nil || !matched {
		t.Fatalf("classify UA matched=%v err=%v", matched, err)
	}
	if classification.DeviceType != "WORKSTATION" || classification.Confidence != 0.58 ||
		!classification.ReviewRequired || classification.FingerprintID != uaRule.FingerprintID ||
		classification.SignalType != fingerprint.SignalUA {
		t.Fatalf("unexpected UA classification: %+v", classification)
	}
	if _, matched, _ := service.Classify(ctx, testScope, map[string]any{
		"user_agent": "Windows NT 6.1",
	}); !matched {
		t.Fatal("fallback UA rule must match")
	}
	ja3, matched, err := service.Classify(ctx, testScope, map[string]any{"tls.ja3": "abc,1,2"})
	if err != nil || !matched || ja3.DeviceType != "IOT_CAMERA" || ja3.ReviewRequired ||
		ja3.FingerprintID != ja3Rule.FingerprintID {
		t.Fatalf("unexpected JA3 classification: %+v matched=%v err=%v", ja3, matched, err)
	}
	dhcp, matched, err := service.Classify(ctx, testScope, map[string]any{
		"dhcp.option55": []any{float64(1), float64(3), float64(6), float64(15)},
	})
	if err != nil || !matched || dhcp.DeviceType != "PRINTER" || dhcp.ReviewRequired {
		t.Fatalf("unexpected DHCP classification: %+v matched=%v err=%v", dhcp, matched, err)
	}
	snmp, matched, err := service.Classify(ctx, testScope, map[string]any{
		"snmp.sys_descr": "Cisco IOS Software, C2960",
	})
	if err != nil || !matched || snmp.DeviceType != "SWITCH" || snmp.Vendor != "Cisco" {
		t.Fatalf("unexpected SNMP classification: %+v matched=%v err=%v", snmp, matched, err)
	}
	if _, matched, err := service.Classify(ctx, testScope, map[string]any{
		"http.user_agent": "curl/8.5.0",
	}); err != nil || matched {
		t.Fatalf("unknown UA matched=%v err=%v", matched, err)
	}

	ruleList, err := service.ListRules(ctx, testScope)
	if err != nil || len(ruleList) != 5 {
		t.Fatalf("rules=%+v err=%v", ruleList, err)
	}
	if ruleList[0].Priority < ruleList[len(ruleList)-1].Priority {
		t.Fatalf("rules not sorted by priority desc: %+v", ruleList)
	}

	review, err := service.RecordReview(ctx, testScope, fingerprint.ReviewInput{
		DeviceIDHash: testDevice, EventID: "evt-1", FingerprintID: uaRule.FingerprintID,
		ObservedType: "WORKSTATION", ObservedConfidence: 0.58,
		SignalType: fingerprint.SignalUA, SignalValue: "Mozilla/5.0 (Windows NT 10.0)",
	})
	if err != nil {
		t.Fatalf("record review: %v", err)
	}
	duplicate, err := service.RecordReview(ctx, testScope, fingerprint.ReviewInput{
		DeviceIDHash: testDevice, ObservedType: "WORKSTATION", ObservedConfidence: 0.58,
		SignalType: fingerprint.SignalUA,
	})
	if err != nil || duplicate.ReviewID != review.ReviewID {
		t.Fatalf("idempotent review = %+v err=%v", duplicate, err)
	}
	open, err := service.ListReviews(ctx, testScope, fingerprint.ReviewOpen)
	if err != nil || len(open) != 1 || open[0].Status != fingerprint.ReviewOpen {
		t.Fatalf("open reviews=%+v err=%v", open, err)
	}

	stats, err := service.Accuracy(ctx, testScope)
	if err != nil || stats.RuleCount != 5 || stats.EnabledRuleCount != 5 ||
		stats.OpenReviewCount != 1 || stats.ReviewedCount != 0 {
		t.Fatalf("initial accuracy=%+v err=%v", stats, err)
	}
	resolved, err := service.ResolveReview(ctx, testScope, review.ReviewID, fingerprint.ResolutionInput{
		Decision: fingerprint.ReviewConfirmed, Actor: "reviewer-a", Note: "确认为工作站",
	})
	if err != nil {
		t.Fatalf("resolve confirm: %v", err)
	}
	if resolved.Status != fingerprint.ReviewConfirmed || resolved.ReviewedType != "WORKSTATION" ||
		resolved.ReviewedBy != "reviewer-a" || resolved.ReviewedAt == nil {
		t.Fatalf("unexpected resolved review: %+v", resolved)
	}
	if _, err := service.ResolveReview(ctx, testScope, review.ReviewID, fingerprint.ResolutionInput{
		Decision: fingerprint.ReviewDismissed, Actor: "reviewer-a",
	}); !errors.Is(err, fingerprint.ErrConflict) {
		t.Fatalf("duplicate resolve err = %v, want ErrConflict", err)
	}

	second, err := service.RecordReview(ctx, testScope, fingerprint.ReviewInput{
		DeviceIDHash: strings.Repeat("b", 64), ObservedType: "WORKSTATION",
		ObservedConfidence: 0.4, SignalType: fingerprint.SignalUA,
	})
	if err != nil {
		t.Fatalf("record second review: %v", err)
	}
	if _, err := service.ResolveReview(ctx, testScope, second.ReviewID, fingerprint.ResolutionInput{
		Decision: fingerprint.ReviewCorrected, ReviewedType: "LAPTOP", Actor: "reviewer-b",
	}); err != nil {
		t.Fatalf("resolve corrected: %v", err)
	}
	stats, err = service.Accuracy(ctx, testScope)
	if err != nil || stats.ConfirmedCount != 1 || stats.CorrectedCount != 1 ||
		stats.ReviewedCount != 2 || stats.Accuracy != 0.5 || len(stats.ByDeviceType) != 1 ||
		stats.ByDeviceType[0].DeviceType != "WORKSTATION" ||
		stats.ByDeviceType[0].Accuracy != 0.5 {
		t.Fatalf("accuracy after resolutions=%+v err=%v", stats, err)
	}
	if len(audit.actions) == 0 {
		t.Fatal("expected fingerprint audit events")
	}
	seenActions := map[string]bool{}
	for _, action := range audit.actions {
		seenActions[action] = true
	}
	if !seenActions["fingerprint.upsert"] || !seenActions["fingerprint.review.resolve"] {
		t.Fatalf("audit actions = %v", audit.actions)
	}

	invalidInputs := []fingerprint.UpsertRuleInput{
		{Name: "", SignalType: fingerprint.SignalUA, MatchType: fingerprint.MatchExact, Pattern: "x", DeviceType: "X", Confidence: 0.5},
		{Name: "x", SignalType: "BAD", MatchType: fingerprint.MatchExact, Pattern: "x", DeviceType: "X", Confidence: 0.5},
		{Name: "x", SignalType: fingerprint.SignalUA, MatchType: "BAD", Pattern: "x", DeviceType: "X", Confidence: 0.5},
		{Name: "x", SignalType: fingerprint.SignalUA, MatchType: fingerprint.MatchExact, Pattern: "", DeviceType: "X", Confidence: 0.5},
		{Name: "x", SignalType: fingerprint.SignalUA, MatchType: fingerprint.MatchExact, Pattern: "x", DeviceType: "", Confidence: 0.5},
		{Name: "x", SignalType: fingerprint.SignalUA, MatchType: fingerprint.MatchExact, Pattern: "x", DeviceType: "X", Confidence: 1.5},
		{Name: "x", SignalType: fingerprint.SignalUA, MatchType: fingerprint.MatchExact, Pattern: "x", DeviceType: "X", Confidence: 0.5, Priority: 1001},
	}
	for index, input := range invalidInputs {
		if _, err := service.UpsertRule(ctx, testScope, input); !errors.Is(err, fingerprint.ErrInvalid) {
			t.Fatalf("invalid input %d err = %v", index, err)
		}
	}
	if _, err := service.ResolveReview(ctx, testScope, "bad-id", fingerprint.ResolutionInput{
		Decision: fingerprint.ReviewConfirmed, Actor: "a",
	}); !errors.Is(err, fingerprint.ErrInvalid) {
		t.Fatalf("bad review id err = %v", err)
	}
	if _, err := service.ResolveReview(ctx, testScope, review.ReviewID, fingerprint.ResolutionInput{
		Decision: fingerprint.ReviewCorrected, Actor: "a",
	}); !errors.Is(err, fingerprint.ErrInvalid) {
		t.Fatalf("corrected without type err = %v", err)
	}
	if _, err := service.ResolveReview(ctx, testScope, "11111111-1111-4111-8111-111111111111",
		fingerprint.ResolutionInput{Decision: fingerprint.ReviewConfirmed, Actor: "a"}); !errors.Is(err, fingerprint.ErrNotFound) {
		t.Fatalf("unknown review err = %v", err)
	}
	if _, err := service.ListReviews(ctx, testScope, "BAD"); !errors.Is(err, fingerprint.ErrInvalid) {
		t.Fatalf("bad status err = %v", err)
	}
}

type customExtractor struct{}

func (customExtractor) Supports(field string) bool { return field == "x.custom" }

func (customExtractor) Extract(fields map[string]any) (fingerprint.Signal, bool) {
	value, ok := fields["x.custom"].(string)
	if !ok || value == "" {
		return fingerprint.Signal{}, false
	}
	return fingerprint.Signal{Type: fingerprint.SignalUA, Value: value}, true
}

func TestFingerprintCustomExtractorSPI(t *testing.T) {
	ctx := context.Background()
	service := newTestService(nil, fingerprint.WithExtractor(customExtractor{}))
	if _, err := service.UpsertRule(ctx, testScope, fingerprint.UpsertRuleInput{
		Name: "Custom SDK", SignalType: fingerprint.SignalUA, MatchType: fingerprint.MatchExact,
		Pattern: "Custom-Agent/1.0", DeviceType: "CUSTOM_AGENT", Confidence: 0.85, Actor: "operator-a",
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	result, matched, err := service.Classify(ctx, testScope, map[string]any{"x.custom": "Custom-Agent/1.0"})
	if err != nil || !matched || result.DeviceType != "CUSTOM_AGENT" || result.ReviewRequired {
		t.Fatalf("custom extractor classification = %+v matched=%v err=%v", result, matched, err)
	}
}

func TestFingerprintHandlerRoutes(t *testing.T) {
	ctx := context.Background()
	service := newTestService(nil)
	rulesHandler := fingerprint.NewRulesHandler(service)
	accuracyHandler := fingerprint.NewAccuracyHandler(service)
	reviewsHandler := fingerprint.NewReviewsHandler(service)
	resolveHandler := fingerprint.NewReviewResolveHandler(service)

	post := func(handler http.Handler, target, roles, actor, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
		req.Header.Set("X-Tenant-Id", testTenant)
		req.Header.Set("X-Region-Id", testRegion)
		req.Header.Set("X-Roles", roles)
		if actor != "" {
			req.Header.Set("X-User-Id", actor)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	get := func(handler http.Handler, target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("X-Tenant-Id", testTenant)
		req.Header.Set("X-Region-Id", testRegion)
		req.Header.Set("X-Roles", "VIEWER")
		req.Header.Set("X-User-Id", "viewer-1")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	viewerCreate := post(rulesHandler, "/api/v1/fingerprints", "VIEWER", "viewer-1",
		`{"name":"x","signalType":"UA","matchType":"CONTAINS","pattern":"Chrome","deviceType":"PC","confidence":0.8}`)
	if viewerCreate.Code != http.StatusForbidden {
		t.Fatalf("viewer create status = %d", viewerCreate.Code)
	}
	missingConfidence := post(rulesHandler, "/api/v1/fingerprints", "OPERATOR", "operator-1",
		`{"name":"x","signalType":"UA","matchType":"CONTAINS","pattern":"Chrome","deviceType":"PC"}`)
	if missingConfidence.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing confidence status = %d", missingConfidence.Code)
	}
	unknownField := post(rulesHandler, "/api/v1/fingerprints", "OPERATOR", "operator-1",
		`{"name":"x","unknown":1}`)
	if unknownField.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown field status = %d", unknownField.Code)
	}
	created := post(rulesHandler, "/api/v1/fingerprints", "OPERATOR", "operator-1",
		`{"name":"Chrome 桌面","signalType":"UA","matchType":"CONTAINS","pattern":"Chrome/","deviceType":"DESKTOP","confidence":0.7,"priority":80}`)
	if created.Code != http.StatusOK {
		t.Fatalf("create status = %d body=%s", created.Code, created.Body.String())
	}
	var createdRule fingerprint.Rule
	if err := json.Unmarshal(created.Body.Bytes(), &createdRule); err != nil {
		t.Fatalf("decode created rule: %v", err)
	}
	if createdRule.FingerprintID == "" || createdRule.DeviceType != "DESKTOP" {
		t.Fatalf("created rule = %+v", createdRule)
	}
	conflict := post(rulesHandler, "/api/v1/fingerprints", "OPERATOR", "operator-1",
		`{"name":"重复","signalType":"UA","matchType":"CONTAINS","pattern":"chrome/","deviceType":"DESKTOP","confidence":0.7}`)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("duplicate pattern status = %d body=%s", conflict.Code, conflict.Body.String())
	}
	listed := get(rulesHandler, "/api/v1/fingerprints")
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), createdRule.FingerprintID) {
		t.Fatalf("list status=%d body=%s", listed.Code, listed.Body.String())
	}
	stats := get(accuracyHandler, "/api/v1/fingerprints/accuracy")
	if stats.Code != http.StatusOK || !strings.Contains(stats.Body.String(), `"ruleCount":1`) {
		t.Fatalf("accuracy status=%d body=%s", stats.Code, stats.Body.String())
	}

	review, err := service.RecordReview(ctx, testScope, fingerprint.ReviewInput{
		DeviceIDHash: testDevice, ObservedType: "DESKTOP", ObservedConfidence: 0.55,
		SignalType: fingerprint.SignalUA, SignalValue: "Chrome/120",
	})
	if err != nil {
		t.Fatalf("record review: %v", err)
	}
	reviews := get(reviewsHandler, "/api/v1/fingerprint-reviews?status=OPEN")
	if reviews.Code != http.StatusOK || !strings.Contains(reviews.Body.String(), review.ReviewID) {
		t.Fatalf("reviews status=%d body=%s", reviews.Code, reviews.Body.String())
	}
	badReviewID := post(resolveHandler, "/api/v1/fingerprint-reviews/not-a-uuid/resolve",
		"OPERATOR", "operator-1", `{"decision":"CONFIRMED"}`)
	if badReviewID.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad review id status = %d", badReviewID.Code)
	}
	viewerResolve := post(resolveHandler, "/api/v1/fingerprint-reviews/"+review.ReviewID+"/resolve",
		"VIEWER", "viewer-1", `{"decision":"CONFIRMED"}`)
	if viewerResolve.Code != http.StatusForbidden {
		t.Fatalf("viewer resolve status = %d", viewerResolve.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/fingerprint-reviews/"+review.ReviewID+"/resolve",
		strings.NewReader(`{"decision":"CORRECTED","deviceType":"LAPTOP","note":"实为笔记本"}`))
	req.SetPathValue("reviewId", review.ReviewID)
	req.Header.Set("X-Tenant-Id", testTenant)
	req.Header.Set("X-Region-Id", testRegion)
	req.Header.Set("X-Roles", "OPERATOR")
	req.Header.Set("X-User-Id", "operator-1")
	rec := httptest.NewRecorder()
	resolveHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"CORRECTED"`) ||
		!strings.Contains(rec.Body.String(), `"reviewedType":"LAPTOP"`) {
		t.Fatalf("resolve status=%d body=%s", rec.Code, rec.Body.String())
	}
}
