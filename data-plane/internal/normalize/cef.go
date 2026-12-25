package normalize

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// IsCEFLEEF 判断原始报文是否为 CEF 或 LEEF 文本（FR-ING-03 兼容适配器）。
func IsCEFLEEF(payload []byte) bool {
	trimmed := strings.TrimSpace(string(payload))
	upper := strings.ToUpper(trimmed)
	return strings.HasPrefix(upper, "CEF:") || strings.HasPrefix(upper, "LEEF:")
}

// ParseCEFLEEF 解析单行 CEF/LEEF 报文为可进入标准化流程的字段映射；
// 保留原始扩展键并将常见身份字段（src/shost/suser/mac）映射到标准键，不修改原文存储策略。
func ParseCEFLEEF(payload []byte) (map[string]any, error) {
	line := strings.TrimSpace(string(payload))
	if line == "" {
		return nil, fmt.Errorf("normalize: empty CEF/LEEF payload")
	}
	upper := strings.ToUpper(line)
	switch {
	case strings.HasPrefix(upper, "CEF:"):
		return parseCEF(line[len("CEF:"):])
	case strings.HasPrefix(upper, "LEEF:"):
		return parseLEEF(line[len("LEEF:"):])
	default:
		return nil, fmt.Errorf("normalize: not a CEF/LEEF payload")
	}
}

func parseCEF(body string) (map[string]any, error) {
	parts := splitEscapedMax(body, '|', 8)
	if len(parts) < 8 {
		return nil, fmt.Errorf("normalize: invalid CEF header: expected 7 fields plus extension")
	}
	record := map[string]any{
		"format":         "cef",
		"cef_version":    unescapeKV(strings.TrimSpace(parts[0])),
		"device_vendor":  unescapeKV(strings.TrimSpace(parts[1])),
		"device_product": unescapeKV(strings.TrimSpace(parts[2])),
		"device_version": unescapeKV(strings.TrimSpace(parts[3])),
		"signature_id":   unescapeKV(strings.TrimSpace(parts[4])),
		"event_name":     unescapeKV(strings.TrimSpace(parts[5])),
		"severity":       unescapeKV(strings.TrimSpace(parts[6])),
	}
	extension := parseCEFExtension(parts[7])
	applyCEFExtension(record, extension)
	if _, ok := record["source"]; !ok {
		for _, key := range []string{"dvchost", "shost", "dhost", "device_product"} {
			if value := strings.TrimSpace(stringify(record[key])); value != "" {
				record["source"] = value
				break
			}
		}
	}
	return record, nil
}

func parseCEFExtension(input string) map[string]string {
	result := map[string]string{}
	i := 0
	n := len(input)
	for i < n {
		for i < n && unicode.IsSpace(rune(input[i])) {
			i++
		}
		if i >= n {
			break
		}
		keyStart := i
		for i < n && input[i] != '=' && !unicode.IsSpace(rune(input[i])) {
			i++
		}
		if i >= n || input[i] != '=' {
			// 跳过无法识别的片段，避免死循环。
			for i < n && !unicode.IsSpace(rune(input[i])) {
				i++
			}
			continue
		}
		key := strings.TrimSpace(input[keyStart:i])
		i++ // '='
		var value strings.Builder
		for i < n {
			ch := input[i]
			if ch == '\\' && i+1 < n {
				next := input[i+1]
				switch next {
				case 'n':
					value.WriteByte('\n')
				case 'r':
					value.WriteByte('\r')
				case 't':
					value.WriteByte('\t')
				default:
					value.WriteByte(next)
				}
				i += 2
				continue
			}
			if unicode.IsSpace(rune(ch)) {
				break
			}
			value.WriteByte(ch)
			i++
		}
		key = strings.TrimSpace(unescapeKV(key))
		if key != "" {
			result[key] = value.String()
		}
	}
	return result
}

