package query

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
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

func (f *fakeLister) GetComplianceResult(_ context.Context, scope Scope, resultID string) (ComplianceResult, error) {
	f.scope = scope
	if f.err != nil {
		return ComplianceResult{}, f.err
	}
	return ComplianceResult{ResultID: resultID, TenantID: scope.TenantID, RegionID: scope.RegionID}, nil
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
		IP:           "192.0.2.23",
		MAC:          "00:00:5E:00:53:01",
	}}
	recorder := httptest.NewRecorder()
	request := requestWithContext(t, "/api/v1/devices/"+hash+"/sensitive?field=ip")
	request.SetPathValue("deviceIdHash", hash)

	NewDeviceSensitiveHandler(reader).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", recorder.Code, recorder.Body.String())
	}
	if !reflect.DeepEqual(reader.scope, Scope{TenantID: testTenantID, RegionID: testRegionID}) || reader.hash != hash {
		t.Fatalf("scope=%+v hash=%s", reader.scope, reader.hash)
	}
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["field"] != "ip" || body["value"] != "192.0.2.23" {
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
			status:   http.StatusUnprocessableEntity,
			code:     codeInvalidArgument,
		},
		{
			name:     "invalid hash",
			target:   "/api/v1/devices/not-a-hash/sensitive?field=hostname",
			pathHash: "not-a-hash",
			reader:   &fakeSensitiveReader{},
			status:   http.StatusUnprocessableEntity,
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
	request := requestWithContext(t, "/api/v1/compliance-results?page=2&pageSize=10&verdict=FAIL&riskLevel=HIGH&deviceIdHash=abc123&ruleId=R-1&startTime=2026-12-01T00:00:00Z&endTime=2026-12-21T00:00:00Z")

	NewComplianceResultsHandler(lister).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", recorder.Code, recorder.Body.String())
	}
	if !reflect.DeepEqual(lister.scope, Scope{TenantID: testTenantID, RegionID: testRegionID}) {
		t.Fatalf("scope = %+v", lister.scope)
	}
	if lister.paging != (Paging{Page: 2, PageSize: 10}) {
		t.Fatalf("paging = %+v", lister.paging)
	}
	if lister.compliance.Verdict != "FAIL" || lister.compliance.RiskLevel != "HIGH" ||
		lister.compliance.DeviceIDHash != "abc123" || lister.compliance.RuleID != "R-1" {
		t.Fatalf("filter = %+v", lister.compliance)
	}
	if lister.compliance.StartTime == nil || lister.compliance.StartTime.Format(time.RFC3339) != "2026-12-01T00:00:00Z" ||
		lister.compliance.EndTime == nil || lister.compliance.EndTime.Format(time.RFC3339) != "2026-12-21T00:00:00Z" {
		t.Fatalf("time filter = %+v", lister.compliance)
	}
	var page Page[ComplianceResult]
	if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if page.Total != 24 || len(page.Items) != 1 {
		t.Fatalf("page = %+v", page)
	}
}

