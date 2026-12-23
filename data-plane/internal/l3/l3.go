// Package l3 提供区域侧 L3 敏感字段（MAC/IP/主机名）的信封加解密与脱敏展示。
//
// 设计依据：ADR-0004、系统设计 §8.3/§8.4、STD-DATA-001 §6。
// 数据库只保存自描述 AES-256-GCM 密文与确定性 HMAC 索引；DEK 由独立 KMS
// 使用区域 KEK 封装，identity pepper 不参与字段加密或字段/审计索引派生。
package l3

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

const (
	encKeyLabel      = "tcgp/l3/enc/v1"
	hmacSaltLabel    = "tcgp/hmac-salt/v1"
	hmacSaltBytes    = 32
	minKeyBytes      = 32
	envelopeMagic    = "L3E1"
	envelopePrefix   = 12
	gcmNonceSize     = 12
	gcmTagSize       = 16
	maxKeyIDBytes    = 256
	maxVersionBytes  = 64
	maxWrappedDEKLen = 64 << 10
	masked           = "***"
)

var (
	// ErrWeakKey 表示 KEK 或旧格式解密密钥不足 32 字节。
	ErrWeakKey = errors.New("l3: key must be at least 32 bytes")
	// ErrDecrypt 表示密文无法解密、密钥域不匹配或已损坏。
	ErrDecrypt = errors.New("l3: decrypt ciphertext")
	// ErrUnknownKey 表示 KMS 中不存在请求的密钥域。
	ErrUnknownKey = errors.New("l3: unknown KMS key")
	// ErrKMSUnavailable 表示外部 KMS 不可用、认证失败或返回异常，调用方必须 fail-closed。
	ErrKMSUnavailable = errors.New("l3: KMS unavailable")
)

// WrappedDEK 是 KMS 返回的版本化 DEK 密文，不包含 DEK 明文。
type WrappedDEK struct {
	Version    string
	Ciphertext []byte
}

// KMS 抽象区域 KEK 的封装、解封和当前版本查询；VaultKMS 为外部 Vault Transit 适配器，
// LocalFakeKMS 仅用于本地与测试，禁止用于生产密钥闭环。
type KMS interface {
	WrapDEK(ctx context.Context, keyID string, dek []byte) (WrappedDEK, error)
	UnwrapDEK(ctx context.Context, keyID, version string, ciphertext []byte) ([]byte, error)
	CurrentVersion(ctx context.Context, keyID string) (string, error)
	// DeriveHMACSalt 在 KMS 侧按 KDF(租户主密钥, region_id) 派生区域 HMAC 盐。
	// 返回的盐仅允许驻留进程内存用于字段/审计索引派生，禁止落库、日志或导出。
	DeriveHMACSalt(ctx context.Context, tenantMasterKeyID, regionID string) ([]byte, error)
	// DeriveHMACSaltVersion 按指定 KMS 密钥版本派生 HMAC 盐；version 为空时使用当前最新版本。
	// 轮换双写窗口内用旧版本盐派生旧代索引，盐仍不落库、不导出。
	DeriveHMACSaltVersion(ctx context.Context, tenantMasterKeyID, regionID, version string) ([]byte, error)
	// CurrentHMACSaltVersion 返回租户主密钥当前最新版本。
	CurrentHMACSaltVersion(ctx context.Context, tenantMasterKeyID string) (string, error)
}

type fakeKeyVersion struct {
	version string
	kek     []byte
}

// LocalFakeKMS 是仅供本地与测试使用的并发安全版本化 KMS；KEK 与租户主密钥仅保存在进程内存。
type LocalFakeKMS struct {
	mu             sync.RWMutex
	keys           map[string][]fakeKeyVersion
	hmacMasterKeys map[string][]fakeKeyVersion
}

// NewLocalFakeKMS 创建 fake KMS，每个 keyID 表示独立区域密钥域。
func NewLocalFakeKMS(keys map[string][]byte) (*LocalFakeKMS, error) {
	return NewLocalFakeKMSWithHMACKeys(keys, nil)
}

