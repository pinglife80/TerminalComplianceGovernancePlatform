package query

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

const (
	testTenantID = "11111111-1111-4111-8111-111111111111"
	testRegionID = "22222222-2222-4222-8222-222222222222"
)

type fakeLister struct {
	devicesCalled    bool
	complianceCalled bool
	actionsCalled    bool
	scope            Scope
	paging           Paging
	deviceFilter     DeviceFilter
	compliance       ComplianceFilter
	actionFilter     ActionFilter
	err              error
}

func (f *fakeLister) ListDevices(_ context.Context, scope Scope, paging Paging, filter DeviceFilter) (Page[Device], error) {
	f.devicesCalled = true
	f.scope, f.paging, f.deviceFilter = scope, paging, filter
	if f.err != nil {
		return Page[Device]{}, f.err
	}
	return Page[Device]{Items: []Device{{DeviceIDHash: "abc"}}, Page: paging.Page, PageSize: paging.PageSize, Total: 1}, nil
}

func (f *fakeLister) ListComplianceResults(_ context.Context, scope Scope, paging Paging, filter ComplianceFilter) (Page[ComplianceResult], error) {
	f.complianceCalled = true
	f.scope, f.paging, f.compliance = scope, paging, filter
	if f.err != nil {
		return Page[ComplianceResult]{}, f.err
	}
	return Page[ComplianceResult]{Items: []ComplianceResult{{ResultID: "r1"}}, Page: paging.Page, PageSize: paging.PageSize, Total: 24}, nil
}

func (f *fakeLister) ListActions(_ context.Context, scope Scope, paging Paging, filter ActionFilter) (Page[Action], error) {
	f.actionsCalled = true
	f.scope, f.paging, f.actionFilter = scope, paging, filter
	if f.err != nil {
		return Page[Action]{}, f.err
	}
	return Page[Action]{Items: []Action{{ActionID: "a1"}}, Page: paging.Page, PageSize: paging.PageSize, Total: 1}, nil
}

func requestWithContext(t *testing.T, target string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	request.Header.Set(headerTenant, testTenantID)
	request.Header.Set(headerRegion, testRegionID)
	return request
}

type fakeSensitiveReader struct {
	scope Scope
	hash  string
	value DeviceSensitive
	err   error
}

func (f *fakeSensitiveReader) DeviceSensitive(_ context.Context, scope Scope, deviceIDHash string) (DeviceSensitive, error) {
	f.scope, f.hash = scope, deviceIDHash
	if f.err != nil {
		return DeviceSensitive{}, f.err
	}
	return f.value, nil
}

func TestDeviceSensitiveHandlerReturnsRequestedField(t *testing.T) {
	hash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	reader := &fakeSensitiveReader{value: DeviceSensitive{
		DeviceIDHash: hash,
		Hostname:     "finance-ws-014-01",
		IP:           "10.20.31.23",
		MAC:          "00:11:22:33:44:55",
	}}
	recorder := httptest.NewRecorder()
	request := requestWithContext(t, "/api/v1/devices/"+hash+"/sensitive?field=ip")
	request.SetPathValue("deviceIdHash", hash)

	NewDeviceSensitiveHandler(reader).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", recorder.Code, recorder.Body.String())
	}
	if reader.scope != (Scope{TenantID: testTenantID, RegionID: testRegionID}) || reader.hash != hash {
		t.Fatalf("scope=%+v hash=%s", reader.scope, reader.hash)
	}
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["field"] != "ip" || body["value"] != "10.20.31.23" {
		t.Fatalf("body = %+v", body)
	}
}

func TestDeviceSensitiveHandlerValidatesInputAndMapsErrors(t *testing.T) {
	validHash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cases := []struct {
		name     string
		target   string
		pathHash string
		reader   *fakeSensitiveReader
		status   int
		code     string
	}{
		{
			name:     "invalid field",
			target:   "/api/v1/devices/" + validHash + "/sensitive?field=ssn",
			pathHash: validHash,
			reader:   &fakeSensitiveReader{},
			status:   http.StatusBadRequest,
			code:     codeInvalidArgument,
		},
		{
			name:     "invalid hash",
			target:   "/api/v1/devices/not-a-hash/sensitive?field=hostname",
			pathHash: "not-a-hash",
			reader:   &fakeSensitiveReader{},
			status:   http.StatusBadRequest,
			code:     codeInvalidArgument,
		},
		{
			name:     "device not found",
			target:   "/api/v1/devices/" + validHash + "/sensitive?field=hostname",
			pathHash: validHash,
			reader:   &fakeSensitiveReader{err: ErrNotFound},
			status:   http.StatusNotFound,
			code:     codeNotFound,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := requestWithContext(t, testCase.target)
			request.SetPathValue("deviceIdHash", testCase.pathHash)
			NewDeviceSensitiveHandler(testCase.reader).ServeHTTP(recorder, request)
			if recorder.Code != testCase.status {
				t.Fatalf("status = %d, want %d, body=%s", recorder.Code, testCase.status, recorder.Body.String())
			}
			var body errorResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Code != testCase.code {
				t.Fatalf("code = %s, want %s", body.Code, testCase.code)
			}
		})
	}
}