func TestComplianceResultHandlerReturnsDetailAndMapsNotFound(t *testing.T) {
	lister := &fakeLister{}
	recorder := httptest.NewRecorder()
	request := requestWithContext(t, "/api/v1/compliance-results/res-1")
	request.SetPathValue("resultId", "res-1")
	NewComplianceResultHandler(lister).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"resultId":"res-1"`) {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	notFound := &fakeLister{err: ErrNotFound}
	recorder = httptest.NewRecorder()
	request = requestWithContext(t, "/api/v1/compliance-results/missing")
	request.SetPathValue("resultId", "missing")
	NewComplianceResultHandler(notFound).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestPagingAcceptsLowerAndUpperBounds(t *testing.T) {
	lister := &fakeLister{}
	recorder := httptest.NewRecorder()
	NewDevicesHandler(lister).ServeHTTP(recorder, requestWithContext(t, "/api/v1/devices?page=1&pageSize=200"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if lister.paging != (Paging{Page: 1, PageSize: 200}) {
		t.Fatalf("paging = %+v", lister.paging)
	}
}

type blockingLister struct {
	*fakeLister
}

func (l *blockingLister) ListActions(ctx context.Context, _ Scope, _ Paging, _ ActionFilter) (Page[Action], error) {
	<-ctx.Done()
	return Page[Action]{}, ctx.Err()
}

func TestHangingStoreReturnsTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	request := requestWithContext(t, "/api/v1/actions").WithContext(ctx)
	recorder := httptest.NewRecorder()
	NewActionsHandler(&blockingLister{fakeLister: &fakeLister{}}).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504, body = %s", recorder.Code, recorder.Body.String())
	}
	var body errorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Code != codeTimeout || !body.Retryable {
		t.Fatalf("body = %+v", body)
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

			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", recorder.Code)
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
			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", recorder.Code)
			}
		})
	}
}

func TestHandlerMapsStoreFailureToInternalError(t *testing.T) {
	recorder := httptest.NewRecorder()
	lister := &fakeLister{err: errors.New("connection refused")}
	NewActionsHandler(lister).ServeHTTP(recorder, requestWithContext(t, "/api/v1/actions"))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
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
		"ACTIVE": "ONLINE", "INACTIVE": "OFFLINE", "QUARANTINED": "QUARANTINED", "BLOCKED": "BLOCKED", "UNKNOWN": "UNKNOWN", "": "UNKNOWN",
	}
	for input, want := range cases {
		if got := deviceStatusFromDB(input); got != want {
			t.Fatalf("deviceStatusFromDB(%q) = %q, want %q", input, got, want)
		}
	}
}

type fakeOperationalLister struct {
	auditFilter  AuditFilter
	verifyScope  Scope
	verification AuditChainVerification
	err          error
}

func (f *fakeOperationalLister) ListEvents(_ context.Context, _ Scope, paging Paging, _ string) (Page[EventRecord], error) {
	return Page[EventRecord]{Page: paging.Page, PageSize: paging.PageSize}, f.err
}

func (f *fakeOperationalLister) ListAuditRecords(_ context.Context, _ Scope, paging Paging, filter AuditFilter) (Page[AuditRecord], error) {
	f.auditFilter = filter
	if f.err != nil {
		return Page[AuditRecord]{}, f.err
	}
	return Page[AuditRecord]{
		Items: []AuditRecord{{
			ID: "894ec1f0-89fd-4aba-8377-b12b626b51ee", TenantID: testTenantID, RegionID: testRegionID,
			ChainScope: "region:" + testRegionID, Sequence: 1, Actor: "result-consumer",
			Action: "command.completed", Resource: "cmd-1", Result: "SUCCESS", TraceID: "trace-1", Hash: strings.Repeat("a", 64),
		}},
		Page: paging.Page, PageSize: paging.PageSize, Total: 1,
	}, nil
}

func (f *fakeOperationalLister) VerifyAuditChain(_ context.Context, scope Scope) (AuditChainVerification, error) {
	f.verifyScope = scope
	if f.err != nil {
		return AuditChainVerification{}, f.err
	}
	return f.verification, nil
}

func TestAuditRecordsHandlerForwardsRegionAuditFilters(t *testing.T) {
	hash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	lister := &fakeOperationalLister{verification: AuditChainVerification{Valid: true}}
	recorder := httptest.NewRecorder()
	target := "/api/v1/audit-records?actor=result-consumer&action=command.completed&resource=cmd-1" +
		"&decision=FAIL&keyword=cmd&traceId=trace-1&deviceIdHash=" + hash +
		"&from=2026-12-21T00:00:00Z&to=2026-12-21T23:59:59Z&page=2&pageSize=10"
	NewAuditRecordsHandler(lister).ServeHTTP(recorder, requestWithContext(t, target))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", recorder.Code, recorder.Body.String())
	}
	filter := lister.auditFilter
	if filter.Actor != "result-consumer" || filter.Action != "command.completed" || filter.Resource != "cmd-1" ||
		filter.Decision != "FAIL" || filter.Keyword != "cmd" ||
		filter.TraceID != "trace-1" || filter.DeviceIDHash != hash || filter.From == nil || filter.To == nil {
		t.Fatalf("filter = %+v", filter)
	}
	if !strings.Contains(recorder.Body.String(), `"id":"894ec1f0-89fd-4aba-8377-b12b626b51ee"`) {
		t.Fatalf("response missing audit id: %s", recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"traceId":"trace-1"`) {
		t.Fatalf("response missing trace id: %s", recorder.Body.String())
	}
}

