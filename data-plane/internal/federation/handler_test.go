package federation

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
	testTenantID = "11111111-1111-4111-8111-111111111111"
	testRegionID = "22222222-2222-4222-8222-222222222222"
	otherTenant  = "44444444-4444-4444-8444-444444444444"
	otherRegion  = "55555555-5555-4555-8555-555555555555"
)

type fakeQuerier struct {
	called bool
	scope  Scope
	filter Filter
	result Aggregate
	err    error
	block  bool
}

func (f *fakeQuerier) Aggregate(ctx context.Context, scope Scope, filter Filter) (Aggregate, error) {
	f.called = true
	f.scope, f.filter = scope, filter
	if f.block {
		<-ctx.Done()
		return Aggregate{}, ctx.Err()
	}
	if f.err != nil {
		return Aggregate{}, f.err
	}
	return f.result, nil
}

func queryRequestWithHeaders(body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/federation/query", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(headerTenant, testTenantID)
	request.Header.Set(headerRegion, testRegionID)
	return request
}

func TestQueryHandlerReturnsAggregatesAndForwardsFilters(t *testing.T) {
	querier := &fakeQuerier{result: Aggregate{
		TenantID: testTenantID,
		RegionID: testRegionID,
		Total:    5, Pass: 2, Fail: 2, Unknown: 1,
		ByRiskLevel: []RiskLevelCount{
			{RiskLevel: "LOW", Count: 2},
			{RiskLevel: "MEDIUM", Count: 0},
			{RiskLevel: "HIGH", Count: 2},
			{RiskLevel: "CRITICAL", Count: 1},
		},
		ByRule: []RuleAggregate{
			{RuleID: "R-1", RuleVersion: "v1", Count: 3, FailCount: 1},
			{RuleID: "R-2", RuleVersion: "v2", Count: 2, FailCount: 1},
		},
	}}
	recorder := httptest.NewRecorder()
	request := queryRequestWithHeaders(`{
		"tenantId": "` + testTenantID + `",
		"regionId": "` + testRegionID + `",
		"verdict": " fail ",
		"riskLevel": " high ",
		"ruleId": " R-1 ",
		"startTime": "2026-12-01T00:00:00Z",
		"endTime": "2026-12-21T00:00:00Z"
	}`)

	NewQueryHandler(querier).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", recorder.Code, recorder.Body.String())
	}
	if !querier.called {
		t.Fatal("querier was not called")
	}
	if querier.scope != (Scope{TenantID: testTenantID, RegionID: testRegionID}) {
		t.Fatalf("scope = %+v", querier.scope)
	}
	if querier.filter.Verdict != "FAIL" || querier.filter.RiskLevel != "HIGH" || querier.filter.RuleID != "R-1" {
		t.Fatalf("filter = %+v", querier.filter)
	}
	if querier.filter.StartTime == nil || querier.filter.StartTime.Format(time.RFC3339) != "2026-12-01T00:00:00Z" ||
		querier.filter.EndTime == nil || querier.filter.EndTime.Format(time.RFC3339) != "2026-12-21T00:00:00Z" {
		t.Fatalf("time filter = %+v", querier.filter)
	}

	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["total"].(float64) != 5 || body["pass"].(float64) != 2 ||
		body["fail"].(float64) != 2 || body["unknown"].(float64) != 1 {
		t.Fatalf("body = %+v", body)
	}
	if len(body["byRiskLevel"].([]any)) != 4 || len(body["byRule"].([]any)) != 2 {
		t.Fatalf("aggregate series = %+v", body)
	}
	forbiddenKeys := map[string]bool{
		"deviceId": true, "deviceIdHash": true, "ip": true, "mac": true,
		"hostname": true, "ipMasked": true, "hostnameMasked": true,
	}
	assertNoDetailKeys(t, body, forbiddenKeys)
	for _, token := range []string{"deviceId", "deviceIdHash", "hostname", "ipMasked", "mac"} {
		if strings.Contains(recorder.Body.String(), token) {
			t.Fatalf("aggregate response leaked detail token %q: %s", token, recorder.Body.String())
		}
	}
}

