package admission

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tcgp/data-plane/internal/enforcement"
)

func admissionHeaders(tenantID, regionID, roles string) map[string]string {
	return map[string]string{
		"X-Tenant-Id": tenantID,
		"X-Region-Id": regionID,
		"X-Roles":     roles,
		"X-User-Id":   "handler-test",
	}
}

func performAdmissionRequest(
	t *testing.T, handler http.Handler, method, path string, body string, headers map[string]string,
) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func decodeAdmissionBody(t *testing.T, recorder *httptest.ResponseRecorder, target any) {
	t.Helper()
	if err := json.Unmarshal(recorder.Body.Bytes(), target); err != nil {
		t.Fatalf("decode body %q: %v", recorder.Body.String(), err)
	}
}

func TestAdmissionHandlerValidatesContextRolesAndScope(t *testing.T) {
	service, audit, _ := newTestService(t)
	handler := NewHandler(service)

	missing := performAdmissionRequest(t, handler, http.MethodGet, "/api/v1/admission/status", "", nil)
	if missing.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(missing.Body.String(), "TENANT_CONTEXT_REQUIRED") {
		t.Fatalf("missing headers status=%d body=%s", missing.Code, missing.Body.String())
	}
	invalid := performAdmissionRequest(t, handler, http.MethodGet, "/api/v1/admission/status", "",
		admissionHeaders("not-uuid", testScope.RegionID, "ADMIN"))
	if invalid.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(invalid.Body.String(), "TENANT_CONTEXT_INVALID") {
		t.Fatalf("invalid headers status=%d body=%s", invalid.Code, invalid.Body.String())
	}
	wrongScope := performAdmissionRequest(t, handler, http.MethodGet, "/api/v1/admission/status", "",
		admissionHeaders("44444444-4444-4444-8444-444444444444", testScope.RegionID, "ADMIN"))
	if wrongScope.Code != http.StatusForbidden || !strings.Contains(wrongScope.Body.String(), "AUTHZ_403") {
		t.Fatalf("wrong scope status=%d body=%s", wrongScope.Code, wrongScope.Body.String())
	}
	if audit.count("admission.access") != 1 {
		t.Fatalf("access audit count=%d want 1", audit.count("admission.access"))
	}
	noRole := performAdmissionRequest(t, handler, http.MethodGet, "/api/v1/admission/status", "",
		admissionHeaders(testScope.TenantID, testScope.RegionID, "UNKNOWN"))
	if noRole.Code != http.StatusForbidden {
		t.Fatalf("missing role status=%d", noRole.Code)
	}
	viewerWrite := performAdmissionRequest(t, handler, http.MethodPost, "/api/v1/admission/events", `{}`,
		admissionHeaders(testScope.TenantID, testScope.RegionID, "VIEWER"))
	if viewerWrite.Code != http.StatusForbidden {
		t.Fatalf("viewer write status=%d body=%s", viewerWrite.Code, viewerWrite.Body.String())
	}
}

