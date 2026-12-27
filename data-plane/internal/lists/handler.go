package lists

import (
	"context"
	"encoding/hex"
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
	codeConflict        = "CONFLICT_409"
	codeMethod          = "VAL_405"
	codeInternal        = "DEP_503"
	codeTimeout         = "TIMEOUT_504"

	maxJSONBodyBytes   = 1 << 20
	maxImportBodyBytes = 32 << 20
	requestTimeout     = 10 * time.Second
)

// NewHandler 返回名单 API 的统一路由处理器。
// 路由遵循设计文档 §6.2 与 contracts/openapi/lists.yaml。
func NewHandler(service *Service) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/lists", NewListsHandler(service, true))
	mux.Handle("POST /api/v1/lists", NewListsHandler(service, false))
	mux.Handle("POST /api/v1/lists:reclaim", NewReclaimHandler(service))
	mux.Handle("GET /api/v1/lists/{listId}", NewListHandler(service))
	mux.Handle("PUT /api/v1/lists/{listId}", NewUpdateListHandler(service))
	mux.Handle("DELETE /api/v1/lists/{listId}", NewDisableListHandler(service))
	mux.Handle("GET /api/v1/lists/{listId}/entries", NewListEntriesHandler(service))
	mux.Handle("GET /api/v1/lists/{listId}/export", NewExportEntriesHandler(service))
	mux.Handle("POST /api/v1/lists/{listId}/entries:batch", NewBatchEntriesHandler(service))
	mux.Handle("POST /api/v1/lists/{listId}/entries:import", NewImportEntriesHandler(service))
	mux.Handle("POST /api/v1/lists/{listId}/entries:unblock", NewUnblockEntryHandler(service))
	mux.Handle("POST /api/v1/lists/{listId}/entries:revoke", NewRevokeEntriesHandler(service))
	mux.Handle("POST /api/v1/lists/{listId}/dek:rotate", NewRotateDEKHandler(service))
	return mux
}

// NewListsHandler 处理名单列表与创建。readOnly 为 true 时仅处理 GET。
func NewListsHandler(service *Service, readOnly bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			handleListLists(w, r, service)
			return
		}
		if r.Method == http.MethodPost && !readOnly {
			handleCreateList(w, r, service)
			return
		}
		writeListError(w, http.StatusMethodNotAllowed, codeMethod, "不支持的请求方法")
	})
}

// NewListHandler 返回单名单详情处理器 GET /api/v1/lists/{listId}。
func NewListHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeListError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 GET")
			return
		}
		scope, ok := listScope(w, r)
		if !ok {
			return
		}
		listID, ok := listIDFromPath(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		list, err := service.GetList(ctx, scope, listID)
		if err != nil {
			writeServiceError(w, err, "名单不存在")
			return
		}
		writeListJSON(w, http.StatusOK, newListResponse(list))
	})
}

// NewDisableListHandler 返回名单停用处理器 DELETE /api/v1/lists/{listId}（G2-18，软删除语义）。
func NewDisableListHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			writeListError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 DELETE")
			return
		}
		scope, ok := listScope(w, r)
		if !ok {
			return
		}
		actor, ok := listWriteActor(w, r)
		if !ok {
			return
		}
		listID, ok := listIDFromPath(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		list, err := service.DisableList(ctx, scope, actor, listID)
		if err != nil {
			writeServiceError(w, err, "名单不存在")
			return
		}
		writeListJSON(w, http.StatusOK, newListResponse(list))
	})
}

