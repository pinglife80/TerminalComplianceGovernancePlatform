package falsepositive

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestHandler(t *testing.T) (http.Handler, *MemoryStore) {
	t.Helper()
	store := NewMemoryStore()
	service, err := NewService(store, Options{
		Now:       func() time.Time { return testNow },
		Audit:     NewMemoryAuditSink(),
		Unblocker: &fakeUnblocker{updated: 1},
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return NewHandler(service), store
}

func performRequest(handler http.Handler, method, path string, body string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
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

func writeHeaders(role string) map[string]string {
	return map[string]string{
		"X-Tenant-Id": testTenantA,
		"X-Region-Id": testRegionA,
		"X-User-Id":   "analyst-1",
		"X-Roles":     role,
	}
}

func TestHandlerMarkAndListFlow(t *testing.T) {
	handler, store := newTestHandler(t)
	seedResult(store, scopeA(), "res-1", "FAIL")

	recorder := performRequest(handler, http.MethodPost, "/api/v1/false-positives",
		`{"resultId":"res-1","reason":"规则误命中合法设备","category":"RULE"}`, writeHeaders("OPERATOR"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("mark status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var created MarkResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode mark: %v", err)
	}
	if created.AlreadyMarked || created.Review.ResultID != "res-1" ||
		created.Sample.ExpectedVerdict != "PASS" || created.Improvement.Status != ImprovementStatusOpen {
		t.Fatalf("created = %+v", created)
	}

	duplicate := performRequest(handler, http.MethodPost, "/api/v1/false-positives",
		`{"resultId":"res-1","reason":"重复"}`, writeHeaders("ADMIN"))
	if duplicate.Code != http.StatusOK {
		t.Fatalf("duplicate status=%d body=%s", duplicate.Code, duplicate.Body.String())
	}
	var parsed MarkResult
	if err := json.Unmarshal(duplicate.Body.Bytes(), &parsed); err != nil || !parsed.AlreadyMarked {
		t.Fatalf("duplicate = %+v err=%v", parsed, err)
	}

	readHeaders := map[string]string{
		"X-Tenant-Id": testTenantA, "X-Region-Id": testRegionA, "X-Roles": "AUDITOR",
	}
	for _, path := range []string{
		"/api/v1/false-positives?page=1&pageSize=10&ruleId=R-USB-001",
		"/api/v1/false-positive-samples?resultId=res-1",
		"/api/v1/improvement-items?status=OPEN",
	} {
		resp := performRequest(handler, http.MethodGet, path, "", readHeaders)
		if resp.Code != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%s", path, resp.Code, resp.Body.String())
		}
		var page map[string]any
		if err := json.Unmarshal(resp.Body.Bytes(), &page); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		items, _ := page["items"].([]any)
		if len(items) != 1 || page["total"].(float64) != 1 {
			t.Fatalf("GET %s page=%s", path, resp.Body.String())
		}
	}
}

func TestHandlerValidationRolesAndIsolation(t *testing.T) {
	handler, store := newTestHandler(t)
	seedResult(store, scopeA(), "res-1", "FAIL")
	seedResult(store, scopeA(), "res-pass", "PASS")

	cases := []struct {
		name    string
		method  string
		path    string
		body    string
		headers map[string]string
		want    int
	}{
		{"write auditor denied", http.MethodPost, "/api/v1/false-positives",
			`{"resultId":"res-1","reason":"x"}`, writeHeaders("AUDITOR"), 403},
		{"write viewer denied", http.MethodPost, "/api/v1/false-positives",
			`{"resultId":"res-1","reason":"x"}`, writeHeaders("VIEWER"), 403},
		{"write without actor", http.MethodPost, "/api/v1/false-positives",
			`{"resultId":"res-1","reason":"x"}`,
			map[string]string{"X-Tenant-Id": testTenantA, "X-Region-Id": testRegionA, "X-Roles": "OPERATOR"}, 422},
		{"missing scope", http.MethodPost, "/api/v1/false-positives",
			`{"resultId":"res-1","reason":"x"}`, map[string]string{"X-User-Id": "a", "X-Roles": "OPERATOR"}, 422},
		{"invalid body unknown field", http.MethodPost, "/api/v1/false-positives",
			`{"resultId":"res-1","reason":"x","extra":1}`, writeHeaders("OPERATOR"), 422},
		{"pass result", http.MethodPost, "/api/v1/false-positives",
			`{"resultId":"res-pass","reason":"x"}`, writeHeaders("OPERATOR"), 422},
		{"missing reason", http.MethodPost, "/api/v1/false-positives",
			`{"resultId":"res-1"}`, writeHeaders("OPERATOR"), 422},
		{"list unblock missing entry", http.MethodPost, "/api/v1/false-positives",
			`{"resultId":"res-1","reason":"x","listId":"lst-1"}`, writeHeaders("OPERATOR"), 422},
		{"missing result", http.MethodPost, "/api/v1/false-positives",
			`{"resultId":"res-missing","reason":"x"}`, writeHeaders("OPERATOR"), 404},
		{"read bad role", http.MethodGet, "/api/v1/false-positives", "",
			map[string]string{"X-Tenant-Id": testTenantA, "X-Region-Id": testRegionA, "X-Roles": "GUEST"}, 403},
		{"read bad pageSize", http.MethodGet, "/api/v1/false-positives?pageSize=0", "",
			map[string]string{"X-Tenant-Id": testTenantA, "X-Region-Id": testRegionA, "X-Roles": "AUDITOR"}, 422},
		{"read cross scope", http.MethodGet, "/api/v1/false-positives", "",
			map[string]string{"X-Tenant-Id": testTenantB, "X-Region-Id": testRegionB, "X-Roles": "AUDITOR"}, 200},
		{"method not allowed", http.MethodDelete, "/api/v1/false-positives", "", writeHeaders("ADMIN"), 405},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := performRequest(handler, testCase.method, testCase.path, testCase.body, testCase.headers)
			if recorder.Code != testCase.want {
				t.Fatalf("status = %d, want %d, body=%s", recorder.Code, testCase.want, recorder.Body.String())
			}
		})
	}
	recorder := performRequest(handler, http.MethodPost, "/api/v1/false-positives",
		`{"resultId":"res-1","reason":"名单误命中","listId":"lst-1","entryId":"ent-1"}`, writeHeaders("ADMIN"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("unblock mark status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var result MarkResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Review.Category != CategoryList || !result.Review.ListUnblocked || result.Review.ListUnblockCount != 1 {
		t.Fatalf("result = %+v", result.Review)
	}
}

func TestPostgresAuditSinkRequiresPool(t *testing.T) {
	sink := NewPostgresAuditSink(nil)
	err := sink.Record(context.Background(), AuditEvent{
		Scope: scopeA(), Actor: "a", Action: AuditActionMarked, Resource: "r", At: testNow,
	})
	if err == nil {
		t.Fatalf("expected error without pool")
	}
}
