package identity

import (
	"fmt"
	"strings"
)

// ObservationFlags 从标准化事件字段提取设备证明与 NAT 观测标记。
// 支持显式布尔值或 "true"/"1"/"yes" 字符串；字段缺失时返回 false，保持 fail-closed 语义。
func ObservationFlags(fields map[string]any) (deviceAttested, natObserved bool) {
	deviceAttested = truthyField(fields,
		"device.attested", "device.proof", "device.device_attested",
		"auth.device_attested", "security.device_attested", "device_attested")
	natObserved = truthyField(fields,
		"network.nat_observed", "network.nat", "nat.observed",
		"source.nat_observed", "network.nat_detected", "nat_observed")
	return deviceAttested, natObserved
}

func truthyField(fields map[string]any, paths ...string) bool {
	if len(fields) == 0 {
		return false
	}
	for _, path := range paths {
		if value, ok := fields[path]; ok && truthy(value) {
			return true
		}
		if value, ok := lookupNested(fields, strings.Split(path, ".")); ok && truthy(value) {
			return true
		}
	}
	return false
}

func lookupNested(fields map[string]any, parts []string) (any, bool) {
	var current any = fields
	for _, part := range parts {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		next, exists := object[part]
		if !exists {
			return nil, false
		}
		current = next
	}
	return current, true
}

func truthy(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "true", "1", "yes", "on", "attested", "observed":
			return true
		default:
			return false
		}
	case fmt.Stringer:
		return truthy(typed.String())
	default:
		return false
	}
}
