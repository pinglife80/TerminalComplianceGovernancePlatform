package admission

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
)

const (
	simFaultTimeout     = "TIMEOUT"
	simFaultAuthFailed  = "AUTH_FAILED"
	simFaultCmdRejected = "COMMAND_REJECTED"
)

// NAC 抽象 802.1X/MAB/Portal 认证器（NAC/交换机）会话操作；
// simulator 模式使用本地替身，live 模式必须由外部 NAC 适配实现，不允许回退模拟器。
type NAC interface {
	Authenticate(ctx context.Context, scope Scope, method AccessMethod, deviceHash, nasID string) (Session, error)
	MoveVLAN(ctx context.Context, scope Scope, deviceHash, vlan string) (Session, error)
	Disconnect(ctx context.Context, scope Scope, deviceHash string) (Session, error)
	Restore(scope Scope, snapshot Session) error
	GetActual(scope Scope, deviceHash string) (Session, bool, error)
	GetReadback(scope Scope, deviceHash string) (Session, bool, error)
	FindBySessionID(scope Scope, sessionID string) (Session, bool)
	ActiveCount(scope Scope) int
	SetReadbackDrift(deviceHash string, enabled bool)
	ExportState() nacPersistedState
	ImportState(state nacPersistedState)
}

var _ NAC = (*NACSimulator)(nil)

// NACSimulator 是 802.1X/MAB/Portal 认证器（NAC/交换机）测试替身：
// 维护会话认证方式、VLAN 与状态，支持故障注入、回读漂移与回读查询。
type NACSimulator struct {
	authorizedVLAN string
	quarantineVLAN string
	now            func() time.Time

	mu       sync.Mutex
	sessions map[string]Session
	faults   map[string][]string
	drift    map[string]bool
}

// NewNACSimulator 创建认证器测试替身。
func NewNACSimulator(authorizedVLAN, quarantineVLAN string, now func() time.Time) *NACSimulator {
	if now == nil {
		now = time.Now
	}
	return &NACSimulator{
		authorizedVLAN: authorizedVLAN, quarantineVLAN: quarantineVLAN, now: now,
		sessions: make(map[string]Session), faults: make(map[string][]string),
		drift: make(map[string]bool),
	}
}

