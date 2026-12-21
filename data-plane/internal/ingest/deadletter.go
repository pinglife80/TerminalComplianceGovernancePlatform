package ingest

import (
	"context"
	"sync"
	"time"
)

// DeadLetter 保留解析失败样本与原因，原始样本按上限截断以控制内存占用。
type DeadLetter struct {
	EventID         string    `json:"event_id"`
	TenantID        string    `json:"tenant_id,omitempty"`
	RegionID        string    `json:"region_id,omitempty"`
	SourceID        string    `json:"source_id"`
	SourceType      string    `json:"source_type"`
	Protocol        string    `json:"protocol"`
	Reason          string    `json:"reason"`
	RawSample       string    `json:"raw_sample"`
	Truncated       bool      `json:"truncated"`
	FailedAt        time.Time `json:"failed_at"`
	ReplayState     string    `json:"replay_state,omitempty"`
	ReplayAttempts  int       `json:"replay_attempts,omitempty"`
	ReplayedAt      time.Time `json:"replayed_at,omitempty"`
	LastReplayError string    `json:"last_replay_error,omitempty"`
}

// Scope 是受控死信查询和重放的强制租户/区域边界。
type Scope struct {
	TenantID string
	RegionID string
}

// PersistentDeadLetterQueue 是管道使用的可报错持久死信写入接口。
type PersistentDeadLetterQueue interface {
	Add(context.Context, DeadLetter) (bool, error)
}

// DeadLetterQueue 是死信队列的最小接口，后续可替换为 Kafka 或持久化实现。
type DeadLetterQueue interface {
	Add(DeadLetter)
	List() []DeadLetter
	Len() int
}

// MemoryDeadLetterQueue 是带容量上限的内存环形死信队列。
type MemoryDeadLetterQueue struct {
	mu             sync.Mutex
	items          []DeadLetter
	capacity       int
	maxSampleBytes int
}

func NewMemoryDeadLetterQueue(capacity, maxSampleBytes int) *MemoryDeadLetterQueue {
	if capacity <= 0 {
		capacity = 1
	}
	if maxSampleBytes <= 0 {
		maxSampleBytes = 4096
	}
	return &MemoryDeadLetterQueue{
		items:          make([]DeadLetter, 0, capacity),
		capacity:       capacity,
		maxSampleBytes: maxSampleBytes,
	}
}

func (q *MemoryDeadLetterQueue) Add(item DeadLetter) {
	if len(item.RawSample) > q.maxSampleBytes {
		item.RawSample = item.RawSample[:q.maxSampleBytes]
		item.Truncated = true
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) == q.capacity {
		copy(q.items, q.items[1:])
		q.items[len(q.items)-1] = item
		return
	}
	q.items = append(q.items, item)
}

func (q *MemoryDeadLetterQueue) List() []DeadLetter {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := make([]DeadLetter, len(q.items))
	copy(items, q.items)
	return items
}

func (q *MemoryDeadLetterQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)
}
