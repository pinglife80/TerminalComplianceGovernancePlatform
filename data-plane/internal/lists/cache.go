package lists

import (
	"container/list"
	"context"
	"sync"
)

const defaultIndexCacheSize = 128

// CacheSync 是名单版本缓存的外部失效通知端口（例如 Redis Hash + Pub/Sub）。
// 实现只同步版本与失效事件，禁止传输解封后的 L3 明文。
type CacheSync interface {
	Notify(ctx context.Context, tenantID, regionID, listID string, version int64) error
}

// indexCache 是按 (tenant, region, list) 为键、以名单版本判新的本地 LRU。
// 缓存仅存在于区域进程内存中，保存解封后的匹配索引，不落盘也不写入外部缓存。
type indexCache struct {
	capacity int

	mu      sync.Mutex
	order   *list.List
	items   map[string]*list.Element
	hits    uint64
	misses  uint64
	evicts  uint64
	deletes uint64
}

type indexCacheEntry struct {
	key     string
	version int64
	index   *listIndex
}

func newIndexCache(capacity int) *indexCache {
	if capacity <= 0 {
		capacity = defaultIndexCacheSize
	}
	return &indexCache{
		capacity: capacity,
		order:    list.New(),
		items:    make(map[string]*list.Element, capacity),
	}
}

func (c *indexCache) Get(key string, version int64) (*listIndex, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.items[key]
	if !ok {
		c.misses++
		return nil, false
	}
	entry := element.Value.(*indexCacheEntry)
	if entry.version != version {
		c.removeLocked(element)
		c.deletes++
		c.misses++
		return nil, false
	}
	c.order.MoveToFront(element)
	c.hits++
	return entry.index, true
}

func (c *indexCache) Put(key string, version int64, index *listIndex) {
	if c == nil || index == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if element, ok := c.items[key]; ok {
		entry := element.Value.(*indexCacheEntry)
		entry.version = version
		entry.index = index
		c.order.MoveToFront(element)
		return
	}
	element := c.order.PushFront(&indexCacheEntry{key: key, version: version, index: index})
	c.items[key] = element
	for c.order.Len() > c.capacity {
		oldest := c.order.Back()
		if oldest == nil {
			break
		}
		c.removeLocked(oldest)
		c.evicts++
	}
}

func (c *indexCache) Delete(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if element, ok := c.items[key]; ok {
		c.removeLocked(element)
		c.deletes++
	}
}

func (c *indexCache) DeleteIfVersionAtMost(key string, version int64) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.items[key]
	if !ok {
		return
	}
	entry := element.Value.(*indexCacheEntry)
	if entry.version <= version {
		c.removeLocked(element)
		c.deletes++
	}
}

func (c *indexCache) removeLocked(element *list.Element) {
	entry := element.Value.(*indexCacheEntry)
	delete(c.items, entry.key)
	c.order.Remove(element)
}

type indexCacheStats struct {
	Size    int
	Hits    uint64
	Misses  uint64
	Evicts  uint64
	Deletes uint64
}

func (c *indexCache) Stats() indexCacheStats {
	if c == nil {
		return indexCacheStats{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return indexCacheStats{
		Size: len(c.items), Hits: c.hits, Misses: c.misses,
		Evicts: c.evicts, Deletes: c.deletes,
	}
}
