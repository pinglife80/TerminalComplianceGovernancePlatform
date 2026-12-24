package reporting

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

const (
	headerTenant = "X-Tenant-Id"
	headerRegion = "X-Region-Id"
	headerRoles  = "X-Roles"

	codeContextRequired = "TENANT_CONTEXT_REQUIRED"
	codeContextInvalid  = "TENANT_CONTEXT_INVALID"
	codeInvalidArgument = "VAL_422"
	codeInternal        = "DEP_503"
	codeTimeout         = "TIMEOUT_504"
	requestTimeout      = 10 * time.Second
	maxReportRangeDays  = 366
	defaultTimezone     = "Asia/Shanghai"
)

// Handler 暴露区域合规报表聚合端点 GET /api/v1/reports/compliance。
type Handler struct {
	store Store
	now   func() time.Time
}

func NewHandler(store Store) *Handler {
	return &Handler{store: store, now: time.Now}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.store == nil {
		writeError(w, http.StatusServiceUnavailable, codeInternal, "报表服务未启用")
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET")
		return
	}
	scope, err := scopeFromRequest(r)
	if err != nil {
		code := codeContextRequired
		if errors.Is(err, errContextInvalid) {
			code = codeContextInvalid
		}
		writeError(w, http.StatusUnprocessableEntity, code, err.Error())
		return
	}
	roles := r.Header.Get(headerRoles)
	if roles != "" && !hasAnyRole(roles, "ADMIN", "OPERATOR", "AUDITOR", "VIEWER") {
		writeError(w, http.StatusForbidden, "AUTHZ_403", "缺少报表读取权限")
		return
	}
	now := h.now().UTC()
	to, err := timeParam(r, "to")
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "to 必须为 RFC3339 时间")
		return
	}
	from, err := timeParam(r, "from")
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "from 必须为 RFC3339 时间")
		return
	}
	if to == nil {
		value := now
		to = &value
	}
	if from == nil {
		value := to.Add(-24 * time.Hour)
		from = &value
	}
	if from.After(*to) {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "from 必须早于或等于 to")
		return
	}
	if to.Sub(*from) > maxReportRangeDays*24*time.Hour {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "报表时间范围不能超过 366 天")
		return
	}
	timezone := strings.TrimSpace(r.URL.Query().Get("timezone"))
	if timezone == "" {
		timezone = defaultTimezone
	}
	if _, err := time.LoadLocation(timezone); err != nil {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "timezone 必须为合法 IANA 时区")
		return
	}
	ruleID := strings.TrimSpace(r.URL.Query().Get("ruleId"))
	if len(ruleID) > 128 {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "ruleId 长度不能超过 128")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	report, err := h.store.Report(ctx, scope, Query{
		From:     from.UTC(),
		To:       to.UTC(),
		RuleID:   ruleID,
		Timezone: timezone,
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			writeError(w, http.StatusGatewayTimeout, codeTimeout, "报表聚合超时")
			return
		}
		writeError(w, http.StatusServiceUnavailable, codeInternal, "报表聚合查询失败")
		return
	}
	writeJSON(w, http.StatusOK, report)
}

var errContextInvalid = errors.New("租户或区域上下文格式非法")

func scopeFromRequest(r *http.Request) (Scope, error) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" {
		return Scope{}, errors.New("缺少租户或区域上下文")
	}
	if !isUUID(tenantID) || !isUUID(regionID) {
		return Scope{}, errContextInvalid
	}
	return Scope{TenantID: tenantID, RegionID: regionID}, nil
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

func timeParam(r *http.Request, name string) (*time.Time, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return nil, nil
	}
	value, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, err
	}
	return &value, nil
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
		TraceID:   "reporting",
		Retryable: status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
