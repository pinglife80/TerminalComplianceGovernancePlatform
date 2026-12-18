package observability

import (
	"regexp"
	"strings"
)

var (
	// IPv4 在保留下两段的前提下脱敏，兼顾网段排障与终端定位。
	publicIPv4Pattern = regexp.MustCompile(`\b(\d{1,3}\.\d{1,3})\.\d{1,3}\.\d{1,3}\b`)
	// MAC 保留 OUI，避免暴露终端唯一定位信息。
	macPattern = regexp.MustCompile(`(?i)\b([0-9a-f]{2}[:-][0-9a-f]{2}[:-][0-9a-f]{2})(?:[:-][0-9a-f]{2}){3}\b`)
)

// RedactText 对自由文本中的 IPv4 与 MAC 做兜底脱敏。
func RedactText(text string) string {
	if text == "" {
		return text
	}
	redacted := publicIPv4Pattern.ReplaceAllString(text, "${1}.x.x")
	return macPattern.ReplaceAllString(redacted, "${1}:xx:xx:xx")
}

// RedactMap 返回脱敏后的字段副本，不修改调用方数据。
func RedactMap(fields map[string]any) map[string]any {
	if fields == nil {
		return nil
	}
	redacted := make(map[string]any, len(fields))
	for key, value := range fields {
		redacted[key] = RedactValue(key, value)
	}
	return redacted
}

// RedactValue 按字段名与值类型脱敏，覆盖 MAC、IP、主机名与账号。
func RedactValue(key string, value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case map[string]any:
		return RedactMap(typed)
	case []any:
		items := make([]any, len(typed))
		for index, item := range typed {
			items[index] = RedactValue(key, item)
		}
		return items
	case string:
		return redactString(key, typed)
	default:
		return typed
	}
}

func redactString(key, value string) string {
	if value == "" {
		return value
	}
	switch fieldKind(key) {
	case "mac":
		if macPattern.MatchString(value) {
			return macPattern.ReplaceAllString(value, "${1}:xx:xx:xx")
		}
		return RedactText(value)
	case "ip":
		return RedactText(value)
	case "hostname":
		return maskHostname(value)
	case "account":
		return maskAccount(value)
	default:
		return RedactText(value)
	}
}

func fieldKind(key string) string {
	lower := strings.ToLower(key)
	for _, token := range strings.FieldsFunc(lower, func(r rune) bool {
		return r == '.' || r == '_' || r == '-' || r == '/'
	}) {
		switch token {
		case "mac", "macs", "macaddress":
			return "mac"
		case "ip", "ips", "addr", "address", "srcip", "dstip":
			return "ip"
		case "hostname", "host":
			return "hostname"
		case "account", "user", "username":
			return "account"
		}
	}
	return ""
}

func maskHostname(value string) string {
	runes := []rune(value)
	if len(runes) <= 4 {
		return strings.Repeat("*", len(runes))
	}
	return string(runes[:2]) + "***" + string(runes[len(runes)-2:])
}

func maskAccount(value string) string {
	runes := []rune(value)
	if len(runes) <= 1 {
		return "*"
	}
	return string(runes[0]) + "***"
}
