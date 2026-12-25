// Package ippool 管理区域 IPv4 地址池并基于设备当前 IP 计算利用率（FR-IDN-04）。
package ippool

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"time"
)

// Scope 限制一次数据库操作只能访问一个租户与区域。
type Scope struct {
	TenantID string
	RegionID string
}

var (
	// ErrInvalid 表示 IP 池参数非法。
	ErrInvalid = errors.New("ippool: invalid request")
	// ErrConflict 表示 CIDR 或名称已存在。
	ErrConflict = errors.New("ippool: conflict")
)

// Pool 是区域 IP 地址池视图（含按当前设备 IP 计算的利用率）。
type Pool struct {
	PoolID         string    `json:"poolId"`
	TenantID       string    `json:"tenantId"`
	RegionID       string    `json:"regionId"`
	Name           string    `json:"name"`
	CIDR           string    `json:"cidr"`
	VLAN           string    `json:"vlan,omitempty"`
	Description    string    `json:"description,omitempty"`
	TotalAddresses int       `json:"totalAddresses"`
	UsedAddresses  int       `json:"usedAddresses"`
	Utilization    float64   `json:"utilization"`
	CreatedBy      string    `json:"createdBy"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedBy      string    `json:"updatedBy"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// CreateInput 是创建 IP 池的参数。
type CreateInput struct {
	Name        string
	CIDR        string
	VLAN        string
	Description string
	Actor       string
}

// Store 持久化 IP 池并计算使用量。
type Store interface {
	Create(context.Context, Scope, Pool) (Pool, error)
	List(context.Context, Scope) ([]Pool, error)
}

// AuditWriter 将 IP 池管理操作追加到区域审计链。
type AuditWriter interface {
	Record(ctx context.Context, scope Scope, actor, action, resource string,
		before, after map[string]any, result string, occurredAt time.Time) error
}

// Service 提供 IP 池创建与利用率查询。
type Service struct {
	store Store
	audit AuditWriter
	now   func() time.Time
}

type ServiceOption func(*Service)

func WithClock(now func() time.Time) ServiceOption {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

func NewService(store Store, audit AuditWriter, options ...ServiceOption) *Service {
	service := &Service{store: store, audit: audit, now: time.Now}
	for _, option := range options {
		option(service)
	}
	return service
}

// ListPools 返回当前租户/区域的 IP 池（按名称排序）。
func (s *Service) ListPools(ctx context.Context, scope Scope) ([]Pool, error) {
	if err := validateScope(scope); err != nil {
		return nil, err
	}
	pools, err := s.store.List(ctx, scope)
	if err != nil {
		return nil, err
	}
	if pools == nil {
		pools = []Pool{}
	}
	return pools, nil
}

// CreatePool 校验 CIDR/VLAN 并创建 IP 池，写区域审计。
func (s *Service) CreatePool(ctx context.Context, scope Scope, input CreateInput) (Pool, error) {
	if err := validateScope(scope); err != nil {
		return Pool{}, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 128 {
		return Pool{}, fmt.Errorf("%w: name is required and <=128 chars", ErrInvalid)
	}
	network, err := parseIPv4CIDR(input.CIDR)
	if err != nil {
		return Pool{}, err
	}
	vlan := strings.TrimSpace(input.VLAN)
	if vlan != "" {
		number, parseErr := strconv.Atoi(vlan)
		if parseErr != nil || number < 1 || number > 4094 {
			return Pool{}, fmt.Errorf("%w: vlan must be 1-4094", ErrInvalid)
		}
		vlan = strconv.Itoa(number)
	}
	description := strings.TrimSpace(input.Description)
	if len([]rune(description)) > 256 {
		return Pool{}, fmt.Errorf("%w: description exceeds 256 chars", ErrInvalid)
	}
	actor := strings.TrimSpace(input.Actor)
	if actor == "" {
		actor = "unknown"
	}
	actor = truncateText(actor, 128)
	now := s.now().UTC()
	ones, _ := network.Mask.Size()
	pool := Pool{
		PoolID:         newPoolID(),
		TenantID:       scope.TenantID,
		RegionID:       scope.RegionID,
		Name:           name,
		CIDR:           network.String(),
		VLAN:           vlan,
		Description:    description,
		TotalAddresses: totalAddresses(ones),
		CreatedBy:      actor,
		CreatedAt:      now,
		UpdatedBy:      actor,
		UpdatedAt:      now,
	}
	saved, err := s.store.Create(ctx, scope, pool)
	if err != nil {
		return Pool{}, err
	}
	if s.audit != nil {
		after := map[string]any{
			"pool_id":         saved.PoolID,
			"name":            saved.Name,
			"cidr":            saved.CIDR,
			"vlan":            saved.VLAN,
			"description":     saved.Description,
			"total_addresses": saved.TotalAddresses,
		}
		if auditErr := s.audit.Record(ctx, scope, actor, "ip_pool.create",
			"ip-pool:"+saved.PoolID, nil, after, "SUCCESS", now); auditErr != nil {
			return Pool{}, auditErr
		}
	}
	return saved, nil
}

// MemoryStore 是内存 IP 池存储（单测/无数据库场景，使用量保持 0）。
type MemoryStore struct {
	pools map[string]Pool
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{pools: make(map[string]Pool)}
}

func (s *MemoryStore) Create(_ context.Context, scope Scope, pool Pool) (Pool, error) {
	for _, existing := range s.pools {
		if existing.TenantID != scope.TenantID || existing.RegionID != scope.RegionID {
			continue
		}
		if existing.CIDR == pool.CIDR || strings.EqualFold(existing.Name, pool.Name) {
			return Pool{}, ErrConflict
		}
	}
	s.pools[pool.PoolID] = pool
	return pool, nil
}

func (s *MemoryStore) List(_ context.Context, scope Scope) ([]Pool, error) {
	items := make([]Pool, 0)
	for _, pool := range s.pools {
		if pool.TenantID == scope.TenantID && pool.RegionID == scope.RegionID {
			items = append(items, pool)
		}
	}
	return items, nil
}

func validateScope(scope Scope) error {
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.RegionID) == "" {
		return fmt.Errorf("%w: tenant and region scope are required", ErrInvalid)
	}
	return nil
}

func parseIPv4CIDR(value string) (*net.IPNet, error) {
	trimmed := strings.TrimSpace(value)
	ip, network, err := net.ParseCIDR(trimmed)
	if err != nil || ip.To4() == nil {
		return nil, fmt.Errorf("%w: cidr must be IPv4 CIDR", ErrInvalid)
	}
	ones, bits := network.Mask.Size()
	if bits != 32 || ones < 8 {
		return nil, fmt.Errorf("%w: IPv4 prefix must be between /8 and /32", ErrInvalid)
	}
	return network, nil
}

// totalAddresses 计算 IPv4 池可用地址数：/31 与 /32 按主机数计，其余扣除网络与广播地址。
func totalAddresses(ones int) int {
	if ones >= 31 {
		return 1 << (32 - ones)
	}
	return (1 << (32 - ones)) - 2
}

func utilization(used, total int) float64 {
	if total <= 0 {
		return 0
	}
	return math.Round(float64(used)/float64(total)*10000) / 10000
}

func newPoolID() string {
	var raw [8]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		copy(raw[:], []byte(fmt.Sprintf("%016x", time.Now().UnixNano())))
	}
	return "pool-" + hex.EncodeToString(raw[:])
}

func truncateText(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