// NewUpdateListHandler 返回名单更新处理器 PUT /api/v1/lists/{listId}（G2-18）。
func NewUpdateListHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			writeListError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 PUT")
			return
		}
		scope, ok := listScope(w, r)
		if !ok {
			return
		}
		actor, ok := listWriteActor(w, r)
		if !ok {
			return
		}
		listID, ok := listIDFromPath(w, r)
		if !ok {
			return
		}
		var payload createListPayload
		if !decodeListJSON(w, r, maxJSONBodyBytes, &payload) {
			return
		}
		if payload.Name == nil || strings.TrimSpace(*payload.Name) == "" {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "name 为必填字段")
			return
		}
		effectiveFrom, err := parseOptionalTime(payload.EffectiveFrom, "effectiveFrom")
		if err != nil {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
			return
		}
		effectiveUntil, err := parseOptionalTime(payload.EffectiveUntil, "effectiveUntil")
		if err != nil {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
			return
		}
		expireAt, err := parseOptionalTime(payload.ExpireAt, "expireAt")
		if err != nil {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		list, err := service.UpdateList(ctx, scope, actor, listID, UpdateListInput{
			Name: strings.TrimSpace(*payload.Name), Description: stringValue(payload.Description),
			Source: stringValue(payload.Source), EffectiveFrom: effectiveFrom,
			EffectiveUntil: effectiveUntil, ExpireAt: expireAt,
		})
		if err != nil {
			writeServiceError(w, err, "名单不存在")
			return
		}
		writeListJSON(w, http.StatusOK, newListResponse(list))
	})
}

// NewListEntriesHandler 返回条目分页处理器 GET /api/v1/lists/{listId}/entries。
func NewListEntriesHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeListError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 GET")
			return
		}
		scope, ok := listScope(w, r)
		if !ok {
			return
		}
		listID, ok := listIDFromPath(w, r)
		if !ok {
			return
		}
		paging, ok := listPaging(w, r)
		if !ok {
			return
		}
		state := EntryState(strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("state"))))
		if state != "" && !state.Valid() {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "state 取值非法")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		page, err := service.ListEntries(ctx, scope, listID, state, paging)
		if err != nil {
			writeServiceError(w, err, "名单不存在")
			return
		}
		writeListJSON(w, http.StatusOK, newEntryPageResponse(page))
	})
}

// NewBatchEntriesHandler 返回批量写入处理器 POST /api/v1/lists/{listId}/entries:batch。
func NewBatchEntriesHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeListError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 POST")
			return
		}
		scope, ok := listScope(w, r)
		if !ok {
			return
		}
		actor, ok := listWriteActor(w, r)
		if !ok {
			return
		}
		listID, ok := listIDFromPath(w, r)
		if !ok {
			return
		}
		var payload batchEntriesPayload
		if !decodeListJSON(w, r, maxJSONBodyBytes, &payload) {
			return
		}
		entries, ok := payload.toInputs(w)
		if !ok {
			return
		}
		mode := ImportMode("")
		if payload.Mode != nil {
			mode = ImportMode(strings.ToUpper(strings.TrimSpace(*payload.Mode)))
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		result, err := service.AddEntries(ctx, scope, actor, BatchRequest{
			ListID: listID, Mode: mode, Entries: entries,
		})
		if err != nil {
			writeServiceError(w, err, "名单不存在")
			return
		}
		writeListJSON(w, http.StatusOK, newBatchResponse(result))
	})
}

// NewImportEntriesHandler 返回批量导入处理器 POST /api/v1/lists/{listId}/entries:import。
func NewImportEntriesHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeListError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 POST")
			return
		}
		scope, ok := listScope(w, r)
		if !ok {
			return
		}
		actor, ok := listWriteActor(w, r)
		if !ok {
			return
		}
		listID, ok := listIDFromPath(w, r)
		if !ok {
			return
		}
		var payload importPayload
		if !decodeListJSON(w, r, maxImportBodyBytes, &payload) {
			return
		}
		if payload.Format == nil || strings.TrimSpace(*payload.Format) == "" {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "format 为必填字段")
			return
		}
		format, err := ParseImportFormat(*payload.Format)
		if err != nil {
			writeServiceError(w, err, "")
			return
		}
		if payload.Content == nil || strings.TrimSpace(*payload.Content) == "" {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "content 为必填字段")
			return
		}
		mode := ImportMode("")
		if payload.Mode != nil {
			mode = ImportMode(strings.ToUpper(strings.TrimSpace(*payload.Mode)))
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		report, err := service.Import(ctx, scope, actor, ImportRequest{
			ListID: listID, Format: format, Mode: mode, Content: *payload.Content,
		})
		if err != nil {
			writeServiceError(w, err, "名单不存在")
			return
		}
		writeListJSON(w, http.StatusOK, newImportReportResponse(report))
	})
}

