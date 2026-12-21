// Package l3 提供区域侧 L3 敏感字段（MAC/IP/主机名）的本地加解密与脱敏展示。
//
// 设计依据：系统设计 §8.3、STD-DATA-001 §6。
// 数据库只保存 AES-256-GCM 密文与确定性 HMAC 索引；列表接口只返回脱敏后的摘要，
// 明文仅在具备 device:sensitive:read 权限并写入审计后由服务端短暂解密返回。
package l3

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	encKeyLabel = "tcgp/l3/enc/v1"
	minPepper   = 32
	masked      = "***"
)

var (
	// ErrWeakKey 表示 pepper 不足以派生 L3 加密密钥。
	ErrWeakKey = errors.New("l3: pepper must be at least 32 bytes")
	// ErrDecrypt 表示密文无法解密或已损坏。
	ErrDecrypt = errors.New("l3: decrypt ciphertext")
)

// Encrypt 使用由 pepper 派生的 AES-256-GCM 密钥加密明文，输出 nonce||ciphertext。
func Encrypt(pepper []byte, plaintext string) ([]byte, error) {
	aead, err := newAEAD(pepper)
	if err != nil {
		return nil, err
	}
	if plaintext == "" {
		return nil, nil
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("l3: generate nonce: %w", err)
	}
	return aead.Seal(nonce, nonce, []byte(plaintext), nil), nil
}

// Decrypt 解密 Encrypt 产生的密文。
func Decrypt(pepper []byte, ciphertext []byte) (string, error) {
	if len(ciphertext) == 0 {
		return "", nil
	}
	aead, err := newAEAD(pepper)
	if err != nil {
		return "", err
	}
	if len(ciphertext) <= aead.NonceSize() {
		return "", ErrDecrypt
	}
	nonce, sealed := ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():]
	plaintext, err := aead.Open(nil, nonce, sealed, nil)
	if err != nil {
		return "", ErrDecrypt
	}
	return string(plaintext), nil
}

func newAEAD(pepper []byte) (cipher.AEAD, error) {
	if len(pepper) < minPepper {
		return nil, ErrWeakKey
	}
	mac := hmac.New(sha256.New, pepper)
	mac.Write([]byte(encKeyLabel))
	key := mac.Sum(nil)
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
