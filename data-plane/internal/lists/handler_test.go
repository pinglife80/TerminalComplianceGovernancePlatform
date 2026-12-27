package lists

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func listTestHeaders() map[string]string {
	return map[string]string{
		headerTenant: testTenantA,
		headerRegion: testRegionA,
		headerUserID: "admin-1",
		headerRoles:  "ADMIN",
	}
}

func performListRequest(
	t *testing.T, handler http.Handler, method, target, body string, overrides map[string]string,
) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	headers := listTestHeaders()
	for key, value := range overrides {
		headers[key] = value
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func decodeListBody[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode response: %v body=%s", err, recorder.Body.String())
	}
	return value
}

func assertListError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d, body=%s", recorder.Code, status, recorder.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body["code"] != code {
		t.Fatalf("code = %v, want %s, body=%s", body["code"], code, recorder.Body.String())
	}
	if message, ok := body["message"].(string); !ok || message == "" {
		t.Fatalf("error message missing: %s", recorder.Body.String())
	}
	if details, ok := body["details"]; !ok || details == nil {
		t.Fatalf("error details missing/null: %s", recorder.Body.String())
	}
	if _, ok := body["traceId"]; !ok {
		t.Fatalf("error traceId missing: %s", recorder.Body.String())
	}
	if _, ok := body["retryable"].(bool); !ok {
		t.Fatalf("error retryable missing: %s", recorder.Body.String())
	}
}