// NewUnblockEntryHandler 返回动态解封处理器 POST /api/v1/lists/{listId}/entries:unblock。
func NewUnblockEntryHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeListError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 POST")
			return
		}
		scope, ok := listScope(w, r)
		if !ok {
			return
		}
		actor, ok := listWriteActor(w, r)
		if !ok {
			return
		}
		listID, ok := listIDFromPath(w, r)
		if !ok {
			return
		}
		var payload unblockPayload
		if !decodeListJSON(w, r, maxJSONBodyBytes, &payload) {
			return
		}
		if payload.Reason == nil || strings.TrimSpace(*payload.Reason) == "" {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "reason 为必填字段")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		result, err := service.UnblockEntry(ctx, scope, actor, UnblockRequest{
			ListID: listID, EntryID: stringValue(payload.EntryID),
			Value: stringValue(payload.Value), Reason: *payload.Reason,
		})
		if err != nil {
			writeServiceError(w, err, "名单或条目不存在")
			return
		}
		writeListJSON(w, http.StatusOK, newUnblockResponse(result))
	})
}

// NewRevokeEntriesHandler 返回名单条目批量撤销处理器 POST /api/v1/lists/{listId}/entries:revoke。
func NewRevokeEntriesHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeListError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 POST")
			return
		}
		scope, ok := listScope(w, r)
		if !ok {
			return
		}
		actor, ok := listWriteActor(w, r)
		if !ok {
			return
		}
		listID, ok := listIDFromPath(w, r)
		if !ok {
			return
		}
		var payload revokeEntriesPayload
		if !decodeListJSON(w, r, maxJSONBodyBytes, &payload) {
			return
		}
		if payload.Reason == nil || strings.TrimSpace(*payload.Reason) == "" {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "reason 为必填字段")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		result, err := service.RevokeEntries(ctx, scope, actor, RevokeRequest{
			ListID: listID, EntryIDs: payload.EntryIDs,
			All: payload.All != nil && *payload.All, Reason: *payload.Reason,
		})
		if err != nil {
			writeServiceError(w, err, "名单不存在")
			return
		}
		writeListJSON(w, http.StatusOK, newRevokeResponse(result))
	})
}

// NewRotateDEKHandler 返回 DEK 轮换处理器 POST /api/v1/lists/{listId}/dek:rotate。
func NewRotateDEKHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeListError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 POST")
			return
		}
		scope, ok := listScope(w, r)
		if !ok {
			return
		}
		actor, ok := listWriteActor(w, r)
		if !ok {
			return
		}
		listID, ok := listIDFromPath(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		result, err := service.RotateDEK(ctx, scope, actor, listID)
		if err != nil {
			writeServiceError(w, err, "名单不存在")
			return
		}
		writeListJSON(w, http.StatusOK, newRotateResponse(result))
	})
}

// NewReclaimHandler 返回到期回收处理器 POST /api/v1/lists:reclaim。
func NewReclaimHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeListError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 POST")
			return
		}
		scope, ok := listScope(w, r)
		if !ok {
			return
		}
		actor, ok := listWriteActor(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		result, err := service.ReclaimExpired(ctx, scope, actor)
		if err != nil {
			writeServiceError(w, err, "")
			return
		}
		writeListJSON(w, http.StatusOK, newReclaimResponse(result))
	})
}

