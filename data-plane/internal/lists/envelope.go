package lists

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/l3"
)

const (
	dekBytes            = 32
	valueNonceBytes     = 12
	hmacDomainLabel     = "tcgp/list/hmac/v1"
	valueAADDomainLabel = "tcgp/list/value/v1"
)

// Envelope 实现名单 L3 条目的跨域信封加密：
// 每个名单 DEK 版本生成独立 32 字节 DEK，按目标区域 KEK 分别封装；
// 条目密文以目标区域 DEK 加密并把租户/名单/区域/DEK 版本放入 AAD，
// 因此非目标区域即使拿到密文或他区封装也无法解封（系统设计 §8.3、STD-DATA-001 §5）。
type Envelope struct {
	kms               l3.KMS
	regionKeyID       func(regionID string) string
	tenantMasterKeyID func(tenantID string) string
	random            io.Reader

	mu    sync.RWMutex
	salts map[string][]byte
}

// NewEnvelope 创建信封加密器；regionKeyID 与 tenantMasterKeyID 用于解析区域 KEK 与
// 租户主密钥 ID，未提供时默认直接使用 regionID / tenantID。
func NewEnvelope(
	kms l3.KMS,
	regionKeyID func(regionID string) string,
	tenantMasterKeyID func(tenantID string) string,
) (*Envelope, error) {
	if kms == nil {
		return nil, errors.New("lists: KMS is required")
	}
	if regionKeyID == nil {
		regionKeyID = func(regionID string) string { return regionID }
	}
	if tenantMasterKeyID == nil {
		tenantMasterKeyID = func(tenantID string) string { return tenantID }
	}
	return &Envelope{
		kms:               kms,
		regionKeyID:       regionKeyID,
		tenantMasterKeyID: tenantMasterKeyID,
		random:            rand.Reader,
		salts:             make(map[string][]byte),
	}, nil
}

// NewDEK 生成一次性 32 字节数据密钥；调用方负责在用完后清零。
func (e *Envelope) NewDEK() ([]byte, error) {
	dek := make([]byte, dekBytes)
	if _, err := io.ReadFull(e.random, dek); err != nil {
		return nil, fmt.Errorf("lists: generate DEK: %w", err)
	}
	return dek, nil
}

// WrapDEKForRegions 使用各目标区域 KEK 封装同一 DEK，返回区域绑定封装记录。
func (e *Envelope) WrapDEKForRegions(
	ctx context.Context,
	tenantID, listID string,
	listVersion int64,
	dekVersion int,
	regions []string,
	dek []byte,
	createdAt time.Time,
) ([]VersionKey, error) {
	if len(dek) != dekBytes {
		return nil, errors.New("lists: DEK must be 32 bytes")
	}
	if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(listID) == "" {
		return nil, fmt.Errorf("%w: tenantId 与 listId 必填", ErrValidation)
	}
	if len(regions) == 0 {
		return nil, fmt.Errorf("%w: 名单必须至少有一个目标区域", ErrValidation)
	}
	seen := make(map[string]bool, len(regions))
	keys := make([]VersionKey, 0, len(regions))
	for _, region := range regions {
		region = strings.TrimSpace(region)
		if region == "" {
			return nil, fmt.Errorf("%w: 目标区域不能为空", ErrValidation)
		}
		if seen[region] {
			return nil, fmt.Errorf("%w: 目标区域重复", ErrValidation)
		}
		seen[region] = true
		keyID := e.regionKeyID(region)
		wrapped, err := e.kms.WrapDEK(ctx, keyID, dek)
		if err != nil {
			return nil, fmt.Errorf("lists: wrap DEK for region %s: %w", region, err)
		}
		if wrapped.Version == "" || len(wrapped.Ciphertext) == 0 {
			return nil, errors.New("lists: KMS returned an invalid wrapped DEK")
		}
		keys = append(keys, VersionKey{
			TenantID:    tenantID,
			ListID:      listID,
			ListVersion: listVersion,
			DEKVersion:  dekVersion,
			RegionID:    region,
			KeyID:       keyID,
			KMSVersion:  wrapped.Version,
			WrappedDEK:  append([]byte(nil), wrapped.Ciphertext...),
			CreatedAt:   createdAt,
		})
	}
	return keys, nil
}

// EncryptValue 使用区域 DEK 加密条目值并计算区域确定性 HMAC 索引。
// 返回值不包含明文；调用方需保证 value 已经过 ValidateMatchValue 校验。
func (e *Envelope) EncryptValue(
	ctx context.Context,
	tenantID, listID, regionID string,
	dekVersion int,
	dek []byte,
	value string,
) (ciphertext []byte, valueHMAC []byte, err error) {
	if len(dek) != dekBytes {
		return nil, nil, errors.New("lists: DEK must be 32 bytes")
	}
	aead, err := newAESGCM(dek)
	if err != nil {
		return nil, nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(e.random, nonce); err != nil {
		return nil, nil, fmt.Errorf("lists: generate value nonce: %w", err)
	}
	aad := valueAAD(tenantID, listID, regionID, dekVersion)
	ciphertext = make([]byte, 0, len(nonce)+len(value)+aead.Overhead())
	ciphertext = append(ciphertext, nonce...)
	ciphertext = aead.Seal(ciphertext, nonce, []byte(value), aad)
	valueHMAC, err = e.HMACValue(ctx, tenantID, regionID, value)
	if err != nil {
		return nil, nil, err
	}
	return ciphertext, valueHMAC, nil
}

// HMACValue 计算区域盐派生的确定性 HMAC-SHA256 索引；盐仅驻留进程内存。
func (e *Envelope) HMACValue(ctx context.Context, tenantID, regionID, value string) ([]byte, error) {
	salt, err := e.hmacSalt(ctx, tenantID, regionID)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, salt)
	_, _ = mac.Write([]byte(hmacDomainLabel))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil), nil
}

