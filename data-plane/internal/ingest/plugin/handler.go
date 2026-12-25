package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	headerTenant = "X-Tenant-Id"
	headerRegion = "X-Region-Id"
	headerRoles  = "X-Roles"
	maxBodyBytes = 64 * 1024
)

// Handler 暴露插件管理内部端点（FR-ING-02）：
//   - GET  /api/v1/ingest/plugins
//   - GET  /api/v1/ingest/plugins/{name}
//   - POST /api/v1/ingest/plugins/{name}:start
//   - POST /api/v1/ingest/plugins/{name}:stop
//   - PUT  /api/v1/ingest/plugins/{name}/config
type Handler struct {
	manager  *Manager
	tenantID string
	regionID string
}

func NewHandler(manager *Manager, tenantID, regionID string) *Handler {
	return &Handler{
		manager: manager, tenantID: strings.TrimSpace(tenantID), regionID: strings.TrimSpace(regionID),
	}
}

type listResponse struct {
	Items []Info `json:"items"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.manager == nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "插件管理器未启用")
		return
	}
	if !h.authorizeScope(w, r) {
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/ingest/plugins")
	switch {
	case path == "" || path == "/":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET")
			return
		}
		writeJSON(w, http.StatusOK, listResponse{Items: h.manager.List()})
	case strings.HasSuffix(path, ":start"):
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		if !requireOperator(w, r) {
			return
		}
		name := strings.TrimSuffix(strings.TrimPrefix(path, "/"), ":start")
		if err := h.manager.StartPlugin(name); err != nil {
			h.writeActionError(w, err)
			return
		}
		h.writeStatus(w, name)
	case strings.HasSuffix(path, ":stop"):
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		if !requireOperator(w, r) {
			return
		}
		name := strings.TrimSuffix(strings.TrimPrefix(path, "/"), ":stop")
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if err := h.manager.StopPlugin(ctx, name); err != nil {
			h.writeActionError(w, err)
			return
		}
		h.writeStatus(w, name)
	case strings.HasSuffix(path, "/config"):
		if r.Method != http.MethodPut {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 PUT")
			return
		}
		if !requireOperator(w, r) {
			return
		}
		name := strings.TrimSuffix(strings.TrimPrefix(path, "/"), "/config")
		var config map[string]any
		decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes+1))
		decoder.UseNumber()
		if err := decoder.Decode(&config); err != nil || config == nil {
			writeError(w, http.StatusUnprocessableEntity, "VAL_422", "配置正文必须为 JSON 对象")
			return
		}
		if err := h.manager.UpdateConfig(name, config); err != nil {
			h.writeActionError(w, err)
			return
		}
		h.writeStatus(w, name)
	case strings.HasPrefix(path, "/"):
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET")
			return
		}
		name := strings.TrimPrefix(path, "/")
		if _, ok := h.manager.Status(name); !ok {
			writeError(w, http.StatusNotFound, "RES_404", "插件不存在")
			return
		}
		h.writeStatus(w, name)
	default:
		writeError(w, http.StatusNotFound, "RES_404", "插件端点不存在")
	}
}

func (h *Handler) writeStatus(w http.ResponseWriter, name string) {
	info, ok := h.manager.Status(name)
	if !ok {
		writeError(w, http.StatusNotFound, "RES_404", "插件不存在")
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (h *Handler) writeActionError(w http.ResponseWriter, err error) {
	if strings.Contains(err.Error(), "not loaded") {
		writeError(w, http.StatusNotFound, "RES_404", "插件不存在")
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusGatewayTimeout, "DEP_504", "插件操作超时")
		return
	}
	writeError(w, http.StatusUnprocessableEntity, "VAL_422", "插件操作失败")
}

func (h *Handler) authorizeScope(w http.ResponseWriter, r *http.Request) bool {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" ||
		tenantID != h.tenantID || regionID != h.regionID {
		writeError(w, http.StatusForbidden, "AUTHZ_403", "租户或区域作用域不匹配")
		return false
	}
	return true
}

func requireOperator(w http.ResponseWriter, r *http.Request) bool {
	for _, item := range strings.Split(r.Header.Get(headerRoles), ",") {
		role := strings.ToUpper(strings.TrimSpace(item))
		if role == "ADMIN" || role == "OPERATOR" {
			return true
		}
	}
	writeError(w, http.StatusForbidden, "AUTHZ_403", "仅 ADMIN/OPERATOR 可管理接入插件")
	return false
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"code": code, "message": message, "retryable": status >= 500,
	})
}
