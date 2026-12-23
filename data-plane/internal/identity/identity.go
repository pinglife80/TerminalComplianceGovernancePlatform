// Package identity 按稳定键优先级派生 device_id 与确定性 HMAC 索引。
//
// 设计依据：系统设计 §5.3、STD-DATA-001 §4/§5、STD-BE-001 §7。
// device_id 派生公式：
//
//	device_id = base32(HMAC-SHA-256(tenantRegionPepper, region_id || key_type || normalized_key))[:26]
//
// 其中 tenantRegionPepper 由区域级长期 pepper 结合租户与区域派生，
// 因此同一终端在不同租户或区域得到不同 device_id，跨租户/跨区域不可关联。
// 本包只输出不可逆摘要，不记录原始 MAC/IP/主机名。
package identity

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/tcgp/data-plane/internal/ingest"
)

const (
	// KeyTypeMAC 全局唯一 MAC（U/L 位为 0）。
	KeyTypeMAC = "mac"
	// KeyTypeCertFingerprint 802.1X/EAP 证书指纹。
	KeyTypeCertFingerprint = "cert_fingerprint"
	// KeyTypeAccount 设备证明后绑定的账号，结果标记 user_bound。
	KeyTypeAccount = "account"
	// KeyTypeIPHostname 受控网段内的 IP + 主机名组合。
	KeyTypeIPHostname = "ip_hostname"
	// KeyTypeSysName SNMP sysName。
	KeyTypeSysName = "sysname"
)

const (
	minPepperBytes = 32
	hmacSaltBytes  = 32
	deviceIDLength = 26
	kdfLabel       = "tcgp/identity/kdf/v1"
	deviceIDLabel  = "tcgp/identity/device-id/v1"
	indexLabel     = "tcgp/identity/index/v1"
)

var (
	// ErrEmptyTenant 表示未提供租户上下文。
	ErrEmptyTenant = errors.New("identity: tenant id is required")
	// ErrEmptyRegion 表示未提供区域上下文。
	ErrEmptyRegion = errors.New("identity: region id is required")
	// ErrWeakPepper 表示 identity pepper 长度不足 32 字节，无法满足长期密钥要求。
	ErrWeakPepper = errors.New("identity: pepper must be at least 32 bytes")
	// ErrWeakHMACKey 保留兼容错误定义；HMAC 主密钥现由 KMS 管理，不再经应用配置传入。
	ErrWeakHMACKey = errors.New("identity: HMAC master key must be at least 32 bytes")
	// ErrWeakHMACSalt 表示 KMS 返回的 HMAC 盐长度不是 32 字节。
	ErrWeakHMACSalt = errors.New("identity: HMAC salt must be 32 bytes")
	// ErrMissingSaltSource 表示未提供 KMS HMAC 盐派生源。
	ErrMissingSaltSource = errors.New("identity: HMAC salt source is required")
	// ErrSameHMACSalt 表示轮换双写窗口的新旧 HMAC 盐相同，必须 fail-closed 拒绝启动。
	ErrSameHMACSalt = errors.New("identity: previous HMAC salt must differ from active salt")
	// ErrNoStableKey 表示事件中不存在可用的稳定候选键。
	ErrNoStableKey = errors.New("identity: no eligible stable key")
	// ErrEmptyIndexField 表示索引字段名为空。
	ErrEmptyIndexField = errors.New("identity: index field is required")
	// ErrInvalidIndexValue 表示待索引的值无法规范化。
	ErrInvalidIndexValue = errors.New("identity: invalid index value")
)

// Input 是一次身份派生所需的上下文与候选键。
// DeviceAttested 表示事件已通过设备证明，只有此时账号才可作为稳定键。
// NATObserved 表示观测到地址转换，IP 组合键仅作会话属性，不参与派生。
type Input struct {
	TenantID       string
	RegionID       string
	Keys           []ingest.DeviceKey
	DeviceAttested bool
	NATObserved    bool
}

// Result 是派生结果。KeyHash 为所选键的 32 字节 HMAC 索引，
// 对应 *_hmac 或 device_id_hash 列；不包含任何 L3 明文。
type Result struct {
	DeviceID        string
	KeyType         string
	UserBound       bool
	Conflict        bool
	KeyHash         []byte
	PreviousKeyHash []byte
}

// HMACSaltSource 在 KMS 侧按 KDF(租户主密钥, region_id) 派生区域 HMAC 盐。
// 盐只允许缓存在进程内存，禁止落库、写入日志或随数据导出。
type HMACSaltSource interface {
	HMACSalt(ctx context.Context, tenantID, regionID string) ([]byte, error)
}

