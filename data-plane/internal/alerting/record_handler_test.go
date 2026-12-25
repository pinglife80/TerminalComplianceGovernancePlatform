package alerting

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newRecordTestService() (*Service, *platformRecordingStore) {
	store := newPlatformRecordingStore()
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	return NewService(store, nil, ServiceOptions{Now: func() time.Time { return now }}), store
}

func recordRequest(body string, roles string, user string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/alerts:record", strings.NewReader(body))
	request.Header.Set("X-Tenant-Id", "11111111-1111-4111-8111-111111111111")
	request.Header.Set("X-Region-Id", "22222222-2222-4222-8222-222222222222")
	request.Header.Set("X-User-Id", user)
	if roles != "" {
		request.Header.Set("X-Roles", roles)
	}
	return request
}

// FR-OBS-02/FR-ALT-04：平台 SLO 告警经内部端点进入统一告警中心，需 ADMIN 且仅支持 PLATFORM 告警。
func TestAlertRecordHandlerRecordsPlatformAlertAndResolvesByDedupe(t *testing.T) {
	service, store := newRecordTestService()
	handler := NewRecordHandler(service)

	forbidden := httptest.NewRecorder()
	handler.ServeHTTP(forbidden, recordRequest(
		`{"kind":"SLO_BUDGET_EXHAUSTED","level":"CRITICAL","title":"t","message":"m","dedupeKey":"slo:api_availability:budget"}`,
		"OPERATOR", "operator-a"))
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("non-admin status = %d, want 403", forbidden.Code)
	}

	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, recordRequest(`{"kind":"SLO_BUDGET_EXHAUSTED"}`, "ADMIN", "slo-evaluator"))
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing dedupeKey status = %d, want 422", invalid.Code)
	}

	body := `{
		"kind":"SLO_BUDGET_EXHAUSTED",
		"level":"CRITICAL",
		"title":"SLO 错误预算耗尽：接口可用性",
		"message":"kind=SLO_BUDGET_EXHAUSTED slo=api_availability action=ALERT_ONLY",
		"ruleId":"SLO:api_availability",
		"dedupeKey":"slo:api_availability:budget",
		"occurredAt":"2026-12-25T10:00:00Z",
		"resolved":false
	}`
	created := httptest.NewRecorder()
	handler.ServeHTTP(created, recordRequest(body, "ADMIN", "slo-evaluator"))
	if created.Code != http.StatusCreated {
		t.Fatalf("record status = %d body=%s", created.Code, created.Body.String())
	}
	var alert Alert
	if err := json.Unmarshal(created.Body.Bytes(), &alert); err != nil {
		t.Fatalf("decode created alert: %v", err)
	}
	if alert.Source != SourcePlatform || alert.Kind != "SLO_BUDGET_EXHAUSTED" ||
		alert.Level != LevelCritical {
		t.Fatalf("unexpected alert: %+v", alert)
	}
	if len(store.inputs) != 1 || store.inputs[0].Actor != "slo-evaluator" ||
		store.inputs[0].DedupKey != "slo:api_availability:budget" ||
		store.inputs[0].RuleID != "SLO:api_availability" {
		t.Fatalf("unexpected recorded inputs: %+v", store.inputs)
	}

	resolved := httptest.NewRecorder()
	handler.ServeHTTP(resolved, recordRequest(
		`{"dedupeKey":"slo:api_availability:budget","resolved":true,"note":"slo condition recovered"}`,
		"ADMIN", "slo-evaluator"))
	if resolved.Code != http.StatusOK || !strings.Contains(resolved.Body.String(), `"resolved":true`) {
		t.Fatalf("resolve status = %d body=%s", resolved.Code, resolved.Body.String())
	}
	replay := httptest.NewRecorder()
	handler.ServeHTTP(replay, recordRequest(
		`{"dedupeKey":"slo:api_availability:budget","resolved":true}`, "ADMIN", "slo-evaluator"))
	if replay.Code != http.StatusOK || !strings.Contains(replay.Body.String(), `"resolved":false`) {
		t.Fatalf("idempotent resolve status = %d body=%s", replay.Code, replay.Body.String())
	}
	if len(store.resolved) != 1 || store.resolved[0] != "slo:api_availability:budget" {
		t.Fatalf("unexpected resolved keys: %+v", store.resolved)
	}
}

// STD-QA-001/FR-OBS-02：非法时间、非 POST 与越权角色均被拒绝，不产生告警。
func TestAlertRecordHandlerValidation(t *testing.T) {
	service, store := newRecordTestService()
	handler := NewRecordHandler(service)

	notPost := httptest.NewRecorder()
	handler.ServeHTTP(notPost, httptest.NewRequest(http.MethodGet, "/api/v1/alerts:record", nil))
	if notPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", notPost.Code)
	}

	badTime := httptest.NewRecorder()
	handler.ServeHTTP(badTime, recordRequest(
		`{"kind":"SLO_BURN_RATE_FAST","level":"CRITICAL","title":"t","message":"m","dedupeKey":"slo:x:burn-fast","occurredAt":"not-time"}`,
		"ADMIN", "slo-evaluator"))
	if badTime.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad time status = %d, want 422", badTime.Code)
	}

	unknownField := httptest.NewRecorder()
	handler.ServeHTTP(unknownField, recordRequest(
		`{"dedupeKey":"slo:x:burn-fast","resolved":true,"deviceMac":"00:11:22:33:44:55"}`,
		"ADMIN", "slo-evaluator"))
	if unknownField.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown field status = %d, want 422", unknownField.Code)
	}
	if len(store.inputs) != 0 {
		t.Fatalf("unexpected alerts recorded: %+v", store.inputs)
	}
	// 确认服务层按去重键恢复无活跃告警时幂等返回 false。
	resolved, err := service.ResolveByDedupe(
		context.Background(), Scope{TenantID: "t", RegionID: "r"}, "missing-key", "slo-evaluator", "note")
	if err != nil || resolved {
		t.Fatalf("resolve missing = %v err=%v", resolved, err)
	}
}
