package query

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	headerTenant       = "X-Tenant-Id"
	headerRegion       = "X-Region-Id"
	headerDeviceGroups = "X-Device-Groups"

	codeContextRequired = "TENANT_CONTEXT_REQUIRED"
	codeContextInvalid  = "TENANT_CONTEXT_INVALID"
	codeInvalidArgument = "VAL_422"
	codeForbidden       = "AUTHZ_403"
	codeNotFound        = "RES_404"
	codeInternal        = "DEP_503"
	codeTimeout         = "TIMEOUT_504"

	requestTimeout = 5 * time.Second
)

var deviceGroupPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func normalizeDeviceGroupFilter(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if trimmed == "*" || !deviceGroupPattern.MatchString(trimmed) {
		return "", errors.New("deviceGroup 仅允许字母、数字、下划线、连字符（1-64 字符）")
	}
	return trimmed, nil
}

func parseDeviceGroupsHeader(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	groups := make([]string, 0)
	for _, item := range strings.Split(trimmed, ",") {
		group := strings.TrimSpace(item)
		if group == "" {
			continue
		}
		if group == "*" {
			return nil, nil
		}
		if !deviceGroupPattern.MatchString(group) {
			return nil, errContextInvalid
		}
		groups = append(groups, group)
	}
	if len(groups) == 0 {
		return nil, nil
	}
	return groups, nil
}

func deviceGroupFilter(w http.ResponseWriter, r *http.Request, scope Scope) (string, bool) {
	group, err := normalizeDeviceGroupFilter(r.URL.Query().Get("deviceGroup"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
		return "", false
	}
	if group != "" && !scope.AllowsDeviceGroup(group) {
		writeError(w, http.StatusForbidden, codeForbidden, "无权访问该设备组数据域")
		return "", false
	}
	return group, true
}

// SensitiveReader 是授权后 L3 明文读取依赖。
type SensitiveReader interface {
	DeviceSensitive(context.Context, Scope, string) (DeviceSensitive, error)
}

// Lister 是 BFF 只读查询依赖。
type Lister interface {
	ListDevices(context.Context, Scope, Paging, DeviceFilter) (Page[Device], error)
	ListComplianceResults(context.Context, Scope, Paging, ComplianceFilter) (Page[ComplianceResult], error)
	GetComplianceResult(context.Context, Scope, string) (ComplianceResult, error)
	ListActions(context.Context, Scope, Paging, ActionFilter) (Page[Action], error)
}

// NewDevicesHandler 返回设备列表只读端点。
func NewDevicesHandler(lister Lister) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, paging, ok := prepare(w, r)
		if !ok {
			return
		}
		status := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status")))
		if status != "" && !validDeviceStatuses[status] {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "status 取值非法")
			return
		}
		deviceGroup, ok := deviceGroupFilter(w, r, scope)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		page, err := lister.ListDevices(ctx, scope, paging, DeviceFilter{
			Status:      status,
			Keyword:     r.URL.Query().Get("keyword"),
			DeviceGroup: deviceGroup,
		})
		writePage(w, page, err)
	})
}

// NewComplianceResultsHandler 返回检测结果列表只读端点。
func NewComplianceResultsHandler(lister Lister) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, paging, ok := prepare(w, r)
		if !ok {
			return
		}
		verdict := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("verdict")))
		if verdict != "" && !validVerdicts[verdict] {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "verdict 取值非法")
			return
		}
		riskLevel := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("riskLevel")))
		if riskLevel != "" && !validRiskLevels[riskLevel] {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "riskLevel 取值非法")
			return
		}
		startTime, err := timeParam(r, "startTime")
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "startTime 必须为 RFC3339 时间")
			return
		}
		endTime, err := timeParam(r, "endTime")
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "endTime 必须为 RFC3339 时间")
			return
		}
		if startTime != nil && endTime != nil && startTime.After(*endTime) {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "startTime 必须早于或等于 endTime")
			return
		}
		var falsePositive *bool
		if raw := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("falsePositive"))); raw != "" {
			switch raw {
			case "true":
				value := true
				falsePositive = &value
			case "false":
				value := false
				falsePositive = &value
			default:
				writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "falsePositive 必须为 true 或 false")
				return
			}
		}
		deviceGroup, ok := deviceGroupFilter(w, r, scope)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		page, err := lister.ListComplianceResults(ctx, scope, paging, ComplianceFilter{
			Verdict:       verdict,
			RiskLevel:     riskLevel,
			DeviceIDHash:  r.URL.Query().Get("deviceIdHash"),
			RuleID:        r.URL.Query().Get("ruleId"),
			DeviceGroup:   deviceGroup,
			StartTime:     startTime,
			EndTime:       endTime,
			FalsePositive: falsePositive,
		})
		writePage(w, page, err)
	})
}

