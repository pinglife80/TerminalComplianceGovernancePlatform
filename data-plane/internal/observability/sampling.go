package observability

import (
	"encoding/binary"
	"hash/fnv"
	"strings"
)

// TraceSampleRate 是正常请求的采样比例分母：1 表示 1% 采样。
const TraceSampleRate = 100

// ShouldSample 对正常请求按 trace_id 稳定分桶 1% 采样；错误与慢请求始终采样。
// 使用确定性哈希保证同一 trace 在多次判定中结果一致，避免链路断裂。
func ShouldSample(traceID string, isError, slow bool) bool {
	if isError || slow {
		return true
	}
	trimmed := strings.ToLower(strings.TrimSpace(traceID))
	if trimmed == "" {
		return false
	}
	digest := fnv.New64a()
	_, _ = digest.Write([]byte(trimmed))
	return binary.BigEndian.Uint64(digest.Sum(nil))%TraceSampleRate == 0
}
