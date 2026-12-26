package alerting

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	headerTenant       = "X-Tenant-Id"
	headerRegion       = "X-Region-Id"
	headerUserID       = "X-User-Id"
	headerRoles        = "X-Roles"
	headerDeviceGroups = "X-Device-Groups"
	codeAlertForbidden = "AUTHZ_403"
)

var alertDeviceGroupPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func parseAlertDeviceGroupsHeader(raw string) ([]string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	groups := make([]string, 0)
	for _, item := range strings.Split(trimmed, ",") {
		group := strings.TrimSpace(item)
		if group == "" {
			continue
		}
		if group == "*" {
			return nil, true
		}
		if !alertDeviceGroupPattern.MatchString(group) {
			return nil, false
		}
		groups = append(groups, group)
	}
	if len(groups) == 0 {
		return nil, true
	}
	return groups, true
}

func explicitAlertDeviceGroup(w http.ResponseWriter, r *http.Request, scope Scope) (string, bool) {
	group := strings.TrimSpace(r.URL.Query().Get("deviceGroup"))
	if group == "" {
		return "", true
	}
	if group == "*" || !alertDeviceGroupPattern.MatchString(group) {
		writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "deviceGroup 仅允许字母、数字、下划线、连字符（1-64 字符）")
		return "", false
	}
	if !scope.AllowsDeviceGroup(group) {
		writeAlertError(w, http.StatusForbidden, codeAlertForbidden, "无权访问该设备组数据域")
		return "", false
	}
	return group, true
}

// NewListHandler 返回告警列表 HTTP 端点。
func NewListHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, ok := alertScope(w, r)
		if !ok {
			return
		}
		page, pageSize, ok := alertPaging(w, r)
		if !ok {
			return
		}
		filter := AlertFilter{
			State:  State(strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("state")))),
			Level:  Level(strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("level")))),
			Source: Source(strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("source")))),
		}
		if filter.State != "" && !filter.State.Valid() {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "state 取值非法")
			return
		}
		if filter.Level != "" && !filter.Level.Valid() {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "level 取值非法")
			return
		}
		if filter.Source != "" && !filter.Source.Valid() {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "source 取值非法")
			return
		}
		deviceGroup, ok := explicitAlertDeviceGroup(w, r, scope)
		if !ok {
			return
		}
		filter.DeviceGroup = deviceGroup
		result, err := service.List(r.Context(), scope, filter, Paging{Page: page, PageSize: pageSize})
		if err != nil {
			if errors.Is(err, ErrAlertForbidden) {
				writeAlertError(w, http.StatusForbidden, codeAlertForbidden, "无权访问该设备组数据域")
				return
			}
			writeAlertError(w, http.StatusInternalServerError, "INTERNAL_500", "告警查询失败")
			return
		}
		writeAlertJSON(w, http.StatusOK, result)
	})
}

// NewDetailHandler 返回告警详情 HTTP 端点。
func NewDetailHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, ok := alertScope(w, r)
		if !ok {
			return
		}
		alertID := strings.TrimSpace(r.PathValue("alertId"))
		if alertID == "" || len(alertID) > 128 || strings.Contains(alertID, "/") {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "alertId 长度必须在 1 到 128 之间")
			return
		}
		alert, err := service.Get(r.Context(), scope, alertID)
		if err != nil {
			if errors.Is(err, ErrAlertNotFound) {
				writeAlertError(w, http.StatusNotFound, "RES_404", "告警不存在")
				return
			}
			if errors.Is(err, ErrAlertForbidden) {
				writeAlertError(w, http.StatusForbidden, codeAlertForbidden, "无权访问该设备组数据域")
				return
			}
			writeAlertError(w, http.StatusInternalServerError, "INTERNAL_500", "告警查询失败")
			return
		}
		writeAlertJSON(w, http.StatusOK, alert)
	})
}