func TestComplianceResultsHandlerPassesScopePagingAndFilters(t *testing.T) {
	lister := &fakeLister{}
	recorder := httptest.NewRecorder()
	request := requestWithContext(t, "/api/v1/compliance-results?page=2&pageSize=10&verdict=FAIL&riskLevel=HIGH")

	NewComplianceResultsHandler(lister).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", recorder.Code, recorder.Body.String())
	}
	if lister.scope != (Scope{TenantID: testTenantID, RegionID: testRegionID}) {
		t.Fatalf("scope = %+v", lister.scope)
	}
	if lister.paging != (Paging{Page: 2, PageSize: 10}) {
		t.Fatalf("paging = %+v", lister.paging)
	}
	if lister.compliance != (ComplianceFilter{Verdict: "FAIL", RiskLevel: "HIGH"}) {
		t.Fatalf("filter = %+v", lister.compliance)
	}
	var page Page[ComplianceResult]
	if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if page.Total != 24 || len(page.Items) != 1 {
		t.Fatalf("page = %+v", page)
	}
}

func TestHandlersRequireTenantContext(t *testing.T) {
	cases := []struct {
		name   string
		tenant string
		region string
		code   string
	}{
		{name: "missing tenant", region: testRegionID, code: codeContextRequired},
		{name: "missing region", tenant: testTenantID, code: codeContextRequired},
		{name: "invalid tenant", tenant: "tenant-east", region: testRegionID, code: codeContextInvalid},
		{name: "invalid region", tenant: testTenantID, region: "region-shanghai", code: codeContextInvalid},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
			if testCase.tenant != "" {
				request.Header.Set(headerTenant, testCase.tenant)
			}
			if testCase.region != "" {
				request.Header.Set(headerRegion, testCase.region)
			}
			recorder := httptest.NewRecorder()
			NewDevicesHandler(&fakeLister{}).ServeHTTP(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", recorder.Code)
			}
			var body errorResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body.Code != testCase.code {
				t.Fatalf("code = %q, want %q", body.Code, testCase.code)
			}
		})
	}
}

func TestHandlersRejectInvalidFilters(t *testing.T) {
	cases := []struct {
		name    string
		handler http.Handler
		target  string
	}{
		{name: "verdict", handler: NewComplianceResultsHandler(&fakeLister{}), target: "/api/v1/compliance-results?verdict=MAYBE"},
		{name: "risk", handler: NewComplianceResultsHandler(&fakeLister{}), target: "/api/v1/compliance-results?riskLevel=SEVERE"},
		{name: "status", handler: NewDevicesHandler(&fakeLister{}), target: "/api/v1/devices?status=SLEEPING"},
		{name: "action state", handler: NewActionsHandler(&fakeLister{}), target: "/api/v1/actions?state=UNKNOWN_STATE"},
		{name: "page", handler: NewDevicesHandler(&fakeLister{}), target: "/api/v1/devices?page=0"},
		{name: "page size", handler: NewDevicesHandler(&fakeLister{}), target: "/api/v1/devices?pageSize=201"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			testCase.handler.ServeHTTP(recorder, requestWithContext(t, testCase.target))
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", recorder.Code)
			}
		})
	}
}

func TestHandlerMapsStoreFailureToInternalError(t *testing.T) {
	recorder := httptest.NewRecorder()
	lister := &fakeLister{err: errors.New("connection refused")}
	NewActionsHandler(lister).ServeHTTP(recorder, requestWithContext(t, "/api/v1/actions"))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	var body errorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Code != codeInternal {
		t.Fatalf("code = %q", body.Code)
	}
}

func TestDeviceStatusMapping(t *testing.T) {
	cases := map[string]string{
		"ACTIVE": "ONLINE", "INACTIVE": "OFFLINE", "QUARANTINED": "QUARANTINED", "UNKNOWN": "UNKNOWN", "": "UNKNOWN",
	}
	for input, want := range cases {
		if got := deviceStatusFromDB(input); got != want {
			t.Fatalf("deviceStatusFromDB(%q) = %q, want %q", input, got, want)
		}
	}
}
