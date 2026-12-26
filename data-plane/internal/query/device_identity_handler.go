package query

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// NewDeviceIdentityHistoryHandler 返回设备绑定历史只读端点：
// GET /api/v1/devices/{deviceIdHash}/identities（FR-IDN-04）。
func NewDeviceIdentityHistoryHandler(lister DeviceIdentityHistoryLister) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, err := scopeFromRequest(r)
		if err != nil {
			code := codeContextRequired
			if errors.Is(err, errContextInvalid) {
				code = codeContextInvalid
			}
			writeError(w, http.StatusUnprocessableEntity, code, err.Error())
			return
		}
		deviceHash := strings.ToLower(strings.TrimSpace(r.PathValue("deviceIdHash")))
		if !isHex64(deviceHash) {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "deviceIdHash 必须为 64 位十六进制")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		items, err := lister.ListDeviceIdentityHistory(ctx, scope, deviceHash, 200)
		if err != nil {
			switch {
			case errors.Is(err, ErrForbidden):
				writeError(w, http.StatusForbidden, codeForbidden, "无权访问该设备组数据域")
			case errors.Is(err, ErrNotFound):
				writeError(w, http.StatusNotFound, codeNotFound, "设备不存在")
			case errors.Is(err, ErrMergeConflict):
				writeError(w, http.StatusConflict, codeConflict, "设备摘要匹配多个设备，请先人工确认")
			case errors.Is(err, context.DeadlineExceeded):
				writeError(w, http.StatusGatewayTimeout, codeTimeout, "设备绑定历史查询超时")
			default:
				writeError(w, http.StatusServiceUnavailable, codeInternal, "设备绑定历史查询失败")
			}
			return
		}
		if items == nil {
			items = []DeviceIdentityBinding{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
}
