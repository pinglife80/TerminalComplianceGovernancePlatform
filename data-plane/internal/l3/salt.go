package l3

import (
	"context"
	"errors"
	"strings"
)

// KMSHMACSaltSource 将租户映射到 KMS 租户主密钥 ID，并按 KDF(租户主密钥, region_id) 派生盐。
// 盐只在调用期间存在于进程内存，不落库、不写入日志，也不随数据导出。
type KMSHMACSaltSource struct {
	kms         KMS
	tenantKeyID map[string]string
}

// NewKMSHMACSaltSource 创建按租户映射的 KMS HMAC 盐派生源。
func NewKMSHMACSaltSource(kms KMS, tenantKeyIDs map[string]string) (*KMSHMACSaltSource, error) {
	if kms == nil {
		return nil, errors.New("l3: KMS is required for HMAC salt derivation")
	}
	if len(tenantKeyIDs) == 0 {
		return nil, errors.New("l3: at least one tenant master key id is required")
	}
	mapping := make(map[string]string, len(tenantKeyIDs))
	for tenantID, keyID := range tenantKeyIDs {
		tenant := strings.TrimSpace(tenantID)
		key := strings.TrimSpace(keyID)
		if tenant == "" || key == "" {
			return nil, errors.New("l3: tenant id and tenant master key id are required")
		}
		mapping[tenant] = key
	}
	return &KMSHMACSaltSource{kms: kms, tenantKeyID: mapping}, nil
}

// HMACSalt 为指定租户与区域派生 HMAC 盐；未配置租户主密钥映射时 fail-closed。
func (s *KMSHMACSaltSource) HMACSalt(ctx context.Context, tenantID, regionID string) ([]byte, error) {
	tenant := strings.TrimSpace(tenantID)
	if tenant == "" {
		return nil, errors.New("l3: tenant id is required")
	}
	keyID, ok := s.tenantKeyID[tenant]
	if !ok {
		return nil, ErrUnknownKey
	}
	return s.kms.DeriveHMACSalt(ctx, keyID, regionID)
}
