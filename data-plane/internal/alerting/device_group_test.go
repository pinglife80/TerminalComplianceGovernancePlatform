package alerting

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// FR-GOV-01：告警接口解析设备组上下文并按数据域拒绝跨组请求。
func TestAlertDeviceGroupScopeAndHeader_FR_GOV_01(t *testing.T) {
	restricted := Scope{
		TenantID:     "11111111-1111-4111-8111-111111111111",
		RegionID:     "22222222-2222-4222-8222-222222222222",
		DeviceGroups: []string{"office"},
	}
	if !restricted.AllowsDeviceGroup("office") {
		t.Fatal("office should be allowed")
	}
	if restricted.AllowsDeviceGroup("finance") {
		t.Fatal("finance must be denied for office-only scope")
	}
	if !(Scope{}).AllowsDeviceGroup("finance") {
		t.Fatal("unrestricted scope must keep compatibility")
	}

	groups, ok := parseAlertDeviceGroupsHeader(" office , lab ")
	if !ok || len(groups) != 2 || groups[0] != "office" || groups[1] != "lab" {
		t.Fatalf("groups=%v ok=%v", groups, ok)
	}
	if groups, ok := parseAlertDeviceGroupsHeader("*"); !ok || groups != nil {
		t.Fatalf("wildcard groups=%v ok=%v", groups, ok)
	}
	if _, ok := parseAlertDeviceGroupsHeader("bad group"); ok {
		t.Fatal("malformed header must be rejected")
	}

	service := NewService(nil, nil, ServiceOptions{})
	headers := map[string]string{
		"X-Tenant-Id":     "11111111-1111-4111-8111-111111111111",
		"X-Region-Id":     "22222222-2222-4222-8222-222222222222",
		"X-User-Id":       "operator-a",
		"X-Roles":         "OPERATOR",
		"X-Device-Groups": "office",
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/alerts?deviceGroup=finance", nil)
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	NewListHandler(service).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), `"code":"AUTHZ_403"`) {
		t.Fatalf("cross group status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/api/v1/alerts", nil)
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	request.Header.Set("X-Device-Groups", "bad group")
	NewListHandler(service).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(recorder.Body.String(), `"code":"TENANT_CONTEXT_INVALID"`) {
		t.Fatalf("malformed header status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