// PreviousHMACSaltSource 是支持轮换双写窗口的盐派生源；上一代盐仅用于旧索引查询与重建校验。
type PreviousHMACSaltSource interface {
	HMACSaltSource
	PreviousHMACSalt(ctx context.Context, tenantID, regionID string) ([]byte, error)
	RotationActive() bool
}

// IndexPair 是由同一字段值派生的当前与上一代 HMAC 索引；上一代仅在轮换双写窗口内非空。
type IndexPair struct {
	Active   []byte
	Previous []byte
}

// Deriver 持有身份派生 pepper 与 KMS HMAC 盐派生源，禁止复用密钥职责。
// device_id 只依赖 identity pepper；字段/审计索引只依赖 KMS 派生的区域 HMAC 盐。
type Deriver struct {
	identityPepper    []byte
	salts             HMACSaltSource
	previousSalts     HMACSaltSource
	saltCache         sync.Map // tenantID + "\x00" + regionID -> []byte（仅进程内存）
	previousSaltCache sync.Map // 同上，仅轮换双写窗口使用
}

// NewDeriver 使用长期 identity pepper 与 KMS HMAC 盐派生源构造派生器。
func NewDeriver(identityPepper []byte, salts HMACSaltSource) (*Deriver, error) {
	if len(identityPepper) < minPepperBytes {
		return nil, ErrWeakPepper
	}
	if salts == nil {
		return nil, ErrMissingSaltSource
	}
	deriver := &Deriver{
		identityPepper: append([]byte(nil), identityPepper...),
		salts:          salts,
	}
	if rotating, ok := salts.(PreviousHMACSaltSource); ok && rotating.RotationActive() {
		deriver.previousSalts = rotating
	}
	return deriver, nil
}

// RotationActive 表示是否处于 HMAC 盐轮换双写窗口。
func (d *Deriver) RotationActive() bool {
	return d != nil && d.previousSalts != nil
}

// Prepare 预取并缓存指定租户/区域的 HMAC 盐，用于启动时 fail-closed 校验 KMS 可用性。
// 轮换双写窗口内同时预取上一代盐并校验其与当前盐不同。
func (d *Deriver) Prepare(ctx context.Context, tenantID, regionID string) error {
	active, err := d.hmacSalt(ctx, tenantID, regionID)
	if err != nil {
		return err
	}
	previous, err := d.previousSalt(ctx, tenantID, regionID)
	if err != nil {
		return err
	}
	if previous != nil && bytes.Equal(active, previous) {
		return ErrSameHMACSalt
	}
	return nil
}

// Derive 按“MAC > 证书指纹 > 设备证明账号 > ip:hostname > sysName”选择稳定键。
// 本地管理位 MAC、IPv6 隐私地址与 NAT 后地址会被排除；无可用键时返回 ErrNoStableKey。
func (d *Deriver) Derive(in Input) (Result, error) {
	return d.DeriveContext(context.Background(), in)
}

// DeriveContext 是带上下文与 KMS 盐派生的 Derive。
func (d *Deriver) DeriveContext(ctx context.Context, in Input) (Result, error) {
	tenant := strings.TrimSpace(in.TenantID)
	region := strings.TrimSpace(in.RegionID)
	if tenant == "" {
		return Result{}, ErrEmptyTenant
	}
	if region == "" {
		return Result{}, ErrEmptyRegion
	}
	candidates := collectCandidates(in)
	key, conflict, ok := selectCandidate(candidates)
	if !ok {
		return Result{}, ErrNoStableKey
	}
	salt, err := d.hmacSalt(ctx, tenant, region)
	if err != nil {
		return Result{}, err
	}
	previousSalt, err := d.previousSalt(ctx, tenant, region)
	if err != nil {
		return Result{}, err
	}
	result := Result{
		DeviceID:  d.deviceID(tenant, region, key.keyType, key.value),
		KeyType:   key.keyType,
		UserBound: key.userBound,
		Conflict:  conflict,
		KeyHash:   d.indexWithSalt(salt, region, key.keyType, key.value),
	}
	if len(previousSalt) > 0 {
		result.PreviousKeyHash = d.indexWithSalt(previousSalt, region, key.keyType, key.value)
	}
	return result, nil
}

// Index 返回字段值的 32 字节确定性 HMAC 索引，用于 *_hmac 等值查询与唯一约束。
// 索引密钥由 KMS 按 KDF(租户主密钥, region_id) 派生，因此跨租户、跨区域不可关联。
func (d *Deriver) Index(tenantID, regionID, field, value string) ([]byte, error) {
	return d.IndexContext(context.Background(), tenantID, regionID, field, value)
}

