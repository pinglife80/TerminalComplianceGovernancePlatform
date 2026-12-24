package reporting

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	testTenant = "11111111-1111-4111-8111-111111111111"
	testRegion = "22222222-2222-4222-8222-222222222222"
)

type fakeStore struct {
	called bool
	scope  Scope
	query  Query
	report Report
	err    error
}

func (f *fakeStore) Report(_ context.Context, scope Scope, query Query) (Report, error) {
	f.called = true
	f.scope = scope
	f.query = query
	if f.err != nil {
		return Report{}, f.err
	}
	return f.report, nil
}

func TestHandlerParsesScopeWindowTimezoneAndReturnsAggregate(t *testing.T) {
	store := &fakeStore{report: Report{
		TenantID: testTenant,
		RegionID: testRegion,
		Timezone: "Asia/Shanghai",
		Summary: Metrics{
			TotalDevices: 10, EvaluatedDevices: 5, CoverageRate: 0.5,
			ComplianceTotal: 5, Pass: 3, Fail: 2, ComplianceRate: 0.6,
			ActionTotal: 3, Effective: 2, Failed: 0, RolledBack: 1,
			EnforcementRate: 0.6667, FalsePositiveRate: 0.3333,
		},
		ByRule: []RuleReport{{RuleID: "R-1", RuleVersion: "v1", Total: 5, Pass: 3, Fail: 2, ComplianceRate: 0.6, ActionTotal: 3, Effective: 2, RolledBack: 1, EnforcementRate: 0.6667, FalsePositiveRate: 0.3333}},
	}}
	handler := NewHandler(store)
	handler.now = func() time.Time { return time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC) }

	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/reports/compliance?from=2026-12-23T00:00:00Z&to=2026-12-24T00:00:00Z&ruleId=R-1&timezone=Asia/Shanghai", nil)
	request.Header.Set("X-Tenant-Id", testTenant)
	request.Header.Set("X-Region-Id", testRegion)
	request.Header.Set("X-Roles", "AUDITOR")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !store.called || store.scope.TenantID != testTenant || store.scope.RegionID != testRegion {
		t.Fatalf("scope=%+v called=%v", store.scope, store.called)
	}
	if store.query.RuleID != "R-1" || store.query.Timezone != "Asia/Shanghai" {
		t.Fatalf("query=%+v", store.query)
	}
	if !store.query.From.Equal(time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)) ||
		!store.query.To.Equal(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("window=%s..%s", store.query.From, store.query.To)
	}
	var body Report
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Summary.ComplianceRate != 0.6 || len(body.ByRule) != 1 || body.ByRule[0].RuleID != "R-1" {
		t.Fatalf("body=%+v", body)
	}
}

func TestHandlerDefaultsWindowAndRejectsInvalidRequests(t *testing.T) {
	store := &fakeStore{}
	handler := NewHandler(store)
	handler.now = func() time.Time { return time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC) }

	request := httptest.NewRequest(http.MethodGet, "/api/v1/reports/compliance", nil)
	request.Header.Set("X-Tenant-Id", testTenant)
	request.Header.Set("X-Region-Id", testRegion)
	request.Header.Set("X-Roles", "VIEWER")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("default status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if store.query.Timezone != "Asia/Shanghai" ||
		store.query.To.Sub(store.query.From) != 24*time.Hour {
		t.Fatalf("default query=%+v", store.query)
	}

	cases := []struct {
		name    string
		url     string
		headers map[string]string
		want    int
	}{
		{"missing scope", "/api/v1/reports/compliance", nil, 422},
		{"invalid scope", "/api/v1/reports/compliance", map[string]string{"X-Tenant-Id": "bad", "X-Region-Id": testRegion}, 422},
		{"invalid from", "/api/v1/reports/compliance?from=bad", map[string]string{"X-Tenant-Id": testTenant, "X-Region-Id": testRegion}, 422},
		{"from after to", "/api/v1/reports/compliance?from=2026-12-25T00:00:00Z&to=2026-12-24T00:00:00Z", map[string]string{"X-Tenant-Id": testTenant, "X-Region-Id": testRegion}, 422},
		{"too large range", "/api/v1/reports/compliance?from=2025-01-01T00:00:00Z&to=2026-12-24T00:00:00Z", map[string]string{"X-Tenant-Id": testTenant, "X-Region-Id": testRegion}, 422},
		{"invalid timezone", "/api/v1/reports/compliance?timezone=Mars/Phobos", map[string]string{"X-Tenant-Id": testTenant, "X-Region-Id": testRegion}, 422},
		{"invalid role", "/api/v1/reports/compliance", map[string]string{"X-Tenant-Id": testTenant, "X-Region-Id": testRegion, "X-Roles": "GUEST"}, 403},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, testCase.url, nil)
			for key, value := range testCase.headers {
				req.Header.Set(key, value)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != testCase.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, testCase.want, rec.Body.String())
			}
		})
	}
}

func TestHandlerMapsStoreErrors(t *testing.T) {
	handler := NewHandler(&fakeStore{err: errors.New("db down")})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/reports/compliance", nil)
	request.Header.Set("X-Tenant-Id", testTenant)
	request.Header.Set("X-Region-Id", testRegion)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), "DEP_503") {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	handler = NewHandler(&fakeStore{err: context.DeadlineExceeded})
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusGatewayTimeout || !strings.Contains(recorder.Body.String(), "TIMEOUT_504") {
		t.Fatalf("timeout status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