// NewComplianceResultHandler 返回单条检测结果详情。
func NewComplianceResultHandler(lister Lister) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, err := scopeFromRequest(r)
		if err != nil {
			code := codeContextRequired
			if errors.Is(err, errContextInvalid) {
				code = codeContextInvalid
			}
			writeError(w, http.StatusUnprocessableEntity, code, err.Error())
			return
		}
		resultID := strings.TrimSpace(r.PathValue("resultId"))
		if resultID == "" || len(resultID) > 128 {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "resultId 长度必须在 1 到 128 之间")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		result, err := lister.GetComplianceResult(ctx, scope, resultID)
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound, "检测结果不存在")
			return
		}
		if errors.Is(err, ErrForbidden) {
			writeError(w, http.StatusForbidden, codeForbidden, "无权访问该设备组数据域")
			return
		}
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				writeError(w, http.StatusGatewayTimeout, codeTimeout, "区域查询超时")
				return
			}
			writeError(w, http.StatusServiceUnavailable, codeInternal, "区域查询失败")
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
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

// NewActionsHandler 返回处置指令列表只读端点。
func NewActionsHandler(lister Lister) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, paging, ok := prepare(w, r)
		if !ok {
			return
		}
		state := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("state")))
		if state != "" && !validActionStates[state] {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "state 取值非法")
			return
		}
		deviceGroup, ok := deviceGroupFilter(w, r, scope)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		page, err := lister.ListActions(ctx, scope, paging, ActionFilter{
			State:       state,
			DeviceGroup: deviceGroup,
		})
		writePage(w, page, err)
	})
}

// NewDeviceSensitiveHandler 返回授权后的单字段 L3 明文查询端点。
// 该端点仅供控制面 BFF 在完成 RBAC 校验与审计后调用。
func NewDeviceSensitiveHandler(reader SensitiveReader) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, err := scopeFromRequest(r)
		if err != nil {
			code := codeContextRequired
			if errors.Is(err, errContextInvalid) {
				code = codeContextInvalid
			}
			writeError(w, http.StatusUnprocessableEntity, code, err.Error())
			return
		}
		deviceIDHash := strings.ToLower(strings.TrimSpace(r.PathValue("deviceIdHash")))
		if !isHex64(deviceIDHash) {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "deviceIdHash 必须为 64 位十六进制")
			return
		}
		field := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("field")))
		if field != "hostname" && field != "ip" && field != "mac" {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "field 必须为 hostname、ip 或 mac")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		sensitive, err := reader.DeviceSensitive(ctx, scope, deviceIDHash)
		if err != nil {
			if errors.Is(err, ErrForbidden) {
				writeError(w, http.StatusForbidden, codeForbidden, "无权访问该设备组数据域")
				return
			}
			if errors.Is(err, ErrNotFound) {
				writeError(w, http.StatusNotFound, codeNotFound, "设备不存在")
				return
			}
			if errors.Is(err, context.DeadlineExceeded) {
				writeError(w, http.StatusGatewayTimeout, codeTimeout, "区域查询超时")
				return
			}
			writeError(w, http.StatusServiceUnavailable, codeInternal, "区域查询失败")
			return
		}
		value := sensitive.Hostname
		switch field {
		case "ip":
			value = sensitive.IP
		case "mac":
			value = sensitive.MAC
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"deviceIdHash": deviceIDHash,
			"field":        field,
			"value":        value,
		})
	})
}

