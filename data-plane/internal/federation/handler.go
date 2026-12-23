package federation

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

	codeContextRequired = "TENANT_CONTEXT_REQUIRED"
	codeContextInvalid  = "TENANT_CONTEXT_INVALID"
	codeForbidden       = "AUTHZ_403"
	codeInvalidArgument = "VAL_422"
	codeInternal        = "DEP_503"
	codeTimeout         = "TIMEOUT_504"

	requestTimeout = 5 * time.Second
	maxBodyBytes   = 1 << 20
)

type queryRequest struct {
	TenantID  string  `json:"tenantId"`
	RegionID  string  `json:"regionId"`
	Verdict   string  `json:"verdict"`
	RiskLevel string  `json:"riskLevel"`
	RuleID    string  `json:"ruleId"`
	StartTime *string `json:"startTime"`
	EndTime   *string `json:"endTime"`
}

// NewQueryHandler 返回联邦聚合查询端点。仅接受限定在请求头租户/区域内的查询，
// 响应只包含聚合指标，任何明细字段都不会离开区域。
func NewQueryHandler(querier Querier) http.Handler {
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

		request, err := decodeRequest(r)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
			return
		}
		if err := validateQueryScope(scope, request); err != nil {
			if errors.Is(err, ErrForbidden) {
				writeError(w, http.StatusForbidden, codeForbidden, "查询范围与租户/区域上下文不一致")
				return
			}
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
			return
		}
		filter, err := parseFilter(request)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
			return
		}
		if querier == nil {
			writeError(w, http.StatusServiceUnavailable, codeInternal, "区域联邦查询不可用")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		aggregate, err := querier.Aggregate(ctx, scope, filter)
		if err != nil {
			switch {
			case errors.Is(err, ErrInvalidFilter):
				writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
			case errors.Is(err, ErrForbidden):
				writeError(w, http.StatusForbidden, codeForbidden, "查询范围越域")
			case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
				writeError(w, http.StatusGatewayTimeout, codeTimeout, "区域联邦查询超时")
			default:
				// 错误信息不含 SQL 或连接串，避免向调用方泄露内部地址。
				writeError(w, http.StatusServiceUnavailable, codeInternal, "区域联邦查询失败")
			}
			return
		}
		writeJSON(w, http.StatusOK, aggregate)
	})
}

func decodeRequest(r *http.Request) (queryRequest, error) {
	if r.Body == nil {
		return queryRequest{}, errors.New("请求正文不能为空")
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	var request queryRequest
	if err := decoder.Decode(&request); err != nil {
		if errors.Is(err, io.EOF) {
			return queryRequest{}, errors.New("请求正文不能为空")
		}
		return queryRequest{}, errors.New("请求正文必须为合法 JSON 且只包含联邦查询字段")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return queryRequest{}, errors.New("请求正文只能包含单个 JSON 对象")
	}
	return request, nil
}

func validateQueryScope(scope Scope, request queryRequest) error {
	tenantID := strings.TrimSpace(request.TenantID)
	regionID := strings.TrimSpace(request.RegionID)
	if tenantID == "" {
		return errors.New("tenantId 不能为空")
	}
	if regionID == "" {
		return errors.New("regionId 不能为空")
	}
	if !validUUID(tenantID) || !validUUID(regionID) {
		return errors.New("tenantId 与 regionId 必须为 UUID")
	}
	if tenantID != scope.TenantID || regionID != scope.RegionID {
		return ErrForbidden
	}
	return nil
}

func parseFilter(request queryRequest) (Filter, error) {
	filter := Filter{
		Verdict:   strings.ToUpper(strings.TrimSpace(request.Verdict)),
		RiskLevel: strings.ToUpper(strings.TrimSpace(request.RiskLevel)),
		RuleID:    strings.TrimSpace(request.RuleID),
	}
	if filter.Verdict != "" && !validVerdicts[filter.Verdict] {
		return Filter{}, errors.New("verdict 取值非法")
	}
	if filter.RiskLevel != "" && !validRiskLevels[filter.RiskLevel] {
		return Filter{}, errors.New("riskLevel 取值非法")
	}
	if len(filter.RuleID) > maxRuleIDLength {
		return Filter{}, errors.New("ruleId 长度不能超过 128")
	}
	startTime, err := parseTime(request.StartTime, "startTime")
	if err != nil {
		return Filter{}, err
	}
	endTime, err := parseTime(request.EndTime, "endTime")
	if err != nil {
		return Filter{}, err
	}
	if startTime != nil && endTime != nil && startTime.After(*endTime) {
		return Filter{}, errors.New("startTime 必须早于或等于 endTime")
	}
	filter.StartTime = startTime
	filter.EndTime = endTime
	return filter, nil
}

func parseTime(raw *string, name string) (*time.Time, error) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}
	value, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return nil, errors.New(name + " 必须为 RFC3339 时间")
	}
	return &value, nil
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
	return Scope{TenantID: tenantID, RegionID: regionID}, nil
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