// IndexContext 是带上下文与 KMS 盐派生的 Index。
func (d *Deriver) IndexContext(ctx context.Context, tenantID, regionID, field, value string) ([]byte, error) {
	pair, err := d.IndexPairContext(ctx, tenantID, regionID, field, value)
	if err != nil {
		return nil, err
	}
	return pair.Active, nil
}

// IndexPairContext 同时返回当前与上一代 HMAC 索引，用于轮换双写窗口内的双写与双读。
func (d *Deriver) IndexPairContext(ctx context.Context, tenantID, regionID, field, value string) (IndexPair, error) {
	tenant := strings.TrimSpace(tenantID)
	region := strings.TrimSpace(regionID)
	if tenant == "" {
		return IndexPair{}, ErrEmptyTenant
	}
	if region == "" {
		return IndexPair{}, ErrEmptyRegion
	}
	normalizedField := strings.ToLower(strings.TrimSpace(field))
	if normalizedField == "" {
		return IndexPair{}, ErrEmptyIndexField
	}
	normalized, ok := canonicalFieldValue(normalizedField, value)
	if !ok {
		return IndexPair{}, fmt.Errorf("%w: %s", ErrInvalidIndexValue, normalizedField)
	}
	salt, err := d.hmacSalt(ctx, tenant, region)
	if err != nil {
		return IndexPair{}, err
	}
	previousSalt, err := d.previousSalt(ctx, tenant, region)
	if err != nil {
		return IndexPair{}, err
	}
	pair := IndexPair{Active: d.indexWithSalt(salt, region, normalizedField, normalized)}
	if len(previousSalt) > 0 {
		pair.Previous = d.indexWithSalt(previousSalt, region, normalizedField, normalized)
	}
	return pair, nil
}

func (d *Deriver) hmacSalt(ctx context.Context, tenant, region string) ([]byte, error) {
	return d.cachedSalt(ctx, tenant, region, &d.saltCache, d.salts, "HMAC salt")
}

func (d *Deriver) previousSalt(ctx context.Context, tenant, region string) ([]byte, error) {
	if d.previousSalts == nil {
		return nil, nil
	}
	source, ok := d.previousSalts.(PreviousHMACSaltSource)
	if !ok {
		return nil, ErrMissingSaltSource
	}
	return d.cachedSaltWith(ctx, tenant, region, &d.previousSaltCache,
		func(ctx context.Context, tenant, region string) ([]byte, error) {
			return source.PreviousHMACSalt(ctx, tenant, region)
		}, "previous HMAC salt")
}

func (d *Deriver) cachedSalt(ctx context.Context, tenant, region string, cache *sync.Map,
	fetch HMACSaltSource, label string,
) ([]byte, error) {
	return d.cachedSaltWith(ctx, tenant, region, cache, fetch.HMACSalt, label)
}

func (d *Deriver) cachedSaltWith(ctx context.Context, tenant, region string, cache *sync.Map,
	fetch func(context.Context, string, string) ([]byte, error), label string,
) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cacheKey := tenant + "\x00" + region
	if cached, ok := cache.Load(cacheKey); ok {
		return cached.([]byte), nil
	}
	salt, err := fetch(ctx, tenant, region)
	if err != nil {
		return nil, fmt.Errorf("identity: derive %s: %w", label, err)
	}
	if len(salt) != hmacSaltBytes {
		return nil, ErrWeakHMACSalt
	}
	copied := append([]byte(nil), salt...)
	actual, _ := cache.LoadOrStore(cacheKey, copied)
	return actual.([]byte), nil
}

type candidate struct {
	keyType   string
	value     string
	userBound bool
}

type candidateSet map[string][]string

func collectCandidates(in Input) candidateSet {
	set := candidateSet{}
	for _, key := range in.Keys {
		keyType := strings.ToLower(strings.TrimSpace(key.Type))
		value, ok := eligibleValue(keyType, key.Value, in)
		if !ok {
			continue
		}
		set[keyType] = appendUnique(set[keyType], value)
	}
	return set
}

func eligibleValue(keyType, value string, in Input) (string, bool) {
	switch keyType {
	case KeyTypeMAC:
		mac, ok := canonicalMAC(value)
		if !ok || locallyAdministered(mac) {
			return "", false
		}
		return mac, true
	case KeyTypeCertFingerprint:
		fingerprint := canonicalFingerprint(value)
		return fingerprint, fingerprint != ""
	case KeyTypeAccount:
		if !in.DeviceAttested {
			return "", false
		}
		account := normalizeText(value)
		return account, account != ""
	case KeyTypeIPHostname:
		if in.NATObserved {
			return "", false
		}
		return canonicalIPHostname(value)
	case KeyTypeSysName:
		sysname := normalizeHostname(value)
		return sysname, sysname != ""
	default:
		// mac_randomized 与 hostname 等优先级为 0 的键仅作会话属性。
		return "", false
	}
}

