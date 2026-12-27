package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

type deadLetterAuditorFunc func(ctx context.Context, scope Scope, actor, action, result, resource string, detail map[string]any) error

type deadLetterResponse struct {
	EventID         string    `json:"eventId"`
	SourceID        string    `json:"sourceId"`
	SourceType      string    `json:"sourceType"`
	Protocol        string    `json:"protocol"`
	Reason          string    `json:"reason"`
	Truncated       bool      `json:"truncated"`
	FailedAt        time.Time `json:"failedAt"`
	ReplayState     string    `json:"replayState"`
	ReplayAttempts  int       `json:"replayAttempts"`
	ReplayedAt      time.Time `json:"replayedAt,omitempty"`
	LastReplayError string    `json:"lastReplayError,omitempty"`
}

type deadLetterListResponse struct {
	Items []deadLetterResponse `json:"items"`
	Count int                  `json:"count"`
}

type deadLetterReplayResponse struct {
	EventID         string `json:"eventId"`
	Outcome         string `json:"outcome,omitempty"`
	Replayed        bool   `json:"replayed"`
	AlreadyReplayed bool   `json:"alreadyReplayed"`
	Attempts        int    `json:"attempts"`
}

// NewDeadLetterHandler 暴露区域内部 DLQ 查询与受控重放端点（FR-NRM-04）。
// 仅返回死信元数据，不回显原始样本；重放要求 ADMIN/OPERATOR 与 X-User-Id 并写区域审计。
func NewDeadLetterHandler(store *PostgresDeadLetterStore, replayer *DeadLetterReplayer,
	tenantID, regionID string, auditor deadLetterAuditorFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, ok := deadLetterScope(w, r, tenantID, regionID)
		if !ok {
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/v1/ingest/dead-letters")
		if rest == "" {
			if r.Method != http.MethodGet {
				writeDeadLetterError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET")
				return
			}
			handleListDeadLetters(w, r, store, scope)
			return
		}
		if !strings.HasPrefix(rest, "/") {
			writeDeadLetterError(w, http.StatusNotFound, "RES_404", "资源不存在")
			return
		}
		rest = strings.TrimPrefix(rest, "/")
		if strings.HasSuffix(rest, ":replay") {
			if r.Method != http.MethodPost {
				writeDeadLetterError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
				return
			}
			eventID := strings.TrimSuffix(rest, ":replay")
			actor, ok := deadLetterReplayActor(w, r)
			if !ok {
				return
			}
			handleReplayDeadLetter(w, r, replayer, auditor, scope, eventID, actor)
			return
		}
		if r.Method != http.MethodGet {
			writeDeadLetterError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET")
			return
		}
		handleGetDeadLetter(w, r, store, scope, rest)
	})
}

func handleListDeadLetters(w http.ResponseWriter, r *http.Request, store *PostgresDeadLetterStore, scope Scope) {
	if store == nil {
		writeDeadLetterError(w, http.StatusServiceUnavailable, "DEP_503", "死信持久化未启用")
		return
	}
	limit, err := intQuery(r, "limit", 50)
	if err != nil {
		writeDeadLetterError(w, http.StatusUnprocessableEntity, "VAL_422", "limit 必须为整数")
		return
	}
	offset, err := intQuery(r, "offset", 0)
	if err != nil {
		writeDeadLetterError(w, http.StatusUnprocessableEntity, "VAL_422", "offset 必须为整数")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	items, err := store.List(ctx, scope, DeadLetterFilter{
		SourceID:    strings.TrimSpace(r.URL.Query().Get("sourceId")),
		ReplayState: strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("replayState"))),
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidDeadLetterQuery) {
			writeDeadLetterError(w, http.StatusUnprocessableEntity, "VAL_422", "死信查询参数非法")
			return
		}
		writeDeadLetterError(w, http.StatusServiceUnavailable, "DEP_503", "查询死信失败")
		return
	}
	out := make([]deadLetterResponse, 0, len(items))
	for _, item := range items {
		out = append(out, toDeadLetterResponse(item))
	}
	writeDeadLetterJSON(w, http.StatusOK, deadLetterListResponse{Items: out, Count: len(out)})
}

