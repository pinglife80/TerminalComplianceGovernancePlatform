package lists

import (
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

const maxRegionKeyIDLength = 128

// ParseRegionKeyIDs 解析 LISTS_REGION_KEY_IDS 区域 KEK 映射（格式 regionId=keyId;regionId=keyId）。
// 区域必须为 UUID；keyId 仅允许字母、数字、-、_、.（与 Vault Transit 键名约束一致），
// 重复区域或格式非法时 fail-closed 返回错误。
func ParseRegionKeyIDs(raw string) (map[string]string, error) {
	mapping := make(map[string]string)
	if strings.TrimSpace(raw) == "" {
		return mapping, nil
	}
	for _, entry := range strings.Split(raw, ";") {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		separator := strings.Index(trimmed, "=")
		if separator <= 0 || separator == len(trimmed)-1 {
			return nil, fmt.Errorf("%w: LISTS_REGION_KEY_IDS 条目格式应为 regionId=keyId", ErrValidation)
		}
		regionID := strings.TrimSpace(trimmed[:separator])
		keyID := strings.TrimSpace(trimmed[separator+1:])
		var id pgtype.UUID
		if id.Scan(regionID) != nil {
			return nil, fmt.Errorf("%w: LISTS_REGION_KEY_IDS 区域 ID 必须为 UUID: %s", ErrValidation, regionID)
		}
		if err := validateRegionKeyID(keyID); err != nil {
			return nil, err
		}
		if _, exists := mapping[regionID]; exists {
			return nil, fmt.Errorf("%w: LISTS_REGION_KEY_IDS 区域重复: %s", ErrValidation, regionID)
		}
		mapping[regionID] = keyID
	}
	return mapping, nil
}

// RegionKeyResolver 构造信封 KEK 解析函数：显式映射优先，其次默认 keyID，最后回退 regionId。
func RegionKeyResolver(defaultKeyID string, mapping map[string]string) func(regionID string) string {
	defaultKeyID = strings.TrimSpace(defaultKeyID)
	normalized := make(map[string]string, len(mapping))
	for regionID, keyID := range mapping {
		region := strings.TrimSpace(regionID)
		key := strings.TrimSpace(keyID)
		if region != "" && key != "" {
			normalized[region] = key
		}
	}
	return func(regionID string) string {
		region := strings.TrimSpace(regionID)
		if keyID, ok := normalized[region]; ok {
			return keyID
		}
		if defaultKeyID != "" {
			return defaultKeyID
		}
		return region
	}
}

func validateRegionKeyID(keyID string) error {
	if keyID == "" || len(keyID) > maxRegionKeyIDLength {
		return fmt.Errorf("%w: LISTS_REGION_KEY_IDS keyId 长度必须为 1-%d 字节", ErrValidation, maxRegionKeyIDLength)
	}
	for _, ch := range keyID {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.' {
			continue
		}
		return fmt.Errorf("%w: LISTS_REGION_KEY_IDS keyId 包含不支持的字符 %q", ErrValidation, ch)
	}
	return nil
}
