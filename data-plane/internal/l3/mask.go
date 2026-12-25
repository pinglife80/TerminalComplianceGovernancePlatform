package l3

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// MaskPolicy 配置 L3 敏感字段对外脱敏展示策略（FR-NRM-02、系统设计 §5.2）：
// 默认沿用设计约定（MAC 保留 OUI 前 3 段、IPv4 保留前 2 段、IPv6 保留首段、
// 主机名保留首尾各 2 字符、账号保留首字符、占位符 ***）；配置不得弱于默认上限。
type MaskPolicy struct {
	Placeholder        string
	HostnameKeepPrefix int
	HostnameKeepSuffix int
	IPv4KeepOctets     int
	IPv6KeepSegments   int
	MacKeepOctets      int
	AccountKeepChars   int
}

// DefaultMaskPolicy 返回设计约定的默认脱敏策略。
func DefaultMaskPolicy() MaskPolicy {
	return MaskPolicy{
		Placeholder: "***", HostnameKeepPrefix: 2, HostnameKeepSuffix: 2,
		IPv4KeepOctets: 2, IPv6KeepSegments: 1, MacKeepOctets: 3, AccountKeepChars: 1,
	}
}

// ParseMaskPolicy 校验并构造脱敏策略；非法配置 fail-closed。
func ParseMaskPolicy(
	placeholder string, hostnamePrefix, hostnameSuffix, ipv4Octets, ipv6Segments, macOctets, accountChars int,
) (MaskPolicy, error) {
	policy := MaskPolicy{
		Placeholder: strings.TrimSpace(placeholder), HostnameKeepPrefix: hostnamePrefix,
		HostnameKeepSuffix: hostnameSuffix, IPv4KeepOctets: ipv4Octets,
		IPv6KeepSegments: ipv6Segments, MacKeepOctets: macOctets, AccountKeepChars: accountChars,
	}
	if err := policy.Validate(); err != nil {
		return MaskPolicy{}, err
	}
	return policy, nil
}

// Validate 校验占位符与保留位数上限；越界配置拒绝启动，避免弱化脱敏强度。
func (p MaskPolicy) Validate() error {
	placeholder := strings.TrimSpace(p.Placeholder)
	if placeholder == "" || len([]rune(placeholder)) > 16 {
		return errors.New("l3: mask placeholder must be 1-16 characters")
	}
	for _, char := range placeholder {
		if unicode.IsSpace(char) || unicode.IsControl(char) || char == '.' || char == ':' {
			return errors.New("l3: mask placeholder contains invalid character")
		}
	}
	switch {
	case p.HostnameKeepPrefix < 0 || p.HostnameKeepPrefix > 2:
		return errors.New("l3: hostname prefix keep must be between 0 and 2")
	case p.HostnameKeepSuffix < 0 || p.HostnameKeepSuffix > 2:
		return errors.New("l3: hostname suffix keep must be between 0 and 2")
	case p.IPv4KeepOctets < 0 || p.IPv4KeepOctets > 2:
		return errors.New("l3: ipv4 keep octets must be between 0 and 2")
	case p.IPv6KeepSegments < 0 || p.IPv6KeepSegments > 1:
		return errors.New("l3: ipv6 keep segments must be between 0 and 1")
	case p.MacKeepOctets < 0 || p.MacKeepOctets > 3:
		return errors.New("l3: mac keep octets must be between 0 and 3")
	case p.AccountKeepChars < 0 || p.AccountKeepChars > 1:
		return errors.New("l3: account keep chars must be between 0 and 1")
	}
	return nil
}

func (p MaskPolicy) normalized() MaskPolicy {
	if strings.TrimSpace(p.Placeholder) == "" {
		return DefaultMaskPolicy()
	}
	return p
}

// MaskHostname 按策略保留主机名前缀/后缀字符，其余替换为占位符。
func (p MaskPolicy) MaskHostname(value string) string {
	policy := p.normalized()
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return policy.Placeholder
	}
	runes := []rune(trimmed)
	keep := policy.HostnameKeepPrefix + policy.HostnameKeepSuffix
	if keep == 0 || len(runes) <= keep {
		return policy.Placeholder
	}
	prefix := ""
	if policy.HostnameKeepPrefix > 0 {
		prefix = string(runes[:policy.HostnameKeepPrefix])
	}
	suffix := ""
	if policy.HostnameKeepSuffix > 0 {
		suffix = string(runes[len(runes)-policy.HostnameKeepSuffix:])
	}
	return prefix + policy.Placeholder + suffix
}

// MaskIP 按策略保留 IPv4 前缀网段或 IPv6 首段，其余网段替换为占位符。
func (p MaskPolicy) MaskIP(value string) string {
	policy := p.normalized()
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return policy.Placeholder
	}
	if strings.Contains(trimmed, ":") {
		parts := strings.Split(trimmed, ":")
		if policy.IPv6KeepSegments <= 0 {
			for index := range parts {
				parts[index] = policy.Placeholder
			}
			return strings.Join(parts, ":")
		}
		if len(parts) <= policy.IPv6KeepSegments {
			return policy.Placeholder
		}
		for index := policy.IPv6KeepSegments; index < len(parts); index++ {
			parts[index] = policy.Placeholder
		}
		return strings.Join(parts, ":")
	}
	parts := strings.Split(trimmed, ".")
	if len(parts) != 4 {
		return policy.Placeholder
	}
	if policy.IPv4KeepOctets <= 0 {
		for index := range parts {
			parts[index] = policy.Placeholder
		}
		return strings.Join(parts, ".")
	}
	for index := policy.IPv4KeepOctets; index < len(parts); index++ {
		parts[index] = policy.Placeholder
	}
	return strings.Join(parts, ".")
}

// MaskMAC 按策略保留 OUI 前 N 段，其余段固定替换为 **。
func (p MaskPolicy) MaskMAC(value string) string {
	policy := p.normalized()
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return policy.Placeholder
	}
	parts := strings.Split(strings.ReplaceAll(strings.ToLower(trimmed), "-", ":"), ":")
	if len(parts) != 6 {
		return policy.Placeholder
	}
	keep := policy.MacKeepOctets
	if keep < 0 {
		keep = 0
	}
	for index := keep; index < len(parts); index++ {
		parts[index] = "**"
	}
	return strings.Join(parts, ":")
}

// MaskAccount 按策略保留账号首字符，其余替换为占位符。
func (p MaskPolicy) MaskAccount(value string) string {
	policy := p.normalized()
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return policy.Placeholder
	}
	runes := []rune(trimmed)
	keep := policy.AccountKeepChars
	if keep <= 0 || len(runes) <= keep {
		return policy.Placeholder
	}
	return string(runes[:keep]) + policy.Placeholder
}

// Format 返回脱敏策略配置摘要，用于启动日志（不含密钥）。
func (p MaskPolicy) Format() string {
	policy := p.normalized()
	return fmt.Sprintf("placeholder=%s hostnamePrefix=%d hostnameSuffix=%d ipv4Octets=%d ipv6Segments=%d macOctets=%d accountChars=%d",
		policy.Placeholder, policy.HostnameKeepPrefix, policy.HostnameKeepSuffix,
		policy.IPv4KeepOctets, policy.IPv6KeepSegments, policy.MacKeepOctets, policy.AccountKeepChars)
}
