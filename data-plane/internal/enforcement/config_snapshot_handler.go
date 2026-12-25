package enforcement

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const snapshotRequestTimeout = 5 * time.Second

type configSnapshotCreatePayload struct {
	Label  string `json:"label"`
	Reason string `json:"reason"`
}

type configSnapshotRestorePayload struct {
	Reason string `json:"reason"`
}

// NewConfigSnapshotCreateHandler 返回人工抓取设备配置快照端点：
// POST /api/v1/devices/{deviceIdHash}/config-snapshots。
func NewConfigSnapshotCreateHandler(service *ConfigSnapshotService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeApprovalError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		scope, ok := approvalScope(w, r)
		if !ok {
			return
		}
		if !hasApprovalRole(r.Header.Get(headerRoles)) {
			writeApprovalError(w, http.StatusForbidden, "AUTHZ_403", "缺少配置快照写入权限")
			return
		}
		deviceHash, ok := snapshotDeviceHash(w, r)
		if !ok {
			return
		}
		actor, ok := snapshotActor(w, r)
		if !ok {
			return
		}
		var payload configSnapshotCreatePayload
		if !decodeOptionalSnapshotBody(w, r, &payload) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), snapshotRequestTimeout)
		defer cancel()
		snapshot, err := service.Capture(
			ctx, scope, deviceHash, payload.Label, payload.Reason, actor)
		if err != nil {
			writeSnapshotError(w, err)
			return
		}
		writeApprovalJSON(w, http.StatusCreated, snapshot)
	})
}

// NewConfigSnapshotListHandler 返回设备配置快照列表端点：
// GET /api/v1/devices/{deviceIdHash}/config-snapshots。
func NewConfigSnapshotListHandler(service *ConfigSnapshotService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeApprovalError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET")
			return
		}
		scope, ok := approvalScope(w, r)
		if !ok {
			return
		}
		deviceHash, ok := snapshotDeviceHash(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), snapshotRequestTimeout)
		defer cancel()
		items, err := service.List(ctx, scope, deviceHash)
		if err != nil {
			writeSnapshotError(w, err)
			return
		}
		writeApprovalJSON(w, http.StatusOK, map[string]any{"items": items})
	})
}

// NewConfigSnapshotDiffHandler 返回快照差异比对端点：
// GET /api/v1/devices/{deviceIdHash}/config-snapshots/{snapshotId}/diff?against=current|<snapshotId>。
func NewConfigSnapshotDiffHandler(service *ConfigSnapshotService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeApprovalError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 GET")
			return
		}
		scope, ok := approvalScope(w, r)
		if !ok {
			return
		}
		deviceHash, ok := snapshotDeviceHash(w, r)
		if !ok {
			return
		}
		snapshotID := strings.TrimSpace(r.PathValue("snapshotId"))
		if !validSnapshotID(snapshotID) {
			writeApprovalError(w, http.StatusUnprocessableEntity, "VAL_422", "snapshotId 必须为 snap- 前缀的 16 位十六进制")
			return
		}
		against := strings.TrimSpace(r.URL.Query().Get("against"))
		if against == "" {
			against = "current"
		}
		if against != "current" && !validSnapshotID(against) {
			writeApprovalError(w, http.StatusUnprocessableEntity, "VAL_422", "against 必须为 current 或合法 snapshotId")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), snapshotRequestTimeout)
		defer cancel()
		diff, err := service.Diff(ctx, scope, deviceHash, snapshotID, against)
		if err != nil {
			writeSnapshotError(w, err)
			return
		}
		writeApprovalJSON(w, http.StatusOK, diff)
	})
}

// NewConfigSnapshotRestoreHandler 返回一键恢复端点：
// POST /api/v1/devices/{deviceIdHash}/config-snapshots/{snapshotId}/restore。
func NewConfigSnapshotRestoreHandler(service *ConfigSnapshotService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeApprovalError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		scope, ok := approvalScope(w, r)
		if !ok {
			return
		}
		if !hasApprovalRole(r.Header.Get(headerRoles)) {
			writeApprovalError(w, http.StatusForbidden, "AUTHZ_403", "缺少配置恢复执行权限")
			return
		}
		deviceHash, ok := snapshotDeviceHash(w, r)
		if !ok {
			return
		}
		snapshotID := strings.TrimSpace(r.PathValue("snapshotId"))
		if !validSnapshotID(snapshotID) {
			writeApprovalError(w, http.StatusUnprocessableEntity, "VAL_422", "snapshotId 必须为 snap- 前缀的 16 位十六进制")
			return
		}
		actor, ok := snapshotActor(w, r)
		if !ok {
			return
		}
		var payload configSnapshotRestorePayload
		if !decodeOptionalSnapshotBody(w, r, &payload) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), snapshotRequestTimeout)
		defer cancel()
		result, err := service.Restore(ctx, scope, deviceHash, snapshotID, payload.Reason, actor)
		if err != nil {
			writeSnapshotError(w, err)
			return
		}
		writeApprovalJSON(w, http.StatusOK, result)
	})
}

func snapshotDeviceHash(w http.ResponseWriter, r *http.Request) (string, bool) {
	deviceHash := strings.ToLower(strings.TrimSpace(r.PathValue("deviceIdHash")))
	if len(deviceHash) != 64 || !isHexString(deviceHash) {
		writeApprovalError(w, http.StatusUnprocessableEntity, "VAL_422", "deviceIdHash 必须为 64 位十六进制")
		return "", false
	}
	return deviceHash, true
}

func snapshotActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	actor := strings.TrimSpace(r.Header.Get(headerUserID))
	if actor == "" || len(actor) > 128 {
		writeApprovalError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "缺少有效的 X-User-Id")
		return "", false
	}
	return actor, true
}

func decodeOptionalSnapshotBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil && !errors.Is(err, io.EOF) {
		writeApprovalError(w, http.StatusUnprocessableEntity, "VAL_422", "请求正文必须为合法 JSON")
		return false
	}
	return true
}

func writeSnapshotError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrSnapshotInvalid):
		writeApprovalError(w, http.StatusUnprocessableEntity, "VAL_422", err.Error())
	case errors.Is(err, ErrSnapshotNotFound):
		writeApprovalError(w, http.StatusNotFound, "RES_404", "配置快照不存在")
	case errors.Is(err, ErrSnapshotRestoreFailed):
		writeApprovalError(w, http.StatusConflict, "CONFLICT_409", "恢复后回读校验未通过")
	case errors.Is(err, context.DeadlineExceeded):
		writeApprovalError(w, http.StatusGatewayTimeout, "TIMEOUT_504", "设备配置操作超时")
	case errors.Is(err, ErrSnapshotUpstream):
		writeApprovalError(w, http.StatusServiceUnavailable, "DEP_503", "设备配置读取或下发失败")
	default:
		writeApprovalError(w, http.StatusServiceUnavailable, "DEP_503", "配置快照处理失败")
	}
}

func isHexString(value string) bool {
	for _, ch := range value {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return len(value) > 0
}