// InjectFault 注入认证/下发故障；times<=0 表示持续生效直到 ClearFaults。
func (n *NACSimulator) InjectFault(deviceHash, kind string, times int) {
	if kind == "" {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if times <= 0 {
		n.faults[deviceHash] = []string{kind}
		return
	}
	for index := 0; index < times; index++ {
		n.faults[deviceHash] = append(n.faults[deviceHash], kind)
	}
}

// ClearFaults 清除指定设备或全部故障。
func (n *NACSimulator) ClearFaults(deviceHash string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if deviceHash == "" {
		n.faults = make(map[string][]string)
		return
	}
	delete(n.faults, deviceHash)
}

// SetReadbackDrift 注入回读漂移：回读仍返回已授权 VLAN，用于验证回读不一致与补偿路径。
func (n *NACSimulator) SetReadbackDrift(deviceHash string, enabled bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if enabled {
		n.drift[deviceHash] = true
		return
	}
	delete(n.drift, deviceHash)
}

func (n *NACSimulator) takeFaultLocked(deviceHash string) string {
	queue := n.faults[deviceHash]
	if len(queue) > 0 {
		fault := queue[0]
		queue = queue[1:]
		if len(queue) == 0 {
			delete(n.faults, deviceHash)
		} else {
			n.faults[deviceHash] = queue
		}
		return fault
	}
	global := n.faults[""]
	if len(global) > 0 {
		fault := global[0]
		global = global[1:]
		if len(global) == 0 {
			delete(n.faults, "")
		} else {
			n.faults[""] = global
		}
		return fault
	}
	return ""
}

func nacFaultError(kind string) error {
	switch kind {
	case simFaultTimeout:
		return fmt.Errorf("%w: admission nac simulated timeout", enforcement.ErrConnectTimeout)
	case simFaultAuthFailed:
		return fmt.Errorf("%w: admission nac simulated auth failure", enforcement.ErrAuthFailed)
	case simFaultCmdRejected:
		return fmt.Errorf("%w: admission nac simulated command rejected", enforcement.ErrCommandRejected)
	default:
		return nil
	}
}

func sessionIDFor(scope Scope, deviceHash string) string {
	digest := sha256.Sum256([]byte(scope.TenantID + "|" + scope.RegionID + "|" + deviceHash))
	return "adm-" + hex.EncodeToString(digest[:12])
}

func nacKey(scope Scope, deviceHash string) string {
	return scope.TenantID + "|" + scope.RegionID + "|" + deviceHash
}

// Authenticate 处理 802.1X/MAB/Portal 认证请求。
func (n *NACSimulator) Authenticate(
	ctx context.Context, scope Scope, method AccessMethod, deviceHash, nasID string,
) (Session, error) {
	if err := ctx.Err(); err != nil {
		return Session{}, fmt.Errorf("%w: %v", enforcement.ErrConnectTimeout, err)
	}
	if err := validateSessionInput(scope, deviceHash, method); err != nil {
		return Session{}, err
	}
	key := nacKey(scope, deviceHash)
	n.mu.Lock()
	defer n.mu.Unlock()
	now := n.now().UTC()
	session, exists := n.sessions[key]
	if !exists {
		session = Session{
			SessionID: sessionIDFor(scope, deviceHash),
			TenantID:  scope.TenantID, RegionID: scope.RegionID, DeviceIDHash: deviceHash,
		}
	}
	session.Method = method
	session.NASID = nasID
	if fault := n.takeFaultLocked(deviceHash); fault != "" {
		session.State = StateRejected
		if fault == simFaultTimeout {
			session.State = StatePending
		}
		session.VLAN = ""
		session.Revision++
		session.UpdatedAt = now
		n.sessions[key] = session
		return session, nacFaultError(fault)
	}
	session.State = StateAuthorized
	session.VLAN = n.authorizedVLAN
	session.Revision++
	session.UpdatedAt = now
	n.sessions[key] = session
	return session, nil
}

// MoveVLAN 通过认证器迁移会话 VLAN（隔离或恢复）。
func (n *NACSimulator) MoveVLAN(
	ctx context.Context, scope Scope, deviceHash, vlan string,
) (Session, error) {
	if err := ctx.Err(); err != nil {
		return Session{}, fmt.Errorf("%w: %v", enforcement.ErrConnectTimeout, err)
	}
	if err := validateSessionInput(scope, deviceHash, MethodMAB); err != nil {
		return Session{}, err
	}
	vlan = strings.TrimSpace(vlan)
	if vlan == "" || len(vlan) > 64 {
		return Session{}, fmt.Errorf("%w: vlan is required", ErrInvalid)
	}
	key := nacKey(scope, deviceHash)
	n.mu.Lock()
	defer n.mu.Unlock()
	session, exists := n.sessions[key]
	if !exists {
		return Session{}, fmt.Errorf("%w: session %s", ErrNotFound, deviceHash)
	}
	if fault := n.takeFaultLocked(deviceHash); fault != "" {
		return session, nacFaultError(fault)
	}
	session.VLAN = vlan
	if vlan == n.authorizedVLAN {
		session.State = StateAuthorized
	} else {
		session.State = StateQuarantined
	}
	session.Revision++
	session.UpdatedAt = n.now().UTC()
	n.sessions[key] = session
	return session, nil
}

// Disconnect 通过认证器断开会话（BLOCK/PORT_ISOLATE 准入联动）。
func (n *NACSimulator) Disconnect(
	ctx context.Context, scope Scope, deviceHash string,
) (Session, error) {
	if err := ctx.Err(); err != nil {
		return Session{}, fmt.Errorf("%w: %v", enforcement.ErrConnectTimeout, err)
	}
	if err := validateSessionInput(scope, deviceHash, MethodMAB); err != nil {
		return Session{}, err
	}
	key := nacKey(scope, deviceHash)
	n.mu.Lock()
	defer n.mu.Unlock()
	session, exists := n.sessions[key]
	if !exists {
		return Session{}, fmt.Errorf("%w: session %s", ErrNotFound, deviceHash)
	}
	if fault := n.takeFaultLocked(deviceHash); fault != "" {
		return session, nacFaultError(fault)
	}
	session.State = StateDisconnected
	session.Revision++
	session.UpdatedAt = n.now().UTC()
	n.sessions[key] = session
	return session, nil
}

// Restore 将会话恢复为快照状态（仅内部补偿/回读修复使用）。
func (n *NACSimulator) Restore(scope Scope, snapshot Session) error {
	if err := validateSessionInput(scope, snapshot.DeviceIDHash, snapshot.Method); err != nil {
		return err
	}
	key := nacKey(scope, snapshot.DeviceIDHash)
	n.mu.Lock()
	defer n.mu.Unlock()
	restored := snapshot
	restored.Revision++
	restored.UpdatedAt = n.now().UTC()
	n.sessions[key] = restored
	return nil
}

// GetActual 返回未经漂移的真实会话状态。
func (n *NACSimulator) GetActual(scope Scope, deviceHash string) (Session, bool, error) {
	if err := validateSessionInput(scope, deviceHash, MethodMAB); err != nil {
		return Session{}, false, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	session, ok := n.sessions[nacKey(scope, deviceHash)]
	return session, ok, nil
}

// GetReadback 返回回读视图；注入漂移时返回已授权 VLAN（模拟配置未生效）。
func (n *NACSimulator) GetReadback(scope Scope, deviceHash string) (Session, bool, error) {
	if err := validateSessionInput(scope, deviceHash, MethodMAB); err != nil {
		return Session{}, false, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	key := nacKey(scope, deviceHash)
	session, ok := n.sessions[key]
	if !ok {
		return Session{}, false, nil
	}
	if n.drift[deviceHash] {
		session.State = StateAuthorized
		session.VLAN = n.authorizedVLAN
	}
	return session, true, nil
}

// FindBySessionID 按会话 ID 查找当前作用域内的会话（CoA 服务端使用）。
func (n *NACSimulator) FindBySessionID(scope Scope, sessionID string) (Session, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, session := range n.sessions {
		if session.TenantID == scope.TenantID && session.RegionID == scope.RegionID &&
			session.SessionID == sessionID {
			return session, true
		}
	}
	return Session{}, false
}

// ActiveCount 返回当前作用域会话数量。
func (n *NACSimulator) ActiveCount(scope Scope) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	count := 0
	for _, session := range n.sessions {
		if session.TenantID == scope.TenantID && session.RegionID == scope.RegionID {
			count++
		}
	}
	return count
}

func validateSessionInput(scope Scope, deviceHash string, method AccessMethod) error {
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.RegionID) == "" {
		return fmt.Errorf("%w: tenant and region scope required", ErrInvalid)
	}
	if !isDeviceHash(deviceHash) {
		return fmt.Errorf("%w: deviceIdHash must be 64 hex characters", ErrInvalid)
	}
	if method != MethodMAB && !method.Valid() {
		return fmt.Errorf("%w: unsupported access method", ErrInvalid)
	}
	return nil
}

func isDeviceHash(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, char := range value {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	return true
}
