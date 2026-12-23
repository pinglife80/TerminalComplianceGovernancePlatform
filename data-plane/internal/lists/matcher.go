package lists

import (
	"fmt"
	"net/netip"
	"path"
	"regexp"
	"strings"
	"sync"
)

const maxRegexCachePatterns = 4096

// ValidateMatchValue 校验条目值/模式并规范化（去首尾空白）。
// 非法正则在导入/写入阶段即被拒绝，避免运行期匹配失败（FR-POL-03）。
func ValidateMatchValue(matchType MatchType, raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("%w: value 不能为空", ErrValidation)
	}
	if len(value) > MaxValueLength {
		return "", fmt.Errorf("%w: value 不能超过 %d 字符", ErrValidation, MaxValueLength)
	}
	if strings.ContainsAny(value, "\x00\r\n") {
		return "", fmt.Errorf("%w: value 包含非法控制字符", ErrValidation)
	}
	if !matchType.Valid() {
		return "", fmt.Errorf("%w: matchType 必须为 EXACT、WILDCARD、REGEX 或 CIDR", ErrValidation)
	}
	switch matchType {
	case MatchExact:
		return value, nil
	case MatchWildcard:
		if err := validateGlob(value); err != nil {
			return "", err
		}
		return value, nil
	case MatchRegex:
		if _, err := regexp.Compile(value); err != nil {
			return "", fmt.Errorf("%w: 非法正则表达式", ErrValidation)
		}
		return value, nil
	case MatchCIDR:
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return "", fmt.Errorf("%w: CIDR 格式非法", ErrValidation)
		}
		return prefix.String(), nil
	default:
		return "", fmt.Errorf("%w: 不支持的 matchType", ErrValidation)
	}
}

func validateGlob(pattern string) error {
	if _, err := path.Match(pattern, "probe"); err != nil {
		return fmt.Errorf("%w: 通配模式非法", ErrValidation)
	}
	// 要求至少包含一个非通配字符或通配符，避免空/纯转义造成歧义。
	if strings.TrimSpace(pattern) == "" {
		return fmt.Errorf("%w: 通配模式不能为空", ErrValidation)
	}
	return nil
}

// globMatch 使用 path.Match 实现通配匹配；`*`/`?`/`[...]` 语义固定且无回溯风险。
func globMatch(pattern, value string) bool {
	matched, err := path.Match(pattern, value)
	return err == nil && matched
}

// regexCache 是带容量上限的编译缓存，避免重复编译与非法正则反复消耗。
type regexCache struct {
	mu       sync.RWMutex
	patterns map[string]*regexp.Regexp
	maxSize  int
}

func newRegexCache(maxSize int) *regexCache {
	if maxSize <= 0 {
		maxSize = maxRegexCachePatterns
	}
	return &regexCache{patterns: make(map[string]*regexp.Regexp), maxSize: maxSize}
}

// compile 返回编译后的正则；非法正则返回错误且不写入缓存。
func (c *regexCache) compile(pattern string) (*regexp.Regexp, error) {
	if c == nil {
		return compileRegexp(pattern)
	}
	c.mu.RLock()
	compiled, ok := c.patterns[pattern]
	c.mu.RUnlock()
	if ok {
		return compiled, nil
	}
	compiled, err := compileRegexp(pattern)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if len(c.patterns) >= c.maxSize {
		c.patterns = make(map[string]*regexp.Regexp)
	}
	c.patterns[pattern] = compiled
	c.mu.Unlock()
	return compiled, nil
}

func compileRegexp(pattern string) (*regexp.Regexp, error) {
	if strings.TrimSpace(pattern) == "" {
		return nil, fmt.Errorf("%w: 正则不能为空", ErrValidation)
	}
	if len(pattern) > MaxValueLength {
		return nil, fmt.Errorf("%w: 正则不能超过 %d 字符", ErrValidation, MaxValueLength)
	}
	// Go RE2 保证线性时间，配合值长度限制提供超时保护。
	return regexp.Compile(pattern)
}

func regexMatch(compiled *regexp.Regexp, value string) bool {
	if compiled == nil {
		return false
	}
	return compiled.MatchString(value)
}

func parseCIDR(value string) (netip.Prefix, error) {
	prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("%w: CIDR 格式非法", ErrValidation)
	}
	return prefix.Masked(), nil
}

// cidrMatch 判断 IP（IPv4/IPv6）是否落在 CIDR 内；IPv4 映射地址先解映射。
func cidrMatch(prefix netip.Prefix, rawIP string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(rawIP))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	if prefix.Addr().Is4In6() && prefix.Bits() >= 96 {
		prefix = netip.PrefixFrom(prefix.Addr().Unmap(), prefix.Bits()-96)
	}
	return prefix.Contains(addr)
}
