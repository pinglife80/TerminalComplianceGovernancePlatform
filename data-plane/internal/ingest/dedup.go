package ingest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DedupLease 表示一次去重占用；处理失败时调用 Release 允许同一事件ID重放。
type DedupLease interface {
	Release(ctx context.Context) error
}

// Deduplicator 按事件 ID 在 TTL 窗口内去重（系统设计 §5.2/§4.7，默认 24 小时重放窗口）。
type Deduplicator interface {
	// Acquire 返回 acquired=true 表示首次占用并返回 lease；false 表示 TTL 内已存在。
	Acquire(ctx context.Context, eventID string) (bool, DedupLease, error)
}

var dedupTokenCounter atomic.Uint64

func newDedupToken() string {
	var random [8]byte
	if _, err := rand.Read(random[:]); err == nil {
		return hex.EncodeToString(random[:])
	}
	return fmt.Sprintf("fallback-%d-%d", time.Now().UnixNano(), dedupTokenCounter.Add(1))
}

type memoryDedupEntry struct {
	expiry time.Time
	token  string
}

// MemoryDedup 是有界 TTL 内存去重实现，适用于单副本开发/未配置 Redis 的环境。
type MemoryDedup struct {
	mu         sync.Mutex
	entries    map[string]memoryDedupEntry
	ttl        time.Duration
	maxEntries int
	now        func() time.Time
}

func NewMemoryDedup(ttl time.Duration, maxEntries int) *MemoryDedup {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if maxEntries <= 0 {
		maxEntries = 100000
	}
	return &MemoryDedup{
		entries:    make(map[string]memoryDedupEntry),
		ttl:        ttl,
		maxEntries: maxEntries,
		now:        time.Now,
	}
}

// SetClock 用于测试注入时钟。
func (m *MemoryDedup) SetClock(now func() time.Time) {
	if now != nil {
		m.now = now
	}
}

func (m *MemoryDedup) Acquire(_ context.Context, eventID string) (bool, DedupLease, error) {
	key := strings.TrimSpace(eventID)
	if key == "" {
		return true, nil, nil
	}
	now := m.now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	if entry, ok := m.entries[key]; ok {
		if now.Before(entry.expiry) {
			return false, nil, nil
		}
		delete(m.entries, key)
	}
	if len(m.entries) >= m.maxEntries {
		m.evictLocked(now)
	}
	token := newDedupToken()
	m.entries[key] = memoryDedupEntry{expiry: now.Add(m.ttl), token: token}
	return true, &memoryDedupLease{store: m, key: key, token: token}, nil
}

func (m *MemoryDedup) evictLocked(now time.Time) {
	for key, entry := range m.entries {
		if !now.Before(entry.expiry) {
			delete(m.entries, key)
		}
	}
	for len(m.entries) >= m.maxEntries {
		var earliestKey string
		var earliest time.Time
		for key, entry := range m.entries {
			if earliestKey == "" || entry.expiry.Before(earliest) {
				earliestKey, earliest = key, entry.expiry
			}
		}
		if earliestKey == "" {
			return
		}
		delete(m.entries, earliestKey)
	}
}

type memoryDedupLease struct {
	store *MemoryDedup
	key   string
	token string
}

func (l *memoryDedupLease) Release(_ context.Context) error {
	if l == nil || l.store == nil {
		return nil
	}
	l.store.mu.Lock()
	defer l.store.mu.Unlock()
	if entry, ok := l.store.entries[l.key]; ok && entry.token == l.token {
		delete(l.store.entries, l.key)
	}
	return nil
}

// FallbackDedup 优先使用主实现（如 Redis），出错时回落本内存实现，避免缓存故障导致重复抑制失效。
type FallbackDedup struct {
	primary  Deduplicator
	fallback Deduplicator
}

func NewFallbackDedup(primary, fallback Deduplicator) *FallbackDedup {
	return &FallbackDedup{primary: primary, fallback: fallback}
}

func (f *FallbackDedup) Acquire(ctx context.Context, eventID string) (bool, DedupLease, error) {
	if f == nil || f.primary == nil {
		if f != nil && f.fallback != nil {
			return f.fallback.Acquire(ctx, eventID)
		}
		return true, nil, errors.New("ingest: no deduplicator configured")
	}
	acquired, lease, err := f.primary.Acquire(ctx, eventID)
	if err == nil {
		return acquired, lease, nil
	}
	if f.fallback == nil {
		return true, nil, err
	}
	return f.fallback.Acquire(ctx, eventID)
}