func handleListLists(w http.ResponseWriter, r *http.Request, service *Service) {
	scope, ok := listScope(w, r)
	if !ok {
		return
	}
	paging, ok := listPaging(w, r)
	if !ok {
		return
	}
	filter := ListFilter{
		State: ListState(strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("state")))),
		Name:  strings.TrimSpace(r.URL.Query().Get("name")),
	}
	if filter.State != "" && !filter.State.Valid() {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "state 取值非法")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	page, err := service.ListLists(ctx, scope, filter, paging)
	if err != nil {
		writeServiceError(w, err, "")
		return
	}
	writeListJSON(w, http.StatusOK, newListPageResponse(page))
}

func handleCreateList(w http.ResponseWriter, r *http.Request, service *Service) {
	scope, ok := listScope(w, r)
	if !ok {
		return
	}
	actor, ok := listWriteActor(w, r)
	if !ok {
		return
	}
	var payload createListPayload
	if !decodeListJSON(w, r, maxJSONBodyBytes, &payload) {
		return
	}
	if payload.Name == nil || strings.TrimSpace(*payload.Name) == "" {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "name 为必填字段")
		return
	}
	if payload.MatchType == nil || strings.TrimSpace(*payload.MatchType) == "" {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "matchType 为必填字段")
		return
	}
	matchType, ok := ParseMatchType(*payload.MatchType)
	if !ok {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "matchType 必须为 EXACT、WILDCARD、REGEX 或 CIDR")
		return
	}
	targetRegions, valid := validateTargetRegionsPayload(payload.TargetRegions)
	if !valid {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "targetRegions 必须为 UUID 列表且不能重复")
		return
	}
	effectiveFrom, err := parseOptionalTime(payload.EffectiveFrom, "effectiveFrom")
	if err != nil {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
		return
	}
	effectiveUntil, err := parseOptionalTime(payload.EffectiveUntil, "effectiveUntil")
	if err != nil {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
		return
	}
	expireAt, err := parseOptionalTime(payload.ExpireAt, "expireAt")
	if err != nil {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
		return
	}
	input := CreateListInput{
		Name: strings.TrimSpace(*payload.Name), MatchType: matchType,
		TargetRegions: targetRegions, Source: stringValue(payload.Source),
		Description: stringValue(payload.Description), EffectiveFrom: effectiveFrom,
		EffectiveUntil: effectiveUntil, ExpireAt: expireAt,
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	list, err := service.CreateList(ctx, scope, actor, input)
	if err != nil {
		writeServiceError(w, err, "")
		return
	}
	writeListJSON(w, http.StatusCreated, newListResponse(list))
}

func listScope(w http.ResponseWriter, r *http.Request) (Scope, bool) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" {
		writeListError(w, http.StatusUnprocessableEntity, codeContextRequired, "缺少租户或区域上下文")
		return Scope{}, false
	}
	if !validListUUID(tenantID) || !validListUUID(regionID) {
		writeListError(w, http.StatusUnprocessableEntity, codeContextInvalid, "租户或区域上下文格式非法")
		return Scope{}, false
	}
	return Scope{TenantID: tenantID, RegionID: regionID}, true
}

func listWriteActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	actor := strings.TrimSpace(r.Header.Get(headerUserID))
	if actor == "" || len(actor) > 128 {
		writeListError(w, http.StatusUnprocessableEntity, codeContextRequired, "缺少有效的 X-User-Id")
		return "", false
	}
	if !hasListWriteRole(r.Header.Get(headerRoles)) {
		writeListError(w, http.StatusForbidden, codeForbidden, "缺少名单写权限")
		return "", false
	}
	return actor, true
}

func hasListWriteRole(raw string) bool {
	for _, role := range strings.Split(raw, ",") {
		normalized := strings.ToUpper(strings.TrimSpace(role))
		normalized = strings.TrimPrefix(normalized, "ROLE_")
		if normalized == "ADMIN" || normalized == "OPERATOR" {
			return true
		}
	}
	return false
}

