package admission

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

	codeContextRequired = "TENANT_CONTEXT_REQUIRED"
	codeContextInvalid  = "TENANT_CONTEXT_INVALID"
	codeInvalidArgument = "VAL_422"
	codeNotFound        = "RES_404"
	codeForbidden       = "AUTHZ_403"
	codeInternal        = "DEP_503"
	codeTimeout         = "TIMEOUT_504"

	maxEventBodyBytes = 64 << 10
	requestTimeout    = 10 * time.Second
)

// NewHandler 返回准入联动数据面内部 API 处理器。
func NewHandler(service *Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/admission/status", func(w http.ResponseWriter, r *http.Request) {
		if !authorizeRequest(w, r, service, false) {
			return
		}
		writeJSON(w, http.StatusOK, service.Status())
	})
	mux.HandleFunc("POST /api/v1/admission/events", func(w http.ResponseWriter, r *http.Request) {
		scope, ok := authorizeWriter(w, r, service)
		if !ok {
			return
		}
		request, ok := decodeEventRequest(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		result, err := service.IngestEvent(ctx, scope, request)
		if err != nil {
			writeServiceError(w, err, scope, r)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	mux.HandleFunc("GET /api/v1/admission/sessions/{deviceIdHash}", func(w http.ResponseWriter, r *http.Request) {
		scope, ok := authorizeReader(w, r, service)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		view, err := service.GetSession(ctx, scope, r.PathValue("deviceIdHash"))
		if err != nil {
			writeServiceError(w, err, scope, r)
			return
		}
		writeJSON(w, http.StatusOK, view)
	})
	mux.HandleFunc("POST /api/v1/admission/sessions/{deviceIdHash}/restore", func(w http.ResponseWriter, r *http.Request) {
		scope, ok := authorizeWriter(w, r, service)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		result, err := service.Restore(ctx, scope, r.PathValue("deviceIdHash"))
		if err != nil {
			writeServiceError(w, err, scope, r)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	return mux
}

func authorizeReader(w http.ResponseWriter, r *http.Request, service *Service) (Scope, bool) {
	return authorize(w, r, service, []string{"ADMIN", "OPERATOR", "AUDITOR", "VIEWER"})
}

func authorizeWriter(w http.ResponseWriter, r *http.Request, service *Service) (Scope, bool) {
	return authorize(w, r, service, []string{"ADMIN", "OPERATOR"})
}

func authorizeRequest(w http.ResponseWriter, r *http.Request, service *Service, _ bool) bool {
	_, ok := authorize(w, r, service, []string{"ADMIN", "OPERATOR", "AUDITOR", "VIEWER"})
	return ok
}

func authorize(
	w http.ResponseWriter, r *http.Request, service *Service, allowedRoles []string,
) (Scope, bool) {
	scope, err := scopeFromRequest(r)
	if err != nil {
		code := codeContextRequired
		if errors.Is(err, ErrInvalid) {
			code = codeContextInvalid
		}
		writeError(w, http.StatusUnprocessableEntity, code, err.Error())
		return Scope{}, false
	}
	if roles := r.Header.Get(headerRoles); !hasAnyRole(roles, allowedRoles...) {
		auditAccessDenied(r, service, scope, "missing required admission role")
		writeError(w, http.StatusForbidden, codeForbidden, "缺少准入联动所需角色")
		return Scope{}, false
	}
	if service != nil && (scope.TenantID != service.scope.TenantID || scope.RegionID != service.scope.RegionID) {
		auditAccessDenied(r, service, scope, "scope does not match region data-plane")
		writeError(w, http.StatusForbidden, codeForbidden, "租户或区域作用域与数据面不一致")
		return Scope{}, false
	}
	return scope, true
}

func auditAccessDenied(r *http.Request, service *Service, scope Scope, reason string) {
	if service == nil {
		return
	}
	actor := strings.TrimSpace(r.Header.Get(headerUserID))
	if actor == "" {
		actor = "unknown"
	}
	if service.audit != nil {
		raw, _ := json.Marshal(map[string]any{
			"method": r.Method, "path": r.URL.Path, "result": "DENIED", "reason": reason,
		})
		_ = service.audit.Append(context.Background(), regionAuditEntry(
			service.scope, actor, "admission.access", "admission:endpoint", raw, "DENIED"))
	}
}

func scopeFromRequest(r *http.Request) (Scope, error) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" {
		return Scope{}, errors.New("缺少租户或区域上下文")
	}
	if !isUUID(tenantID) || !isUUID(regionID) {
		return Scope{}, ErrInvalid
	}
	return Scope{TenantID: tenantID, RegionID: regionID}, nil
}

func decodeEventRequest(w http.ResponseWriter, r *http.Request) (EventRequest, bool) {
	if r.Body == nil {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文不能为空")
		return EventRequest{}, false
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxEventBodyBytes))
	decoder.DisallowUnknownFields()
	var request EventRequest
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文必须为合法准入事件 JSON")
		return EventRequest{}, false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文只能包含单个 JSON 对象")
		return EventRequest{}, false
	}
	return request, true
}

func writeServiceError(w http.ResponseWriter, err error, scope Scope, r *http.Request) {
	if errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusGatewayTimeout, codeTimeout, "准入联动执行超时")
		return
	}
	switch {
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, codeForbidden, "租户或区域作用域越域")
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "准入会话不存在")
	case errors.Is(err, ErrInvalid):
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "准入联动请求参数非法")
	default:
		writeError(w, http.StatusServiceUnavailable, codeInternal, "准入联动执行失败")
	}
	_ = scope
	_ = r
}

func hasAnyRole(raw string, allowed ...string) bool {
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

func isUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index, char := range value {
		switch index {
		case 8, 13, 18, 23:
			if char != '-' {
				return false
			}
		default:
			if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
				return false
			}
		}
	}
	return true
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
		Code: code, Message: message, Details: []any{}, TraceID: "admission",
		Retryable: status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
