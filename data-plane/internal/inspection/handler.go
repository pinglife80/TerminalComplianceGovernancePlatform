package inspection

import (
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
)

// Handler 暴露区域巡检报告内部端点：
//   - GET  /api/v1/inspections/latest
//   - GET  /api/v1/inspections/{date}（YYYY-MM-DD）
//   - POST /api/v1/inspections:run
type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.service == nil {
		writeError(w, http.StatusServiceUnavailable, "DEP_503", "巡检服务未启用")
		return
	}
	if !h.authorizeScope(w, r) {
		return
	}
	switch {
	case r.URL.Path == "/api/v1/inspections:run":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		if !hasRole(r.Header.Get(headerRoles), "ADMIN", "OPERATOR") {
			writeError(w, http.StatusForbidden, "AUTHZ_403", "仅 ADMIN/OPERATOR 可触发巡检")
			return
		}
		report, err := h.service.Generate(r.Context(), h.service.now().UTC())
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "DEP_503", "巡检报告生成失败")
			return
		}
		writeJSON(w, http.StatusOK, report)
	case r.URL.Path == "/api/v1/inspections/latest":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET")
			return
		}
		h.writeReport(w, func() (Report, error) { return h.service.Latest() })
	case strings.HasPrefix(r.URL.Path, "/api/v1/inspections/"):
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET")
			return
		}
		date := strings.TrimPrefix(r.URL.Path, "/api/v1/inspections/")
		h.writeReport(w, func() (Report, error) { return h.service.LoadByDate(date) })
	default:
		writeError(w, http.StatusNotFound, "RES_404", "巡检端点不存在")
	}
}

func (h *Handler) writeReport(w http.ResponseWriter, load func() (Report, error)) {
	report, err := load()
	if errors.Is(err, ErrReportNotFound) {
		writeError(w, http.StatusNotFound, "RES_404", "巡检报告不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VAL_422", "巡检报告参数或读取失败")
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) authorizeScope(w http.ResponseWriter, r *http.Request) bool {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" ||
		tenantID != h.service.tenantID || regionID != h.service.regionID {
		writeError(w, http.StatusForbidden, "AUTHZ_403", "租户或区域作用域不匹配")
		return false
	}
	return true
}

func hasRole(header string, allowed ...string) bool {
	present := map[string]bool{}
	for _, item := range strings.Split(header, ",") {
		role := strings.ToUpper(strings.TrimSpace(item))
		if role != "" {
			present[role] = true
		}
	}
	for _, role := range allowed {
		if present[role] {
			return true
		}
	}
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
		"traceId": time.Now().UTC().Format(time.RFC3339Nano),
	})
}
