package ingest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// G2-02 / FR-NRM-04：DLQ 内部端点租户/区域匹配、角色校验与参数边界；无持久化/重放依赖时显式 503。
func TestDeadLetterHandlerScopeRoleAndValidation_G2_02(t *testing.T) {
	const (
		tenant = "11111111-1111-4111-8111-111111111111"
		region = "22222222-2222-4222-8222-222222222222"
		other  = "33333333-3333-4333-8333-333333333333"
	)
	handler := NewDeadLetterHandler(nil, nil, tenant, region, nil)

	request := func(method, path string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		for key, value := range headers {
			req.Header.Set(key, value)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		return recorder
	}

	if got := request(http.MethodGet, "/api/v1/ingest/dead-letters", nil); got.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(got.Body.String(), "TENANT_CONTEXT_REQUIRED") {
		t.Fatalf("missing context status=%d body=%s", got.Code, got.Body.String())
	}
	if got := request(http.MethodGet, "/api/v1/ingest/dead-letters", map[string]string{
		"X-Tenant-Id": tenant, "X-Region-Id": other,
	}); got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), "AUTHZ_403") {
		t.Fatalf("region mismatch status=%d body=%s", got.Code, got.Body.String())
	}
	if got := request(http.MethodGet, "/api/v1/ingest/dead-letters", map[string]string{
		"X-Tenant-Id": tenant, "X-Region-Id": region,
	}); got.Code != http.StatusServiceUnavailable || !strings.Contains(got.Body.String(), "DEP_503") {
		t.Fatalf("nil store status=%d body=%s", got.Code, got.Body.String())
	}
	if got := request(http.MethodDelete, "/api/v1/ingest/dead-letters", map[string]string{
		"X-Tenant-Id": tenant, "X-Region-Id": region,
	}); got.Code != http.StatusMethodNotAllowed {
		t.Fatalf("method not allowed status=%d", got.Code)
	}

	repoHeaders := map[string]string{
		"X-Tenant-Id": tenant, "X-Region-Id": region,
		"X-User-Id": "viewer-1", "X-Roles": "VIEWER",
	}
	if got := request(http.MethodPost, "/api/v1/ingest/dead-letters/evt-1:replay", repoHeaders); got.Code != http.StatusForbidden ||
		!strings.Contains(got.Body.String(), "AUTHZ_403") {
		t.Fatalf("viewer replay status=%d body=%s", got.Code, got.Body.String())
	}
	operator := map[string]string{
		"X-Tenant-Id": tenant, "X-Region-Id": region,
		"X-User-Id": "operator-1", "X-Roles": "OPERATOR",
	}
	if got := request(http.MethodPost, "/api/v1/ingest/dead-letters/evt-1:replay", operator); got.Code != http.StatusServiceUnavailable {
		t.Fatalf("nil replayer status=%d body=%s", got.Code, got.Body.String())
	}

	replayer := NewDeadLetterReplayer(nil, nil, time.Second)
	withReplayer := NewDeadLetterHandler(nil, replayer, tenant, region, nil)
	invalidEvent := httptest.NewRequest(
		http.MethodPost, "/api/v1/ingest/dead-letters/"+strings.Repeat("a", 129)+":replay", nil)
	for key, value := range operator {
		invalidEvent.Header.Set(key, value)
	}
	invalidRecorder := httptest.NewRecorder()
	withReplayer.ServeHTTP(invalidRecorder, invalidEvent)
	if invalidRecorder.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(invalidRecorder.Body.String(), "VAL_422") {
		t.Fatalf("invalid eventId status=%d body=%s", invalidRecorder.Code, invalidRecorder.Body.String())
	}
}
