package alerting

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// NewRecordHandler 返回平台告警记录/恢复端点（统一告警中心内部入口）：
// POST /api/v1/alerts:record 由控制面 SLO 评估器等内部系统以 ADMIN 身份记录或按去重键恢复
// PLATFORM 告警；请求与响应不包含设备明细或 L3 明文，告警创建/恢复沿用统一审计与通知链路。
func NewRecordHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeAlertError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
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
		if !hasAlertAdminRole(r.Header.Get(headerRoles)) {
			writeAlertError(w, http.StatusForbidden, "AUTHZ_403", "缺少内部告警记录权限")
			return
		}
		var payload alertRecordPayload
		decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&payload); err != nil {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "请求正文格式非法")
			return
		}
		dedupeKey := strings.TrimSpace(derefString(payload.DedupKey))
		if dedupeKey == "" || len(dedupeKey) > 256 {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "dedupeKey 长度必须在 1 到 256 之间")
			return
		}
		if payload.Resolved != nil && *payload.Resolved {
			note := strings.TrimSpace(derefString(payload.Note))
			if note == "" {
				note = "slo condition recovered"
			}
			resolved, err := service.ResolveByDedupe(
				r.Context(), scope, dedupeKey, actor, note)
			if err != nil {
				writeAlertError(w, http.StatusInternalServerError, "INTERNAL_500", "告警恢复失败")
				return
			}
			writeAlertJSON(w, http.StatusOK, map[string]any{"resolved": resolved})
			return
		}
		occurredAt := time.Now().UTC()
		if raw := strings.TrimSpace(derefString(payload.OccurredAt)); raw != "" {
			parsed, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "occurredAt 必须为 RFC3339")
				return
			}
			occurredAt = parsed.UTC()
		}
		input := AlertInput{
			Source:      SourcePlatform,
			Kind:        strings.ToUpper(strings.TrimSpace(derefString(payload.Kind))),
			Level:       Level(strings.ToUpper(strings.TrimSpace(derefString(payload.Level)))),
			Title:       strings.TrimSpace(derefString(payload.Title)),
			Message:     strings.TrimSpace(derefString(payload.Message)),
			RuleID:      strings.TrimSpace(derefString(payload.RuleID)),
			DeviceGroup: strings.TrimSpace(derefString(payload.DeviceGroup)),
			DedupKey:    dedupeKey,
			OccurredAt:  occurredAt,
			Actor:       actor,
			TraceID:     strings.TrimSpace(derefString(payload.TraceID)),
		}
		alert, err := service.Record(r.Context(), scope, input)
		if err != nil {
			switch {
			case errors.Is(err, ErrInvalidAlert), errors.Is(err, ErrScopeRequired):
				writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", err.Error())
			default:
				writeAlertError(w, http.StatusInternalServerError, "INTERNAL_500", "告警记录失败")
			}
			return
		}
		writeAlertJSON(w, http.StatusCreated, alert)
	})
}

type alertRecordPayload struct {
	Kind        *string `json:"kind"`
	Level       *string `json:"level"`
	Title       *string `json:"title"`
	Message     *string `json:"message"`
	RuleID      *string `json:"ruleId"`
	DeviceGroup *string `json:"deviceGroup"`
	DedupKey    *string `json:"dedupeKey"`
	Actor       *string `json:"actor"`
	OccurredAt  *string `json:"occurredAt"`
	TraceID     *string `json:"traceId"`
	Resolved    *bool   `json:"resolved"`
	Note        *string `json:"note"`
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func hasAlertAdminRole(raw string) bool {
	for _, role := range strings.Split(raw, ",") {
		normalized := strings.ToUpper(strings.TrimSpace(role))
		normalized = strings.TrimPrefix(normalized, "ROLE_")
		if normalized == "ADMIN" {
			return true
		}
	}
	return false
}
