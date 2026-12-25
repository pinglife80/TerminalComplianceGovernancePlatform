package falsepositive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	headerTenant = "X-Tenant-Id"
	headerRegion = "X-Region-Id"
	headerUserID = "X-User-Id"
	headerRoles  = "X-Roles"

	codeContextRequired = "TENANT_CONTEXT_REQUIRED"
	codeContextInvalid  = "TENANT_CONTEXT_INVALID"
	codeInvalidArgument = "VAL_422"
	codeNotFound        = "RES_404"
	codeForbidden       = "AUTHZ_403"
	codeMethod          = "VAL_405"
	codeInternal        = "DEP_503"
	codeTimeout         = "TIMEOUT_504"

	maxJSONBodyBytes = 64 << 10
	requestTimeout   = 10 * time.Second
)

// NewHandler 返回误报复核闭环 API 路由处理器。
func NewHandler(service *Service) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/false-positives", NewMarkHandler(service))
	mux.Handle("GET /api/v1/false-positives", NewReviewListHandler(service))
	mux.Handle("GET /api/v1/false-positive-samples", NewSampleListHandler(service))
	mux.Handle("GET /api/v1/improvement-items", NewImprovementListHandler(service))
	return mux
}

type markPayload struct {
	ResultID string  `json:"resultId"`
	Reason   string  `json:"reason"`
	Category *string `json:"category"`
	ListID   *string `json:"listId"`
	EntryID  *string `json:"entryId"`
}

// NewMarkHandler 处理 POST /api/v1/false-positives。
func NewMarkHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 POST")
			return
		}
		scope, ok := requestScope(w, r)
		if !ok {
			return
		}
		actor, ok := writeActor(w, r)
		if !ok {
			return
		}
		var payload markPayload
		if !decodeJSON(w, r, &payload) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		result, err := service.Mark(ctx, scope, actor, MarkRequest{
			ResultID: payload.ResultID,
			Reason:   payload.Reason,
			Category: stringPtr(payload.Category),
			ListID:   stringPtr(payload.ListID),
			EntryID:  stringPtr(payload.EntryID),
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
}

// NewReviewListHandler 处理 GET /api/v1/false-positives。
func NewReviewListHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 GET")
			return
		}
		scope, ok := requestScope(w, r)
		if !ok {
			return
		}
		if !hasReadRole(r.Header.Get(headerRoles)) {
			writeError(w, http.StatusForbidden, codeForbidden, "缺少误报复核读取权限")
			return
		}
		paging, ok := requestPaging(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		page, err := service.ListReviews(ctx, scope, ReviewFilter{
			ResultID: r.URL.Query().Get("resultId"),
			RuleID:   r.URL.Query().Get("ruleId"),
			Category: r.URL.Query().Get("category"),
		}, paging)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, page)
	})
}

// NewSampleListHandler 处理 GET /api/v1/false-positive-samples。
func NewSampleListHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 GET")
			return
		}
		scope, ok := requestScope(w, r)
		if !ok {
			return
		}
		if !hasReadRole(r.Header.Get(headerRoles)) {
			writeError(w, http.StatusForbidden, codeForbidden, "缺少误报复核读取权限")
			return
		}
		paging, ok := requestPaging(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		page, err := service.ListSamples(ctx, scope, SampleFilter{
			RuleID:   r.URL.Query().Get("ruleId"),
			ResultID: r.URL.Query().Get("resultId"),
		}, paging)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, page)
	})
}

// NewImprovementListHandler 处理 GET /api/v1/improvement-items。
func NewImprovementListHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 GET")
			return
		}
		scope, ok := requestScope(w, r)
		if !ok {
			return
		}
		if !hasReadRole(r.Header.Get(headerRoles)) {
			writeError(w, http.StatusForbidden, codeForbidden, "缺少误报复核读取权限")
			return
		}
		paging, ok := requestPaging(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		page, err := service.ListImprovements(ctx, scope, ImprovementFilter{
			RuleID: r.URL.Query().Get("ruleId"),
			Status: r.URL.Query().Get("status"),
		}, paging)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, page)
	})
}

