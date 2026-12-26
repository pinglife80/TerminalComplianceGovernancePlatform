package query

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

const codeConflict = "CONFLICT_409"

type deviceMergeBody struct {
	SourceDeviceIDHash string `json:"sourceDeviceIdHash"`
	MergeID            string `json:"mergeId"`
	Reason             string `json:"reason"`
}

// NewDeviceMergeHandler 返回人工合并设备端点（POST /api/v1/devices/{deviceIdHash}/merge）。
func NewDeviceMergeHandler(merger DeviceIdentityMerger) http.Handler {
	return deviceMergeEndpoint(merger, false)
}

// NewDeviceSplitHandler 返回设备拆分端点（POST /api/v1/devices/{deviceIdHash}/split）。
func NewDeviceSplitHandler(merger DeviceIdentityMerger) http.Handler {
	return deviceMergeEndpoint(merger, true)
}

func deviceMergeEndpoint(merger DeviceIdentityMerger, split bool) http.Handler {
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
		targetHash := strings.ToLower(strings.TrimSpace(r.PathValue("deviceIdHash")))
		if !isHex64(targetHash) {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "deviceIdHash 必须为 64 位十六进制")
			return
		}
		var body deviceMergeBody
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文必须为合法 JSON")
			return
		}
		sourceHash := strings.ToLower(strings.TrimSpace(body.SourceDeviceIDHash))
		mergeID := strings.TrimSpace(body.MergeID)
		if split {
			if mergeID == "" && sourceHash == "" {
				writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument,
					"拆分必须提供 sourceDeviceIdHash 或 mergeId")
				return
			}
			if sourceHash != "" && !isHex64(sourceHash) {
				writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "sourceDeviceIdHash 必须为 64 位十六进制")
				return
			}
		} else if !isHex64(sourceHash) {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "sourceDeviceIdHash 必须为 64 位十六进制")
			return
		} else if sourceHash == targetHash {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "目标设备与来源设备不能相同")
			return
		}
		if len([]rune(strings.TrimSpace(body.Reason))) > 512 {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "reason 不能超过 512 字符")
			return
		}
		actor := strings.TrimSpace(r.Header.Get("X-User-Id"))
		if actor == "" {
			actor = "unknown"
		}
		req := DeviceMergeRequest{
			TargetDeviceIDHash: targetHash,
			SourceDeviceIDHash: sourceHash,
			MergeID:            mergeID,
			Reason:             strings.TrimSpace(body.Reason),
			Actor:              actor,
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		var result DeviceMergeResult
		if split {
			result, err = merger.SplitDevice(ctx, scope, req)
		} else {
			result, err = merger.MergeDevice(ctx, scope, req)
		}
		if err != nil {
			writeMergeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
}

// NewDeviceMergeHistoryHandler 返回目标设备的合并/拆分记录（GET /api/v1/devices/{deviceIdHash}/merges）。
func NewDeviceMergeHistoryHandler(merger DeviceIdentityMerger) http.Handler {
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
		targetHash := strings.ToLower(strings.TrimSpace(r.PathValue("deviceIdHash")))
		if !isHex64(targetHash) {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "deviceIdHash 必须为 64 位十六进制")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		items, err := merger.ListDeviceMerges(ctx, scope, targetHash)
		if err != nil {
			writeMergeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
}

func writeMergeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, codeForbidden, "无权访问该设备组数据域")
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "设备或合并记录不存在")
	case errors.Is(err, ErrMergeConflict):
		writeError(w, http.StatusConflict, codeConflict, "设备合并/拆分状态冲突")
	case errors.Is(err, ErrMergeInvalid):
		writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "设备合并/拆分参数非法")
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, codeTimeout, "区域查询超时")
	default:
		writeError(w, http.StatusServiceUnavailable, codeInternal, "区域设备处理失败")
	}
}
