package query

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeSampleExtractor struct {
	items   []RuleSample
	scope   Scope
	ruleID  string
	verdict string
	limit   int
	err     error
}

func (f *fakeSampleExtractor) ExtractRuleSamples(
	_ context.Context, scope Scope, ruleID, verdict string, limit int) ([]RuleSample, error) {
	f.scope, f.ruleID, f.verdict, f.limit = scope, ruleID, verdict, limit
	return f.items, f.err
}

type fakeSampleAuditor struct {
	calls    int
	actor    string
	returned int
}

func (f *fakeSampleAuditor) RecordSampleExtraction(
	_ context.Context, _ Scope, actor, _ string, _ string, _ int, returned int) error {
	f.calls++
	f.actor = actor
	f.returned = returned
	return nil
}

// TestRuleSampleExtractHandlerFR_DET_02 覆盖 G2-11 脱敏样本抽取权限、上限与审计。
func TestRuleSampleExtractHandlerFR_DET_02(t *testing.T) {
	extractor := &fakeSampleExtractor{items: []RuleSample{{
		ResultID: "res-1", RuleID: "R-USB-001", RuleVersion: "1", Verdict: "FAIL",
		RiskLevel: "HIGH", MatchedEvidence: []string{maskSampleText("device 192.0.2.10 mac 00:00:5E:00:53:01")},
		DeviceIDHash: strings.Repeat("a", 64), EvaluatedAt: time.Now().UTC(),
	}}}
	auditor := &fakeSampleAuditor{}
	handler := NewRuleSampleExtractHandler(extractor, auditor)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/rule-samples:extract",
		strings.NewReader(`{"ruleId":"R-USB-001","verdict":"FAIL","limit":5000}`))
	request.Header.Set("X-Tenant-Id", testTenantID)
	request.Header.Set("X-Region-Id", testRegionID)
	request.Header.Set("X-User-Id", "operator-1")
	request.Header.Set("X-Roles", "OPERATOR")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if extractor.limit != maxSampleExtractLimit || extractor.ruleID != "R-USB-001" {
		t.Fatalf("extractor args = limit %d rule %s", extractor.limit, extractor.ruleID)
	}
	if auditor.calls != 1 || auditor.actor != "operator-1" || auditor.returned != 1 {
		t.Fatalf("auditor = %+v", auditor)
	}
	if strings.Contains(recorder.Body.String(), "192.0.2.10") ||
		strings.Contains(recorder.Body.String(), "00:00:5E:00:53:01") {
		t.Fatalf("sample response leaked L3 plaintext: %s", recorder.Body.String())
	}

	denied := httptest.NewRequest(http.MethodPost, "/api/v1/rule-samples:extract",
		strings.NewReader(`{"ruleId":"R-USB-001"}`))
	denied.Header.Set("X-Tenant-Id", testTenantID)
	denied.Header.Set("X-Region-Id", testRegionID)
	denied.Header.Set("X-Roles", "VIEWER")
	deniedRecorder := httptest.NewRecorder()
	handler.ServeHTTP(deniedRecorder, denied)
	if deniedRecorder.Code != http.StatusForbidden {
		t.Fatalf("viewer status=%d body=%s", deniedRecorder.Code, deniedRecorder.Body.String())
	}
}
