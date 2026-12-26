package federation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeDeviceLister struct {
	called bool
	scope  Scope
	filter DeviceFilter
	page   DevicePage
	err    error
}

func (f *fakeDeviceLister) ListDevices(_ context.Context, scope Scope, filter DeviceFilter) (DevicePage, error) {
	f.called = true
	f.scope, f.filter = scope, filter
	if f.err != nil {
		return DevicePage{}, f.err
	}
	return f.page, nil
}

func devicesRequest(body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/federation/devices", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(headerTenant, testTenantID)
	request.Header.Set(headerRegion, testRegionID)
	return request
}

// FR-GOV-07：设备级下钻下推脱敏字段、分页游标与字段白名单，禁止明文/未授权字段。
func TestDevicesHandlerReturnsMaskedDrilldownAndFilters_FR_GOV_07(t *testing.T) {
	lister := &fakeDeviceLister{page: DevicePage{
		Items: []map[string]any{
			{
				"deviceIdHash":   strings.Repeat("a", 64),
				"hostnameMasked": "fi***01",
				"ipMasked":       "192.0.***.***",
				"macMasked":      "00:00:5e:**:**:**",
				"status":         "ACTIVE",
				"riskLevel":      "HIGH",
			},
		},
		Page: 1, PageSize: 20, Total: 1, NextCursor: "cursor-next",
	}}
	recorder := httptest.NewRecorder()
	request := devicesRequest(`{
		"tenantId":"` + testTenantID + `",
		"regionId":"` + testRegionID + `",
		"verdict":" fail ",
		"riskLevel":" high ",
		"ruleId":" R-1 ",
		"deviceGroup":" office ",
		"startTime":"2026-12-01T00:00:00Z",
		"endTime":"2026-12-21T00:00:00Z",
		"cursor":"",
		"pageSize":20,
		"fields":["deviceIdHash","hostnameMasked","ipMasked"]
	}`)

	NewDevicesHandler(lister).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	if !lister.called || lister.scope != (Scope{TenantID: testTenantID, RegionID: testRegionID}) {
		t.Fatalf("lister scope=%+v", lister.scope)
	}
	if lister.filter.Verdict != "FAIL" || lister.filter.RiskLevel != "HIGH" ||
		lister.filter.RuleID != "R-1" || lister.filter.DeviceGroup != "office" ||
		lister.filter.PageSize != 20 || len(lister.filter.Fields) != 3 {
		t.Fatalf("filter=%+v", lister.filter)
	}
	var body DevicePage
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Total != 1 || len(body.Items) != 1 || body.NextCursor != "cursor-next" {
		t.Fatalf("page=%+v", body)
	}
	item := body.Items[0]
	if item["hostnameMasked"] != "fi***01" || item["ipMasked"] != "192.0.***.***" {
		t.Fatalf("masked item=%+v", item)
	}
	for _, forbidden := range []string{"ip", "mac", "hostname", "account", "ipPlain", "password"} {
		if strings.Contains(recorder.Body.String(), `"`+forbidden+`"`) {
			t.Fatalf("response leaked forbidden field %q: %s", forbidden, recorder.Body.String())
		}
	}
}