func selectCandidate(set candidateSet) (candidate, bool, bool) {
	order := []struct {
		keyType   string
		userBound bool
	}{
		{KeyTypeMAC, false},
		{KeyTypeCertFingerprint, false},
		{KeyTypeAccount, true},
		{KeyTypeIPHostname, false},
		{KeyTypeSysName, false},
	}
	for _, item := range order {
		values := set[item.keyType]
		if len(values) == 0 {
			continue
		}
		return candidate{
			keyType:   item.keyType,
			value:     values[0],
			userBound: item.userBound,
		}, len(values) > 1, true
	}
	return candidate{}, false, false
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	values = append(values, value)
	sort.Strings(values)
	return values
}

func (d *Deriver) tenantRegionKey(masterKey []byte, tenant, region string) []byte {
	return hashParts(masterKey, kdfLabel, tenant, region)
}

func (d *Deriver) deviceID(tenant, region, keyType, key string) string {
	digest := hashParts(d.tenantRegionKey(d.identityPepper, tenant, region), deviceIDLabel, region, keyType, key)
	encoded := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(digest)
	return strings.ToLower(encoded)[:deviceIDLength]
}

func (d *Deriver) indexWithSalt(salt []byte, region, field, value string) []byte {
	return hashParts(salt, indexLabel, region, field, value)
}

func hashParts(key []byte, label string, parts ...string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(label))
	for _, part := range parts {
		mac.Write([]byte{0})
		mac.Write([]byte(part))
	}
	return mac.Sum(nil)
}

func canonicalFieldValue(field, value string) (string, bool) {
	switch field {
	case KeyTypeMAC:
		return canonicalMAC(value)
	case "ip":
		return canonicalIP(value)
	case "hostname", KeyTypeSysName:
		hostname := normalizeHostname(value)
		return hostname, hostname != ""
	case KeyTypeAccount, "user":
		account := normalizeText(value)
		return account, account != ""
	case KeyTypeCertFingerprint, "cert":
		fingerprint := canonicalFingerprint(value)
		return fingerprint, fingerprint != ""
	case KeyTypeIPHostname:
		return canonicalIPHostname(value)
	default:
		normalized := normalizeText(value)
		return normalized, normalized != ""
	}
}

func canonicalMAC(value string) (string, bool) {
	cleaned := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").
		Replace(strings.ToLower(strings.TrimSpace(value)))
	if len(cleaned) != 12 {
		return "", false
	}
	decoded, err := hex.DecodeString(cleaned)
	if err != nil {
		return "", false
	}
	parts := make([]string, len(decoded))
	for index, octet := range decoded {
		parts[index] = fmt.Sprintf("%02x", octet)
	}
	return strings.Join(parts, ":"), true
}

// locallyAdministered 表示 U/L 位为 1 的随机化 MAC，不能作为稳定键。
func locallyAdministered(mac string) bool {
	first := strings.SplitN(mac, ":", 2)[0]
	octet, err := strconv.ParseUint(first, 16, 8)
	return err == nil && octet&0x02 != 0
}

func canonicalFingerprint(value string) string {
	return strings.NewReplacer(":", "", "-", "", " ", "").
		Replace(strings.ToLower(strings.TrimSpace(value)))
}

func canonicalIP(value string) (string, bool) {
	ip := net.ParseIP(strings.TrimSpace(value))
	if ip == nil {
		return "", false
	}
	return ip.String(), true
}

func canonicalIPHostname(value string) (string, bool) {
	parts := strings.SplitN(strings.TrimSpace(value), "|", 2)
	if len(parts) != 2 {
		return "", false
	}
	ip, ok := canonicalIP(parts[0])
	if !ok || unstableIPv6Address(net.ParseIP(ip)) {
		return "", false
	}
	hostname := normalizeHostname(parts[1])
	if hostname == "" {
		return "", false
	}
	return ip + "|" + hostname, true
}

// unstableIPv6Address 判定 IPv6 地址是否可作为稳定键：
// 链路本地、组播、环回与未指定地址不可用；
// RFC 4941 临时地址的随机 IID 的 U/L 位为 0，同样不可用。
func unstableIPv6Address(ip net.IP) bool {
	if ip == nil || ip.To4() != nil {
		return false
	}
	v6 := ip.To16()
	if v6 == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return true
	}
	return v6[8]&0x02 == 0
}

func normalizeText(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func normalizeHostname(value string) string {
	return strings.TrimSuffix(normalizeText(value), ".")
}
