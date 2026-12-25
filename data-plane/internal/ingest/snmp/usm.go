package snmp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"strings"
	"sync"
	"time"
)

const (
	// AuthProtocolMD5 对应 HMAC-MD5-96（12 字节认证参数）。
	AuthProtocolMD5 = "MD5"
	// AuthProtocolSHA 对应 HMAC-SHA-96（12 字节认证参数）。
	AuthProtocolSHA = "SHA"
	// AuthProtocolSHA224 对应 HMAC-SHA-224-128（16 字节认证参数，RFC 7860）。
	AuthProtocolSHA224 = "SHA224"
	// AuthProtocolSHA256 对应 HMAC-SHA-256-192（24 字节认证参数，RFC 7860）。
	AuthProtocolSHA256 = "SHA256"
	// AuthProtocolSHA384 对应 HMAC-SHA-384-256（32 字节认证参数，RFC 7860）。
	AuthProtocolSHA384 = "SHA384"
	// AuthProtocolSHA512 对应 HMAC-SHA-512-384（48 字节认证参数，RFC 7860）。
	AuthProtocolSHA512 = "SHA512"
	// PrivProtocolAES 对应 AES-128-CFB（RFC 3826）。
	PrivProtocolAES = "AES"
	// PrivProtocolDES 对应 DES-CBC（RFC 3414 §8.1.1.1）。
	PrivProtocolDES = "DES"
	// PrivProtocol3DES 对应 3DES-EDE-CBC（USM 3DES 扩展，24 字节密钥 + 8 字节 pre-IV）。
	PrivProtocol3DES = "3DES"

	usmKeyExpansionLength = 1048576
	usmDefaultTimeWindow  = 150 * time.Second
	usmDefaultMaxEngines  = 4096
)

// Security 是 SNMP 接入安全配置：v1/v2c 团体字、v3 用户名及 USM authNoPriv/authPriv 口令。
// 口令仅用于常量时间校验与本地密钥派生，不写入事件字段或日志。
type Security struct {
	Community        string
	V3User           string
	V3AuthProtocol   string
	V3AuthPassphrase string
	V3PrivProtocol   string
	V3PrivPassphrase string
}

// NormalizeAuthProtocol 归一 v3 认证协议名称（空值对应 SHA/SHA-1）；返回错误表示不支持。
func NormalizeAuthProtocol(name string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "", "SHA", "SHA1", "SHA-1":
		return AuthProtocolSHA, nil
	case "MD5":
		return AuthProtocolMD5, nil
	case "SHA224", "SHA-224":
		return AuthProtocolSHA224, nil
	case "SHA256", "SHA-256":
		return AuthProtocolSHA256, nil
	case "SHA384", "SHA-384":
		return AuthProtocolSHA384, nil
	case "SHA512", "SHA-512":
		return AuthProtocolSHA512, nil
	default:
		return "", fmt.Errorf("snmp: unsupported v3 auth protocol %q", name)
	}
}

// NormalizePrivProtocol 归一 v3 加密协议名称（空值对应 AES/AES-128）；
// 支持 RFC 3826 AES-128-CFB、RFC 3414 DES-CBC 与 USM 3DES-EDE-CBC。
func NormalizePrivProtocol(name string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "", "AES", "AES128", "AES-128":
		return PrivProtocolAES, nil
	case "DES":
		return PrivProtocolDES, nil
	case "3DES", "DES3", "TRIPLEDES", "TRIPLE-DES":
		return PrivProtocol3DES, nil
	default:
		return "", fmt.Errorf("snmp: unsupported v3 priv protocol %q", name)
	}
}

