package lists

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestIndexCacheLRUVersionAndInvalidation(t *testing.T) {
	cache := newIndexCache(2)
	indexA := &listIndex{listID: "a", listVersion: 1}
	indexB := &listIndex{listID: "b", listVersion: 1}
	indexC := &listIndex{listID: "c", listVersion: 1}

	cache.Put("a", 1, indexA)
	cache.Put("b", 1, indexB)
	if _, ok := cache.Get("a", 1); !ok {
		t.Fatal("expected cache hit for a")
	}
	cache.Put("c", 1, indexC)
	if _, ok := cache.Get("b", 1); ok {
		t.Fatal("expected b evicted by LRU capacity")
	}
	if _, ok := cache.Get("a", 1); !ok {
		t.Fatal("expected recently used a retained")
	}
	// 版本不一致必须按未命中处理并移除旧索引。
	if _, ok := cache.Get("a", 2); ok {
		t.Fatal("expected version mismatch to miss")
	}
	if _, ok := cache.Get("a", 1); ok {
		t.Fatal("expected stale a removed after version mismatch")
	}

	cache.Put("d", 5, &listIndex{listID: "d", listVersion: 5})
	cache.DeleteIfVersionAtMost("d", 4)
	if _, ok := cache.Get("d", 5); !ok {
		t.Fatal("older invalidation event must not delete newer cache")
	}
	cache.DeleteIfVersionAtMost("d", 5)
	if _, ok := cache.Get("d", 5); ok {
		t.Fatal("expected d deleted by matching invalidation event")
	}
	stats := cache.Stats()
	if stats.Evicts != 1 || stats.Deletes == 0 {
		t.Fatalf("unexpected cache stats: %+v", stats)
	}
}

type recordingCacheSync struct {
	mu     sync.Mutex
	events []cacheSyncEvent
}

type cacheSyncEvent struct {
	tenantID string
	regionID string
	listID   string
	version  int64
}

func (r *recordingCacheSync) Notify(
	_ context.Context, tenantID, regionID, listID string, version int64,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, cacheSyncEvent{
		tenantID: tenantID, regionID: regionID, listID: listID, version: version,
	})
	return nil
}

// TestServiceCacheInvalidationNotifiesOnVersionChange 验证名单写操作使本地 LRU
// 按版本失效并发布跨副本失效事件，且不传递解封明文（系统设计 §5.6、M3-04）。
func TestServiceCacheInvalidationNotifiesOnVersionChange(t *testing.T) {
	sync := &recordingCacheSync{}
	env := newTestEnv(t, Options{CacheSize: 4, CacheSync: sync, BloomThreshold: 100})
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "cache-list"})
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "10.20.30.40", MatchType: MatchExact})

	matched := mustMatch(t, env, scopeA(), "10.20.30.40")
	if !matched.Matched {
		t.Fatalf("expected cache match, got %+v", matched)
	}
	if stats := env.service.cache.Stats(); stats.Size != 1 {
		t.Fatalf("expected cached index, stats=%+v", stats)
	}

	sync.mu.Lock()
	if len(sync.events) == 0 {
		t.Fatal("expected cache invalidation events on list mutation")
	}
	last := sync.events[len(sync.events)-1]
	sync.mu.Unlock()
	if last.tenantID != testTenantA || last.regionID != testRegionA ||
		last.listID != list.ID || last.version < 1 {
		t.Fatalf("unexpected invalidation event: %+v", last)
	}

	// 模拟其它副本收到失效事件：仅清理缓存，不删除数据。
	env.service.InvalidateCachedIndex(testTenantA, testRegionA, list.ID, last.version)
	if stats := env.service.cache.Stats(); stats.Size != 0 {
		t.Fatalf("expected cache cleared after invalidation, stats=%+v", stats)
	}
	again := mustMatch(t, env, scopeA(), "10.20.30.40")
	if !again.Matched {
		t.Fatalf("expected match after cache rebuild, got %+v", again)
	}

	// AddEntries 触发版本递增与新失效事件。
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "10.20.30.41", MatchType: MatchExact})
	sync.mu.Lock()
	events := append([]cacheSyncEvent(nil), sync.events...)
	sync.mu.Unlock()
	if len(events) < 2 || events[len(events)-1].version <= last.version {
		t.Fatalf("expected new version invalidation event, events=%+v", events)
	}
}

func TestServiceCacheSyncTimeoutDoesNotBlockMutation(t *testing.T) {
	slow := &blockingCacheSync{}
	env := newTestEnv(t, Options{CacheSize: 2, CacheSync: slow})
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "slow-cache-list"})
	started := time.Now()
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate,
		EntryInput{Value: "172.16.0.1", MatchType: MatchExact})
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("cache sync should be bounded and not block mutation, elapsed=%s", elapsed)
	}
}

type blockingCacheSync struct{}

func (b *blockingCacheSync) Notify(ctx context.Context, _, _, _ string, _ int64) error {
	<-ctx.Done()
	return ctx.Err()
}
