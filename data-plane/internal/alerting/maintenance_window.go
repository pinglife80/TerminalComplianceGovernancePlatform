package alerting

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/regionaudit"
)

// MaintenanceWindowStore 是告警维护窗口/静默策略的持久化能力（PostgreSQL 实现，测试可注入内存替身）。
type MaintenanceWindowStore interface {
	ListMaintenanceWindows(context.Context, Scope) ([]MaintenanceWindow, error)
	CreateMaintenanceWindow(context.Context, Scope, MaintenanceWindow, string) (MaintenanceWindow, error)
	DeleteMaintenanceWindow(context.Context, Scope, string) (bool, error)
}

// MaintenanceWindowPage 是维护窗口列表响应。
type MaintenanceWindowPage struct {
	Items []MaintenanceWindow `json:"items"`
	Total int                 `json:"total"`
}

// MaintenanceWindowService 管理告警静默/维护窗口（FR-ALT-03、系统设计 §5.8）：
// 窗口内保留告警与事件、延迟通知到窗口结束补发，窗口变更写区域审计链。
type MaintenanceWindowService struct {
	store MaintenanceWindowStore
	audit AuditAppender
	now   func() time.Time
}

func NewMaintenanceWindowService(store MaintenanceWindowStore, audit AuditAppender, now func() time.Time) *MaintenanceWindowService {
	if now == nil {
		now = time.Now
	}
	return &MaintenanceWindowService{store: store, audit: audit, now: now}
}

func (s *MaintenanceWindowService) List(ctx context.Context, scope Scope) (MaintenanceWindowPage, error) {
	if s == nil || s.store == nil {
		return MaintenanceWindowPage{}, errors.New("alerting: maintenance window store not configured")
	}
	windows, err := s.store.ListMaintenanceWindows(ctx, scope)
	if err != nil {
		return MaintenanceWindowPage{}, err
	}
	if windows == nil {
		windows = []MaintenanceWindow{}
	}
	return MaintenanceWindowPage{Items: windows, Total: len(windows)}, nil
}

func (s *MaintenanceWindowService) Create(
	ctx context.Context, scope Scope, actor string, window MaintenanceWindow,
) (MaintenanceWindow, error) {
	if s == nil || s.store == nil {
		return MaintenanceWindow{}, errors.New("alerting: maintenance window store not configured")
	}
	if err := window.NormalizeAndValidate(); err != nil {
		return MaintenanceWindow{}, err
	}
	if window.ID == "" {
		id, err := newMaintenanceWindowID()
		if err != nil {
			return MaintenanceWindow{}, err
		}
		window.ID = id
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "system"
	}
	window.CreatedBy = actor
	saved, err := s.store.CreateMaintenanceWindow(ctx, scope, window, actor)
	if err != nil {
		return MaintenanceWindow{}, err
	}
	if err := s.auditWindow(ctx, scope, actor, "alert.maintenance_window.create",
		saved.ID, nil, saved, s.now().UTC()); err != nil {
		return saved, err
	}
	return saved, nil
}

func (s *MaintenanceWindowService) Delete(
	ctx context.Context, scope Scope, actor, windowID string,
) (bool, error) {
	if s == nil || s.store == nil {
		return false, errors.New("alerting: maintenance window store not configured")
	}
	windowID = strings.TrimSpace(windowID)
	if !validMaintenanceWindowID(windowID) {
		return false, invalidInput("windowId 仅允许字母、数字、下划线、连字符（1-64 字符）")
	}
	deleted, err := s.store.DeleteMaintenanceWindow(ctx, scope, windowID)
	if err != nil || !deleted {
		return deleted, err
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "system"
	}
	now := s.now().UTC()
	if s.audit != nil {
		after, err := json.Marshal(map[string]any{
			"window_id": windowID, "deleted": true,
		})
		if err != nil {
			return true, err
		}
		if err := s.audit.Append(ctx, regionaudit.Entry{
			Scope: regionaudit.Scope{TenantID: scope.TenantID, RegionID: scope.RegionID},
			Actor: actor, Action: "alert.maintenance_window.delete",
			Resource: "alert-maintenance-window:" + windowID,
			Before:   nil, After: after, Result: "SUCCESS", OccurredAt: now,
		}); err != nil {
			return true, err
		}
	}
	return true, nil
}

