package fingerprint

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
		writeError(w, http.StatusNotFound, "RES_404", "指纹资源不存在", "request", "未找到")
	case errors.Is(err, ErrConflict):
		writeError(w, http.StatusConflict, "CONFLICT_409", "指纹规则或复核状态冲突", "request", "冲突")
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "TIMEOUT_504", "指纹库操作超时", "", "")
	default:
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "指纹库处理失败", "", "")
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
	if !validScopeUUID(tenantID) || !validScopeUUID(regionID) {
		writeError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_INVALID",
			"租户或区域上下文格式非法", "request", "UUID 格式非法")
		return Scope{}, false
	}
	return Scope{TenantID: tenantID, RegionID: regionID}, true
}

func validScopeUUID(value string) bool {
	var id pgtype.UUID
	return id.Scan(value) == nil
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

func requireWriteActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !hasWriteRole(r.Header.Get(headerRoles)) {
		writeError(w, http.StatusForbidden, "AUTHZ_403", "缺少指纹库写入权限", "permission", "fingerprint:write")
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

type rulePayload struct {
	FingerprintID string   `json:"fingerprintId"`
	Name          string   `json:"name"`
	SignalType    string   `json:"signalType"`
	MatchType     string   `json:"matchType"`
	Pattern       string   `json:"pattern"`
	DeviceType    string   `json:"deviceType"`
	Vendor        string   `json:"vendor"`
	Model         string   `json:"model"`
	OSType        string   `json:"osType"`
	Confidence    *float64 `json:"confidence"`
	Priority      *int     `json:"priority"`
	Enabled       *bool    `json:"enabled"`
}

type resolvePayload struct {
	Decision   string `json:"decision"`
	DeviceType string `json:"deviceType"`
	Note       string `json:"note"`
}

// NewRulesHandler 返回指纹规则列表与新增/更新端点：
// GET/POST /api/v1/fingerprints。
func NewRulesHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, ok := parseScope(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		switch r.Method {
		case http.MethodGet:
			rules, err := service.ListRules(ctx, scope)
			if err != nil {
				writeServiceError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": rules})
		case http.MethodPost:
			actor, ok := requireWriteActor(w, r)
			if !ok {
				return
			}
			var payload rulePayload
			if !decodeBody(w, r, &payload) {
				return
			}
			if payload.Confidence == nil {
				writeError(w, http.StatusUnprocessableEntity, "VAL_422",
					"confidence 为必填数值", "confidence", "必填")
				return
			}
			priority := 50
			if payload.Priority != nil {
				priority = *payload.Priority
			}
			rule, err := service.UpsertRule(ctx, scope, UpsertRuleInput{
				FingerprintID: payload.FingerprintID,
				Name:          payload.Name,
				SignalType:    payload.SignalType,
				MatchType:     payload.MatchType,
				Pattern:       payload.Pattern,
				DeviceType:    payload.DeviceType,
				Vendor:        payload.Vendor,
				Model:         payload.Model,
				OSType:        payload.OSType,
				Confidence:    *payload.Confidence,
				Priority:      priority,
				Enabled:       payload.Enabled,
				Actor:         actor,
			})
			if err != nil {
				writeServiceError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, rule)
		default:
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET/POST", "", "")
		}
	})
}

// NewAccuracyHandler 返回指纹库与复核准确率统计端点：
// GET /api/v1/fingerprints/accuracy。
func NewAccuracyHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET", "", "")
			return
		}
		scope, ok := parseScope(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		stats, err := service.Accuracy(ctx, scope)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, stats)
	})
}

// NewReviewsHandler 返回人工复核列表端点：
// GET /api/v1/fingerprint-reviews?status=OPEN。
func NewReviewsHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET", "", "")
			return
		}
		scope, ok := parseScope(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		reviews, err := service.ListReviews(ctx, scope, r.URL.Query().Get("status"))
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": reviews})
	})
}

// NewReviewResolveHandler 返回人工复核处理端点：
// POST /api/v1/fingerprint-reviews/{reviewId}/resolve。
func NewReviewResolveHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST", "", "")
			return
		}
		scope, ok := parseScope(w, r)
		if !ok {
			return
		}
		actor, ok := requireWriteActor(w, r)
		if !ok {
			return
		}
		reviewID := strings.TrimSpace(r.PathValue("reviewId"))
		if !validUUID(reviewID) {
			writeError(w, http.StatusUnprocessableEntity, "VAL_422",
				"reviewId 必须为 UUID", "reviewId", "格式非法")
			return
		}
		var payload resolvePayload
		if !decodeBody(w, r, &payload) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		review, err := service.ResolveReview(ctx, scope, reviewID, ResolutionInput{
			Decision:     payload.Decision,
			ReviewedType: payload.DeviceType,
			Note:         payload.Note,
			Actor:        actor,
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, review)
	})
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VAL_422",
			"请求正文必须为合法 JSON", "request", "格式非法")
		return false
	}
	return true
}