// TestHandlerListLifecycleAndPermissions 覆盖名单 HTTP 端到端、权限、校验与租户/区域隔离。
func TestHandlerListLifecycleAndPermissions(t *testing.T) {
	env := newTestEnv(t, Options{})
	handler := NewHandler(env.service)

	createBody := `{"name":"http-list","matchType":"EXACT","targetRegions":["` + testRegionA +
		`"],"source":"MANUAL","description":"http lifecycle"}`
	recorder := performListRequest(t, handler, http.MethodPost, "/api/v1/lists", createBody, nil)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	created := decodeListBody[listResponse](t, recorder)
	if created.ListID == "" || created.Name != "http-list" || created.State != "ACTIVE" ||
		created.Version != 1 || created.CurrentDEKVersion != 1 {
		t.Fatalf("created = %+v", created)
	}
	listID := created.ListID

	recorder = performListRequest(t, handler, http.MethodGet, "/api/v1/lists?page=1&pageSize=10", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	listed := decodeListBody[listPageResponse](t, recorder)
	if listed.Total != 1 || len(listed.Items) != 1 || listed.Items[0].ListID != listID {
		t.Fatalf("listed = %+v", listed)
	}

	recorder = performListRequest(t, handler, http.MethodGet, "/api/v1/lists/"+listID, "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	batchBody := `{"mode":"CREATE","entries":[` +
		`{"value":"192.0.2.50","source":"API"},` +
		`{"value":"192.0.2.51","source":"API"},` +
		`{"value":"   ","source":"API"}]}`
	recorder = performListRequest(t, handler, http.MethodPost,
		"/api/v1/lists/"+listID+"/entries:batch", batchBody, map[string]string{headerRoles: "OPERATOR"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("batch status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	batch := decodeListBody[batchResponse](t, recorder)
	if batch.Total != 3 || batch.Created != 2 || batch.Failed != 1 ||
		len(batch.Errors) != 1 || batch.Errors[0].Row != 3 {
		t.Fatalf("batch = %+v", batch)
	}
	if strings.Contains(recorder.Body.String(), "192.0.2.50") {
		t.Fatalf("batch response leaked plaintext: %s", recorder.Body.String())
	}

	recorder = performListRequest(t, handler, http.MethodGet,
		"/api/v1/lists/"+listID+"/entries?state=ACTIVE&page=1&pageSize=20", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("entries status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	entries := decodeListBody[entryPageResponse](t, recorder)
	if entries.Total != 2 || len(entries.Items) != 2 || entries.Items[0].ValueMasked != "***" ||
		len(entries.Items[0].ValueHMAC) != 64 {
		t.Fatalf("entries = %+v", entries)
	}
	if strings.Contains(recorder.Body.String(), "192.0.2.50") || strings.Contains(recorder.Body.String(), "192.0.2.51") {
		t.Fatalf("entries response leaked plaintext: %s", recorder.Body.String())
	}

	importBody := `{"format":"CSV","mode":"CREATE","content":"value,matchType,source\n203.0.113.9,EXACT,IMPORT\n,EXACT,IMPORT\n"}`
	recorder = performListRequest(t, handler, http.MethodPost,
		"/api/v1/lists/"+listID+"/entries:import", importBody, map[string]string{headerRoles: "OPERATOR"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("import status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	report := decodeListBody[importReportResponse](t, recorder)
	if report.Total != 2 || report.Created != 1 || report.Failed != 1 ||
		len(report.Errors) != 1 || report.Errors[0].Row != 3 || report.ReportID == "" {
		t.Fatalf("import report = %+v", report)
	}

	recorder = performListRequest(t, handler, http.MethodPost, "/api/v1/lists/"+listID+"/entries:unblock",
		`{"value":"192.0.2.50","reason":"false positive"}`, map[string]string{headerRoles: "OPERATOR"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("unblock status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	unblocked := decodeListBody[unblockResponse](t, recorder)
	if unblocked.Updated != 1 || unblocked.State != string(EntryDisabled) {
		t.Fatalf("unblocked = %+v", unblocked)
	}
	if mustMatch(t, env, scopeA(), "192.0.2.50", listID).Matched {
		t.Fatalf("unblocked entry should not match")
	}

	recorder = performListRequest(t, handler, http.MethodPost, "/api/v1/lists/"+listID+"/dek:rotate", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("rotate status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	rotated := decodeListBody[rotateResponse](t, recorder)
	if rotated.DEKVersion != 2 || rotated.ListVersion != 5 {
		t.Fatalf("rotated = %+v", rotated)
	}

	recorder = performListRequest(t, handler, http.MethodPost, "/api/v1/lists:reclaim", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("reclaim status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	reclaim := decodeListBody[reclaimResponse](t, recorder)
	if reclaim.ExpiredEntries != 0 || reclaim.ExpiredLists != 0 || reclaim.ListIDs == nil {
		t.Fatalf("reclaim = %+v", reclaim)
	}

	// 写权限与身份头校验。
	recorder = performListRequest(t, handler, http.MethodPost, "/api/v1/lists", createBody,
		map[string]string{headerRoles: "VIEWER"})
	assertListError(t, recorder, http.StatusForbidden, codeForbidden)
	recorder = performListRequest(t, handler, http.MethodPost, "/api/v1/lists/"+listID+"/entries:batch", batchBody,
		map[string]string{headerUserID: ""})
	assertListError(t, recorder, http.StatusUnprocessableEntity, codeContextRequired)

	// 租户/区域头校验与错误模型。
	recorder = performListRequest(t, handler, http.MethodGet, "/api/v1/lists", "",
		map[string]string{headerTenant: ""})
	assertListError(t, recorder, http.StatusUnprocessableEntity, codeContextRequired)
	recorder = performListRequest(t, handler, http.MethodGet, "/api/v1/lists", "",
		map[string]string{headerRegion: "not-a-uuid"})
	assertListError(t, recorder, http.StatusUnprocessableEntity, codeContextInvalid)

	// 请求校验。
	invalidRequests := []struct {
		method string
		target string
		body   string
	}{
		{method: http.MethodPost, target: "/api/v1/lists", body: `{"matchType":"EXACT"}`},
		{method: http.MethodPost, target: "/api/v1/lists", body: `{"name":"bad","matchType":"NOPE"}`},
		{method: http.MethodPost, target: "/api/v1/lists", body: `{"name":"bad","matchType":"EXACT","unknown":true}`},
		{method: http.MethodGet, target: "/api/v1/lists?page=0", body: ""},
		{method: http.MethodGet, target: "/api/v1/lists?pageSize=201", body: ""},
		{method: http.MethodGet, target: "/api/v1/lists?state=UNKNOWN", body: ""},
		{method: http.MethodPost, target: "/api/v1/lists/" + listID + "/entries:batch", body: `{"mode":"UPSERT","entries":[{"value":"x"}]}`},
		{method: http.MethodPost, target: "/api/v1/lists/" + listID + "/entries:batch", body: `{"entries":[{"value":"x","expireAt":"not-time"}]}`},
		{method: http.MethodPost, target: "/api/v1/lists/" + listID + "/entries:import", body: `{"format":"XLSX","mode":"CREATE","content":"value\n1\n"}`},
	}
	for i, testCase := range invalidRequests {
		recorder = performListRequest(t, handler, testCase.method, testCase.target, testCase.body, nil)
		assertListError(t, recorder, http.StatusUnprocessableEntity, codeInvalidArgument)
		if i == 0 && strings.Contains(recorder.Body.String(), "sql") {
			t.Fatalf("validation error leaked internals")
		}
	}

	// 租户隔离：跨租户读取 404；非目标区域读取 403。
	recorder = performListRequest(t, handler, http.MethodGet, "/api/v1/lists/"+listID, "",
		map[string]string{headerTenant: testTenantB})
	assertListError(t, recorder, http.StatusNotFound, codeNotFound)
	recorder = performListRequest(t, handler, http.MethodGet, "/api/v1/lists/"+listID, "",
		map[string]string{headerRegion: testRegionB})
	assertListError(t, recorder, http.StatusForbidden, codeForbidden)

	// 目标区域可读但不可写；列表归属区域过滤。
	multiBody := `{"name":"http-multi","matchType":"EXACT","targetRegions":["` + testRegionA + `","` + testRegionB + `"]}`
	recorder = performListRequest(t, handler, http.MethodPost, "/api/v1/lists", multiBody, nil)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create multi status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	multi := decodeListBody[listResponse](t, recorder)
	recorder = performListRequest(t, handler, http.MethodGet, "/api/v1/lists/"+multi.ListID, "",
		map[string]string{headerRegion: testRegionB})
	if recorder.Code != http.StatusOK {
		t.Fatalf("target region read status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = performListRequest(t, handler, http.MethodPost,
		"/api/v1/lists/"+multi.ListID+"/entries:batch",
		`{"entries":[{"value":"192.0.2.90"}]}`, map[string]string{headerRegion: testRegionB, headerRoles: "OPERATOR"})
	assertListError(t, recorder, http.StatusForbidden, codeForbidden)
	recorder = performListRequest(t, handler, http.MethodGet, "/api/v1/lists", "",
		map[string]string{headerRegion: testRegionB})
	if recorder.Code != http.StatusOK {
		t.Fatalf("list regionB status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	regionBLists := decodeListBody[listPageResponse](t, recorder)
	if regionBLists.Total != 0 {
		t.Fatalf("regionB should not own lists: %+v", regionBLists)
	}
}

// TestHandlerDisableListFR_POL_03 覆盖 G2-18 名单停用路由、幂等与停用后不参与匹配（FR-POL-03）。
func TestHandlerDisableListFR_POL_03(t *testing.T) {
	env := newTestEnv(t, Options{})
	handler := NewHandler(env.service)

	createBody := `{"name":"disable-list","matchType":"EXACT","targetRegions":["` + testRegionA + `"]}`
	recorder := performListRequest(t, handler, http.MethodPost, "/api/v1/lists", createBody, nil)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	created := decodeListBody[listResponse](t, recorder)
	recorder = performListRequest(t, handler, http.MethodPost,
		"/api/v1/lists/"+created.ListID+"/entries:batch",
		`{"mode":"CREATE","entries":[{"value":"192.0.2.77","source":"API"}]}`, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("batch status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = performListRequest(t, handler, http.MethodPut,
		"/api/v1/lists/"+created.ListID,
		`{"name":"disable-list-v2","description":"updated","source":"API"}`, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	updated := decodeListBody[listResponse](t, recorder)
	if updated.Name != "disable-list-v2" || updated.Description != "updated" ||
		updated.Version <= created.Version {
		t.Fatalf("updated = %+v", updated)
	}

	recorder = performListRequest(t, handler, http.MethodDelete,
		"/api/v1/lists/"+created.ListID, "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("disable status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	disabled := decodeListBody[listResponse](t, recorder)
	if disabled.State != string(ListDisabled) || disabled.Version <= created.Version {
		t.Fatalf("disabled = %+v", disabled)
	}
	// 重复停用幂等，不递增版本。
	recorder = performListRequest(t, handler, http.MethodDelete,
		"/api/v1/lists/"+created.ListID, "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("repeat disable status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	repeat := decodeListBody[listResponse](t, recorder)
	if repeat.State != string(ListDisabled) || repeat.Version != disabled.Version {
		t.Fatalf("repeat = %+v", repeat)
	}
	// 停用后匹配不再命中（软删除语义：条目不物理删除）。
	result, err := env.service.Match(t.Context(), Scope{TenantID: testTenantA, RegionID: testRegionA},
		MatchRequest{Value: "192.0.2.77"})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if result.Matched {
		t.Fatalf("disabled list must not match: %+v", result)
	}
}
