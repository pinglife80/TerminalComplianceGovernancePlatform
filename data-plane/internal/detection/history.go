package detection

import (
	"sync"
	"time"
)

const defaultHistoryLimit = 512

type historyEntry struct {
	at     time.Time
	fields map[string]any
}

// MemoryHistory 是进程内按设备保留的有界历史事件索引，供 time_window 谓词在开发/标准组件环境使用。
// 仅保留最近 defaultHistoryLimit 条事件；多副本持久化历史由目标环境接入（M6）。
type MemoryHistory struct {
	mu      sync.RWMutex
	limit   int
	entries map[string][]historyEntry
}

// NewMemoryHistory 创建有界内存历史索引。
func NewMemoryHistory(limit int) *MemoryHistory {
	if limit <= 0 {
		limit = defaultHistoryLimit
	}
	return &MemoryHistory{limit: limit, entries: make(map[string][]historyEntry)}
}

// Record 记录一个标准化事件字段；deviceIDHash 为十六进制设备摘要，at 为事件时间。
func (h *MemoryHistory) Record(tenantID, regionID, deviceIDHash string, at time.Time, fields map[string]any) {
	if h == nil || deviceIDHash == "" || len(fields) == 0 {
		return
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	key := tenantID + "\x00" + regionID + "\x00" + deviceIDHash
	h.mu.Lock()
	items := append(h.entries[key], historyEntry{at: at.UTC(), fields: fields})
	if len(items) > h.limit {
		items = items[len(items)-h.limit:]
	}
	h.entries[key] = items
	h.mu.Unlock()
}

// Within 返回 [from,to] 窗口内的历史事件字段副本。
func (h *MemoryHistory) Within(tenantID, regionID, deviceIDHash string, from, to time.Time) []map[string]any {
	if h == nil {
		return nil
	}
	key := tenantID + "\x00" + regionID + "\x00" + deviceIDHash
	h.mu.RLock()
	defer h.mu.RUnlock()
	items := h.entries[key]
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if item.at.Before(from) || item.at.After(to) {
			continue
		}
		out = append(out, item.fields)
	}
	return out
}
