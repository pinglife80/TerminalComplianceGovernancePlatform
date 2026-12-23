package autonomy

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

// M3-02/NFR-AVL-02：自治 HTTP 入口按租户/区域拒绝越域、角色受限并写审计。
func TestAutonomyHandlerReconcileStatusAndScope(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	desired := &stubDesired{snap: Snapshot{
		Version: 4,
		Rules:   []RuleState{{RuleID: "r1", RuleVersion: 1, Checksum: "c1"}},
	}}
	actual := &stubActual{snap: Snapshot{
		Version: 4,
		Rules:   []RuleState{{RuleID: "r1", RuleVersion: 2, Checksum: "c2"}},
	}}
	reconciler, err := NewReconciler(Config{
		TenantID: "tenant-a",
		RegionID: "region-east",
		Desired:  desired,
		Actual:   actual,
		Clock:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("创建对账器失败: %v", err)
	}
	audit := &recordingAudit{}
	handler := NewHandler(reconciler, NewOfflineBuffer(), audit)

	// 缺少租户/区域上下文。
	request := httptest.NewRequest(http.MethodPost, "/api/v1/autonomy/reconcile", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("缺少上下文应返回 422，实际 %d", response.Code)
	}

	// 越域（跨租户/跨区域）返回 403 并写审计。
	request = httptest.NewRequest(http.MethodGet, "/api/v1/autonomy/status", nil)
	request.Header.Set(headerTenant, "tenant-a")
	request.Header.Set(headerRegion, "region-north")
	request.Header.Set(headerUserID, "alice")
	request.Header.Set(headerRoles, "VIEWER")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "AUTHZ_403") {
		t.Fatalf("越域应返回 403: %d %s", response.Code, response.Body.String())
	}
	if len(audit.entries) != 1 || audit.entries[0].Action != "autonomy.access" || audit.entries[0].Result != "DENY" {
		t.Fatalf("越域拒绝未写审计: %+v", audit.entries)
	}

	// 只读角色不能触发对账。
	request = httptest.NewRequest(http.MethodPost, "/api/v1/autonomy/reconcile", nil)
	request.Header.Set(headerTenant, "tenant-a")
	request.Header.Set(headerRegion, "region-east")
	request.Header.Set(headerUserID, "viewer")
	request.Header.Set(headerRoles, "VIEWER")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("只读角色触发对账应返回 403，实际 %d", response.Code)
	}

	// ADMIN 触发对账成功，返回冲突并写审计。
	request = httptest.NewRequest(http.MethodPost, "/api/v1/autonomy/reconcile", nil)
	request.Header.Set(headerTenant, "tenant-a")
	request.Header.Set(headerRegion, "region-east")
	request.Header.Set(headerUserID, "admin@example.com")
	request.Header.Set(headerRoles, "ROLE_ADMIN")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("对账应成功: %d %s", response.Code, response.Body.String())
	}
	var report Report
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		t.Fatalf("解析对账响应失败: %v", err)
	}
	if report.TenantID != "tenant-a" || report.RegionID != "region-east" || report.State != StateOutOfSync || len(report.Diffs) != 1 {
		t.Fatalf("对账响应不符合预期: %+v", report)
	}
	lastAudit := audit.entries[len(audit.entries)-1]
	if lastAudit.Action != "autonomy.reconcile" || lastAudit.Result != StateOutOfSync || lastAudit.Actor != "admin@example.com" {
		t.Fatalf("对账成功未正确写审计: %+v", lastAudit)
	}

	// 状态查询返回缓存版本与待确认冲突。
	request = httptest.NewRequest(http.MethodGet, "/api/v1/autonomy/status", nil)
	request.Header.Set(headerTenant, "tenant-a")
	request.Header.Set(headerRegion, "region-east")
	request.Header.Set(headerUserID, "viewer")
	request.Header.Set(headerRoles, "VIEWER")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("状态查询应成功: %d %s", response.Code, response.Body.String())
	}
	var status statusResponse
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
		t.Fatalf("解析状态响应失败: %v", err)
	}
	if status.CachedVersion != 4 || status.State != StateOutOfSync || len(status.PendingConflicts) != 1 {
		t.Fatalf("状态响应不符合预期: %+v", status)
	}

	// 人工确认需要 ADMIN，确认后队列清空。
	request = httptest.NewRequest(http.MethodPost, "/api/v1/autonomy/conflicts/r1:confirm", nil)
	request.Header.Set(headerTenant, "tenant-a")
	request.Header.Set(headerRegion, "region-east")
	request.Header.Set(headerUserID, "operator@example.com")
	request.Header.Set(headerRoles, "OPERATOR")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("OPERATOR 确认冲突应返回 403，实际 %d", response.Code)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v1/autonomy/conflicts/r1:confirm", nil)
	request.Header.Set(headerTenant, "tenant-a")
	request.Header.Set(headerRegion, "region-east")
	request.Header.Set(headerUserID, "admin@example.com")
	request.Header.Set(headerRoles, "ADMIN")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("人工确认应成功: %d %s", response.Code, response.Body.String())
	}
	if len(reconciler.PendingConflicts()) != 0 {
		t.Fatalf("确认后冲突队列应清空")
	}
	if err := handler.writeAudit(context.Background(), "", "", "", "", "", ""); err != nil {
		t.Fatalf("审计接口不应报错")
	}
}

// M3-02/NFR-AVL-02：审计失败时写端点返回 503，不静默丢失审计。
func TestAutonomyHandlerAuditFailureReturnsUnavailable(t *testing.T) {
	reconciler, err := NewReconciler(Config{
		TenantID: "tenant-a",
		RegionID: "region-east",
		Desired:  &stubDesired{snap: Snapshot{Version: 1}},
		Actual:   &stubActual{snap: Snapshot{Version: 1}},
	})
	if err != nil {
		t.Fatalf("创建对账器失败: %v", err)
	}
	handler := NewHandler(reconciler, nil, &recordingAudit{err: errors.New("audit down")})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/autonomy/reconcile", nil)
	request.Header.Set(headerTenant, "tenant-a")
	request.Header.Set(headerRegion, "region-east")
	request.Header.Set(headerUserID, "admin@example.com")
	request.Header.Set(headerRoles, "ADMIN")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("审计失败应返回 503，实际 %d", response.Code)
	}
}

type recordingAudit struct {
	entries []AuditEntry
	err     error
}

func (r *recordingAudit) Append(_ context.Context, entry AuditEntry) error {
	if r.err != nil {
		return r.err
	}
	r.entries = append(r.entries, entry)
	return nil
}