func TestDevicesHandlerRejectsUnauthorizedFieldsAndCrossScope_FR_GOV_07(t *testing.T) {
	for _, body := range []string{
		`{"tenantId":"` + testTenantID + `","regionId":"` + testRegionID + `","fields":["ip"]}`,
		`{"tenantId":"` + testTenantID + `","regionId":"` + testRegionID + `","fields":["mac"]}`,
		`{"tenantId":"` + testTenantID + `","regionId":"` + testRegionID + `","fields":["hostname"]}`,
		`{"tenantId":"` + testTenantID + `","regionId":"` + testRegionID + `","fields":["account"]}`,
		`{"tenantId":"` + testTenantID + `","regionId":"` + testRegionID + `","fields":["ipMasked","password"]}`,
	} {
		lister := &fakeDeviceLister{}
		recorder := httptest.NewRecorder()
		NewDevicesHandler(lister).ServeHTTP(recorder, devicesRequest(body))
		if recorder.Code != http.StatusForbidden ||
			!strings.Contains(recorder.Body.String(), `"code":"AUTHZ_403"`) || lister.called {
			t.Fatalf("body=%s status=%d result=%s called=%t", body, recorder.Code, recorder.Body.String(), lister.called)
		}
	}

	cases := []struct {
		name       string
		body       string
		tenant     string
		region     string
		wantStatus int
	}{
		{
			name: "cross tenant", body: `{"tenantId":"` + otherTenant + `","regionId":"` + testRegionID + `"}`,
			tenant: testTenantID, region: testRegionID, wantStatus: http.StatusForbidden,
		},
		{
			name: "cross region", body: `{"tenantId":"` + testTenantID + `","regionId":"` + otherRegion + `"}`,
			tenant: testTenantID, region: testRegionID, wantStatus: http.StatusForbidden,
		},
		{
			name: "invalid cursor", body: `{"tenantId":"` + testTenantID + `","regionId":"` + testRegionID + `","cursor":"bad!"}`,
			tenant: testTenantID, region: testRegionID, wantStatus: http.StatusUnprocessableEntity,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			lister := &fakeDeviceLister{}
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/api/v1/federation/devices", strings.NewReader(testCase.body))
			request.Header.Set(headerTenant, testCase.tenant)
			request.Header.Set(headerRegion, testCase.region)
			NewDevicesHandler(lister).ServeHTTP(recorder, request)
			if recorder.Code != testCase.wantStatus {
				t.Fatalf("status=%d want %d body=%s", recorder.Code, testCase.wantStatus, recorder.Body.String())
			}
		})
	}
}

func TestDevicesHandlerMapsTimeoutAndUnavailable_FR_GOV_07(t *testing.T) {
	for _, testCase := range []struct {
		err    error
		status int
		code   string
	}{
		{err: context.DeadlineExceeded, status: http.StatusGatewayTimeout, code: codeTimeout},
		{err: ErrForbidden, status: http.StatusForbidden, code: codeForbidden},
		{err: ErrInvalidFilter, status: http.StatusUnprocessableEntity, code: codeInvalidArgument},
	} {
		lister := &fakeDeviceLister{err: testCase.err}
		recorder := httptest.NewRecorder()
		NewDevicesHandler(lister).ServeHTTP(recorder, devicesRequest(
			`{"tenantId":"`+testTenantID+`","regionId":"`+testRegionID+`"}`))
		if recorder.Code != testCase.status || !strings.Contains(recorder.Body.String(), `"code":"`+testCase.code+`"`) {
			t.Fatalf("err=%v status=%d body=%s", testCase.err, recorder.Code, recorder.Body.String())
		}
	}
}

func TestDeviceCursorRoundTripAndFieldWhitelist_FR_GOV_07(t *testing.T) {
	cursor := encodeDeviceCursor(mustTime(t, "2026-12-21T00:00:00Z"), strings.Repeat("b", 64))
	decoded, err := DecodeDeviceCursor(cursor)
	if err != nil || decoded.DeviceHash != strings.Repeat("b", 64) {
		t.Fatalf("decoded=%+v err=%v", decoded, err)
	}
	if _, err := ValidateDeviceFields([]string{"ipMasked", "macMasked"}); err != nil {
		t.Fatalf("allowed fields rejected: %v", err)
	}
	if _, err := ValidateDeviceFields([]string{"ipPlain"}); err == nil {
		t.Fatal("unauthorized field accepted")
	}
}

func mustTime(t *testing.T, raw string) time.Time {
	t.Helper()
	value, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		t.Fatalf("parse time: %v", err)
	}
	return value
}
