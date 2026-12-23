package l3

import (
	"context"
	"errors"
	"strings"
)

// ErrNoPreviousSalt 表示当前未配置 HMAC 盐轮换双写窗口的上一代盐来源。
var ErrNoPreviousSalt = errors.New("l3: previous HMAC salt is not configured")

// TenantSaltConfig 描述租户 HMAC 盐的当前与上一代 KMS 密钥来源。
// 上一代仅在轮换双写窗口内配置；PreviousKeyID 为空表示沿用当前 key 的旧版本，
// PreviousVersion 为空表示使用上一代 key 的当前最新版本。
type TenantSaltConfig struct {
	ActiveKeyID     string
	PreviousKeyID   string
	PreviousVersion string
}

// KMSHMACSaltSource 将租户映射到 KMS 租户主密钥 ID，并按 KDF(租户主密钥, region_id) 派生盐。
// 盐只在调用期间存在于进程内存，不落库、不写入日志，也不随数据导出。
type KMSHMACSaltSource struct {
	kms      KMS
	tenants  map[string]TenantSaltConfig
	rotating bool
}

// NewKMSHMACSaltSource 创建无轮换窗口的按租户映射的 KMS HMAC 盐派生源。
func NewKMSHMACSaltSource(kms KMS, tenantKeyIDs map[string]string) (*KMSHMACSaltSource, error) {
	tenants := make(map[string]TenantSaltConfig, len(tenantKeyIDs))
	for tenantID, keyID := range tenantKeyIDs {
		tenants[tenantID] = TenantSaltConfig{ActiveKeyID: keyID}
	}
	return NewRotatingKMSHMACSaltSource(kms, tenants)
}

// NewRotatingKMSHMACSaltSource 创建支持轮换双写窗口的 KMS HMAC 盐派生源。
func NewRotatingKMSHMACSaltSource(kms KMS, tenants map[string]TenantSaltConfig) (*KMSHMACSaltSource, error) {
	if kms == nil {
		return nil, errors.New("l3: KMS is required for HMAC salt derivation")
	}
	if len(tenants) == 0 {
		return nil, errors.New("l3: at least one tenant master key id is required")
	}
	mapping := make(map[string]TenantSaltConfig, len(tenants))
	rotating := false
	for tenantID, cfg := range tenants {
		tenant := strings.TrimSpace(tenantID)
		active := strings.TrimSpace(cfg.ActiveKeyID)
		previousKey := strings.TrimSpace(cfg.PreviousKeyID)
		previousVersion := strings.TrimSpace(cfg.PreviousVersion)
		if tenant == "" || active == "" {
			return nil, errors.New("l3: tenant id and tenant master key id are required")
		}
		if previousKey != "" || previousVersion != "" {
			rotating = true
		}
		mapping[tenant] = TenantSaltConfig{
			ActiveKeyID:     active,
			PreviousKeyID:   previousKey,
			PreviousVersion: previousVersion,
		}
	}
	return &KMSHMACSaltSource{kms: kms, tenants: mapping, rotating: rotating}, nil
}

// RotationActive 表示是否配置了 HMAC 盐轮换双写窗口。
func (s *KMSHMACSaltSource) RotationActive() bool {
	return s != nil && s.rotating
}

// HMACSalt 为指定租户与区域派生当前 HMAC 盐；未配置租户主密钥映射时 fail-closed。
func (s *KMSHMACSaltSource) HMACSalt(ctx context.Context, tenantID, regionID string) ([]byte, error) {
	_, cfg, err := s.lookup(tenantID)
	if err != nil {
		return nil, err
	}
	return s.kms.DeriveHMACSalt(ctx, cfg.ActiveKeyID, regionID)
}

// PreviousHMACSalt 为指定租户与区域派生上一代 HMAC 盐，用于轮换双写窗口内的旧索引查询与重建校验。
func (s *KMSHMACSaltSource) PreviousHMACSalt(ctx context.Context, tenantID, regionID string) ([]byte, error) {
	_, cfg, err := s.lookup(tenantID)
	if err != nil {
		return nil, err
	}
	if cfg.PreviousKeyID == "" && cfg.PreviousVersion == "" {
		return nil, ErrNoPreviousSalt
	}
	keyID := cfg.PreviousKeyID
	if keyID == "" {
		keyID = cfg.ActiveKeyID
	}
	if cfg.PreviousVersion != "" {
		return s.kms.DeriveHMACSaltVersion(ctx, keyID, regionID, cfg.PreviousVersion)
	}
	return s.kms.DeriveHMACSalt(ctx, keyID, regionID)
}

func (s *KMSHMACSaltSource) lookup(tenantID string) (string, TenantSaltConfig, error) {
	if s == nil {
		return "", TenantSaltConfig{}, errors.New("l3: HMAC salt source is nil")
	}
	tenant := strings.TrimSpace(tenantID)
	if tenant == "" {
		return "", TenantSaltConfig{}, errors.New("l3: tenant id is required")
	}
	cfg, ok := s.tenants[tenant]
	if !ok {
		return "", TenantSaltConfig{}, ErrUnknownKey
	}
	return tenant, cfg, nil
}