func authAlgorithm(protocol string) (func() hash.Hash, int, error) {
	normalized, err := NormalizeAuthProtocol(protocol)
	if err != nil {
		return nil, 0, err
	}
	switch normalized {
	case AuthProtocolMD5:
		return md5.New, 12, nil
	case AuthProtocolSHA:
		return sha1.New, 12, nil
	case AuthProtocolSHA224:
		return sha256.New224, 16, nil
	case AuthProtocolSHA256:
		return sha256.New, 24, nil
	case AuthProtocolSHA384:
		return sha512.New384, 32, nil
	case AuthProtocolSHA512:
		return sha512.New, 48, nil
	default:
		return nil, 0, fmt.Errorf("snmp: unsupported v3 auth protocol %q", protocol)
	}
}

// localizedKey 按 RFC 3414 §2.6 将口令扩展为 1MiB 摘要后再用权威引擎 ID 本地化。
func localizedKey(newHash func() hash.Hash, passphrase string, engineID []byte) []byte {
	digest := newHash()
	remaining := usmKeyExpansionLength
	for remaining > 0 {
		chunk := passphrase
		if len(chunk) > remaining {
			chunk = chunk[:remaining]
		}
		_, _ = digest.Write([]byte(chunk))
		remaining -= len(chunk)
	}
	ku := digest.Sum(nil)
	digest = newHash()
	_, _ = digest.Write(ku)
	_, _ = digest.Write(engineID)
	_, _ = digest.Write(ku)
	return digest.Sum(nil)
}

func verifyUSMAuthentication(packet []byte, usm berValue, security Security, engineID []byte) error {
	if subtle.ConstantTimeCompare(usm.children[3].data, []byte(security.V3User)) != 1 {
		return errors.New("snmp: USM user mismatch")
	}
	newHash, paramLength, err := authAlgorithm(security.V3AuthProtocol)
	if err != nil {
		return err
	}
	authParams := usm.children[4]
	if len(authParams.data) != paramLength {
		return fmt.Errorf("snmp: invalid USM auth parameter length %d, want %d",
			len(authParams.data), paramLength)
	}
	if authParams.dataStart < 0 || authParams.dataStart+len(authParams.data) > len(packet) {
		return errors.New("snmp: USM auth parameters out of packet bounds")
	}
	key := localizedKey(newHash, security.V3AuthPassphrase, engineID)
	zeroed := append([]byte(nil), packet...)
	for index := authParams.dataStart; index < authParams.dataStart+len(authParams.data); index++ {
		zeroed[index] = 0
	}
	mac := hmac.New(newHash, key)
	_, _ = mac.Write(zeroed)
	expected := mac.Sum(nil)[:paramLength]
	if subtle.ConstantTimeCompare(authParams.data, expected) != 1 {
		return errors.New("snmp: USM authentication failed")
	}
	return nil
}

func decryptUSMScopedPDU(
	ciphertext []byte, security Security, engineID []byte, boots, engineTime int64, privParams []byte,
) ([]byte, error) {
	protocol, err := NormalizePrivProtocol(security.V3PrivProtocol)
	if err != nil {
		return nil, err
	}
	if len(privParams) != 8 {
		return nil, fmt.Errorf("snmp: invalid USM privacy parameter length %d, want 8", len(privParams))
	}
	newHash, _, err := authAlgorithm(security.V3AuthProtocol)
	if err != nil {
		return nil, err
	}
	key := localizedKey(newHash, security.V3PrivPassphrase, engineID)
	switch protocol {
	case PrivProtocolAES:
		if len(key) < aes.BlockSize {
			return nil, errors.New("snmp: derived USM privacy key too short")
		}
		block, err := aes.NewCipher(key[:aes.BlockSize])
		if err != nil {
			return nil, fmt.Errorf("snmp: init AES cipher: %w", err)
		}
		iv := make([]byte, aes.BlockSize)
		binary.BigEndian.PutUint32(iv[0:4], uint32(boots))
		binary.BigEndian.PutUint32(iv[4:8], uint32(engineTime))
		copy(iv[8:16], privParams)
		plaintext := make([]byte, len(ciphertext))
		cipher.NewCFBDecrypter(block, iv).XORKeyStream(plaintext, ciphertext)
		return plaintext, nil
	case PrivProtocolDES, PrivProtocol3DES:
		if len(ciphertext) == 0 || len(ciphertext)%des.BlockSize != 0 {
			return nil, fmt.Errorf("snmp: invalid %s ciphertext length %d", protocol, len(ciphertext))
		}
		var (
			block              cipher.Block
			keyBytes, preIVPos int
		)
		switch protocol {
		case PrivProtocolDES:
			keyBytes, preIVPos = 8, 8
			if len(key) < preIVPos+des.BlockSize {
				return nil, errors.New("snmp: derived USM privacy key too short")
			}
			block, err = des.NewCipher(key[:keyBytes])
		case PrivProtocol3DES:
			keyBytes, preIVPos = 24, 24
			if len(key) < preIVPos+des.BlockSize {
				return nil, errors.New("snmp: derived USM privacy key too short")
			}
			block, err = des.NewTripleDESCipher(key[:keyBytes])
		}
		if err != nil {
			return nil, fmt.Errorf("snmp: init %s cipher: %w", protocol, err)
		}
		iv := make([]byte, des.BlockSize)
		for index := 0; index < des.BlockSize; index++ {
			iv[index] = key[preIVPos+index] ^ privParams[index]
		}
		plaintext := make([]byte, len(ciphertext))
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(plaintext, ciphertext)
		return plaintext, nil
	default:
		return nil, fmt.Errorf("snmp: unsupported v3 priv protocol %q", security.V3PrivProtocol)
	}
}