func validListUUID(value string) bool {
	var id pgtype.UUID
	return id.Scan(value) == nil
}

func listIDFromPath(w http.ResponseWriter, r *http.Request) (string, bool) {
	listID := strings.TrimSpace(r.PathValue("listId"))
	if listID == "" || len(listID) > 128 || strings.ContainsAny(listID, "/ ") {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "listId 长度必须在 1 到 128 之间")
		return "", false
	}
	return listID, true
}

func listPaging(w http.ResponseWriter, r *http.Request) (Paging, bool) {
	page, err := intListQuery(r, "page", 1)
	if err != nil || page < 1 {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "page 必须为大于等于 1 的整数")
		return Paging{}, false
	}
	pageSize, err := intListQuery(r, "pageSize", defaultPageSize)
	if err != nil || pageSize < 1 || pageSize > maxPageSize {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, fmt.Sprintf("pageSize 必须在 1 到 %d 之间", maxPageSize))
		return Paging{}, false
	}
	return Paging{Page: page, PageSize: pageSize}, true
}

func intListQuery(r *http.Request, name string, fallback int) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return fallback, nil
	}
	return strconv.Atoi(raw)
}

func decodeListJSON(w http.ResponseWriter, r *http.Request, limit int64, target any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文格式非法")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文只能包含单个 JSON 对象")
		return false
	}
	return true
}

func parseOptionalTime(raw *string, field string) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*raw))
	if err != nil {
		return nil, fmt.Errorf("%s 必须为 RFC3339 时间", field)
	}
	utc := parsed.UTC()
	return &utc, nil
}

func validateTargetRegionsPayload(raw []string) ([]string, bool) {
	if len(raw) == 0 {
		return nil, true
	}
	seen := make(map[string]bool, len(raw))
	result := make([]string, 0, len(raw))
	for _, value := range raw {
		region := strings.TrimSpace(value)
		if !validListUUID(region) || seen[region] {
			return nil, false
		}
		seen[region] = true
		result = append(result, region)
	}
	return result, true
}

func writeServiceError(w http.ResponseWriter, err error, notFoundMessage string) {
	switch {
	case errors.Is(err, ErrNotFound):
		if notFoundMessage == "" {
			notFoundMessage = "名单不存在"
		}
		writeListError(w, http.StatusNotFound, codeNotFound, notFoundMessage)
	case errors.Is(err, ErrOutOfScope):
		writeListError(w, http.StatusForbidden, codeForbidden, "当前区域不在名单作用域内或无权操作")
	case errors.Is(err, ErrConflict):
		message := strings.TrimPrefix(err.Error(), ErrConflict.Error()+": ")
		if message == "" || message == err.Error() {
			message = "名单或条目冲突"
		}
		writeListError(w, http.StatusConflict, codeConflict, message)
	case errors.Is(err, ErrValidation):
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, validationReason(err))
	case errors.Is(err, context.DeadlineExceeded):
		writeListError(w, http.StatusGatewayTimeout, codeTimeout, "名单处理超时")
	default:
		writeListError(w, http.StatusServiceUnavailable, codeInternal, "名单服务暂不可用")
	}
}

type listErrorDetail struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

type listErrorBody struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Details   []listErrorDetail `json:"details"`
	TraceID   string            `json:"traceId"`
	Retryable bool              `json:"retryable"`
}

func writeListError(w http.ResponseWriter, status int, code, message string) {
	writeListJSON(w, status, listErrorBody{
		Code: code, Message: message, Details: []listErrorDetail{}, TraceID: "",
		Retryable: status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
	})
}

func writeListJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

type createListPayload struct {
	Name           *string  `json:"name"`
	MatchType      *string  `json:"matchType"`
	TargetRegions  []string `json:"targetRegions"`
	Source         *string  `json:"source"`
	Description    *string  `json:"description"`
	EffectiveFrom  *string  `json:"effectiveFrom"`
	EffectiveUntil *string  `json:"effectiveUntil"`
	ExpireAt       *string  `json:"expireAt"`
}

