package pipeline

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"github.com/tcgp/data-plane/internal/fingerprint"
	"github.com/tcgp/data-plane/internal/ingest"
)

// deviceProfile 是设备画像属性（系统设计 §5.3）：厂商、型号、操作系统类型/版本与开放端口。
// 所有字段仅来自事件显式字段与指纹分类结果，不包含身份 L3 明文。
type deviceProfile struct {
	Vendor    string
	Model     string
	OSType    string
	OSVersion string
	OpenPorts string // JSON 数组字符串；空字符串表示本次未观测到开放端口
}

func extractDeviceProfile(
	event ingest.NormalizedEvent, classification *fingerprint.Classification,
) deviceProfile {
	profile := deviceProfile{
		Vendor:    truncateText(profileField(event.Fields, "device.vendor", "vendor"), 128),
		Model:     truncateText(profileField(event.Fields, "device.model", "model"), 128),
		OSType:    truncateText(profileField(event.Fields, "device.os_type", "os_type", "device.os.type", "os.type"), 64),
		OSVersion: truncateText(profileField(event.Fields, "device.os_version", "os_version", "device.os.version", "os.version"), 64),
	}
	if classification != nil {
		if value := strings.TrimSpace(classification.Vendor); value != "" {
			profile.Vendor = truncateText(value, 128)
		}
		if value := strings.TrimSpace(classification.Model); value != "" {
			profile.Model = truncateText(value, 128)
		}
		if value := strings.TrimSpace(classification.OSType); value != "" {
			profile.OSType = truncateText(value, 64)
		}
	}
	ports := parseOpenPorts(firstProfileValue(event.Fields,
		"device.open_ports", "open_ports", "device.ports", "ports"))
	if len(ports) > 0 {
		if encoded, err := json.Marshal(ports); err == nil {
			profile.OpenPorts = string(encoded)
		}
	}
	return profile
}

func firstProfileValue(fields map[string]any, keys ...string) any {
	for _, key := range keys {
		if value, ok := fields[key]; ok && value != nil {
			return value
		}
	}
	return nil
}

func profileField(fields map[string]any, keys ...string) string {
	return profileText(firstProfileValue(fields, keys...))
}

func profileText(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return strings.TrimSpace(typed.String())
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	default:
		return ""
	}
}

func parseOpenPorts(value any) []int {
	seen := map[int]bool{}
	var add func(any)
	add = func(raw any) {
		switch typed := raw.(type) {
		case []any:
			for _, item := range typed {
				add(item)
			}
		case []int:
			for _, item := range typed {
				add(item)
			}
		case []string:
			for _, item := range typed {
				add(item)
			}
		case string:
			text := strings.TrimSpace(typed)
			if text == "" {
				return
			}
			if strings.HasPrefix(text, "[") {
				var decoded []any
				if err := json.Unmarshal([]byte(text), &decoded); err == nil {
					add(decoded)
					return
				}
			}
			for _, part := range strings.FieldsFunc(text, func(char rune) bool {
				return char == ',' || char == ';' || char == ' ' || char == '\t' || char == '\n'
			}) {
				if port, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
					add(port)
				}
			}
		case json.Number:
			if parsed, err := typed.Int64(); err == nil {
				add(int(parsed))
			}
		case float64:
			if typed == float64(int64(typed)) {
				add(int(typed))
			}
		case int, int32, int64, uint, uint16, uint32, uint64:
			port := profileInt(typed)
			if port >= 0 && port <= 65535 && !seen[port] {
				seen[port] = true
			}
		}
	}
	add(value)
	ports := make([]int, 0, len(seen))
	for port := range seen {
		ports = append(ports, port)
	}
	sort.Ints(ports)
	if len(ports) > 256 {
		ports = ports[:256]
	}
	return ports
}

func profileInt(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int32:
		return int(typed)
	case int64:
		return int(typed)
	case uint:
		return int(typed)
	case uint16:
		return int(typed)
	case uint32:
		return int(typed)
	case uint64:
		return int(typed)
	default:
		return -1
	}
}