func assertNoDetailKeys(t *testing.T, value any, forbidden map[string]bool) {
	t.Helper()
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			if forbidden[key] {
				t.Fatalf("response contains forbidden detail field %q", key)
			}
			assertNoDetailKeys(t, item, forbidden)
		}
	case []any:
		for _, item := range typed {
			assertNoDetailKeys(t, item, forbidden)
		}
	}
}

func TestQueryHandlerRequiresValidTenantAndRegionHeaders(t *testing.T) {
	validBody := `{"tenantId":"` + testTenantID + `","regionId":"` + testRegionID + `"}`
	cases := []struct {
		name   string
		tenant string
		region string
		status int
		code   string
	}{
		{name: "missing tenant", region: testRegionID, status: 422, code: codeContextRequired},
		{name: "missing region", tenant: testTenantID, status: 422, code: codeContextRequired},
		{name: "invalid tenant", tenant: "tenant-east", region: testRegionID, status: 422, code: codeContextInvalid},
		{name: "invalid region", tenant: testTenantID, region: "region-shanghai", status: 422, code: codeContextInvalid},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			querier := &fakeQuerier{}
			request := httptest.NewRequest(http.MethodPost, "/api/v1/federation/query", strings.NewReader(validBody))
			if testCase.tenant != "" {
				request.Header.Set(headerTenant, testCase.tenant)
			}
			if testCase.region != "" {
				request.Header.Set(headerRegion, testCase.region)
			}
			recorder := httptest.NewRecorder()
			NewQueryHandler(querier).ServeHTTP(recorder, request)

			if recorder.Code != testCase.status {
				t.Fatalf("status = %d, want %d, body=%s", recorder.Code, testCase.status, recorder.Body.String())
			}
			assertErrorCode(t, recorder, testCase.code)
			if querier.called {
				t.Fatal("querier must not be called when context is invalid")
			}
		})
	}
}

func TestQueryHandlerRejectsCrossTenantAndCrossRegionWithForbidden(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{
			name: "cross tenant",
			body: `{"tenantId":"` + otherTenant + `","regionId":"` + testRegionID + `"}`,
		},
		{
			name: "cross region",
			body: `{"tenantId":"` + testTenantID + `","regionId":"` + otherRegion + `"}`,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			querier := &fakeQuerier{}
			recorder := httptest.NewRecorder()
			NewQueryHandler(querier).ServeHTTP(recorder, queryRequestWithHeaders(testCase.body))
			if recorder.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403, body=%s", recorder.Code, recorder.Body.String())
			}
			assertErrorCode(t, recorder, codeForbidden)
			if querier.called {
				t.Fatal("querier must not be called for cross-tenant or cross-region scope")
			}
		})
	}
}

func TestQueryHandlerRejectsInvalidBodiesAndFilters(t *testing.T) {
	scopeFields := `"tenantId":"` + testTenantID + `","regionId":"` + testRegionID + `"`
	cases := []struct {
		name string
		body string
	}{
		{name: "empty body", body: ``},
		{name: "malformed json", body: `{`},
		{name: "unknown field", body: `{` + scopeFields + `,"deviceId":"abc"}`},
		{name: "missing tenant", body: `{"regionId":"` + testRegionID + `"}`},
		{name: "missing region", body: `{"tenantId":"` + testTenantID + `"}`},
		{name: "invalid tenant", body: `{"tenantId":"bad","regionId":"` + testRegionID + `"}`},
		{name: "invalid verdict", body: `{` + scopeFields + `,"verdict":"MAYBE"}`},
		{name: "invalid risk level", body: `{` + scopeFields + `,"riskLevel":"SEVERE"}`},
		{name: "rule id too long", body: `{` + scopeFields + `,"ruleId":"` + strings.Repeat("a", 129) + `"}`},
		{name: "invalid start time", body: `{` + scopeFields + `,"startTime":"2026-12-21"}`},
		{name: "invalid end time", body: `{` + scopeFields + `,"endTime":"not-a-time"}`},
		{
			name: "start after end",
			body: `{` + scopeFields + `,"startTime":"2026-12-22T00:00:00Z","endTime":"2026-12-21T00:00:00Z"}`,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			querier := &fakeQuerier{}
			recorder := httptest.NewRecorder()
			NewQueryHandler(querier).ServeHTTP(recorder, queryRequestWithHeaders(testCase.body))
			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422, body=%s", recorder.Code, recorder.Body.String())
			}
			assertErrorCode(t, recorder, codeInvalidArgument)
			if querier.called {
				t.Fatal("querier must not be called for invalid request")
			}
		})
	}
}

