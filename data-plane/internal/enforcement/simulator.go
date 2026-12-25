package enforcement

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// QuarantineVLAN 是模拟器对 QUARANTINE 动作使用的默认隔离 VLAN。
const QuarantineVLAN = "999"

// FaultKind 是可注入的失败类型，对应规范要求的超时、认证失败与命令拒绝。
type FaultKind string

const (
	FaultNone            FaultKind = ""
	FaultTimeout         FaultKind = "TIMEOUT"
	FaultAuthFailed      FaultKind = "AUTH_FAILED"
	FaultCommandRejected FaultKind = "COMMAND_REJECTED"
)

type faultPlan struct {
	kind      FaultKind
	remaining int // <0 表示持续注入，直到 ClearFaults
}

// Simulator 是内存版模拟设备：支持 ACL 下发、查询回读与失败注入三种模式。
// 同一 command_id 重复下发只生效一次，重复调用返回首次结果且 Changed=false。
type Simulator struct {
	mu               sync.Mutex
	now              func() time.Time
	state            map[string][]ACLEntry
	applied          map[string]ExecutionResult
	faults           map[string][]faultPlan
	readbackMismatch bool
	mismatched       map[string]ACLEntry
}

var _ Adapter = (*Simulator)(nil)

// SimulatorOption 用于覆盖模拟器默认行为。
type SimulatorOption func(*Simulator)

// WithClock 注入时钟，便于测试确定性时间。
func WithClock(now func() time.Time) SimulatorOption {
	return func(s *Simulator) {
		if now != nil {
			s.now = now
		}
	}
}

// WithReadbackMismatch 让成功下发后的回读持续隐藏目标项，直到补偿完成。
func WithReadbackMismatch(enabled bool) SimulatorOption {
	return func(s *Simulator) { s.readbackMismatch = enabled }
}

// NewSimulator 创建空状态的模拟设备集合。
func NewSimulator(options ...SimulatorOption) *Simulator {
	simulator := &Simulator{
		now:        time.Now,
		state:      make(map[string][]ACLEntry),
		applied:    make(map[string]ExecutionResult),
		faults:     make(map[string][]faultPlan),
		mismatched: make(map[string]ACLEntry),
	}
	for _, option := range options {
		option(simulator)
	}
	return simulator
}

// Capability 返回模拟器支持的动作；模拟设备始终支持回读。
func (s *Simulator) Capability(string) DeviceCapability {
	return DeviceCapability{ActionTypes: copyActionTypes(SupportedActionTypes), Readback: true}
}