// NewLocalFakeKMSWithHMACKeys 创建 fake KMS，并登记仅用于 KDF 派生区域 HMAC 盐的租户主密钥。
// hmacMasterKeys 与 KEK 密钥域职责分离；盐只在派生时驻留进程内存，不落盘、不落库。
func NewLocalFakeKMSWithHMACKeys(keys, hmacMasterKeys map[string][]byte) (*LocalFakeKMS, error) {
	kms := &LocalFakeKMS{
		keys:           make(map[string][]fakeKeyVersion, len(keys)),
		hmacMasterKeys: make(map[string][]fakeKeyVersion, len(hmacMasterKeys)),
	}
	for keyID, kek := range keys {
		if strings.TrimSpace(keyID) == "" {
			return nil, errors.New("l3: KMS key id is required")
		}
		if len(kek) < minKeyBytes {
			return nil, ErrWeakKey
		}
		kms.keys[keyID] = []fakeKeyVersion{{version: "1", kek: append([]byte(nil), kek...)}}
	}
	for keyID, masterKey := range hmacMasterKeys {
		if strings.TrimSpace(keyID) == "" {
			return nil, errors.New("l3: KMS tenant master key id is required")
		}
		if len(masterKey) < minKeyBytes {
			return nil, ErrWeakKey
		}
		kms.hmacMasterKeys[keyID] = []fakeKeyVersion{{version: "1", kek: append([]byte(nil), masterKey...)}}
	}
	return kms, nil
}

// DeriveHMACSalt 使用当前租户主密钥版本与 region_id 计算 KDF 盐（HMAC-SHA256）。
func (k *LocalFakeKMS) DeriveHMACSalt(ctx context.Context, tenantMasterKeyID, regionID string) ([]byte, error) {
	return k.DeriveHMACSaltVersion(ctx, tenantMasterKeyID, regionID, "")
}

// DeriveHMACSaltVersion 使用指定租户主密钥版本派生盐；version 为空时使用当前最新版本。
func (k *LocalFakeKMS) DeriveHMACSaltVersion(_ context.Context, tenantMasterKeyID, regionID, version string) ([]byte, error) {
	keyID := strings.TrimSpace(tenantMasterKeyID)
	region := strings.TrimSpace(regionID)
	if keyID == "" || region == "" {
		return nil, errors.New("l3: tenant master key id and region id are required")
	}
	k.mu.RLock()
	versions, ok := k.hmacMasterKeys[keyID]
	k.mu.RUnlock()
	if !ok || len(versions) == 0 {
		return nil, ErrUnknownKey
	}
	requested := strings.TrimSpace(version)
	if requested == "" {
		return deriveHMACSalt(versions[len(versions)-1].kek, region), nil
	}
	for _, candidate := range versions {
		if candidate.version == requested {
			return deriveHMACSalt(candidate.kek, region), nil
		}
	}
	return nil, fmt.Errorf("%w: tenant master key version %s", ErrUnknownKey, requested)
}

// CurrentHMACSaltVersion 返回租户主密钥最新版本。
func (k *LocalFakeKMS) CurrentHMACSaltVersion(_ context.Context, tenantMasterKeyID string) (string, error) {
	keyID := strings.TrimSpace(tenantMasterKeyID)
	if keyID == "" {
		return "", errors.New("l3: tenant master key id is required")
	}
	k.mu.RLock()
	defer k.mu.RUnlock()
	versions, ok := k.hmacMasterKeys[keyID]
	if !ok || len(versions) == 0 {
		return "", ErrUnknownKey
	}
	return versions[len(versions)-1].version, nil
}