// usmPrivacyAllowsPadding 报告加密协议是否允许 DES/3DES CBC 的块填充尾部。
func usmPrivacyAllowsPadding(security Security) bool {
	protocol, err := NormalizePrivProtocol(security.V3PrivProtocol)
	if err != nil {
		return false
	}
	return protocol == PrivProtocolDES || protocol == PrivProtocol3DES
}

type usmClockEntry struct {
	boots      int64
	engineTime int64
}

// USMClock 维护按权威引擎 ID 的 v3 时间窗缓存（RFC 3414 §3.2.7），默认窗口 150 秒。
// 首次出现的引擎接受并记录；后续报文要求 boots 不回退且 engineTime 处于 ±窗口内。
type USMClock struct {
	mu         sync.Mutex
	entries    map[string]usmClockEntry
	window     int64
	maxEntries int
}

func NewUSMClock() *USMClock {
	return &USMClock{
		entries:    make(map[string]usmClockEntry),
		window:     int64(usmDefaultTimeWindow / time.Second),
		maxEntries: usmDefaultMaxEngines,
	}
}

// Check 校验并更新引擎时间状态；boots/engineTime 不得为负。
func (c *USMClock) Check(engineID []byte, boots, engineTime int64, _ time.Time) error {
	if len(engineID) == 0 {
		return errors.New("snmp: empty USM engine ID")
	}
	if boots < 0 || engineTime < 0 {
		return errors.New("snmp: invalid USM engine time")
	}
	key := hex.EncodeToString(engineID)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]usmClockEntry)
	}
	if c.window <= 0 {
		c.window = int64(usmDefaultTimeWindow / time.Second)
	}
	if c.maxEntries <= 0 {
		c.maxEntries = usmDefaultMaxEngines
	}
	entry, exists := c.entries[key]
	if exists {
		if boots < entry.boots {
			return errors.New("snmp: USM engine boots regressed")
		}
		if boots == entry.boots {
			delta := engineTime - entry.engineTime
			if delta < -c.window || delta > c.window {
				return errors.New("snmp: USM engine time outside window")
			}
		}
		if boots > entry.boots || engineTime > entry.engineTime {
			c.entries[key] = usmClockEntry{boots: boots, engineTime: engineTime}
		}
		return nil
	}
	if len(c.entries) >= c.maxEntries {
		for oldestKey := range c.entries {
			delete(c.entries, oldestKey)
			break
		}
	}
	c.entries[key] = usmClockEntry{boots: boots, engineTime: engineTime}
	return nil
}
