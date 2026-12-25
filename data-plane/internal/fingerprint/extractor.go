package fingerprint

import (
	"fmt"
	"strconv"
	"strings"
)

// 指纹信号类型（与 V24 fingerprint_rule.signal_type 一致）。
const (
	SignalUA           = "UA"
	SignalJA3          = "JA3"
	SignalDHCPOption55 = "DHCP_OPTION55"
	SignalSNMPDesc     = "SNMP_DESC"
)

// Signal 是从标准化事件字段提取出的一个被动指纹信号。
type Signal struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// SignalExtractor 是发射指纹提取器 SPI（系统设计 §5.3）：
// Supports 声明支持的标准化字段名，Extract 返回规范化信号；新增指纹维度无需修改核心流程。
type SignalExtractor interface {
	Supports(field string) bool
	Extract(fields map[string]any) (Signal, bool)
}

type fieldSignalExtractor struct {
	signalType string
	fields     []string
	listJoin   string
	canonical  bool
}

func (e fieldSignalExtractor) Supports(field string) bool {
	normalized := strings.ToLower(strings.TrimSpace(field))
	for _, candidate := range e.fields {
		if normalized == candidate {
			return true
		}
	}
	return false
}

func (e fieldSignalExtractor) Extract(fields map[string]any) (Signal, bool) {
	for _, key := range e.fields {
		raw, ok := fields[key]
		if !ok {
			continue
		}
		value := stringifySignalValue(raw, e.listJoin)
		if e.canonical {
			value = canonicalDHCPOption55(value)
		} else {
			value = collapseSpaces(value)
		}
		if value == "" {
			continue
		}
		return Signal{Type: e.signalType, Value: value}, true
	}
	return Signal{}, false
}

// WithExtractor 注册自定义指纹提取器（SPI 扩展点）。
func WithExtractor(extractor SignalExtractor) ServiceOption {
	return func(s *Service) {
		if extractor != nil {
			s.extractors = append(s.extractors, extractor)
		}
	}
}

func defaultExtractors() []SignalExtractor {
	return []SignalExtractor{
		fieldSignalExtractor{
			signalType: SignalUA,
			fields:     []string{"http.user_agent", "user_agent", "user-agent", "ua"},
		},
		fieldSignalExtractor{
			signalType: SignalJA3,
			fields:     []string{"tls.ja3", "ja3"},
		},
		fieldSignalExtractor{
			signalType: SignalDHCPOption55,
			fields:     []string{"dhcp.option55", "dhcp.option_55", "dhcp_option55", "option55"},
			listJoin:   ",",
			canonical:  true,
		},
		fieldSignalExtractor{
			signalType: SignalSNMPDesc,
			fields:     []string{"snmp.sys_descr", "snmp.sysdescr", "snmp_description", "sys_descr"},
		},
	}
}

func stringifySignalValue(value any, listJoin string) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case []string:
		return strings.Join(typed, listJoin)
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			part := stringifySignalValue(item, listJoin)
			if part != "" {
				parts = append(parts, part)
			}
		}
		return strings.Join(parts, listJoin)
	case fmt.Stringer:
		return strings.TrimSpace(typed.String())
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", typed))
	}
}

func collapseSpaces(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

func canonicalDHCPOption55(value string) string {
	normalized := strings.NewReplacer(",", " ", ";", " ", "|", " ").Replace(value)
	parts := strings.Fields(normalized)
	options := make([]string, 0, len(parts))
	for _, part := range parts {
		if number, err := strconv.Atoi(part); err == nil && number >= 0 && number <= 255 {
			options = append(options, strconv.Itoa(number))
			continue
		}
		options = append(options, part)
	}
	return strings.Join(options, ",")
}

func canonicalRulePattern(signalType, pattern string) string {
	trimmed := strings.TrimSpace(pattern)
	if signalType == SignalDHCPOption55 {
		return canonicalDHCPOption55(trimmed)
	}
	return collapseSpaces(trimmed)
}