type batchEntryPayload struct {
	MatchType      *string `json:"matchType"`
	Value          *string `json:"value"`
	Source         *string `json:"source"`
	Reason         *string `json:"reason"`
	ExpireAt       *string `json:"expireAt"`
	EffectiveFrom  *string `json:"effectiveFrom"`
	EffectiveUntil *string `json:"effectiveUntil"`
}

type batchEntriesPayload struct {
	Mode    *string             `json:"mode"`
	Entries []batchEntryPayload `json:"entries"`
}

func (p batchEntriesPayload) toInputs(w http.ResponseWriter) ([]EntryInput, bool) {
	if len(p.Entries) == 0 {
		writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "entries 不能为空")
		return nil, false
	}
	inputs := make([]EntryInput, 0, len(p.Entries))
	for i, raw := range p.Entries {
		expireAt, err := parseOptionalTime(raw.ExpireAt, fmt.Sprintf("entries[%d].expireAt", i))
		if err != nil {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
			return nil, false
		}
		effectiveFrom, err := parseOptionalTime(raw.EffectiveFrom, fmt.Sprintf("entries[%d].effectiveFrom", i))
		if err != nil {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
			return nil, false
		}
		effectiveUntil, err := parseOptionalTime(raw.EffectiveUntil, fmt.Sprintf("entries[%d].effectiveUntil", i))
		if err != nil {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, err.Error())
			return nil, false
		}
		matchType := MatchType("")
		if raw.MatchType != nil {
			matchType = MatchType(strings.ToUpper(strings.TrimSpace(*raw.MatchType)))
		}
		inputs = append(inputs, EntryInput{
			MatchType: matchType, Value: stringValue(raw.Value), Source: stringValue(raw.Source),
			Reason: stringValue(raw.Reason), ExpireAt: expireAt,
			EffectiveFrom: effectiveFrom, EffectiveUntil: effectiveUntil,
		})
	}
	return inputs, true
}

type importPayload struct {
	Format  *string `json:"format"`
	Mode    *string `json:"mode"`
	Content *string `json:"content"`
}

type unblockPayload struct {
	EntryID *string `json:"entryId"`
	Value   *string `json:"value"`
	Reason  *string `json:"reason"`
}

type revokeEntriesPayload struct {
	EntryIDs []string `json:"entryIds"`
	All      *bool    `json:"all"`
	Reason   *string  `json:"reason"`
}

type listResponse struct {
	ListID            string     `json:"listId"`
	TenantID          string     `json:"tenantId"`
	RegionID          string     `json:"regionId"`
	Name              string     `json:"name"`
	MatchType         string     `json:"matchType"`
	TargetRegions     []string   `json:"targetRegions"`
	State             string     `json:"state"`
	Source            string     `json:"source"`
	Description       string     `json:"description"`
	EffectiveFrom     *time.Time `json:"effectiveFrom"`
	EffectiveUntil    *time.Time `json:"effectiveUntil"`
	ExpireAt          *time.Time `json:"expireAt"`
	Version           int64      `json:"version"`
	CurrentDEKVersion int        `json:"currentDekVersion"`
	CreatedBy         string     `json:"createdBy"`
	UpdatedBy         string     `json:"updatedBy"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

func newListResponse(list List) listResponse {
	targets := append([]string(nil), list.TargetRegions...)
	if targets == nil {
		targets = []string{}
	}
	return listResponse{
		ListID: list.ID, TenantID: list.TenantID, RegionID: list.RegionID,
		Name: list.Name, MatchType: string(list.MatchType), TargetRegions: targets,
		State: string(list.State), Source: list.Source, Description: list.Description,
		EffectiveFrom: copyTime(list.EffectiveFrom), EffectiveUntil: copyTime(list.EffectiveUntil),
		ExpireAt: copyTime(list.ExpireAt), Version: list.Version,
		CurrentDEKVersion: list.CurrentDEKVersion, CreatedBy: list.CreatedBy,
		UpdatedBy: list.UpdatedBy, CreatedAt: list.CreatedAt, UpdatedAt: list.UpdatedAt,
	}
}

type listPageResponse struct {
	Items    []listResponse `json:"items"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
	Total    int            `json:"total"`
}

