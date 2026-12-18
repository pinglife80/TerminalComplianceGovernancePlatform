package enforcement

import (
	"errors"
	"sync"
	"time"
)

// ErrCommandNotFound 表示编排层不存在该 command_id。
var ErrCommandNotFound = errors.New("orchestrator: command not found")

// State 是执行编排状态机的状态。
// 正常路径为 PENDING → RUNNING → SUCCEEDED；
// 失败进入 FAILED，回读不一致并补偿成功后进入 ROLLED_BACK。
type State string

const (
	StatePending    State = "PENDING"
	StateRunning    State = "RUNNING"
	StateSucceeded  State = "SUCCEEDED"
	StateFailed     State = "FAILED"
	StateRolledBack State = "ROLLED_BACK"
)

// Terminal 判断状态是否已终止，终止状态不会再自动重试。
func (s State) Terminal() bool {
	switch s {
	case StateSucceeded, StateFailed, StateRolledBack:
		return true
	default:
		return false
	}
}

// Command 是编排层持久化的指令记录，包含状态、尝试次数与回读证据。
type Command struct {
	Action        Action          `json:"action"`
	State         State           `json:"state"`
	Attempts      int             `json:"attempts"`
	Snapshot      []ACLEntry      `json:"snapshot,omitempty"`
	SnapshotTaken bool            `json:"snapshot_taken"`
	Result        ExecutionResult `json:"result"`
	LastError     string          `json:"last_error,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

// CommandStore 是编排层状态存储的最小接口，后续可替换为数据库实现。
type CommandStore interface {
	Save(Command)
	Get(commandID string) (Command, bool)
	List() []Command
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
