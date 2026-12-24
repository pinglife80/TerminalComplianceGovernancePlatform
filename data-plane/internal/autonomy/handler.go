package autonomy

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const (
	headerTenant = "X-Tenant-Id"
	headerRegion = "X-Region-Id"
	headerUserID = "X-User-Id"
	headerRoles  = "X-Roles"
)

// AuditEntry 是自治操作与越权拒绝的区域审计条目。
type AuditEntry struct {
	TenantID   string    `json:"tenantId"`
	RegionID   string    `json:"regionId"`
	Actor      string    `json:"actor"`
	Action     string    `json:"action"`
	Resource   string    `json:"resource"`
	Result     string    `json:"result"`
	TraceID    string    `json:"traceId"`
	OccurredAt time.Time `json:"occurredAt"`
}

// AuditSink 接收自治操作审计；生产可接入区域审计哈希链。
type AuditSink interface {
	Append(ctx context.Context, entry AuditEntry) error
}

// Handler 暴露区域自治对账、状态查询、差异导出与冲突人工确认内部端点：
//   - POST /api/v1/autonomy/reconcile
//   - GET  /api/v1/autonomy/status
//   - GET  /api/v1/autonomy/diff
//   - POST /api/v1/autonomy/conflicts/{ruleId}:confirm
type Handler struct {
	reconciler *Reconciler
	buffer     *OfflineBuffer
	audit      AuditSink
	clock      func() time.Time
}

func NewHandler(reconciler *Reconciler, buffer *OfflineBuffer, audit AuditSink) *Handler {
	if buffer == nil {
		buffer = NewOfflineBuffer()
	}
	return &Handler{
		reconciler: reconciler,
		buffer:     buffer,
		audit:      audit,
		clock:      time.Now,
	}
}

