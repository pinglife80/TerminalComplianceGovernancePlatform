package datasource

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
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
	codeConflict        = "CONFLICT_409"
	codeMethod          = "VAL_405"
	codeInternal        = "INTERNAL_500"
	codeTimeout         = "TIMEOUT_504"

	maxJSONBodyBytes = 1 << 20
	requestTimeout   = 10 * time.Second
)

// errorResponse 是数据面统一错误响应体。
type errorResponse struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Details   []any  `json:"details,omitempty"`
	TraceID   string `json:"traceId,omitempty"`
	Retryable bool   `json:"retryable"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{
		Code:      code,
		Message:   message,
		Details:   []any{},
		Retryable: status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// NewHandler 返回数据源与采集任务 API 的统一处理器：
//
//	GET/POST /api/v1/datasources
//	GET/PATCH /api/v1/datasources/{datasourceId}
//	POST /api/v1/datasources/{datasourceId}/test
//	GET/POST /api/v1/datasources/{datasourceId}/tasks
//	GET/PATCH /api/v1/tasks/{taskId}
//	POST /api/v1/tasks/{taskId}:run
//	GET /api/v1/tasks/{taskId}/runs
//	POST /api/v1/tasks/{taskId}/runs/{runId}:retry
func NewHandler(service *Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/datasources", func(w http.ResponseWriter, r *http.Request) {
		handleListDatasources(w, r, service)
	})
	mux.HandleFunc("POST /api/v1/datasources", func(w http.ResponseWriter, r *http.Request) {
		handleCreateDatasource(w, r, service)
	})
	mux.HandleFunc("GET /api/v1/datasources/{datasourceId}", func(w http.ResponseWriter, r *http.Request) {
		handleGetDatasource(w, r, service)
	})
	mux.HandleFunc("PATCH /api/v1/datasources/{datasourceId}", func(w http.ResponseWriter, r *http.Request) {
		handleUpdateDatasource(w, r, service)
	})
	mux.HandleFunc("POST /api/v1/datasources/{datasourceId}/test", func(w http.ResponseWriter, r *http.Request) {
		handleTestDatasource(w, r, service)
	})
	mux.HandleFunc("GET /api/v1/datasources/{datasourceId}/tasks", func(w http.ResponseWriter, r *http.Request) {
		handleListTasks(w, r, service)
	})
	mux.HandleFunc("POST /api/v1/datasources/{datasourceId}/tasks", func(w http.ResponseWriter, r *http.Request) {
		handleCreateTask(w, r, service)
	})
	mux.HandleFunc("/api/v1/tasks/", func(w http.ResponseWriter, r *http.Request) {
		handleTaskDispatch(w, r, service)
	})
	return mux
}

func handleListDatasources(w http.ResponseWriter, r *http.Request, service *Service) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	page, pageSize, ok := requestPaging(w, r)
	if !ok {
		return
	}
	filter := DatasourceFilter{
		Protocol: r.URL.Query().Get("protocol"),
		Mode:     r.URL.Query().Get("mode"),
		Name:     r.URL.Query().Get("name"),
		Page:     page,
		PageSize: pageSize,
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("enabled")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "enabled 必须为 true/false")
			return
		}
		filter.Enabled = &parsed
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	result, err := service.ListDatasources(ctx, scope, filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func handleCreateDatasource(w http.ResponseWriter, r *http.Request, service *Service) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	actor, ok := writeActor(w, r)
	if !ok {
		return
	}
	var payload DatasourceCreateInput
	if !decodeJSON(w, r, &payload) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	created, err := service.CreateDatasource(ctx, scope, actor, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func handleGetDatasource(w http.ResponseWriter, r *http.Request, service *Service) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	item, err := service.GetDatasource(ctx, scope, r.PathValue("datasourceId"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func handleUpdateDatasource(w http.ResponseWriter, r *http.Request, service *Service) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	actor, ok := writeActor(w, r)
	if !ok {
		return
	}
	var payload DatasourceUpdateInput
	if !decodeJSON(w, r, &payload) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	updated, err := service.UpdateDatasource(ctx, scope, r.PathValue("datasourceId"), actor, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func handleTestDatasource(w http.ResponseWriter, r *http.Request, service *Service) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	actor, ok := writeActor(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	result, err := service.TestDatasource(ctx, scope, r.PathValue("datasourceId"), actor)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func handleListTasks(w http.ResponseWriter, r *http.Request, service *Service) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	page, pageSize, ok := requestPaging(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	result, err := service.ListTasks(ctx, scope, r.PathValue("datasourceId"), page, pageSize)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func handleCreateTask(w http.ResponseWriter, r *http.Request, service *Service) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	actor, ok := writeActor(w, r)
	if !ok {
		return
	}
	var payload TaskCreateInput
	if !decodeJSON(w, r, &payload) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	created, err := service.CreateTask(ctx, scope, r.PathValue("datasourceId"), actor, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func handleTaskDispatch(w http.ResponseWriter, r *http.Request, service *Service) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/")
	if rest == "" {
		writeError(w, http.StatusNotFound, codeNotFound, "资源不存在")
		return
	}
	parts := strings.Split(rest, "/")
	taskID := parts[0]
	if strings.HasSuffix(taskID, ":run") {
		if len(parts) != 1 || r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 POST /api/v1/tasks/{taskId}:run")
			return
		}
		handleRunTask(w, r, service, strings.TrimSuffix(taskID, ":run"))
		return
	}
	switch len(parts) {
	case 1:
		switch r.Method {
		case http.MethodGet:
			handleGetTask(w, r, service, taskID)
		case http.MethodPatch:
			handleUpdateTask(w, r, service, taskID)
		default:
			writeError(w, http.StatusMethodNotAllowed, codeMethod, "不支持的请求方法")
		}
	case 2:
		if parts[1] != "runs" || r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 GET /api/v1/tasks/{taskId}/runs")
			return
		}
		handleListRuns(w, r, service, taskID)
	case 3:
		if parts[1] != "runs" || !strings.HasSuffix(parts[2], ":retry") || r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, codeMethod,
				"仅支持 POST /api/v1/tasks/{taskId}/runs/{runId}:retry")
			return
		}
		handleRetryRun(w, r, service, taskID, strings.TrimSuffix(parts[2], ":retry"))
	default:
		writeError(w, http.StatusNotFound, codeNotFound, "资源不存在")
	}
}

func handleGetTask(w http.ResponseWriter, r *http.Request, service *Service, taskID string) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	task, err := service.GetTask(ctx, scope, taskID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func handleUpdateTask(w http.ResponseWriter, r *http.Request, service *Service, taskID string) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	actor, ok := writeActor(w, r)
	if !ok {
		return
	}
	var payload TaskUpdateInput
	if !decodeJSON(w, r, &payload) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	updated, err := service.UpdateTask(ctx, scope, taskID, actor, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func handleRunTask(w http.ResponseWriter, r *http.Request, service *Service, taskID string) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	actor, ok := writeActor(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	run, err := service.RunTask(ctx, scope, taskID, actor)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func handleRetryRun(w http.ResponseWriter, r *http.Request, service *Service, taskID, runID string) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	actor, ok := writeActor(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	run, err := service.RetryRun(ctx, scope, taskID, runID, actor)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func handleListRuns(w http.ResponseWriter, r *http.Request, service *Service, taskID string) {
	scope, ok := requestScope(w, r)
	if !ok {
		return
	}
	page, pageSize, ok := requestPaging(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	result, err := service.ListRuns(ctx, scope, taskID, r.URL.Query().Get("status"), page, pageSize)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func requestScope(w http.ResponseWriter, r *http.Request) (Scope, bool) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" {
		writeError(w, http.StatusUnprocessableEntity, codeContextRequired, "缺少租户或区域上下文")
		return Scope{}, false
	}
	scope := Scope{TenantID: tenantID, RegionID: regionID}
	if !scope.Valid() {
		writeError(w, http.StatusUnprocessableEntity, codeContextInvalid, "租户或区域上下文格式非法")
		return Scope{}, false
	}
	return scope, true
}

func writeActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	actor := strings.TrimSpace(r.Header.Get(headerUserID))
	if actor == "" || len(actor) > 128 {
		writeError(w, http.StatusUnprocessableEntity, codeContextRequired, "缺少有效的 X-User-Id")
		return "", false
	}
	roles := strings.ToUpper(r.Header.Get(headerRoles))
	allowed := false
	for _, role := range strings.Split(roles, ",") {
		role = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(role), "ROLE_"))
		if role == "ADMIN" || role == "OPERATOR" {
			allowed = true
			break
		}
	}
	if !allowed {
		writeError(w, http.StatusForbidden, codeForbidden, "缺少数据源/采集任务写权限")
		return "", false
	}
	return actor, true
}

func requestPaging(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	page := 1
	pageSize := defaultPageSize
	if raw := strings.TrimSpace(r.URL.Query().Get("page")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "page 必须为大于等于 1 的整数")
			return 0, 0, false
		}
		page = parsed
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("pageSize")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxPageSize {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument,
				"pageSize 必须在 1 到 "+strconv.Itoa(maxPageSize)+" 之间")
			return 0, 0, false
		}
		pageSize = parsed
	}
	return page, pageSize, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxJSONBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文格式非法")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文必须为单个 JSON 对象")
		return false
	}
	return true
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "资源不存在")
	case errors.Is(err, ErrConflict):
		writeError(w, http.StatusConflict, codeConflict, err.Error())
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, codeForbidden, err.Error())
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled):
		writeError(w, http.StatusGatewayTimeout, codeTimeout, "任务执行或查询超时")
	default:
		writeError(w, http.StatusInternalServerError, codeInternal, "数据源或采集任务操作失败")
	}
}