func requestScope(w http.ResponseWriter, r *http.Request) (Scope, bool) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" {
		writeError(w, http.StatusUnprocessableEntity, codeContextRequired, "缺少租户或区域上下文")
		return Scope{}, false
	}
	if !validUUID(tenantID) || !validUUID(regionID) {
		writeError(w, http.StatusUnprocessableEntity, codeContextInvalid, "租户或区域上下文格式非法")
		return Scope{}, false
	}
	return Scope{TenantID: tenantID, RegionID: regionID}, true
}

func writeActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	actor := strings.TrimSpace(r.Header.Get(headerUserID))
	if actor == "" || len(actor) > MaxActorLength {
		writeError(w, http.StatusUnprocessableEntity, codeContextRequired, "缺少有效的 X-User-Id")
		return "", false
	}
	if !hasWriteRole(r.Header.Get(headerRoles)) {
		writeError(w, http.StatusForbidden, codeForbidden, "缺少误报标记写权限")
		return "", false
	}
	return actor, true
}

func hasWriteRole(raw string) bool {
	for _, role := range strings.Split(raw, ",") {
		normalized := strings.ToUpper(strings.TrimSpace(role))
		normalized = strings.TrimPrefix(normalized, "ROLE_")
		if normalized == "ADMIN" || normalized == "OPERATOR" {
			return true
		}
	}
	return false
}

func hasReadRole(raw string) bool {
	if strings.TrimSpace(raw) == "" {
		return true
	}
	for _, role := range strings.Split(raw, ",") {
		normalized := strings.ToUpper(strings.TrimSpace(role))
		normalized = strings.TrimPrefix(normalized, "ROLE_")
		switch normalized {
		case "ADMIN", "OPERATOR", "AUDITOR", "VIEWER":
			return true
		}
	}
	return false
}

func validUUID(value string) bool {
	var id pgtype.UUID
	return id.Scan(value) == nil
}

func requestPaging(w http.ResponseWriter, r *http.Request) (Paging, bool) {
	page, err := intQuery(r, "page", 1)
	if err != nil || page < 1 {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "page 必须为大于等于 1 的整数")
		return Paging{}, false
	}
	pageSize, err := intQuery(r, "pageSize", DefaultPageSize)
	if err != nil || pageSize < 1 || pageSize > MaxPageSize {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument,
			fmt.Sprintf("pageSize 必须在 1 到 %d 之间", MaxPageSize))
		return Paging{}, false
	}
	return Paging{Page: page, PageSize: pageSize}, true
}

func intQuery(r *http.Request, name string, fallback int) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return fallback, nil
	}
	return strconv.Atoi(raw)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxJSONBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文格式非法")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文只能包含单个 JSON 对象")
		return false
	}
	return true
}

func stringPtr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "检测结果或复核记录不存在")
	case errors.Is(err, ErrUnblock):
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, stripValidation(err))
	case errors.Is(err, ErrAlertClose):
		writeError(w, http.StatusServiceUnavailable, codeInternal, "关联告警关闭失败")
	case errors.Is(err, ErrValidation):
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, stripValidation(err))
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, codeTimeout, "误报复核处理超时")
	default:
		writeError(w, http.StatusServiceUnavailable, codeInternal, "误报复核服务暂不可用")
	}
}

func stripValidation(err error) string {
	message := strings.TrimPrefix(err.Error(), ErrValidation.Error()+": ")
	message = strings.TrimPrefix(message, ErrUnblock.Error()+": ")
	if message == "" || message == err.Error() {
		return "请求参数或状态校验失败"
	}
	return message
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
		Code: code, Message: message, Details: []any{}, TraceID: "",
		Retryable: status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