func parseLEEF(body string) (map[string]any, error) {
	parts := splitEscapedMax(body, '|', 6)
	if len(parts) < 5 {
		return nil, fmt.Errorf("normalize: invalid LEEF header: expected at least 5 fields")
	}
	record := map[string]any{
		"format":         "leef",
		"leef_version":   unescapeKV(strings.TrimSpace(parts[0])),
		"device_vendor":  unescapeKV(strings.TrimSpace(parts[1])),
		"device_product": unescapeKV(strings.TrimSpace(parts[2])),
		"device_version": unescapeKV(strings.TrimSpace(parts[3])),
		"signature_id":   unescapeKV(strings.TrimSpace(parts[4])),
	}
	attrs := ""
	delimiter := "\t"
	if len(parts) == 6 {
		rest := parts[5]
		if strings.HasPrefix(strings.TrimSpace(parts[0]), "2") {
			sub := splitEscapedMax(rest, '|', 2)
			if len(sub) == 2 && sub[0] != "" {
				delimiter = decodeLEEFDelimiter(sub[0])
				attrs = sub[1]
			} else {
				attrs = rest
			}
		} else {
			attrs = rest
		}
	}
	if delimiter == "\t" && !strings.Contains(attrs, "\t") && strings.Contains(attrs, "^") {
		delimiter = "^"
	}
	extension := map[string]string{}
	for _, pair := range strings.Split(attrs, delimiter) {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		key, value, found := strings.Cut(pair, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(unescapeKV(key))
		if key != "" {
			extension[key] = strings.TrimSpace(unescapeKV(value))
		}
	}
	applyCEFExtension(record, extension)
	if _, ok := record["source"]; !ok {
		for _, key := range []string{"devHost", "dvchost", "shost", "dhost", "device_product"} {
			if value := strings.TrimSpace(stringify(record[key])); value != "" {
				record["source"] = value
				break
			}
		}
	}
	return record, nil
}

func decodeLEEFDelimiter(raw string) string {
	trimmed := strings.TrimSpace(raw)
	switch strings.ToLower(trimmed) {
	case "", "\\t", "tab", "\\x09", "0x09":
		return "\t"
	case "^":
		return "^"
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "0x") {
		if code, err := strconv.ParseInt(trimmed[2:], 16, 32); err == nil && code > 0 {
			return string(rune(code))
		}
	}
	if unescaped := unescapeKV(trimmed); unescaped != "" {
		return string([]rune(unescaped)[0])
	}
	return "\t"
}

var cefStandardFieldMappings = []struct {
	target string
	keys   []string
}{
	{"ip", []string{"src", "sourceip", "source_address"}},
	{"mac", []string{"smac", "sourcemac", "source_mac"}},
	{"hostname", []string{"shost", "sourcehost", "dvchost", "devhost"}},
	{"account", []string{"suser", "sourceuser", "username", "usrname", "user"}},
	{"time", []string{"rt", "end", "start", "devtime", "readtime"}},
}

func applyCEFExtension(record map[string]any, extension map[string]string) {
	keys := make([]string, 0, len(extension))
	for key := range extension {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	lowered := make(map[string]string, len(extension))
	for _, key := range keys {
		if _, exists := record[key]; !exists {
			record[key] = extension[key]
		}
		if _, exists := lowered[strings.ToLower(key)]; !exists {
			lowered[strings.ToLower(key)] = extension[key]
		}
	}
	for _, mapping := range cefStandardFieldMappings {
		if _, exists := record[mapping.target]; exists {
			continue
		}
		for _, key := range mapping.keys {
			value := strings.TrimSpace(lowered[key])
			if value == "" {
				continue
			}
			if mapping.target == "time" {
				if normalized := normalizeCEFTime(value); normalized != "" {
					record["time"] = normalized
					break
				}
				continue
			}
			record[mapping.target] = value
			break
		}
	}
}

func normalizeCEFTime(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	digitsOnly := true
	for _, char := range value {
		if char < '0' || char > '9' {
			digitsOnly = false
			break
		}
	}
	if digitsOnly {
		number, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return ""
		}
		switch len(value) {
		case 13:
			return time.UnixMilli(number).UTC().Format(time.RFC3339Nano)
		case 10:
			return time.Unix(number, 0).UTC().Format(time.RFC3339Nano)
		}
		return ""
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.UTC().Format(time.RFC3339Nano)
	}
	return ""
}

func splitEscapedMax(input string, delim byte, maxParts int) []string {
	if maxParts <= 0 {
		maxParts = 1
	}
	parts := make([]string, 0, maxParts)
	start := 0
	for i := 0; i < len(input); i++ {
		if input[i] == '\\' && i+1 < len(input) {
			i++
			continue
		}
		if input[i] == delim && len(parts) < maxParts-1 {
			parts = append(parts, input[start:i])
			start = i + 1
		}
	}
	parts = append(parts, input[start:])
	return parts
}

func unescapeKV(value string) string {
	replacer := strings.NewReplacer(`\|`, `|`, `\=`, `=`, `\\`, `\`, `\n`, "\n", `\r`, "\r", `\t`, "\t")
	return replacer.Replace(value)
}