func handleGetDeadLetter(w http.ResponseWriter, r *http.Request, store *PostgresDeadLetterStore, scope Scope, eventID string) {
	if store == nil {
		writeDeadLetterError(w, http.StatusServiceUnavailable, "DEP_503", "死信持久化未启用")
		return
	}
	if eventID == "" || len(eventID) > 128 {
		writeDeadLetterError(w, http.StatusUnprocessableEntity, "VAL_422", "eventId 非法")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	item, found, err := store.Get(ctx, scope, eventID)
	if err != nil {
		writeDeadLetterError(w, http.StatusServiceUnavailable, "DEP_503", "查询死信失败")
		return
	}
	if !found {
		writeDeadLetterError(w, http.StatusNotFound, "RES_404", "死信不存在")
		return
	}
	writeDeadLetterJSON(w, http.StatusOK, toDeadLetterResponse(item))
}

func handleReplayDeadLetter(w http.ResponseWriter, r *http.Request, replayer *DeadLetterReplayer,
	auditor deadLetterAuditorFunc, scope Scope, eventID, actor string) {
	if replayer == nil {
		writeDeadLetterError(w, http.StatusServiceUnavailable, "DEP_503", "死信重放未启用")
		return
	}
	if eventID == "" || len(eventID) > 128 {
		writeDeadLetterError(w, http.StatusUnprocessableEntity, "VAL_422", "eventId 非法")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := replayer.Replay(ctx, scope, eventID, actor)
	if err != nil {
		if auditor != nil {
			_ = auditor(ctx, scope, actor, "ingest.dead_letter.replay", "FAILURE", "dead-letter:"+eventID,
				map[string]any{"eventId": eventID, "attempts": result.Attempts, "error": err.Error()})
		}
		switch {
		case errors.Is(err, ErrReplayInProgress):
			writeDeadLetterError(w, http.StatusConflict, "CONFLICT_409", "该死信正在重放或已完成")
		case errors.Is(err, ErrReplayNotEmitted):
			writeDeadLetterError(w, http.StatusUnprocessableEntity, "VAL_422", "重放未产生输出")
		default:
			writeDeadLetterError(w, http.StatusServiceUnavailable, "DEP_503", "死信重放失败")
		}
		return
	}
	if auditor != nil {
		_ = auditor(ctx, scope, actor, "ingest.dead_letter.replay", "SUCCESS", "dead-letter:"+eventID,
			map[string]any{"eventId": eventID, "replayed": result.Replayed, "alreadyReplayed": result.AlreadyReplayed,
				"outcome": string(result.Outcome), "attempts": result.Attempts})
	}
	writeDeadLetterJSON(w, http.StatusOK, deadLetterReplayResponse{
		EventID: eventID, Outcome: string(result.Outcome), Replayed: result.Replayed,
		AlreadyReplayed: result.AlreadyReplayed, Attempts: result.Attempts,
	})
}

func toDeadLetterResponse(item DeadLetter) deadLetterResponse {
	return deadLetterResponse{
		EventID: item.EventID, SourceID: item.SourceID, SourceType: item.SourceType, Protocol: item.Protocol,
		Reason: item.Reason, Truncated: item.Truncated, FailedAt: item.FailedAt,
		ReplayState: item.ReplayState, ReplayAttempts: item.ReplayAttempts,
		ReplayedAt: item.ReplayedAt, LastReplayError: item.LastReplayError,
	}
}

func deadLetterScope(w http.ResponseWriter, r *http.Request, serverTenant, serverRegion string) (Scope, bool) {
	tenantID := strings.TrimSpace(r.Header.Get("X-Tenant-Id"))
	regionID := strings.TrimSpace(r.Header.Get("X-Region-Id"))
	if tenantID == "" || regionID == "" || !validDeadLetterUUID(tenantID) || !validDeadLetterUUID(regionID) {
		writeDeadLetterError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "缺少或非法租户/区域上下文")
		return Scope{}, false
	}
	if (serverTenant != "" && !strings.EqualFold(serverTenant, tenantID)) ||
		(serverRegion != "" && !strings.EqualFold(serverRegion, regionID)) {
		writeDeadLetterError(w, http.StatusForbidden, "AUTHZ_403", "死信查询仅限当前区域")
		return Scope{}, false
	}
	return Scope{TenantID: tenantID, RegionID: regionID}, true
}

func deadLetterReplayActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	actor := strings.TrimSpace(r.Header.Get("X-User-Id"))
	if actor == "" || len(actor) > 128 {
		writeDeadLetterError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "缺少有效的 X-User-Id")
		return "", false
	}
	allowed := false
	for _, role := range strings.Split(r.Header.Get("X-Roles"), ",") {
		normalized := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(role), "ROLE_"))
		if normalized == "ADMIN" || normalized == "OPERATOR" {
			allowed = true
			break
		}
	}
	if !allowed {
		writeDeadLetterError(w, http.StatusForbidden, "AUTHZ_403", "缺少死信重放权限")
		return "", false
	}
	return actor, true
}

func validDeadLetterUUID(value string) bool {
	var id pgtype.UUID
	return id.Scan(value) == nil
}

func intQuery(r *http.Request, name string, fallback int) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return fallback, nil
	}
	return strconv.Atoi(raw)
}

func writeDeadLetterJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeDeadLetterError(w http.ResponseWriter, status int, code, message string) {
	writeDeadLetterJSON(w, status, map[string]any{
		"code": code, "message": message, "error": fmt.Sprintf("%s: %s", code, message),
	})
}
