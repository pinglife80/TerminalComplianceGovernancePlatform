package ippool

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

func parseScope(w http.ResponseWriter, r *http.Request) (Scope, bool) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" {
		writeError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED",
			"缺少租户或区域上下文", "request", "X-Tenant-Id/X-Region-Id 必填")
		return Scope{}, false
	}
	var tenantUUID, regionUUID pgtype.UUID
	if tenantUUID.Scan(tenantID) != nil || regionUUID.Scan(regionID) != nil {
		writeError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_INVALID",
			"租户或区域上下文格式非法", "request", "UUID 格式非法")
		return Scope{}, false
	}
	return Scope{TenantID: tenantID, RegionID: regionID}, true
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
		writeError(w, http.StatusForbidden, "AUTHZ_403", "缺少 IP 池写入权限", "permission", "device:write")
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

type createPoolPayload struct {
	Name        string `json:"name"`
	CIDR        string `json:"cidr"`
	VLAN        string `json:"vlan"`
	Description string `json:"description"`
}

// NewPoolsHandler 返回 IP 池列表与创建端点：GET/POST /api/v1/ip-pools（FR-IDN-04）。
func NewPoolsHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, ok := parseScope(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		switch r.Method {
		case http.MethodGet:
			pools, err := service.ListPools(ctx, scope)
			if err != nil {
				writePoolServiceError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": pools})
		case http.MethodPost:
			actor, ok := requireWriteActor(w, r)
			if !ok {
				return
			}
			var payload createPoolPayload
			decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&payload); err != nil {
				writeError(w, http.StatusUnprocessableEntity, "VAL_422",
					"请求正文必须为合法 JSON", "request", "格式非法")
				return
			}
			pool, err := service.CreatePool(ctx, scope, CreateInput{
				Name:        payload.Name,
				CIDR:        payload.CIDR,
				VLAN:        payload.VLAN,
				Description: payload.Description,
				Actor:       actor,
			})
			if err != nil {
				writePoolServiceError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, pool)
		default:
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET/POST", "", "")
		}
	})
}

func writePoolServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		writeError(w, http.StatusUnprocessableEntity, "VAL_422", err.Error(), "request", "参数校验失败")
	case errors.Is(err, ErrConflict):
		writeError(w, http.StatusConflict, "CONFLICT_409", "IP 池 CIDR 或名称已存在", "request", "冲突")
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "TIMEOUT_504", "IP 池操作超时", "", "")
	default:
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "IP 池处理失败", "", "")
	}
}