func newListPageResponse(page Page[List]) listPageResponse {
	items := make([]listResponse, 0, len(page.Items))
	for _, list := range page.Items {
		items = append(items, newListResponse(list))
	}
	return listPageResponse{Items: items, Page: page.Page, PageSize: page.PageSize, Total: page.Total}
}

type entryResponse struct {
	EntryID        string     `json:"entryId"`
	ListID         string     `json:"listId"`
	TenantID       string     `json:"tenantId"`
	RegionID       string     `json:"regionId"`
	MatchType      string     `json:"matchType"`
	ValueMasked    string     `json:"valueMasked"`
	ValueHMAC      string     `json:"valueHmac"`
	Source         string     `json:"source"`
	State          string     `json:"state"`
	Reason         string     `json:"reason"`
	ExpireAt       *time.Time `json:"expireAt"`
	EffectiveFrom  *time.Time `json:"effectiveFrom"`
	EffectiveUntil *time.Time `json:"effectiveUntil"`
	ListVersion    int64      `json:"listVersion"`
	DEKVersion     int        `json:"dekVersion"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	ExpiredAt      *time.Time `json:"expiredAt"`
}

func newEntryResponse(entry Entry) entryResponse {
	return entryResponse{
		EntryID: entry.ID, ListID: entry.ListID, TenantID: entry.TenantID,
		RegionID: entry.RegionID, MatchType: string(entry.MatchType),
		ValueMasked: "***", ValueHMAC: hex.EncodeToString(entry.ValueHMAC),
		Source: entry.Source, State: string(entry.State), Reason: entry.Reason,
		ExpireAt: copyTime(entry.ExpireAt), EffectiveFrom: copyTime(entry.EffectiveFrom),
		EffectiveUntil: copyTime(entry.EffectiveUntil), ListVersion: entry.ListVersion,
		DEKVersion: entry.DEKVersion, CreatedAt: entry.CreatedAt, UpdatedAt: entry.UpdatedAt,
		ExpiredAt: copyTime(entry.ExpiredAt),
	}
}

type entryPageResponse struct {
	Items    []entryResponse `json:"items"`
	Page     int             `json:"page"`
	PageSize int             `json:"pageSize"`
	Total    int             `json:"total"`
}

func newEntryPageResponse(page Page[Entry]) entryPageResponse {
	items := make([]entryResponse, 0, len(page.Items))
	for _, entry := range page.Items {
		items = append(items, newEntryResponse(entry))
	}
	return entryPageResponse{Items: items, Page: page.Page, PageSize: page.PageSize, Total: page.Total}
}

type batchResponse struct {
	ListID      string     `json:"listId"`
	Mode        string     `json:"mode"`
	Version     int64      `json:"version"`
	Total       int        `json:"total"`
	Created     int        `json:"created"`
	Updated     int        `json:"updated"`
	Skipped     int        `json:"skipped"`
	Failed      int        `json:"failed"`
	Errors      []RowError `json:"errors"`
	ProcessedAt time.Time  `json:"processedAt"`
}

func newBatchResponse(result BatchResult) batchResponse {
	errs := result.Errors
	if errs == nil {
		errs = []RowError{}
	}
	return batchResponse{
		ListID: result.ListID, Mode: string(result.Mode), Version: result.Version,
		Total: result.Total, Created: result.Created, Updated: result.Updated,
		Skipped: result.Skipped, Failed: result.Failed, Errors: errs,
		ProcessedAt: result.ProcessedAt,
	}
}

type importReportResponse struct {
	ReportID    string     `json:"reportId"`
	TenantID    string     `json:"tenantId"`
	RegionID    string     `json:"regionId"`
	ListID      string     `json:"listId"`
	Format      string     `json:"format"`
	Mode        string     `json:"mode"`
	Total       int        `json:"total"`
	Created     int        `json:"created"`
	Updated     int        `json:"updated"`
	Skipped     int        `json:"skipped"`
	Failed      int        `json:"failed"`
	Errors      []RowError `json:"errors"`
	ImportedBy  string     `json:"importedBy"`
	ImportedAt  time.Time  `json:"importedAt"`
	ListVersion int64      `json:"listVersion"`
}

func newImportReportResponse(report ImportReport) importReportResponse {
	errs := report.Errors
	if errs == nil {
		errs = []RowError{}
	}
	return importReportResponse{
		ReportID: report.ReportID, TenantID: report.TenantID, RegionID: report.RegionID,
		ListID: report.ListID, Format: string(report.Format), Mode: string(report.Mode),
		Total: report.Total, Created: report.Created, Updated: report.Updated,
		Skipped: report.Skipped, Failed: report.Failed, Errors: errs,
		ImportedBy: report.ImportedBy, ImportedAt: report.ImportedAt,
		ListVersion: report.ListVersion,
	}
}

type unblockResponse struct {
	ListID  string `json:"listId"`
	EntryID string `json:"entryId"`
	Updated int    `json:"updated"`
	State   string `json:"state"`
	Reason  string `json:"reason"`
	Version int64  `json:"version"`
}

func newUnblockResponse(result UnblockResult) unblockResponse {
	return unblockResponse{
		ListID: result.ListID, EntryID: result.EntryID, Updated: result.Updated,
		State: string(result.State), Reason: result.Reason, Version: result.Version,
	}
}

type revokeResponse struct {
	ListID    string    `json:"listId"`
	Mode      string    `json:"mode"`
	Requested int       `json:"requested"`
	Revoked   int       `json:"revoked"`
	Version   int64     `json:"version"`
	Reason    string    `json:"reason"`
	RevokedAt time.Time `json:"revokedAt"`
}

func newRevokeResponse(result RevokeResult) revokeResponse {
	return revokeResponse{
		ListID: result.ListID, Mode: result.Mode, Requested: result.Requested,
		Revoked: result.Revoked, Version: result.Version,
		Reason: result.Reason, RevokedAt: result.RevokedAt,
	}
}

type rotateResponse struct {
	ListID      string    `json:"listId"`
	DEKVersion  int       `json:"dekVersion"`
	ListVersion int64     `json:"listVersion"`
	Regions     []string  `json:"regions"`
	RotatedAt   time.Time `json:"rotatedAt"`
}

func newRotateResponse(result RotateResult) rotateResponse {
	regions := append([]string(nil), result.Regions...)
	if regions == nil {
		regions = []string{}
	}
	return rotateResponse{
		ListID: result.ListID, DEKVersion: result.DEKVersion,
		ListVersion: result.ListVersion, Regions: regions, RotatedAt: result.RotatedAt,
	}
}

type reclaimResponse struct {
	ExpiredEntries int       `json:"expiredEntries"`
	ExpiredLists   int       `json:"expiredLists"`
	ListIDs        []string  `json:"listIds"`
	ExecutedAt     time.Time `json:"executedAt"`
}

func newReclaimResponse(result ReclaimResult) reclaimResponse {
	listIDs := append([]string(nil), result.ListIDs...)
	if listIDs == nil {
		listIDs = []string{}
	}
	return reclaimResponse{
		ExpiredEntries: result.ExpiredEntries, ExpiredLists: result.ExpiredLists,
		ListIDs: listIDs, ExecutedAt: result.ExecutedAt,
	}
}
