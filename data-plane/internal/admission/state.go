package admission

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/enforcement"
)

const admissionStateVersion = 1

// StateStore 持久化准入模拟器状态，用于数据面重启后恢复会话、事件幂等与 DHCP 状态。
type StateStore interface {
	Load(ctx context.Context, scope Scope) ([]byte, bool, error)
	Save(ctx context.Context, scope Scope, state []byte) error
}

// persistedSnapshot / persistedMeta 是内部不可导出结构体的持久化形式。
type persistedSnapshot struct {
	HasSession  bool    `json:"hasSession"`
	Session     Session `json:"session"`
	DHCPBlocked bool    `json:"dhcpBlocked"`
}

type persistedMeta struct {
	ActionType string `json:"actionType"`
	Value      string `json:"value"`
}

type nacPersistedState struct {
	Sessions map[string]Session  `json:"sessions"`
	Faults   map[string][]string `json:"faults,omitempty"`
	Drift    map[string]bool     `json:"drift,omitempty"`
}

type dhcpPersistedLease struct {
	ClientID  string    `json:"clientId"`
	Address   string    `json:"address"`
	State     string    `json:"state"`
	LeaseFrom time.Time `json:"leaseFrom"`
	LeaseTo   time.Time `json:"leaseTo"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type dhcpPersistedState struct {
	Leases  map[string]dhcpPersistedLease `json:"leases"`
	Blocked map[string]bool               `json:"blocked"`
	Offered map[string]string             `json:"offered"`
}

type admissionPersistedState struct {
	Version       int                                    `json:"version"`
	Sessions      map[string]Session                     `json:"sessions"`
	NACFaults     map[string][]string                    `json:"nacFaults,omitempty"`
	NACDrift      map[string]bool                        `json:"nacDrift,omitempty"`
	Events        map[string]EventResult                 `json:"events"`
	PreSnapshots  map[string]persistedSnapshot           `json:"preSnapshots"`
	Meta          map[string]persistedMeta               `json:"meta"`
	Applied       map[string]enforcement.ExecutionResult `json:"applied"`
	CommandDevice map[string]string                      `json:"commandDevice"`
	DHCPLeases    map[string]dhcpPersistedLease          `json:"dhcpLeases"`
	DHCPBlocked   map[string]bool                        `json:"dhcpBlocked"`
	DHCPOffered   map[string]string                      `json:"dhcpOffered"`
}

// ExportState 导出认证器状态副本（调用方通常持有服务锁，但内部仍按自身锁保护）。
func (n *NACSimulator) ExportState() nacPersistedState {
	n.mu.Lock()
	defer n.mu.Unlock()
	state := nacPersistedState{
		Sessions: make(map[string]Session, len(n.sessions)),
		Faults:   make(map[string][]string, len(n.faults)),
		Drift:    make(map[string]bool, len(n.drift)),
	}
	for key, value := range n.sessions {
		state.Sessions[key] = value
	}
	for key, value := range n.faults {
		state.Faults[key] = append([]string(nil), value...)
	}
	for key, value := range n.drift {
		state.Drift[key] = value
	}
	return state
}

// ImportState 恢复认证器状态（用于重启恢复）。
func (n *NACSimulator) ImportState(state nacPersistedState) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sessions = make(map[string]Session, len(state.Sessions))
	for key, value := range state.Sessions {
		n.sessions[key] = value
	}
	n.faults = make(map[string][]string, len(state.Faults))
	for key, value := range state.Faults {
		n.faults[key] = append([]string(nil), value...)
	}
	n.drift = make(map[string]bool, len(state.Drift))
	for key, value := range state.Drift {
		n.drift[key] = value
	}
}

// ExportState 导出 DHCP 服务端状态副本。
func (s *DHCPServer) ExportState() dhcpPersistedState {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := dhcpPersistedState{
		Leases:  make(map[string]dhcpPersistedLease, len(s.leases)),
		Blocked: make(map[string]bool, len(s.blocked)),
		Offered: make(map[string]string, len(s.offered)),
	}
	for key, lease := range s.leases {
		if lease == nil {
			continue
		}
		// 不持久化客户端 UDP 临时地址（无重连价值且避免 L3 地址落库）。
		state.Leases[key] = dhcpPersistedLease{
			ClientID: lease.clientID, Address: lease.address, State: lease.state,
			LeaseFrom: lease.leaseFrom, LeaseTo: lease.leaseTo, UpdatedAt: lease.updatedAt,
		}
	}
	for key, value := range s.blocked {
		state.Blocked[key] = value
	}
	for key, value := range s.offered {
		state.Offered[key] = value
	}
	return state
}

// ImportState 恢复 DHCP 服务端状态。
func (s *DHCPServer) ImportState(state dhcpPersistedState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leases = make(map[string]*dhcpLease, len(state.Leases))
	for key, value := range state.Leases {
		s.leases[key] = &dhcpLease{
			clientID: value.ClientID, address: value.Address, state: value.State,
			leaseFrom: value.LeaseFrom, leaseTo: value.LeaseTo, updatedAt: value.UpdatedAt,
		}
	}
	s.blocked = make(map[string]bool, len(state.Blocked))
	for key, value := range state.Blocked {
		s.blocked[key] = value
	}
	s.offered = make(map[string]string, len(state.Offered))
	for key, value := range state.Offered {
		s.offered[key] = value
	}
}

func (s *Service) exportState() ([]byte, error) {
	s.mu.Lock()
	state := admissionPersistedState{
		Version:       admissionStateVersion,
		Events:        make(map[string]EventResult, len(s.events)),
		PreSnapshots:  make(map[string]persistedSnapshot, len(s.preSnapshots)),
		Meta:          make(map[string]persistedMeta, len(s.meta)),
		Applied:       make(map[string]enforcement.ExecutionResult, len(s.applied)),
		CommandDevice: make(map[string]string, len(s.commandDevice)),
	}
	for key, value := range s.events {
		state.Events[key] = value
	}
	for key, value := range s.preSnapshots {
		state.PreSnapshots[key] = persistedSnapshot{
			HasSession: value.hasSession, Session: value.session, DHCPBlocked: value.dhcpBlocked,
		}
	}
	for key, value := range s.meta {
		state.Meta[key] = persistedMeta{ActionType: string(value.actionType), Value: value.value}
	}
	for key, value := range s.applied {
		state.Applied[key] = value
	}
	for key, value := range s.commandDevice {
		state.CommandDevice[key] = value
	}
	s.mu.Unlock()

	nacState := s.nac.ExportState()
	state.Sessions = nacState.Sessions
	state.NACFaults = nacState.Faults
	state.NACDrift = nacState.Drift
	if s.dhcp != nil {
		dhcpState := s.dhcp.ExportState()
		state.DHCPLeases = dhcpState.Leases
		state.DHCPBlocked = dhcpState.Blocked
		state.DHCPOffered = dhcpState.Offered
	}
	return json.Marshal(state)
}

func (s *Service) restoreState(raw []byte) error {
	var state admissionPersistedState
	if err := json.Unmarshal(raw, &state); err != nil {
		return fmt.Errorf("decode admission state: %w", err)
	}
	if state.Version != admissionStateVersion {
		return fmt.Errorf("unsupported admission state version %d", state.Version)
	}
	s.nac.ImportState(nacPersistedState{
		Sessions: state.Sessions, Faults: state.NACFaults, Drift: state.NACDrift,
	})
	if s.dhcp != nil {
		s.dhcp.ImportState(dhcpPersistedState{
			Leases: state.DHCPLeases, Blocked: state.DHCPBlocked, Offered: state.DHCPOffered,
		})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = make(map[string]EventResult, len(state.Events))
	for key, value := range state.Events {
		s.events[key] = value
	}
	s.preSnapshots = make(map[string]simSnapshot, len(state.PreSnapshots))
	for key, value := range state.PreSnapshots {
		s.preSnapshots[key] = simSnapshot{
			hasSession: value.HasSession, session: value.Session, dhcpBlocked: value.DHCPBlocked,
		}
	}
	s.meta = make(map[string]deviceMeta, len(state.Meta))
	for key, value := range state.Meta {
		s.meta[key] = deviceMeta{actionType: enforcement.ActionType(value.ActionType), value: value.Value}
	}
	s.applied = make(map[string]enforcement.ExecutionResult, len(state.Applied))
	for key, value := range state.Applied {
		s.applied[key] = value
	}
	s.commandDevice = make(map[string]string, len(state.CommandDevice))
	for key, value := range state.CommandDevice {
		s.commandDevice[key] = value
	}
	return nil
}

func (s *Service) persist(ctx context.Context) {
	if s == nil || s.stateStore == nil {
		return
	}
	raw, err := s.exportState()
	if err != nil {
		log.Printf("admission persist encode failed: %v", err)
		return
	}
	saveCtx := ctx
	if saveCtx == nil || saveCtx.Err() != nil {
		saveCtx = context.Background()
	}
	saveCtx, cancel := context.WithTimeout(saveCtx, 2*time.Second)
	defer cancel()
	if err := s.stateStore.Save(saveCtx, s.scope, raw); err != nil {
		log.Printf("admission persist save failed: %v", err)
	}
}

// PostgresStateStore 使用区域 PostgreSQL 持久化准入模拟器状态，事务内设置 RLS 会话上下文。
type PostgresStateStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStateStore 创建准入状态持久化存储。
func NewPostgresStateStore(pool *pgxpool.Pool) *PostgresStateStore {
	return &PostgresStateStore{pool: pool}
}

// Load 读取当前作用域状态快照；不存在返回 found=false。
func (s *PostgresStateStore) Load(ctx context.Context, scope Scope) ([]byte, bool, error) {
	if s == nil || s.pool == nil {
		return nil, false, errors.New("admission: state store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, false, fmt.Errorf("admission: begin state tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return nil, false, fmt.Errorf("admission: set rls scope: %w", err)
	}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT state::text FROM admission_state
		WHERE tenant_id = $1 AND region_id = $2`, scope.TenantID, scope.RegionID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("admission: load state: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, fmt.Errorf("admission: commit state load: %w", err)
	}
	return raw, true, nil
}