// RotateHMACKey 为既有租户主密钥追加新版本，历史版本保留用于轮换双写窗口内的旧盐派生。
func (k *LocalFakeKMS) RotateHMACKey(keyID string, masterKey []byte) (string, error) {
	if len(masterKey) < minKeyBytes {
		return "", ErrWeakKey
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	versions, ok := k.hmacMasterKeys[keyID]
	if !ok {
		return "", ErrUnknownKey
	}
	version := strconv.Itoa(len(versions) + 1)
	k.hmacMasterKeys[keyID] = append(versions, fakeKeyVersion{version: version, kek: append([]byte(nil), masterKey...)})
	return version, nil
}

func deriveHMACSalt(masterKey []byte, regionID string) []byte {
	mac := hmac.New(sha256.New, masterKey)
	mac.Write([]byte(hmacSaltLabel))
	mac.Write([]byte{0})
	mac.Write([]byte(regionID))
	return mac.Sum(nil)
}

// Rotate 为既有密钥域追加 KEK 版本，历史版本保留用于读取与懒重加密。
func (k *LocalFakeKMS) Rotate(keyID string, kek []byte) (string, error) {
	if len(kek) < minKeyBytes {
		return "", ErrWeakKey
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	versions, ok := k.keys[keyID]
	if !ok {
		return "", ErrUnknownKey
	}
	version := strconv.Itoa(len(versions) + 1)
	k.keys[keyID] = append(versions, fakeKeyVersion{version: version, kek: append([]byte(nil), kek...)})
	return version, nil
}

// CurrentVersion 返回密钥域当前 KEK 版本。
func (k *LocalFakeKMS) CurrentVersion(_ context.Context, keyID string) (string, error) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	versions, ok := k.keys[keyID]
	if !ok || len(versions) == 0 {
		return "", ErrUnknownKey
	}
	return versions[len(versions)-1].version, nil
}

// WrapDEK 使用当前区域 KEK 以 AES-256-GCM 封装一次性 DEK。
func (k *LocalFakeKMS) WrapDEK(_ context.Context, keyID string, dek []byte) (WrappedDEK, error) {
	if len(dek) != 32 {
		return WrappedDEK{}, errors.New("l3: DEK must be 32 bytes")
	}
	k.mu.RLock()
	versions, ok := k.keys[keyID]
	if !ok || len(versions) == 0 {
		k.mu.RUnlock()
		return WrappedDEK{}, ErrUnknownKey
	}
	current := versions[len(versions)-1]
	kek := append([]byte(nil), current.kek...)
	k.mu.RUnlock()

	aead, err := aesGCM(kek)
	if err != nil {
		return WrappedDEK{}, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return WrappedDEK{}, fmt.Errorf("l3: generate DEK wrap nonce: %w", err)
	}
	aad := fakeWrapAAD(keyID, current.version)
	return WrappedDEK{
		Version:    current.version,
		Ciphertext: aead.Seal(nonce, nonce, dek, aad),
	}, nil
}

// UnwrapDEK 解封任意保留版本，支持密钥轮换后的历史数据读取。
func (k *LocalFakeKMS) UnwrapDEK(_ context.Context, keyID, version string, ciphertext []byte) ([]byte, error) {
	k.mu.RLock()
	versions, ok := k.keys[keyID]
	if !ok {
		k.mu.RUnlock()
		return nil, ErrUnknownKey
	}
	var kek []byte
	for _, candidate := range versions {
		if candidate.version == version {
			kek = append([]byte(nil), candidate.kek...)
			break
		}
	}
	k.mu.RUnlock()
	if len(kek) == 0 {
		return nil, ErrDecrypt
	}
	aead, err := aesGCM(kek)
	if err != nil {
		return nil, err
	}
	if len(ciphertext) <= aead.NonceSize() {
		return nil, ErrDecrypt
	}
	dek, err := aead.Open(nil, ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():], fakeWrapAAD(keyID, version))
	if err != nil || len(dek) != 32 {
		return nil, ErrDecrypt
	}
	return dek, nil
}

func fakeWrapAAD(keyID, version string) []byte {
	return []byte("tcgp/l3/fake-kms/v1\x00" + keyID + "\x00" + version)
}

// EnvelopeService 使用一次性 DEK 加密字段，并将 KEK 版本和封装 DEK 写入密文头。
type EnvelopeService struct {
	kms       KMS
	keyID     string
	legacyKey []byte
}

// NewEnvelopeService 创建区域信封服务。legacyKey 只用于读取既有 pepper 派生格式，
// 必须独立配置，禁止回落到 identity pepper；为空时拒绝旧格式密文。
func NewEnvelopeService(kms KMS, keyID string, legacyKey []byte) (*EnvelopeService, error) {
	if kms == nil {
		return nil, errors.New("l3: KMS is required")
	}
	if strings.TrimSpace(keyID) == "" {
		return nil, errors.New("l3: KMS key id is required")
	}
	if len(legacyKey) > 0 && len(legacyKey) < minKeyBytes {
		return nil, ErrWeakKey
	}
	return &EnvelopeService{kms: kms, keyID: keyID, legacyKey: append([]byte(nil), legacyKey...)}, nil
}

