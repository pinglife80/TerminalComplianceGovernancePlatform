package identityconflict

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	headerTenant = "X-Tenant-Id"
	headerRegion = "X-Region-Id"
	headerUserID = "X-User-Id"
	headerRoles  = "X-Roles"

	requestTimeout = 5 * time.Second
)

type errorBody struct {
	Code      string        `json:"code"`
	Message   string        `json:"message"`
	Details   []errorDetail `json:"details"`
	TraceID   string        `json:"traceId"`
	Retryable bool          `json:"retryable"`
}

type errorDetail struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message, field, reason string) {
	details := []errorDetail{}
	if field != "" || reason != "" {
		details = append(details, errorDetail{Field: field, Reason: reason})
	}
	writeJSON(w, status, errorBody{
		Code: code, Message: message, Details: details,
		Retryable: status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
	})
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		writeError(w, http.StatusUnprocessableEntity, "VAL_422", err.Error(), "request", "参数校验失败")
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "RES_404", "身份冲突记录不存在", "request", "未找到")
	case errors.Is(err, ErrConflict):
		writeError(w, http.StatusConflict, "CONFLICT_409", "身份冲突已处理", "request", "冲突")
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "TIMEOUT_504", "身份冲突操作超时", "", "")
	default:
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "身份冲突处理失败", "", "")
	}
}

func parseScope(w http.ResponseWriter, r *http.Request) (Scope, bool) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" {
		writeError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED",
			"缺少租户或区域上下文", "request", "X-Tenant-Id/X-Region-Id 必填")
		return Scope{}, false
	}
	if !validUUID(tenantID) || !validUUID(regionID) {
		writeError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_INVALID",
			"租户或区域上下文格式非法", "request", "UUID 格式非法")
		return Scope{}, false
	}
	return Scope{TenantID: tenantID, RegionID: regionID}, true
}

func validUUID(value string) bool {
	var id pgtype.UUID
	return id.Scan(value) == nil
}

func requireWriteActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	allowed := false
	for _, role := range strings.Split(r.Header.Get(headerRoles), ",") {
		normalized := strings.ToUpper(strings.TrimSpace(role))
		normalized = strings.TrimPrefix(normalized, "ROLE_")
		if normalized == "ADMIN" || normalized == "OPERATOR" {
			allowed = true
			break
		}
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "AUTHZ_403", "缺少身份冲突处理权限", "permission", "device:write")
		return "", false
	}
	actor := strings.TrimSpace(r.Header.Get(headerUserID))
	if actor == "" || len([]rune(actor)) > 128 {
		writeError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED",
			"缺少有效的 X-User-Id", "request", "X-User-Id 必填")
		return "", false
	}
	return actor, true
}

type resolvePayload struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
}

// NewConflictsHandler 返回身份冲突查询与处理端点（FR-IDN-02）：
// GET /api/v1/identity-conflicts?status=OPEN 与
// POST /api/v1/identity-conflicts/{conflictId}/resolve。
func NewConflictsHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, ok := parseScope(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		conflictID := strings.TrimSpace(r.PathValue("conflictId"))
		if r.Method == http.MethodGet && conflictID == "" {
			status := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status")))
			items, err := service.List(ctx, scope, status)
			if err != nil {
				writeServiceError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
			return
		}
		if r.Method == http.MethodPost && conflictID != "" {
			actor, ok := requireWriteActor(w, r)
			if !ok {
				return
			}
			if !validUUID(conflictID) {
				writeError(w, http.StatusUnprocessableEntity, "VAL_422",
					"conflictId 必须为 UUID", "conflictId", "格式非法")
				return
			}
			var payload resolvePayload
			decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&payload); err != nil {
				writeError(w, http.StatusUnprocessableEntity, "VAL_422",
					"请求正文必须为合法 JSON", "request", "格式非法")
				return
			}
			resolved, err := service.Resolve(ctx, scope, conflictID, ResolveInput{
				Decision: payload.Decision,
				Note:     payload.Note,
				Actor:    actor,
			})
			if err != nil {
				writeServiceError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, resolved)
			return
		}
		writeError(w, http.StatusMethodNotAllowed, "VAL_405", "不支持的请求方法或路径", "", "")
	})
}