// Save 写入或更新当前作用域状态快照。
func (s *PostgresStateStore) Save(ctx context.Context, scope Scope, state []byte) error {
	if s == nil || s.pool == nil {
		return errors.New("admission: state store requires a pool")
	}
	valid := json.Valid(state)
	if !valid {
		return errors.New("admission: state must be valid JSON")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("admission: begin state save tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return fmt.Errorf("admission: set rls scope: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO admission_state (tenant_id, region_id, state, updated_at)
		VALUES ($1, $2, $3::jsonb, now())
		ON CONFLICT (tenant_id, region_id) DO UPDATE
		SET state = EXCLUDED.state, updated_at = now()`,
		scope.TenantID, scope.RegionID, string(state)); err != nil {
		return fmt.Errorf("admission: save state: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("admission: commit state save: %w", err)
	}
	return nil
}

// MemoryStateStore 是并发安全的内存状态存储，供单元测试使用。
type MemoryStateStore struct {
	mu     sync.Mutex
	states map[string][]byte
}

// NewMemoryStateStore 创建内存状态存储。
func NewMemoryStateStore() *MemoryStateStore {
	return &MemoryStateStore{states: make(map[string][]byte)}
}

// Load 读取状态副本。
func (s *MemoryStateStore) Load(_ context.Context, scope Scope) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, ok := s.states[scope.TenantID+"|"+scope.RegionID]
	if !ok {
		return nil, false, nil
	}
	return append([]byte(nil), raw...), true, nil
}

// Save 写入状态副本。
func (s *MemoryStateStore) Save(_ context.Context, scope Scope, state []byte) error {
	if !json.Valid(state) {
		return errors.New("admission: state must be valid JSON")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.states[scope.TenantID+"|"+scope.RegionID] = append([]byte(nil), state...)
	return nil
}