func TestAuditRecordsHandlerRejectsInvalidFilters(t *testing.T) {
	cases := []string{
		"/api/v1/audit-records?deviceIdHash=not-a-hash",
		"/api/v1/audit-records?from=2026-12-21",
		"/api/v1/audit-records?from=2026-12-22T00:00:00Z&to=2026-12-21T00:00:00Z",
	}
	for _, target := range cases {
		recorder := httptest.NewRecorder()
		NewAuditRecordsHandler(&fakeOperationalLister{}).ServeHTTP(recorder, requestWithContext(t, target))
		if recorder.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s status = %d, want 422", target, recorder.Code)
		}
	}
}

// FR-GOV-01：设备组数据域隔离，受限主体跨设备组请求被拒绝且查询仅下推授权设备组。
func TestDeviceGroupScopeFiltersAndRejectsCrossGroup_FR_GOV_01(t *testing.T) {
	lister := &fakeLister{}
	recorder := httptest.NewRecorder()
	request := requestWithContext(t, "/api/v1/devices?deviceGroup=office")
	request.Header.Set(headerDeviceGroups, "office,lab")

	NewDevicesHandler(lister).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	if !reflect.DeepEqual(lister.scope.DeviceGroups, []string{"office", "lab"}) {
		t.Fatalf("scope device groups = %+v", lister.scope.DeviceGroups)
	}
	if lister.deviceFilter.DeviceGroup != "office" {
		t.Fatalf("device filter = %+v", lister.deviceFilter)
	}

	denied := &fakeLister{}
	recorder = httptest.NewRecorder()
	request = requestWithContext(t, "/api/v1/devices?deviceGroup=finance")
	request.Header.Set(headerDeviceGroups, "office")
	NewDevicesHandler(denied).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), `"code":"AUTHZ_403"`) {
		t.Fatalf("cross group status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if denied.devicesCalled {
		t.Fatal("cross-device-group request must not query storage")
	}
}