func (s *MaintenanceWindowService) auditWindow(
	ctx context.Context,
	scope Scope,
	actor, action, windowID string,
	before []byte,
	window MaintenanceWindow,
	occurredAt time.Time,
) error {
	if s.audit == nil {
		return nil
	}
	after, err := json.Marshal(map[string]any{
		"window_id": window.ID, "name": window.Name,
		"starts_at": window.StartsAt.UTC().Format(time.RFC3339),
		"ends_at":   window.EndsAt.UTC().Format(time.RFC3339),
		"sources":   window.Sources, "levels": window.Levels, "kinds": window.Kinds,
		"note": window.Note, "created_by": window.CreatedBy,
	})
	if err != nil {
		return fmt.Errorf("alerting: encode maintenance window audit: %w", err)
	}
	return s.audit.Append(ctx, regionaudit.Entry{
		Scope: regionaudit.Scope{TenantID: scope.TenantID, RegionID: scope.RegionID},
		Actor: actor, Action: action, Resource: "alert-maintenance-window:" + windowID,
		Before: before, After: after, Result: "SUCCESS", OccurredAt: occurredAt,
	})
}

func newMaintenanceWindowID() (string, error) {
	var value [8]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", fmt.Errorf("alerting: generate maintenance window id: %w", err)
	}
	return "mw-" + hex.EncodeToString(value[:]), nil
}

type maintenanceWindowPayload struct {
	Name     string    `json:"name"`
	StartsAt time.Time `json:"startsAt"`
	EndsAt   time.Time `json:"endsAt"`
	Sources  []Source  `json:"sources,omitempty"`
	Levels   []Level   `json:"levels,omitempty"`
	Kinds    []string  `json:"kinds,omitempty"`
	Note     string    `json:"note,omitempty"`
}

// NewMaintenanceWindowHandler 返回数据面告警静默/维护窗口内部端点：
// GET/POST /api/v1/alert-maintenance-windows、DELETE /api/v1/alert-maintenance-windows/{windowId}。
func NewMaintenanceWindowHandler(service *MaintenanceWindowService) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/alert-maintenance-windows", func(w http.ResponseWriter, r *http.Request) {
		scope, ok := alertScope(w, r)
		if !ok {
			return
		}
		page, err := service.List(r.Context(), scope)
		if err != nil {
			writeAlertError(w, http.StatusInternalServerError, "INTERNAL_500", "维护窗口查询失败")
			return
		}
		writeAlertJSON(w, http.StatusOK, page)
	})
	mux.HandleFunc("POST /api/v1/alert-maintenance-windows", func(w http.ResponseWriter, r *http.Request) {
		scope, ok := alertScope(w, r)
		if !ok {
			return
		}
		actor, ok := requireAlertActor(w, r)
		if !ok {
			return
		}
		var payload maintenanceWindowPayload
		decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&payload); err != nil {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "请求正文格式非法")
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "请求正文必须为单个 JSON 对象")
			return
		}
		window, err := service.Create(r.Context(), scope, actor, MaintenanceWindow{
			Name: payload.Name, StartsAt: payload.StartsAt, EndsAt: payload.EndsAt,
			Sources: payload.Sources, Levels: payload.Levels, Kinds: payload.Kinds, Note: payload.Note,
		})
		if err != nil {
			if errors.Is(err, ErrInvalidAlert) || errors.Is(err, ErrScopeRequired) {
				writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", err.Error())
				return
			}
			writeAlertError(w, http.StatusInternalServerError, "INTERNAL_500", "维护窗口创建失败")
			return
		}
		writeAlertJSON(w, http.StatusCreated, window)
	})
	mux.HandleFunc("DELETE /api/v1/alert-maintenance-windows/{windowId}", func(w http.ResponseWriter, r *http.Request) {
		scope, ok := alertScope(w, r)
		if !ok {
			return
		}
		actor, ok := requireAlertActor(w, r)
		if !ok {
			return
		}
		windowID := strings.TrimSpace(r.PathValue("windowId"))
		deleted, err := service.Delete(r.Context(), scope, actor, windowID)
		if err != nil {
			if errors.Is(err, ErrInvalidAlert) {
				writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", err.Error())
				return
			}
			writeAlertError(w, http.StatusInternalServerError, "INTERNAL_500", "维护窗口删除失败")
			return
		}
		if !deleted {
			writeAlertError(w, http.StatusNotFound, "RES_404", "维护窗口不存在")
			return
		}
		writeAlertJSON(w, http.StatusOK, map[string]any{"deleted": true, "windowId": windowID})
	})
	return mux
}

func requireAlertActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	actor := strings.TrimSpace(r.Header.Get(headerUserID))
	if actor == "" || len(actor) > 128 {
		writeAlertError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "缺少有效的 X-User-Id")
		return "", false
	}
	if !hasAlertWriteRole(r.Header.Get(headerRoles)) {
		writeAlertError(w, http.StatusForbidden, "AUTHZ_403", "缺少告警处理权限")
		return "", false
	}
	return actor, true
}