// InjectFault 为指定设备注入失败，deviceIDHash 为空时对所有设备生效。
// times<=0 表示持续注入，直到 ClearFaults 或失败被消费到上限。
func (s *Simulator) InjectFault(deviceIDHash string, kind FaultKind, times int) {
	if kind == FaultNone {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	remaining := times
	if remaining <= 0 {
		remaining = -1
	}
	s.faults[deviceIDHash] = append(s.faults[deviceIDHash], faultPlan{kind: kind, remaining: remaining})
}

// ClearFaults 清除指定设备的注入；deviceIDHash 为空时清空全部。
func (s *Simulator) ClearFaults(deviceIDHash string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if deviceIDHash == "" {
		s.faults = make(map[string][]faultPlan)
		return
	}
	delete(s.faults, deviceIDHash)
}

// Apply 下发动作并输出标准化执行结果。
func (s *Simulator) Apply(ctx context.Context, action Action) (ExecutionResult, error) {
	action = s.normalize(action)
	result := ExecutionResult{
		CommandID:    action.CommandID,
		DeviceIDHash: action.DeviceIDHash,
		ActionType:   action.ActionType,
		AppliedAt:    s.now(),
	}

	if err := action.Validate(); err != nil {
		result.Status = StatusFailed
		result.ErrorKind = ErrorKindInvalid
		result.Message = err.Error()
		return result, err
	}
	if !action.ActionType.Supported() {
		result.Status = StatusUnsupported
		result.ErrorKind = ErrorKindUnsupported
		result.Message = fmt.Sprintf("action type %q is not supported", action.ActionType)
		return result, fmt.Errorf("%w: %s", ErrUnsupported, action.ActionType)
	}
	entry, err := desiredEntry(action)
	if err != nil {
		result.Status = StatusFailed
		result.ErrorKind = ErrorKindInvalid
		result.Message = err.Error()
		return result, err
	}

	if err := ctx.Err(); err != nil {
		result.Status = StatusFailed
		result.ErrorKind = ErrorKindTimeout
		result.Message = err.Error()
		return result, fmt.Errorf("%w: %v", ErrConnectTimeout, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if cached, ok := s.applied[action.CommandID]; ok {
		cached.Changed = false
		return cached, nil
	}
	if fault := s.takeFaultLocked(action.DeviceIDHash); fault != FaultNone {
		faultErr := faultError(fault)
		result.Status = StatusFailed
		result.ErrorKind = KindOf(faultErr)
		result.Message = faultErr.Error()
		return result, faultErr
	}

	changed := true
	for _, existing := range s.state[action.DeviceIDHash] {
		if existing == entry {
			changed = false
			break
		}
	}
	if changed {
		s.state[action.DeviceIDHash] = append(s.state[action.DeviceIDHash], entry)
	}
	result.Status = StatusSuccess
	result.ErrorKind = ErrorKindNone
	result.Changed = changed
	s.applied[action.CommandID] = result
	if s.readbackMismatch {
		s.mismatched[action.DeviceIDHash] = entry
	}
	return result, nil
}

// Readback 查询设备当前 ACL 状态；注入的失败同样作用于查询。
func (s *Simulator) Readback(ctx context.Context, deviceIDHash string) ([]ACLEntry, error) {
	if deviceIDHash == "" {
		return nil, actionError("device_id_hash is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrConnectTimeout, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if fault := s.takeFaultLocked(deviceIDHash); fault != FaultNone {
		return nil, faultError(fault)
	}
	entries := s.state[deviceIDHash]
	if hidden, ok := s.mismatched[deviceIDHash]; ok {
		filtered := make([]ACLEntry, 0, len(entries))
		for _, entry := range entries {
			if entry != hidden {
				filtered = append(filtered, entry)
			}
		}
		entries = filtered
	}
	return sortedEntries(entries), nil
}

// Verify 读取设备实际状态并与期望状态比对生成差异。
func (s *Simulator) Verify(ctx context.Context, commandID, deviceIDHash string, expected []ACLEntry) (VerifyResult, error) {
	actual, err := s.Readback(ctx, deviceIDHash)
	if err != nil {
		return VerifyResult{
			CommandID:    commandID,
			DeviceIDHash: deviceIDHash,
			Matched:      false,
			Expected:     sortedEntries(expected),
		}, err
	}
	return Compare(commandID, deviceIDHash, expected, actual), nil
}

// State 返回指定设备当前状态的副本，供测试与演示脚本断言。
func (s *Simulator) State(deviceIDHash string) []ACLEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return sortedEntries(s.state[deviceIDHash])
}

func (s *Simulator) normalize(action Action) Action {
	return NormalizeAction(action, s.now())
}

// Rollback 将设备状态恢复到下发前的快照；snapshot 为 nil 时按动作逆操作
// 移除已下发项。回滚幂等，并清除该 command_id 的幂等缓存。
func (s *Simulator) Rollback(ctx context.Context, action Action, snapshot []ACLEntry) error {
	action = s.normalize(action)
	if action.DeviceIDHash == "" {
		return actionError("device_id_hash is required")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrConnectTimeout, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if fault := s.takeFaultLocked(action.DeviceIDHash); fault != FaultNone {
		return faultError(fault)
	}

	if snapshot != nil {
		s.state[action.DeviceIDHash] = sortedEntries(snapshot)
	} else {
		desired, err := DesiredState(action)
		if err != nil {
			return err
		}
		remaining := make([]ACLEntry, 0, len(s.state[action.DeviceIDHash]))
		for _, existing := range s.state[action.DeviceIDHash] {
			if !containsEntry(desired, existing) {
				remaining = append(remaining, existing)
			}
		}
		s.state[action.DeviceIDHash] = remaining
	}
	delete(s.applied, action.CommandID)
	delete(s.mismatched, action.DeviceIDHash)
	return nil
}

// DesiredState 返回动作对应的期望 ACL 配置，供编排层回读比对。
func DesiredState(action Action) ([]ACLEntry, error) {
	entry, err := desiredEntry(action)
	if err != nil {
		return nil, err
	}
	return []ACLEntry{entry}, nil
}

func containsEntry(entries []ACLEntry, target ACLEntry) bool {
	for _, entry := range entries {
		if entry == target {
			return true
		}
	}
	return false
}

func desiredEntry(action Action) (ACLEntry, error) {
	switch action.ActionType {
	case ActionBlock:
		return ACLEntry{Action: "DENY", Value: valueOrDefault(action.Target, "any")}, nil
	case ActionQuarantine:
		return ACLEntry{Action: "VLAN", Value: valueOrDefault(action.Target, QuarantineVLAN)}, nil
	case ActionVLANMove:
		if action.Target == "" {
			return ACLEntry{}, actionError("vlan_move requires target vlan")
		}
		return ACLEntry{Action: "VLAN", Value: action.Target}, nil
	case ActionPortIsolate:
		return ACLEntry{Action: "SHUTDOWN", Value: valueOrDefault(action.Target, "port")}, nil
	case ActionRateLimit:
		return ACLEntry{Action: "RATE_LIMIT", Value: valueOrDefault(action.Target, "10mbit")}, nil
	default:
		return ACLEntry{}, fmt.Errorf("%w: %s", ErrUnsupported, action.ActionType)
	}
}

func valueOrDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func (s *Simulator) takeFaultLocked(deviceIDHash string) FaultKind {
	if kind := s.takeQueuedFaultLocked(deviceIDHash); kind != FaultNone {
		return kind
	}
	return s.takeQueuedFaultLocked("")
}

func (s *Simulator) takeQueuedFaultLocked(key string) FaultKind {
	queue := s.faults[key]
	if len(queue) == 0 {
		return FaultNone
	}
	plan := queue[0]
	if plan.remaining > 0 {
		plan.remaining--
	}
	if plan.remaining == 0 {
		queue = queue[1:]
	} else {
		queue[0] = plan
	}
	if len(queue) == 0 {
		delete(s.faults, key)
	} else {
		s.faults[key] = queue
	}
	return plan.kind
}