// Encrypt 生成一次性 32 字节 DEK，并输出带密钥域和 KEK 版本的自描述密文。
func (s *EnvelopeService) Encrypt(ctx context.Context, plaintext string) ([]byte, error) {
	if plaintext == "" {
		return nil, nil
	}
	dek := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, fmt.Errorf("l3: generate DEK: %w", err)
	}
	defer clear(dek)
	wrapped, err := s.kms.WrapDEK(ctx, s.keyID, dek)
	if err != nil {
		return nil, fmt.Errorf("l3: wrap DEK: %w", err)
	}
	if wrapped.Version == "" || len(wrapped.Ciphertext) == 0 {
		return nil, errors.New("l3: KMS returned an invalid wrapped DEK")
	}
	header, err := encodeEnvelopeHeader(s.keyID, wrapped.Version, wrapped.Ciphertext)
	if err != nil {
		return nil, err
	}
	aead, err := aesGCM(dek)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("l3: generate nonce: %w", err)
	}
	ciphertext := append(append([]byte(nil), header...), nonce...)
	return aead.Seal(ciphertext, nonce, []byte(plaintext), header), nil
}

// Decrypt 解密当前或历史 KEK 版本封装的密文，也兼容独立 legacyKey 对应的旧格式。
func (s *EnvelopeService) Decrypt(ctx context.Context, ciphertext []byte) (string, error) {
	plaintext, _, err := s.decrypt(ctx, ciphertext)
	return plaintext, err
}

// DecryptAndRotate 解密并在旧格式或旧 KEK 版本时返回当前版本密文，供读路径持久化懒重加密结果。
func (s *EnvelopeService) DecryptAndRotate(ctx context.Context, ciphertext []byte) (plaintext string, rotated []byte, changed bool, err error) {
	if len(ciphertext) == 0 {
		return "", nil, false, nil
	}
	plaintext, version, err := s.decrypt(ctx, ciphertext)
	if err != nil {
		return "", nil, false, err
	}
	currentVersion, err := s.kms.CurrentVersion(ctx, s.keyID)
	if err != nil {
		return "", nil, false, fmt.Errorf("l3: current KEK version: %w", err)
	}
	if version == currentVersion {
		return plaintext, nil, false, nil
	}
	rotated, err = s.Encrypt(ctx, plaintext)
	if err != nil {
		return "", nil, false, err
	}
	return plaintext, rotated, true, nil
}

func (s *EnvelopeService) decrypt(ctx context.Context, ciphertext []byte) (string, string, error) {
	if len(ciphertext) == 0 {
		return "", "", nil
	}
	if !bytes.HasPrefix(ciphertext, []byte(envelopeMagic)) {
		plaintext, err := decryptLegacy(s.legacyKey, ciphertext)
		return plaintext, "", err
	}
	envelope, err := decodeEnvelope(ciphertext)
	if err != nil || envelope.keyID != s.keyID {
		return "", "", ErrDecrypt
	}
	dek, err := s.kms.UnwrapDEK(ctx, envelope.keyID, envelope.version, envelope.wrappedDEK)
	if err != nil {
		if errors.Is(err, ErrKMSUnavailable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return "", "", err
		}
		return "", "", ErrDecrypt
	}
	defer clear(dek)
	aead, err := aesGCM(dek)
	if err != nil {
		return "", "", err
	}
	if len(envelope.nonce) != aead.NonceSize() {
		return "", "", ErrDecrypt
	}
	plaintext, err := aead.Open(nil, envelope.nonce, envelope.sealed, envelope.header)
	if err != nil {
		return "", "", ErrDecrypt
	}
	return string(plaintext), envelope.version, nil
}

type envelope struct {
	header     []byte
	keyID      string
	version    string
	wrappedDEK []byte
	nonce      []byte
	sealed     []byte
}

func encodeEnvelopeHeader(keyID, version string, wrappedDEK []byte) ([]byte, error) {
	if len(keyID) == 0 || len(keyID) > maxKeyIDBytes || len(version) == 0 || len(version) > maxVersionBytes ||
		len(wrappedDEK) == 0 || len(wrappedDEK) > maxWrappedDEKLen {
		return nil, errors.New("l3: invalid envelope metadata")
	}
	header := make([]byte, envelopePrefix, envelopePrefix+len(keyID)+len(version)+len(wrappedDEK))
	copy(header, envelopeMagic)
	binary.BigEndian.PutUint16(header[4:6], uint16(len(keyID)))
	binary.BigEndian.PutUint16(header[6:8], uint16(len(version)))
	binary.BigEndian.PutUint32(header[8:12], uint32(len(wrappedDEK)))
	header = append(header, keyID...)
	header = append(header, version...)
	header = append(header, wrappedDEK...)
	return header, nil
}

