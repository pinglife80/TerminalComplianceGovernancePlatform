package enforcement

import (
	"sync"
	"time"
)

// DeadLetter 记录重试耗尽或补偿失败后需要人工介入的指令。
type DeadLetter struct {
	CommandID    string     `json:"command_id"`
	DeviceIDHash string     `json:"device_id_hash"`
	ActionType   ActionType `json:"action_type"`
	Attempts     int        `json:"attempts"`
	Reason       string     `json:"reason"`
	LastError    string     `json:"last_error,omitempty"`
	FailedAt     time.Time  `json:"failed_at"`
}

// DeadLetterQueue 是死信队列的最小接口，后续可替换为 Kafka 或持久化实现。
type DeadLetterQueue interface {
	Add(DeadLetter)
	List() []DeadLetter
	Len() int
}

// MemoryDeadLetterQueue 是带容量上限的内存死信队列，保留最新的条目。
type MemoryDeadLetterQueue struct {
	mu       sync.Mutex
	items    []DeadLetter
	capacity int
}

// NewMemoryDeadLetterQueue 创建指定容量的内存死信队列。
func NewMemoryDeadLetterQueue(capacity int) *MemoryDeadLetterQueue {
	if capacity <= 0 {
		capacity = 1
	}
	return &MemoryDeadLetterQueue{
		items:    make([]DeadLetter, 0, capacity),
		capacity: capacity,
	}
}

// Add 追加死信；超出容量时丢弃最旧条目。
func (q *MemoryDeadLetterQueue) Add(item DeadLetter) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) == q.capacity {
		copy(q.items, q.items[1:])
		q.items[len(q.items)-1] = item
		return
	}
	q.items = append(q.items, item)
}

// List 返回死信副本。
func (q *MemoryDeadLetterQueue) List() []DeadLetter {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := make([]DeadLetter, len(q.items))
	copy(items, q.items)
	return items
}

// Len 返回当前死信数量。
func (q *MemoryDeadLetterQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)
}

// AlertKind 标识告警类型。
type AlertKind string

const (
	// AlertExecutionFailed 表示指令重试耗尽或遇到不可重试错误。
	AlertExecutionFailed AlertKind = "EXECUTION_FAILED"
	// AlertRolledBack 表示回读不一致后补偿回滚成功。
	AlertRolledBack AlertKind = "ROLLED_BACK"
	// AlertRollbackFailed 表示补偿回滚失败，需要人工介入。
	AlertRollbackFailed AlertKind = "ROLLBACK_FAILED"
)

// Alert 是执行编排产生的告警，交由告警服务或内存接收器处理。
type Alert struct {
	Kind         AlertKind `json:"kind"`
	CommandID    string    `json:"command_id"`
	DeviceIDHash string    `json:"device_id_hash"`
	RuleID       string    `json:"rule_id,omitempty"`
	ActionType   string    `json:"action_type,omitempty"`
	Message      string    `json:"message"`
	At           time.Time `json:"at"`
}

// Alerter 是告警接收器的最小接口。
type Alerter interface {
	Notify(Alert)
}

// MemoryAlerter 在内存中保留告警，供测试与本地演示查询。
type MemoryAlerter struct {
	mu     sync.Mutex
	alerts []Alert
}

// NewMemoryAlerter 创建空的内存告警接收器。
func NewMemoryAlerter() *MemoryAlerter {
	return &MemoryAlerter{}
}

// Notify 记录告警。
func (a *MemoryAlerter) Notify(alert Alert) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.alerts = append(a.alerts, alert)
}

// Alerts 返回已记录告警的副本。
func (a *MemoryAlerter) Alerts() []Alert {
	a.mu.Lock()
	defer a.mu.Unlock()
	alerts := make([]Alert, len(a.alerts))
	copy(alerts, a.alerts)
	return alerts
}
