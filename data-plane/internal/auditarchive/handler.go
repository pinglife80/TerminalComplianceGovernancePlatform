package auditarchive

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	headerTenant = "X-Tenant-Id"
	headerRegion = "X-Region-Id"
	headerRoles  = "X-Roles"
	headerUserID = "X-User-Id"
)

// Handler 暴露区域内部审计归档/锚点端点，供控制面 BFF 与运维验证调用。
type Handler struct {
	service  *Service
	repo     Repository
	scope    Scope
	runLimit time.Duration
}

func NewHandler(service *Service) *Handler {
	return &Handler{
		service:  service,
		repo:     service.repo,
		scope:    service.scope,
		runLimit: 30 * time.Second,
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "审计归档未启用")
		return
	}
	if _, ok := h.authorizeScope(w, r); !ok {
		return
	}
	switch r.URL.Path {
	case "/api/v1/audit-archives":
		if !hasRole(r.Header.Get(headerRoles), "ADMIN", "OPERATOR", "AUDITOR", "VIEWER") {
			writeError(w, http.StatusForbidden, "AUTHZ_403", "缺少审计归档读取权限")
			return
		}
		h.listArchives(w, r)
	case "/api/v1/audit-anchors":
		if !hasRole(r.Header.Get(headerRoles), "ADMIN", "OPERATOR", "AUDITOR", "VIEWER") {
			writeError(w, http.StatusForbidden, "AUTHZ_403", "缺少审计锚点读取权限")
			return
		}
		h.listAnchors(w, r)
	case "/api/v1/audit-archives:run":
		if !hasRole(r.Header.Get(headerRoles), "ADMIN") {
			writeError(w, http.StatusForbidden, "AUTHZ_403", "仅 ADMIN 可执行审计归档与根哈希锚定")
			return
		}
		h.run(w, r)
	case "/api/v1/audit-archives:verify":
		if !hasRole(r.Header.Get(headerRoles), "ADMIN", "OPERATOR", "AUDITOR", "VIEWER") {
			writeError(w, http.StatusForbidden, "AUTHZ_403", "缺少审计归档校验权限")
			return
		}
		h.verify(w, r)
	case "/api/v1/audit-archives:delete":
		if !hasRole(r.Header.Get(headerRoles), "ADMIN") {
			writeError(w, http.StatusForbidden, "AUTHZ_403", "仅 ADMIN 可执行需审批的审计到期删除")
			return
		}
		h.deleteExpired(w, r)
	case "/api/v1/audit-deletion-proofs":
		if !hasRole(r.Header.Get(headerRoles), "ADMIN", "OPERATOR", "AUDITOR", "VIEWER") {
			writeError(w, http.StatusForbidden, "AUTHZ_403", "缺少审计删除证明读取权限")
			return
		}
		h.listDeletionProofs(w, r)
	default:
		writeError(w, http.StatusNotFound, "RES_404", "审计归档端点不存在")
	}
}

func (h *Handler) authorizeScope(w http.ResponseWriter, r *http.Request) (Scope, bool) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" {
		writeError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "缺少租户或区域上下文")
		return Scope{}, false
	}
	if tenantID != h.scope.TenantID || regionID != h.scope.RegionID {
		writeError(w, http.StatusForbidden, "AUTHZ_403", "租户或区域上下文与当前区域数据面不匹配")
		return Scope{}, false
	}
	return h.scope, true
}

func (h *Handler) run(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.runLimit)
	defer cancel()
	result, err := h.service.RunOnce(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "审计归档或根哈希锚定执行失败")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) listArchives(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	archives, err := h.repo.ListArchives(ctx, h.scope)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "读取归档索引失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": archives})
}

func (h *Handler) listAnchors(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	anchors, err := h.repo.ListAnchors(ctx, h.scope)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "读取锚点索引失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": anchors})
}

func (h *Handler) verify(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	report, err := h.service.Verify(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "审计归档校验失败")
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) deleteExpired(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "REQ_405", "审计到期删除仅支持 POST")
		return
	}
	var request DeleteRequest
	decoder := json.NewDecoder(io.LimitReader(r.Body, 64*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_422", "请求体非法")
		return
	}
	if strings.TrimSpace(request.Actor) == "" {
		request.Actor = strings.TrimSpace(r.Header.Get(headerUserID))
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.runLimit)
	defer cancel()
	result, err := h.service.DeleteExpired(ctx, request)
	if errors.Is(err, ErrDeletionApprovalRequired) {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_422", "到期删除必须提供 approvalId、purpose 与操作人")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "审计到期删除执行失败")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) listDeletionProofs(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	proofs, err := h.service.ListDeletionProofs(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "读取审计删除证明失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": proofs})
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
		Code:      code,
		Message:   message,
		Details:   []any{},
		TraceID:   "audit-archive",
		Retryable: status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func hasRole(raw string, allowed ...string) bool {
	for _, part := range strings.Split(raw, ",") {
		normalized := strings.ToUpper(strings.TrimSpace(part))
		normalized = strings.TrimPrefix(normalized, "ROLE_")
		for _, want := range allowed {
			if normalized == want {
				return true
			}
		}
	}
	return false
}