func decodeEnvelope(ciphertext []byte) (envelope, error) {
	if len(ciphertext) < envelopePrefix || string(ciphertext[:4]) != envelopeMagic {
		return envelope{}, ErrDecrypt
	}
	keyIDLen := int(binary.BigEndian.Uint16(ciphertext[4:6]))
	versionLen := int(binary.BigEndian.Uint16(ciphertext[6:8]))
	wrappedLen := uint64(binary.BigEndian.Uint32(ciphertext[8:12]))
	metadataLen := uint64(envelopePrefix + keyIDLen + versionLen)
	if keyIDLen == 0 || keyIDLen > maxKeyIDBytes || versionLen == 0 || versionLen > maxVersionBytes ||
		wrappedLen == 0 || wrappedLen > maxWrappedDEKLen ||
		metadataLen+wrappedLen+gcmNonceSize+gcmTagSize > uint64(len(ciphertext)) {
		return envelope{}, ErrDecrypt
	}
	keyEnd := envelopePrefix + keyIDLen
	versionEnd := keyEnd + versionLen
	wrappedEnd := versionEnd + int(wrappedLen)
	nonceEnd := wrappedEnd + gcmNonceSize
	header := append([]byte(nil), ciphertext[:wrappedEnd]...)
	return envelope{
		header:     header,
		keyID:      string(ciphertext[envelopePrefix:keyEnd]),
		version:    string(ciphertext[keyEnd:versionEnd]),
		wrappedDEK: ciphertext[versionEnd:wrappedEnd],
		nonce:      ciphertext[wrappedEnd:nonceEnd],
		sealed:     ciphertext[nonceEnd:],
	}, nil
}

func decryptLegacy(key, ciphertext []byte) (string, error) {
	if len(key) < minKeyBytes {
		return "", ErrDecrypt
	}
	aead, err := legacyAEAD(key)
	if err != nil {
		return "", err
	}
	if len(ciphertext) <= aead.NonceSize() {
		return "", ErrDecrypt
	}
	plaintext, err := aead.Open(nil, ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():], nil)
	if err != nil {
		return "", ErrDecrypt
	}
	return string(plaintext), nil
}

func legacyAEAD(key []byte) (cipher.AEAD, error) {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(encKeyLabel))
	return aesGCM(mac.Sum(nil))
}

func aesGCM(key []byte) (cipher.AEAD, error) {
	if len(key) < minKeyBytes {
		return nil, ErrWeakKey
	}
	if len(key) > minKeyBytes {
		digest := sha256.Sum256(key)
		key = digest[:]
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("l3: init cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

// MaskHostname 仅保留首尾各 2 个字符，其余替换为 ***。空值返回 ***。
func MaskHostname(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return masked
	}
	runes := []rune(trimmed)
	if len(runes) <= 4 {
		return masked
	}
	return string(runes[:2]) + masked + string(runes[len(runes)-2:])
}

// MaskIP 仅保留 IPv4 前两段（或 IPv6 首段），其余网段脱敏。
func MaskIP(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return masked
	}
	if strings.Contains(trimmed, ":") {
		parts := strings.Split(trimmed, ":")
		kept := make([]string, 0, len(parts))
		kept = append(kept, parts[0])
		for range parts[1:] {
			kept = append(kept, "****")
		}
		return strings.Join(kept, ":")
	}
	parts := strings.Split(trimmed, ".")
	if len(parts) != 4 {
		return masked
	}
	return parts[0] + "." + parts[1] + ".***.***"
}

// MaskMAC 仅保留 OUI 前三段，其余置为 **。
func MaskMAC(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return masked
	}
	separator := ":"
	parts := strings.Split(strings.ReplaceAll(strings.ToLower(trimmed), "-", ":"), ":")
	if len(parts) != 6 {
		return masked
	}
	return strings.Join(parts[:3], separator) + separator + strings.Join([]string{"**", "**", "**"}, separator)
}