// DecryptValue 解封区域 DEK 并在内存中解密条目值。
func (e *Envelope) DecryptValue(
	ctx context.Context,
	tenantID, listID, regionID string,
	dekVersion int,
	key VersionKey,
	ciphertext []byte,
) (string, error) {
	if key.RegionID != regionID {
		return "", ErrOutOfScope
	}
	if key.TenantID != tenantID || key.ListID != listID || key.DEKVersion != dekVersion {
		return "", ErrDecrypt
	}
	if len(ciphertext) <= valueNonceBytes {
		return "", ErrDecrypt
	}
	dek, err := e.UnwrapDEK(ctx, tenantID, listID, regionID, key)
	if err != nil {
		return "", err
	}
	defer clear(dek)
	aead, err := newAESGCM(dek)
	if err != nil {
		return "", ErrDecrypt
	}
	nonce := ciphertext[:valueNonceBytes]
	sealed := ciphertext[valueNonceBytes:]
	plaintext, err := aead.Open(nil, nonce, sealed, valueAAD(tenantID, listID, regionID, dekVersion))
	if err != nil {
		return "", fmt.Errorf("%w: value authentication failed", ErrDecrypt)
	}
	return string(plaintext), nil
}

// UnwrapDEK 按区域绑定的封装记录解封 DEK；非目标区域或密钥域不匹配直接拒绝。
func (e *Envelope) UnwrapDEK(
	ctx context.Context,
	tenantID, listID, regionID string,
	key VersionKey,
) ([]byte, error) {
	if key.RegionID != regionID {
		return nil, ErrOutOfScope
	}
	if key.TenantID != tenantID || key.ListID != listID {
		return nil, ErrDecrypt
	}
	expectedKeyID := e.regionKeyID(regionID)
	if key.KeyID == "" || key.KeyID != expectedKeyID {
		return nil, ErrDecrypt
	}
	dek, err := e.kms.UnwrapDEK(ctx, key.KeyID, key.KMSVersion, key.WrappedDEK)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, l3.ErrKMSUnavailable) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", ErrDecrypt, err)
	}
	if len(dek) != dekBytes {
		clear(dek)
		return nil, ErrDecrypt
	}
	return dek, nil
}

func (e *Envelope) hmacSalt(ctx context.Context, tenantID, regionID string) ([]byte, error) {
	tenantID = strings.TrimSpace(tenantID)
	regionID = strings.TrimSpace(regionID)
	if tenantID == "" || regionID == "" {
		return nil, fmt.Errorf("%w: tenantId 与 regionId 必填", ErrValidation)
	}
	cacheKey := tenantID + "\x00" + regionID
	e.mu.RLock()
	cached, ok := e.salts[cacheKey]
	e.mu.RUnlock()
	if ok {
		return append([]byte(nil), cached...), nil
	}
	salt, err := e.kms.DeriveHMACSalt(ctx, e.tenantMasterKeyID(tenantID), regionID)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, l3.ErrKMSUnavailable) {
			return nil, err
		}
		if errors.Is(err, l3.ErrUnknownKey) {
			// 仅用于仅配置区域 KEK 的本地/测试 KMS 兼容：生产 KMS 必须配置租户主密钥，
			// 由 KDF(租户主密钥, region_id) 派生并驻留内存。HMAC 只作索引关联，不等同机密性保护。
			salt = fallbackHMACSalt(tenantID, regionID)
		} else {
			return nil, fmt.Errorf("lists: derive HMAC salt: %w", err)
		}
	}
	if len(salt) == 0 {
		return nil, errors.New("lists: KMS returned an empty HMAC salt")
	}
	copied := append([]byte(nil), salt...)
	e.mu.Lock()
	if existing, exists := e.salts[cacheKey]; exists {
		copied = append([]byte(nil), existing...)
	} else {
		e.salts[cacheKey] = append([]byte(nil), salt...)
	}
	e.mu.Unlock()
	return copied, nil
}

func fallbackHMACSalt(tenantID, regionID string) []byte {
	digest := sha256.New()
	_, _ = digest.Write([]byte("tcgp/list/hmac-salt-fallback/v1"))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(tenantID))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(regionID))
	return digest.Sum(nil)
}

func valueAAD(tenantID, listID, regionID string, dekVersion int) []byte {
	var builder strings.Builder
	builder.WriteString(valueAADDomainLabel)
	builder.WriteByte(0)
	builder.WriteString(tenantID)
	builder.WriteByte(0)
	builder.WriteString(listID)
	builder.WriteByte(0)
	builder.WriteString(regionID)
	builder.WriteByte(0)
	builder.WriteString(strconv.Itoa(dekVersion))
	return []byte(builder.String())
}

func newAESGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != dekBytes {
		return nil, errors.New("lists: DEK must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("lists: init cipher: %w", err)
	}
	return cipher.NewGCM(block)
}