func TestAdmissionHandlerEventsSessionsAndRestore(t *testing.T) {
	service, audit, _ := newTestService(t)
	handler := NewHandler(service)
	headers := admissionHeaders(testScope.TenantID, testScope.RegionID, "OPERATOR")
	device := deviceHash("7")
	eventBody := `{"eventId":"evt-handler-1","method":"dot1x","deviceIdHash":"` + device + `","nasId":"nas-handler"}`
	created := performAdmissionRequest(t, handler, http.MethodPost, "/api/v1/admission/events", eventBody, headers)
	if created.Code != http.StatusOK {
		t.Fatalf("event status=%d body=%s", created.Code, created.Body.String())
	}
	var eventResult EventResult
	decodeAdmissionBody(t, created, &eventResult)
	if !eventResult.Accepted || eventResult.Session.State != StateAuthorized || eventResult.Session.VLAN != "100" {
		t.Fatalf("event result=%+v", eventResult)
	}
	replayed := performAdmissionRequest(t, handler, http.MethodPost, "/api/v1/admission/events", eventBody, headers)
	var replayResult EventResult
	decodeAdmissionBody(t, replayed, &replayResult)
	if !replayResult.Replayed {
		t.Fatalf("replay result=%+v", replayResult)
	}
	invalidEvent := performAdmissionRequest(t, handler, http.MethodPost, "/api/v1/admission/events",
		`{"eventId":"bad","method":"LDAP","deviceIdHash":"`+device+`"}`, headers)
	if invalidEvent.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(invalidEvent.Body.String(), "VAL_422") {
		t.Fatalf("invalid event status=%d body=%s", invalidEvent.Code, invalidEvent.Body.String())
	}
	unknownField := performAdmissionRequest(t, handler, http.MethodPost, "/api/v1/admission/events",
		`{"eventId":"bad2","method":"MAB","deviceIdHash":"`+device+`","mac":"00:11:22:33:44:55"}`, headers)
	if unknownField.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown field status=%d body=%s", unknownField.Code, unknownField.Body.String())
	}

	readHeaders := admissionHeaders(testScope.TenantID, testScope.RegionID, "VIEWER")
	sessionResponse := performAdmissionRequest(t, handler, http.MethodGet,
		"/api/v1/admission/sessions/"+device, "", readHeaders)
	if sessionResponse.Code != http.StatusOK {
		t.Fatalf("session status=%d body=%s", sessionResponse.Code, sessionResponse.Body.String())
	}
	var view SessionView
	decodeAdmissionBody(t, sessionResponse, &view)
	if view.State != StateAuthorized || view.VLAN != "100" || !view.ReadbackVerified {
		t.Fatalf("session view=%+v", view)
	}
	if strings.Contains(strings.ToLower(sessionResponse.Body.String()), "hostname") ||
		strings.Contains(sessionResponse.Body.String(), "00:11") {
		t.Fatalf("session response leaked L3: %s", sessionResponse.Body.String())
	}
	notFound := performAdmissionRequest(t, handler, http.MethodGet,
		"/api/v1/admission/sessions/"+deviceHash("8"), "", readHeaders)
	if notFound.Code != http.StatusNotFound || !strings.Contains(notFound.Body.String(), "RES_404") {
		t.Fatalf("not found status=%d body=%s", notFound.Code, notFound.Body.String())
	}

	// 通过准入适配器隔离后，再经 HTTP 恢复并回读验证。
	action := admissionAction(device, enforcement.ActionQuarantine, "")
	action.CommandID = enforcement.CommandID(device, action.ActionType, action.Target, action.RuleVersion)
	if _, err := NewAdapter(service).Apply(context.Background(), action); err != nil {
		t.Fatalf("apply quarantine: %v", err)
	}
	quarantined := performAdmissionRequest(t, handler, http.MethodGet,
		"/api/v1/admission/sessions/"+device, "", readHeaders)
	var quarantinedView SessionView
	decodeAdmissionBody(t, quarantined, &quarantinedView)
	if quarantinedView.State != StateQuarantined || quarantinedView.VLAN != "999" {
		t.Fatalf("quarantined view=%+v", quarantinedView)
	}
	restored := performAdmissionRequest(t, handler, http.MethodPost,
		"/api/v1/admission/sessions/"+device+"/restore", "", headers)
	if restored.Code != http.StatusOK {
		t.Fatalf("restore status=%d body=%s", restored.Code, restored.Body.String())
	}
	var restoreResult RestoreResult
	decodeAdmissionBody(t, restored, &restoreResult)
	if !restoreResult.Restored || !restoreResult.Changed ||
		restoreResult.Session.State != StateAuthorized || restoreResult.Session.VLAN != "100" {
		t.Fatalf("restore result=%+v", restoreResult)
	}

	status := performAdmissionRequest(t, handler, http.MethodGet, "/api/v1/admission/status", "", readHeaders)
	if status.Code != http.StatusOK {
		t.Fatalf("status code=%d body=%s", status.Code, status.Body.String())
	}
	var statusBody Status
	decodeAdmissionBody(t, status, &statusBody)
	if !statusBody.Enabled || statusBody.Mode != "simulator" || statusBody.ActiveSessions != 1 {
		t.Fatalf("status body=%+v", statusBody)
	}
	if strings.Contains(status.Body.String(), "secret") || strings.Contains(status.Body.String(), "127.0.0.1") {
		t.Fatalf("status leaked network/secret: %s", status.Body.String())
	}
	if audit.count("admission.restore") != 1 {
		t.Fatalf("restore audit count=%d want 1", audit.count("admission.restore"))
	}
}

func TestAdmissionHandlerUpstreamFailureReturnsRetryableError(t *testing.T) {
	service, _, _ := newTestService(t)
	handler := NewHandler(service)
	device := deviceHash("9")
	if _, err := service.IngestEvent(context.Background(), testScope, admissionEvent("evt-9", MethodMAB, device)); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	action := admissionAction(device, enforcement.ActionQuarantine, "")
	action.CommandID = enforcement.CommandID(device, action.ActionType, action.Target, action.RuleVersion)
	if _, err := NewAdapter(service).Apply(context.Background(), action); err != nil {
		t.Fatalf("apply: %v", err)
	}
	service.coaServer.SetFault(CoAFaultNAK)
	headers := admissionHeaders(testScope.TenantID, testScope.RegionID, "ADMIN")
	response := performAdmissionRequest(t, handler, http.MethodPost,
		"/api/v1/admission/sessions/"+device+"/restore", "", headers)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("restore failure code=%d body=%s", response.Code, response.Body.String())
	}
	var body errorBody
	decodeAdmissionBody(t, response, &body)
	if body.Code != "DEP_503" || !body.Retryable || body.TraceID != "admission" {
		t.Fatalf("error body=%+v", body)
	}
}