func TestQueryHandlerMapsTimeoutAndDependencyFailures(t *testing.T) {
	validBody := `{"tenantId":"` + testTenantID + `","regionId":"` + testRegionID + `"}`

	t.Run("deadline exceeded", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		NewQueryHandler(&fakeQuerier{err: context.DeadlineExceeded}).ServeHTTP(recorder, queryRequestWithHeaders(validBody))
		if recorder.Code != http.StatusGatewayTimeout {
			t.Fatalf("status = %d, want 504, body=%s", recorder.Code, recorder.Body.String())
		}
		assertErrorCode(t, recorder, codeTimeout)
	})

	t.Run("blocking query times out", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		request := queryRequestWithHeaders(validBody).WithContext(ctx)
		recorder := httptest.NewRecorder()
		NewQueryHandler(&fakeQuerier{block: true}).ServeHTTP(recorder, request)
		if recorder.Code != http.StatusGatewayTimeout {
			t.Fatalf("status = %d, want 504, body=%s", recorder.Code, recorder.Body.String())
		}
		assertErrorCode(t, recorder, codeTimeout)
	})

	t.Run("dependency failure", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		NewQueryHandler(&fakeQuerier{err: errors.New("connection refused")}).ServeHTTP(recorder, queryRequestWithHeaders(validBody))
		if recorder.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503, body=%s", recorder.Code, recorder.Body.String())
		}
		assertErrorCode(t, recorder, codeInternal)
	})

	t.Run("forbidden from querier", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		NewQueryHandler(&fakeQuerier{err: ErrForbidden}).ServeHTTP(recorder, queryRequestWithHeaders(validBody))
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403, body=%s", recorder.Code, recorder.Body.String())
		}
		assertErrorCode(t, recorder, codeForbidden)
	})
}

func assertErrorCode(t *testing.T, recorder *httptest.ResponseRecorder, want string) {
	t.Helper()
	var body errorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v, body=%s", err, recorder.Body.String())
	}
	if body.Code != want {
		t.Fatalf("code = %q, want %q", body.Code, want)
	}
}

func TestBuildWherePushesTenantScopeAndFiltersDown(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	where, args, err := buildWhere(
		Scope{TenantID: testTenantID, RegionID: testRegionID},
		Filter{Verdict: "fail", RiskLevel: "HIGH", RuleID: " R-1 ", StartTime: &start, EndTime: &end},
	)
	if err != nil {
		t.Fatalf("buildWhere: %v", err)
	}
	want := "tenant_id = $1 AND region_id = $2 AND verdict = $3 AND risk_level = $4 AND rule_id = $5 " +
		"AND evaluated_at >= $6 AND evaluated_at <= $7"
	if where != want {
		t.Fatalf("where = %q, want %q", where, want)
	}
	if len(args) != 7 || args[0] != testTenantID || args[1] != testRegionID ||
		args[2] != "FAIL" || args[3] != "HIGH" || args[4] != "R-1" {
		t.Fatalf("args = %+v", args)
	}
	for _, forbiddenColumn := range []string{"device_id", "device_id_hash", "hostname", "ip", "mac"} {
		if strings.Contains(strings.ToLower(where), forbiddenColumn) {
			t.Fatalf("where clause references detail column %q: %s", forbiddenColumn, where)
		}
	}
}

func TestBuildWhereRejectsInvalidScopeAndFilter(t *testing.T) {
	if _, _, err := buildWhere(Scope{TenantID: testTenantID}, Filter{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("missing region err = %v, want ErrForbidden", err)
	}
	if _, _, err := buildWhere(Scope{TenantID: testTenantID, RegionID: testRegionID}, Filter{Verdict: "MAYBE"}); !errors.Is(err, ErrInvalidFilter) {
		t.Fatalf("invalid verdict err = %v, want ErrInvalidFilter", err)
	}
}