func isHex64(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, ch := range value {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

func prepare(w http.ResponseWriter, r *http.Request) (Scope, Paging, bool) {
	scope, err := scopeFromRequest(r)
	if err != nil {
		code := codeContextRequired
		if errors.Is(err, errContextInvalid) {
			code = codeContextInvalid
		}
		writeError(w, http.StatusUnprocessableEntity, code, err.Error())
		return Scope{}, Paging{}, false
	}
	paging, err := pagingFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
		return Scope{}, Paging{}, false
	}
	return scope, paging, true
}

func writePage[T any](w http.ResponseWriter, page Page[T], err error) {
	if err != nil {
		if errors.Is(err, ErrInvalidFilter) || errors.Is(err, ErrInvalidPaging) {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
			return
		}
		if errors.Is(err, ErrForbidden) {
			writeError(w, http.StatusForbidden, codeForbidden, "无权访问该设备组数据域")
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			writeError(w, http.StatusGatewayTimeout, codeTimeout, "区域查询超时")
			return
		}
		// 错误信息不含 SQL 或连接串，避免向调用方泄露内部地址。
		writeError(w, http.StatusServiceUnavailable, codeInternal, "区域查询失败")
		return
	}
	writeJSON(w, http.StatusOK, page)
}

var errContextInvalid = errors.New("租户或区域上下文格式非法，必须为 UUID")

func scopeFromRequest(r *http.Request) (Scope, error) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	if tenantID == "" {
		return Scope{}, errors.New("缺少 " + headerTenant + " 请求头")
	}
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if regionID == "" {
		return Scope{}, errors.New("缺少 " + headerRegion + " 请求头")
	}
	if !validUUID(tenantID) || !validUUID(regionID) {
		return Scope{}, errContextInvalid
	}
	deviceGroups, err := parseDeviceGroupsHeader(r.Header.Get(headerDeviceGroups))
	if err != nil {
		return Scope{}, err
	}
	return Scope{TenantID: tenantID, RegionID: regionID, DeviceGroups: deviceGroups}, nil
}

func pagingFromRequest(r *http.Request) (Paging, error) {
	page, err := intParam(r, "page", 1)
	if err != nil || page < 1 {
		return Paging{}, errors.New("page 必须为大于等于 1 的整数")
	}
	pageSize, err := intParam(r, "pageSize", defaultPageSize)
	if err != nil || pageSize < 1 || pageSize > maxPageSize {
		return Paging{}, errors.New("pageSize 必须在 1 到 200 之间")
	}
	return Paging{Page: page, PageSize: pageSize}, nil
}

func intParam(r *http.Request, name string, fallback int) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return fallback, nil
	}
	return strconv.Atoi(raw)
}

func validUUID(value string) bool {
	var id pgtype.UUID
	return id.Scan(value) == nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

type errorDetail struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

type errorResponse struct {
	Code      string        `json:"code"`
	Message   string        `json:"message"`
	Details   []errorDetail `json:"details"`
	TraceID   string        `json:"traceId"`
	Retryable bool          `json:"retryable"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{
		Code: code, Message: message, Details: []errorDetail{}, TraceID: "",
		Retryable: status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
	})
}

var validVerdicts = map[string]bool{"PASS": true, "FAIL": true, "UNKNOWN": true}

var validRiskLevels = map[string]bool{
	"LOW": true, "MEDIUM": true, "HIGH": true, "CRITICAL": true,
}

var validDeviceStatuses = map[string]bool{
	"ONLINE": true, "STALE": true, "OFFLINE": true, "ARCHIVED": true,
	"QUARANTINED": true, "BLOCKED": true, "UNKNOWN": true,
}
