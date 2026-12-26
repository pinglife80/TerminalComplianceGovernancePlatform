package enforcement

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

var (
	ErrCommandNotFound      = errors.New("orchestrator: command not found")
	ErrScopeRequired        = errors.New("orchestrator: tenant and region scope required")
	ErrCommandConflict      = errors.New("orchestrator: command conflict")
	ErrClaimLost            = errors.New("orchestrator: command lease or version lost")
	ErrApprovalRequired     = errors.New("orchestrator: action requires approval")
	ErrApprovalConflict     = errors.New("enforcement: approval conflict")
	ErrApprovalInvalid      = errors.New("enforcement: invalid approval request")
	ErrDeviceGroupForbidden = errors.New("enforcement: device group forbidden")
)

// State 是执行编排状态机的状态。
// 正常路径为 PENDING → RUNNING → SUCCEEDED；
// 需审批动作先进入 APPROVED，拒绝/逾期进入 REJECTED；
// 失败进入 FAILED，回读不一致并补偿成功后进入 ROLLED_BACK。
type State string

const (
	StatePending      State = "PENDING"
	StateApproved     State = "APPROVED"
	StateRejected     State = "REJECTED"
	StateRunning      State = "RUNNING"
	StateRetrying     State = "RETRYING"
	StateVerifying    State = "VERIFYING"
	StateCompensating State = "COMPENSATING"
	StateSucceeded    State = "SUCCEEDED"
	StateFailed       State = "FAILED"
	StateRolledBack   State = "ROLLED_BACK"
)

// Terminal 判断状态是否已终止，终止状态不会再自动重试。
func (s State) Terminal() bool {
	switch s {
	case StateSucceeded, StateFailed, StateRolledBack, StateRejected:
		return true
	default:
		return false
	}
}

// ApprovalState 是处置动作审批生命周期状态。
type ApprovalState string

const (
	ApprovalNotRequired ApprovalState = "NOT_REQUIRED"
	ApprovalPending     ApprovalState = "PENDING"
	ApprovalApproved    ApprovalState = "APPROVED"
	ApprovalRejected    ApprovalState = "REJECTED"
	ApprovalExpired     ApprovalState = "EXPIRED"
)

// Approval 记录动作审批要求、双人复核进度与生效窗口。
type Approval struct {
	Required          bool          `json:"required"`
	State             ApprovalState `json:"state"`
	RequiredApprovals int           `json:"required_approvals"`
	ExpiresAt         time.Time     `json:"expires_at,omitempty"`
	RequestedAt       time.Time     `json:"requested_at,omitempty"`
	ApprovedBy        string        `json:"approved_by,omitempty"`
	ApprovedAt        time.Time     `json:"approved_at,omitempty"`
	Note              string        `json:"note,omitempty"`
	EffectiveFrom     time.Time     `json:"effective_from,omitempty"`
	EffectiveUntil    time.Time     `json:"effective_until,omitempty"`
	ExpiredAt         time.Time     `json:"expired_at,omitempty"`
}

// ApprovalDecision 是单个审批人的决定，写入 action_approval 并进入审计。
type ApprovalDecision struct {
	Approver       string
	Decision       string
	Note           string
	ChangeTicket   string
	SingleOperator bool
	ValidUntil     time.Time
	DecidedAt      time.Time
}

// ApprovalRecord 是 action_approval 的持久化记录。
type ApprovalRecord struct {
	Approver       string    `json:"approver"`
	Decision       string    `json:"decision"`
	Note           string    `json:"note"`
	ChangeTicket   string    `json:"changeTicket,omitempty"`
	SingleOperator bool      `json:"singleOperator"`
	DecidedAt      time.Time `json:"decidedAt"`
}

// ApprovalRequest 是调用方提交的审批决定。
type ApprovalRequest struct {
	Approved     bool
	Note         string
	ChangeTicket string
	ValidUntil   time.Time
}

// ApprovalPolicy 是动作创建时使用的审批阈值与窗口配置。
type ApprovalPolicy struct {
	ApprovalTTL        time.Duration
	EffectiveWindow    time.Duration
	RequiredApprovers  int
	SingleOperatorMode bool
}

// Normalize 补齐审批策略默认值：默认 24 小时决策与生效窗口、双人复核。
func (p ApprovalPolicy) Normalize() ApprovalPolicy {
	if p.ApprovalTTL <= 0 {
		p.ApprovalTTL = 24 * time.Hour
	}
	if p.EffectiveWindow <= 0 {
		p.EffectiveWindow = 24 * time.Hour
	}
	if p.RequiredApprovers != 1 && p.RequiredApprovers != 2 {
		p.RequiredApprovers = 2
	}
	return p
}

// RequiredFor 计算动作需要几位不同审批人。
func (p ApprovalPolicy) RequiredFor(required bool) int {
	p = p.Normalize()
	if !required {
		return 1
	}
	if p.SingleOperatorMode {
		return 1
	}
	return p.RequiredApprovers
}