// FR-GOV-01：检测结果列表透传设备组下推，详情跨组返回 403。
func TestComplianceResultDeviceGroupForbidden_FR_GOV_01(t *testing.T) {
	lister := &fakeLister{}
	recorder := httptest.NewRecorder()
	request := requestWithContext(t, "/api/v1/compliance-results?deviceGroup=office")
	request.Header.Set(headerDeviceGroups, "office")
	NewComplianceResultsHandler(lister).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || lister.compliance.DeviceGroup != "office" {
		t.Fatalf("status=%d filter=%+v body=%s", recorder.Code, lister.compliance, recorder.Body.String())
	}

	detail := &fakeLister{err: ErrForbidden}
	recorder = httptest.NewRecorder()
	request = requestWithContext(t, "/api/v1/compliance-results/res-1")
	request.SetPathValue("resultId", "res-1")
	request.Header.Set(headerDeviceGroups, "office")
	NewComplianceResultHandler(detail).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), `"code":"AUTHZ_403"`) {
		t.Fatalf("detail status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	sensitive := &fakeSensitiveReader{err: ErrForbidden}
	recorder = httptest.NewRecorder()
	hash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	request = requestWithContext(t, "/api/v1/devices/"+hash+"/sensitive?field=ip")
	request.SetPathValue("deviceIdHash", hash)
	request.Header.Set(headerDeviceGroups, "office")
	NewDeviceSensitiveHandler(sensitive).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("sensitive status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// FR-GOV-01：X-Device-Groups 解析、通配兼容与非法值拒绝。
func TestDeviceGroupHeaderParsing_FR_GOV_01(t *testing.T) {
	groups, err := parseDeviceGroupsHeader(" office , lab ")
	if err != nil || !reflect.DeepEqual(groups, []string{"office", "lab"}) {
		t.Fatalf("groups=%v err=%v", groups, err)
	}
	if groups, err := parseDeviceGroupsHeader("*"); err != nil || groups != nil {
		t.Fatalf("wildcard groups=%v err=%v", groups, err)
	}
	if _, err := parseDeviceGroupsHeader("bad group"); err == nil {
		t.Fatal("malformed device groups header must be rejected")
	}
	recorder := httptest.NewRecorder()
	request := requestWithContext(t, "/api/v1/devices")
	request.Header.Set(headerDeviceGroups, "bad group")
	NewDevicesHandler(&fakeLister{}).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(recorder.Body.String(), `"code":"TENANT_CONTEXT_INVALID"`) {
		t.Fatalf("malformed header status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestAuditVerifyHandlerReturnsRegionChainStatus(t *testing.T) {
	lister := &fakeOperationalLister{verification: AuditChainVerification{
		Valid: true, ChainScope: "region:" + testRegionID, Length: 3,
		RootHash: strings.Repeat("b", 64), Problems: []string{},
	}}
	recorder := httptest.NewRecorder()
	NewAuditVerifyHandler(lister).ServeHTTP(recorder, requestWithContext(t, "/api/v1/audit-records:verify"))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", recorder.Code, recorder.Body.String())
	}
	if !reflect.DeepEqual(lister.verifyScope, Scope{TenantID: testTenantID, RegionID: testRegionID}) {
		t.Fatalf("scope = %+v", lister.verifyScope)
	}
	var body AuditChainVerification
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !body.Valid || body.ChainScope != "region:"+testRegionID || body.Length != 3 || body.RootHash != strings.Repeat("b", 64) {
		t.Fatalf("body = %+v", body)
	}
}

func TestVerifyAuditRecordsRecomputesHashAndDetectsTamper(t *testing.T) {
	occurredAt := time.Date(2026, 12, 21, 17, 48, 38, 628598000, time.UTC)
	record := auditChainRecord{
		TenantID: testTenantID, RegionID: testRegionID, ChainScope: "region:" + testRegionID,
		Sequence: 1, Actor: "result-consumer", Action: "command.completed",
		Resource:     "cmd-6512505bd1dceaa967c45b185065773a",
		BeforeState:  []byte(`{"state": "PENDING", "command_id": "cmd-6512505bd1dceaa967c45b185065773a"}`),
		AfterState:   []byte(`{"state": "SUCCEEDED", "attempts": 1, "command_id": "cmd-6512505bd1dceaa967c45b185065773a", "last_error": ""}`),
		Result:       "SUCCESS",
		TraceID:      "45009b71efe15e504adfc6e3e80cb7ea",
		OccurredAt:   occurredAt,
		PreviousHash: make([]byte, 32),
	}
	wantHash := "dd15a04412ac5fd65b2dea4bbd68a22b55e7d0a7e4606ccd868da8bd5a2c25e2"
	computed, err := auditRecordHash(record)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if hex.EncodeToString(computed) != wantHash {
		t.Fatalf("hash = %s, want %s", hex.EncodeToString(computed), wantHash)
	}
	record.Hash = computed
	verification := verifyAuditRecords(testRegionID, []auditChainRecord{record})
	if !verification.Valid || verification.Length != 1 || verification.RootHash != wantHash {
		t.Fatalf("verification = %+v", verification)
	}

	tampered := record
	tampered.AfterState = []byte(`{"state": "FAILED"}`)
	verification = verifyAuditRecords(testRegionID, []auditChainRecord{tampered})
	if verification.Valid || len(verification.Problems) == 0 {
		t.Fatalf("tampered verification = %+v", verification)
	}

	second := auditChainRecord{
		TenantID: testTenantID, RegionID: testRegionID, ChainScope: "region:" + testRegionID,
		Sequence: 3, Actor: "result-consumer", Action: "command.completed", Resource: "cmd-2",
		Result: "SUCCESS", OccurredAt: occurredAt.Add(time.Second),
		PreviousHash: record.Hash,
	}
	second.Hash, _ = auditRecordHash(second)
	verification = verifyAuditRecords(testRegionID, []auditChainRecord{record, second})
	if verification.Valid {
		t.Fatalf("sequence gap should fail: %+v", verification)
	}
}