type statusResponse struct {
	TenantID         string         `json:"tenantId"`
	RegionID         string         `json:"regionId"`
	State            string         `json:"state"`
	Report           Report         `json:"report"`
	CachedVersion    int64          `json:"cachedVersion"`
	PendingConflicts []ConflictItem `json:"pendingConflicts"`
	BufferedEvents   int            `json:"bufferedEvents"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.reconciler == nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "自治对账未启用")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/autonomy/")
	tenantID, regionID, ok := h.scope(w, r)
	if !ok {
		return
	}
	switch {
	case path == "reconcile":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		h.handleReconcile(w, r, tenantID, regionID)
	case path == "status":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET")
			return
		}
		h.handleStatus(w, r, tenantID, regionID)
	case path == "diff":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET")
			return
		}
		h.handleDiffExport(w, r, tenantID, regionID)
	case strings.HasPrefix(path, "conflicts/") && strings.HasSuffix(path, ":confirm"):
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		ruleID := strings.TrimSuffix(strings.TrimPrefix(path, "conflicts/"), ":confirm")
		h.handleConfirm(w, r, tenantID, regionID, ruleID)
	default:
		writeError(w, http.StatusNotFound, "RES_404", "自治端点不存在")
	}
}

func (h *Handler) handleReconcile(w http.ResponseWriter, r *http.Request, tenantID, regionID string) {
	actor, roles := requestActor(r)
	if !hasRole(roles, "ADMIN", "OPERATOR") {
		h.auditOrFail(w, r, tenantID, regionID, actor, "autonomy.reconcile", "autonomy:"+regionID, "DENY")
		return
	}
	report, err := h.reconciler.Reconcile(r.Context())
	if err != nil {
		h.writeAuditBestEffort(r.Context(), tenantID, regionID, actor, "autonomy.reconcile", "autonomy:"+regionID, "ERROR")
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "对账执行失败")
		return
	}
	if err := h.writeAudit(r.Context(), tenantID, regionID, actor, "autonomy.reconcile", "autonomy:"+regionID, report.State); err != nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "审计写入失败")
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) handleStatus(w http.ResponseWriter, r *http.Request, tenantID, regionID string) {
	report := h.reconciler.LastReport()
	cachedVersion := report.CachedVersion
	if snapshot, ok, err := h.reconciler.CachedSnapshot(); err == nil && ok {
		cachedVersion = snapshot.Version
	}
	state := report.State
	if state == "" {
		state = StateOnline
	}
	writeJSON(w, http.StatusOK, statusResponse{
		TenantID:         tenantID,
		RegionID:         regionID,
		State:            state,
		Report:           report,
		CachedVersion:    cachedVersion,
		PendingConflicts: h.reconciler.PendingConflicts(),
		BufferedEvents:   len(h.buffer.Pending(tenantID, regionID)),
	})
}

func (h *Handler) handleDiffExport(w http.ResponseWriter, r *http.Request, tenantID, regionID string) {
	actor, roles := requestActor(r)
	if !hasRole(roles, "ADMIN", "OPERATOR", "AUDITOR", "VIEWER") {
		h.auditOrFail(w, r, tenantID, regionID, actor, "autonomy.diff.export", "autonomy:"+regionID, "DENY")
		return
	}
	report := h.reconciler.LastReport()
	if report.TenantID == "" {
		report.TenantID = tenantID
	}
	if report.RegionID == "" {
		report.RegionID = regionID
	}
	payload, err := ExportDiffCSV(report)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "差异导出失败")
		return
	}
	if err := h.writeAudit(r.Context(), tenantID, regionID, actor, "autonomy.diff.export", "autonomy:"+regionID, "ALLOW"); err != nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "审计写入失败")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="autonomy-diff.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(payload))
}

func (h *Handler) handleConfirm(w http.ResponseWriter, r *http.Request, tenantID, regionID, ruleID string) {
	actor, roles := requestActor(r)
	ruleID = strings.TrimSpace(ruleID)
	if ruleID == "" || len(ruleID) > 128 || strings.Contains(ruleID, "/") {
		writeError(w, http.StatusUnprocessableEntity, "VAL_422", "ruleId 非法")
		return
	}
	if actor == "" || len(actor) > 128 {
		writeError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "缺少有效的 X-User-Id")
		return
	}
	if !hasRole(roles, "ADMIN") {
		h.auditOrFail(w, r, tenantID, regionID, actor, "autonomy.conflict.confirm", "rule:"+ruleID, "DENY")
		return
	}
	item, err := h.reconciler.ConfirmConflict(ruleID, actor)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.writeAuditBestEffort(r.Context(), tenantID, regionID, actor, "autonomy.conflict.confirm", "rule:"+ruleID, "NOT_FOUND")
			writeError(w, http.StatusNotFound, "RES_404", "冲突项不存在")
			return
		}
		if strings.Contains(err.Error(), "persist state") {
			h.writeAuditBestEffort(r.Context(), tenantID, regionID, actor, "autonomy.conflict.confirm", "rule:"+ruleID, "ERROR")
			writeError(w, http.StatusServiceUnavailable, "DEP_503", "自治状态持久化失败")
			return
		}
		writeError(w, http.StatusUnprocessableEntity, "VAL_422", "冲突确认参数非法")
		return
	}
	if err := h.writeAudit(r.Context(), tenantID, regionID, actor, "autonomy.conflict.confirm", "rule:"+ruleID, "CONFIRMED"); err != nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "审计写入失败")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// scope 校验租户/区域上下文必须与当前数据面配置一致，越域请求返回 403 并写审计。
func (h *Handler) scope(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	expectedTenant, expectedRegion := h.reconciler.Scope()
	if tenantID == "" || regionID == "" {
		writeError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "缺少租户或区域上下文")
		return "", "", false
	}
	if tenantID != expectedTenant || regionID != expectedRegion {
		actor, _ := requestActor(r)
		h.writeAuditDenied(r.Context(), tenantID, regionID, actor)
		writeError(w, http.StatusForbidden, "AUTHZ_403", "租户或区域上下文与当前区域数据面不匹配")
		return "", "", false
	}
	return tenantID, regionID, true
}

func (h *Handler) auditOrFail(w http.ResponseWriter, r *http.Request, tenantID, regionID, actor, action, resource, result string) {
	if actor == "" {
		actor = "anonymous"
	}
	if err := h.writeAudit(r.Context(), tenantID, regionID, actor, action, resource, result); err != nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "审计写入失败")
		return
	}
	writeError(w, http.StatusForbidden, "AUTHZ_403", "缺少自治操作权限")
}

func (h *Handler) writeAuditDenied(ctx context.Context, tenantID, regionID, actor string) {
	if actor == "" {
		actor = "anonymous"
	}
	h.writeAuditBestEffort(ctx, tenantID, regionID, actor, "autonomy.access", "autonomy:"+regionID, "DENY")
}

func (h *Handler) writeAuditBestEffort(ctx context.Context, tenantID, regionID, actor, action, resource, result string) {
	_ = h.writeAudit(ctx, tenantID, regionID, actor, action, resource, result)
}

func (h *Handler) writeAudit(ctx context.Context, tenantID, regionID, actor, action, resource, result string) error {
	if h.audit == nil {
		return nil
	}
	return h.audit.Append(ctx, AuditEntry{
		TenantID:   tenantID,
		RegionID:   regionID,
		Actor:      actor,
		Action:     action,
		Resource:   resource,
		Result:     result,
		OccurredAt: h.clock().UTC(),
	})
}

func requestActor(r *http.Request) (string, string) {
	return strings.TrimSpace(r.Header.Get(headerUserID)), r.Header.Get(headerRoles)
}

func hasRole(raw string, allowed ...string) bool {
	for _, role := range strings.Split(raw, ",") {
		normalized := strings.ToUpper(strings.TrimSpace(role))
		normalized = strings.TrimPrefix(normalized, "ROLE_")
		for _, want := range allowed {
			if normalized == want {
				return true
			}
		}
	}
	return false
}

type errorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Details   []any  `json:"details"`
	TraceID   string `json:"traceId"`
	Retryable bool   `json:"retryable"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{
		Code: code, Message: message, Details: []any{},
		Retryable: status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