// NewTransitionHandler 返回告警状态流转内部端点：
// POST /api/v1/alerts/{alertId}:ack|escalate|resolve|close。
func NewTransitionHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeAlertError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/api/v1/alerts/")
		index := strings.LastIndex(path, ":")
		if index <= 0 || index == len(path)-1 || strings.Contains(path[:index], "/") {
			writeAlertError(w, http.StatusNotFound, "RES_404", "告警操作端点不存在")
			return
		}
		alertID := path[:index]
		action, ok := ParseAction(path[index+1:])
		if !ok {
			writeAlertError(w, http.StatusNotFound, "RES_404", "告警操作端点不存在")
			return
		}
		if len(alertID) > 128 {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "alertId 长度必须在 1 到 128 之间")
			return
		}
		scope, ok := alertScope(w, r)
		if !ok {
			return
		}
		actor := strings.TrimSpace(r.Header.Get(headerUserID))
		if actor == "" || len(actor) > 128 {
			writeAlertError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "缺少有效的 X-User-Id")
			return
		}
		if !hasAlertWriteRole(r.Header.Get(headerRoles)) {
			writeAlertError(w, http.StatusForbidden, "AUTHZ_403", "缺少告警处理权限")
			return
		}
		var payload alertTransitionPayload
		decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&payload); err != nil {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "请求正文格式非法")
			return
		}
		if payload.Note == nil || strings.TrimSpace(*payload.Note) == "" {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "note 不能为空")
			return
		}
		note := strings.TrimSpace(*payload.Note)
		if len([]rune(note)) > 500 {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "note 不能超过 500 字符")
			return
		}
		alert, err := service.Transition(r.Context(), scope, alertID, action, actor, note)
		if err != nil {
			switch {
			case errors.Is(err, ErrAlertNotFound):
				writeAlertError(w, http.StatusNotFound, "RES_404", "告警不存在")
			case errors.Is(err, ErrAlertForbidden):
				writeAlertError(w, http.StatusForbidden, codeAlertForbidden, "无权访问该设备组数据域")
			case errors.Is(err, ErrInvalidTransition):
				writeAlertError(w, http.StatusConflict, "CONFLICT_409", err.Error())
			case errors.Is(err, ErrInvalidAlert), errors.Is(err, ErrScopeRequired):
				writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", err.Error())
			default:
				writeAlertError(w, http.StatusInternalServerError, "INTERNAL_500", "告警处理失败")
			}
			return
		}
		writeAlertJSON(w, http.StatusOK, alert)
	})
}

type alertTransitionPayload struct {
	Note *string `json:"note"`
}

func alertScope(w http.ResponseWriter, r *http.Request) (Scope, bool) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" {
		writeAlertError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "缺少租户或区域上下文")
		return Scope{}, false
	}
	if !validAlertUUID(tenantID) || !validAlertUUID(regionID) {
		writeAlertError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_INVALID", "租户或区域上下文格式非法")
		return Scope{}, false
	}
	deviceGroups, ok := parseAlertDeviceGroupsHeader(r.Header.Get(headerDeviceGroups))
	if !ok {
		writeAlertError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_INVALID", "设备组上下文格式非法")
		return Scope{}, false
	}
	return Scope{TenantID: tenantID, RegionID: regionID, DeviceGroups: deviceGroups}, true
}

func validAlertUUID(value string) bool {
	var id pgtype.UUID
	return id.Scan(value) == nil
}

func alertPaging(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	page, err := intQuery(r, "page", 1)
	if err != nil || page < 1 {
		writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "page 必须为大于等于 1 的整数")
		return 0, 0, false
	}
	pageSize, err := intQuery(r, "pageSize", 20)
	if err != nil || pageSize < 1 || pageSize > 200 {
		writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "pageSize 必须在 1 到 200 之间")
		return 0, 0, false
	}
	return page, pageSize, true
}

func intQuery(r *http.Request, name string, fallback int) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return fallback, nil
	}
	return strconv.Atoi(raw)
}

func hasAlertWriteRole(raw string) bool {
	for _, role := range strings.Split(raw, ",") {
		normalized := strings.ToUpper(strings.TrimSpace(role))
		normalized = strings.TrimPrefix(normalized, "ROLE_")
		if normalized == "ADMIN" || normalized == "OPERATOR" {
			return true
		}
	}
	return false
}

type alertErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Details   []any  `json:"details"`
	TraceID   string `json:"traceId"`
	Retryable bool   `json:"retryable"`
}

func writeAlertError(w http.ResponseWriter, status int, code, message string) {
	writeAlertJSON(w, status, alertErrorBody{
		Code: code, Message: message, Details: []any{}, TraceID: "",
		Retryable: status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
	})
}

func writeAlertJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