// Executable 判断命令在当前时间是否允许进入设备执行。
// 需审批动作只有 APPROVED 且处于生效窗口内才可执行；拒绝与逾期一律不可执行。
func (c Command) Executable(now time.Time) bool {
	if c.State.Terminal() {
		return false
	}
	switch c.Approval.State {
	case "", ApprovalNotRequired:
		return true
	case ApprovalApproved:
		if !c.Approval.EffectiveFrom.IsZero() && now.Before(c.Approval.EffectiveFrom) {
			return false
		}
		if !c.Approval.EffectiveUntil.IsZero() && !now.Before(c.Approval.EffectiveUntil) {
			return false
		}
		return true
	default:
		return false
	}
}

// Command 是编排层持久化的指令记录，包含状态、尝试次数与回读证据。
type Command struct {
	Action            Action           `json:"action"`
	State             State            `json:"state"`
	Approval          Approval         `json:"approval"`
	Approvals         []ApprovalRecord `json:"approvals,omitempty"`
	Attempts          int              `json:"attempts"`
	Snapshot          []ACLEntry       `json:"snapshot,omitempty"`
	SnapshotTaken     bool             `json:"snapshot_taken"`
	Result            ExecutionResult  `json:"result"`
	LastError         string           `json:"last_error,omitempty"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
	NextAttemptAt     time.Time        `json:"next_attempt_at,omitempty"`
	AttemptStartedAt  time.Time        `json:"attempt_started_at,omitempty"`
	AttemptFinishedAt time.Time        `json:"attempt_finished_at,omitempty"`
	RecordID          string           `json:"-"`
	Version           int              `json:"-"`
	LeaseOwner        string           `json:"-"`
	LeaseUntil        time.Time        `json:"-"`
	DeviceGroup       string           `json:"-"`
}

// CommandStore 是编排层状态存储的最小接口，后续可替换为数据库实现。
type CommandStore interface {
	Save(Command)
	Get(commandID string) (Command, bool)
	List() []Command
}

// CommandScope 限制一次数据库操作只能访问一个租户与区域；DeviceGroups 非空时限制设备组数据域（FR-GOV-01）。
type CommandScope struct {
	TenantID     string
	RegionID     string
	DeviceGroups []string
}

// AllowsDeviceGroup 判断设备组是否在授权数据域内；无限制时恒为 true。
func (s CommandScope) AllowsDeviceGroup(deviceGroup string) bool {
	if len(s.DeviceGroups) == 0 {
		return true
	}
	normalized := strings.TrimSpace(deviceGroup)
	for _, allowed := range s.DeviceGroups {
		if allowed == normalized {
			return true
		}
	}
	return false
}

// RecentActionChecker 提供按设备与规则查询冷却窗口内既有动作的能力。
type RecentActionChecker interface {
	HasRecentAction(
		ctx context.Context,
		scope CommandScope,
		deviceIDHash, ruleID, excludeCommandID string,
		from, to time.Time,
	) (bool, error)
}

// PersistentCommandStore 提供带错误返回、原子领取和乐观 fencing 的共享存储。
// Save/Finalize 只执行短数据库事务，设备 I/O 由 Orchestrator 在事务外完成。
type PersistentCommandStore interface {
	Create(context.Context, Command) (Command, bool, error)
	Get(context.Context, CommandScope, string) (Command, bool, error)
	Claim(context.Context, CommandScope, string, string, time.Duration) (Command, bool, error)
	ClaimPending(context.Context, CommandScope, string, time.Duration) (Command, bool, error)
	Save(context.Context, *Command) error
	Finalize(context.Context, *Command, *DeadLetter, *Alert) error
}

// MemoryCommandStore 是并发安全的内存指令存储，按 command_id 唯一。
type MemoryCommandStore struct {
	mu       sync.RWMutex
	commands map[string]Command
}

// NewMemoryCommandStore 创建空的指令存储。
func NewMemoryCommandStore() *MemoryCommandStore {
	return &MemoryCommandStore{commands: make(map[string]Command)}
}

// Save 覆盖写入指令记录，写入前复制快照切片避免调用方后续修改。
func (s *MemoryCommandStore) Save(command Command) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commands[command.Action.CommandID] = cloneCommand(command)
}

// Get 返回指令记录的副本。
func (s *MemoryCommandStore) Get(commandID string) (Command, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	command, ok := s.commands[commandID]
	if !ok {
		return Command{}, false
	}
	return cloneCommand(command), true
}

// List 返回全部指令副本，顺序不保证。
func (s *MemoryCommandStore) List() []Command {
	s.mu.RLock()
	defer s.mu.RUnlock()
	commands := make([]Command, 0, len(s.commands))
	for _, command := range s.commands {
		commands = append(commands, cloneCommand(command))
	}
	return commands
}

func cloneCommand(command Command) Command {
	command.Snapshot = cloneEntries(command.Snapshot)
	command.Approvals = append([]ApprovalRecord(nil), command.Approvals...)
	return command
}

func cloneEntries(entries []ACLEntry) []ACLEntry {
	if entries == nil {
		return nil
	}
	copied := make([]ACLEntry, len(entries))
	copy(copied, entries)
	return copied
}
