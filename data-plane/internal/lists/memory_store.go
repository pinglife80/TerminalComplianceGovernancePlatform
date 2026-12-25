package lists

import (
	"context"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// MemoryStore 是并发安全的进程内 Store 实现，用于单元测试与本地开发。
// 同样只保存密文与 HMAC，明文不进入 Store（与 PostgreSQL 实现保持契约一致）。
type MemoryStore struct {
	mu          sync.RWMutex
	lists       map[string]List
	entries     map[string]Entry
	entryHMAC   map[string]string
	versionKeys map[string]VersionKey
	reports     map[string]ImportReport
}

// NewMemoryStore 创建内存名单存储。
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		lists:       make(map[string]List),
		entries:     make(map[string]Entry),
		entryHMAC:   make(map[string]string),
		versionKeys: make(map[string]VersionKey),
		reports:     make(map[string]ImportReport),
	}
}

func listKey(tenantID, listID string) string {
	return tenantID + "\x00" + listID
}

func entryKey(tenantID, listID, regionID, entryID string) string {
	return tenantID + "\x00" + listID + "\x00" + regionID + "\x00" + entryID
}

func entryHMACKey(tenantID, listID, regionID string, matchType MatchType, hmacValue []byte) string {
	return tenantID + "\x00" + listID + "\x00" + regionID + "\x00" + string(matchType) + "\x00" + hex.EncodeToString(hmacValue)
}

func versionKeyID(tenantID, listID string, dekVersion int, regionID string) string {
	return fmt.Sprintf("%s\x00%s\x00%d\x00%s", tenantID, listID, dekVersion, regionID)
}

func reportKey(tenantID, listID, reportID string) string {
	return tenantID + "\x00" + listID + "\x00" + reportID
}

// CreateList 创建名单；同一租户下名称或 ID 重复返回 ErrConflict。
func (s *MemoryStore) CreateList(_ context.Context, list List) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.lists[listKey(list.TenantID, list.ID)]; exists {
		return fmt.Errorf("%w: 名单 ID 已存在", ErrConflict)
	}
	for _, existing := range s.lists {
		if existing.TenantID == list.TenantID && existing.DeletedAt == nil && existing.Name == list.Name {
			return fmt.Errorf("%w: 名单名称已存在", ErrConflict)
		}
	}
	s.lists[listKey(list.TenantID, list.ID)] = cloneList(list)
	return nil
}

// GetList 按租户与名单 ID 读取名单；跨租户不可见。
func (s *MemoryStore) GetList(_ context.Context, tenantID, listID string) (List, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list, exists := s.lists[listKey(tenantID, listID)]
	if !exists || list.DeletedAt != nil {
		return List{}, ErrNotFound
	}
	return cloneList(list), nil
}

// GetListByName 按租户与名称读取未删除名单。
func (s *MemoryStore) GetListByName(_ context.Context, tenantID, name string) (List, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, list := range s.lists {
		if list.TenantID == tenantID && list.DeletedAt == nil && list.Name == name {
			return cloneList(list), nil
		}
	}
	return List{}, ErrNotFound
}

// UpdateList 更新名单定义；保持租户与 ID 不变，名称冲突返回 ErrConflict。
func (s *MemoryStore) UpdateList(_ context.Context, list List) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := listKey(list.TenantID, list.ID)
	if _, exists := s.lists[key]; !exists {
		return ErrNotFound
	}
	for otherKey, existing := range s.lists {
		if otherKey == key || existing.TenantID != list.TenantID || existing.DeletedAt != nil {
			continue
		}
		if existing.Name == list.Name {
			return fmt.Errorf("%w: 名单名称已存在", ErrConflict)
		}
	}
	s.lists[key] = cloneList(list)
	return nil
}

// ListLists 按租户与归属区域分页列出名单。
func (s *MemoryStore) ListLists(_ context.Context, scope Scope, filter ListFilter, paging Paging) (Page[List], error) {
	s.mu.RLock()
	items := make([]List, 0)
	for _, list := range s.lists {
		if list.TenantID != scope.TenantID || list.RegionID != scope.RegionID || list.DeletedAt != nil {
			continue
		}
		if filter.State != "" && list.State != filter.State {
			continue
		}
		if filter.Name != "" && !strings.Contains(strings.ToLower(list.Name), strings.ToLower(filter.Name)) {
			continue
		}
		items = append(items, cloneList(list))
	}
	s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.After(items[j].CreatedAt)
		}
		return items[i].ID < items[j].ID
	})
	return paginate(items, paging), nil
}

// ListListsForRegion 返回所有以该区域为目标作用域的名单，供区域匹配/回收使用。
func (s *MemoryStore) ListListsForRegion(_ context.Context, tenantID, regionID string) ([]List, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]List, 0)
	for _, list := range s.lists {
		if list.TenantID != tenantID || list.DeletedAt != nil || !list.TargetsRegion(regionID) {
			continue
		}
		items = append(items, cloneList(list))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

// GetEntryByHMAC 通过区域 HMAC 索引读取条目。
func (s *MemoryStore) GetEntryByHMAC(
	_ context.Context, tenantID, listID, regionID string,
	matchType MatchType, hmacValue []byte,
) (Entry, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entryID, exists := s.entryHMAC[entryHMACKey(tenantID, listID, regionID, matchType, hmacValue)]
	if !exists {
		return Entry{}, false, nil
	}
	entry, found := s.entries[entryKey(tenantID, listID, regionID, entryID)]
	if !found {
		return Entry{}, false, nil
	}
	return cloneEntry(entry), true, nil
}

// GetEntryByID 按区域与条目 ID 读取条目。
func (s *MemoryStore) GetEntryByID(_ context.Context, tenantID, listID, regionID, entryID string) (Entry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, exists := s.entries[entryKey(tenantID, listID, regionID, entryID)]
	if !exists {
		return Entry{}, ErrNotFound
	}
	return cloneEntry(entry), nil
}

// PutEntry 插入条目；同 ID 或同唯一键冲突返回 ErrConflict。
func (s *MemoryStore) PutEntry(_ context.Context, entry Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := entryKey(entry.TenantID, entry.ListID, entry.RegionID, entry.ID)
	if _, exists := s.entries[key]; exists {
		return fmt.Errorf("%w: 条目 ID 已存在", ErrConflict)
	}
	hmacKey := entryHMACKey(entry.TenantID, entry.ListID, entry.RegionID, entry.MatchType, entry.ValueHMAC)
	if _, exists := s.entryHMAC[hmacKey]; exists {
		return fmt.Errorf("%w: 条目唯一键冲突", ErrConflict)
	}
	s.entries[key] = cloneEntry(entry)
	s.entryHMAC[hmacKey] = entry.ID
	return nil
}

// UpdateEntry 更新条目并维护唯一键索引。
func (s *MemoryStore) UpdateEntry(_ context.Context, entry Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := entryKey(entry.TenantID, entry.ListID, entry.RegionID, entry.ID)
	previous, exists := s.entries[key]
	if !exists {
		return ErrNotFound
	}
	oldHMACKey := entryHMACKey(previous.TenantID, previous.ListID, previous.RegionID, previous.MatchType, previous.ValueHMAC)
	newHMACKey := entryHMACKey(entry.TenantID, entry.ListID, entry.RegionID, entry.MatchType, entry.ValueHMAC)
	if oldHMACKey != newHMACKey {
		if _, conflict := s.entryHMAC[newHMACKey]; conflict {
			return fmt.Errorf("%w: 条目唯一键冲突", ErrConflict)
		}
		delete(s.entryHMAC, oldHMACKey)
	}
	s.entries[key] = cloneEntry(entry)
	s.entryHMAC[newHMACKey] = entry.ID
	return nil
}

// ListEntries 按条件列出条目；支持可选分页。
func (s *MemoryStore) ListEntries(_ context.Context, query EntryQuery) (Page[Entry], error) {
	s.mu.RLock()
	items := make([]Entry, 0)
	for _, entry := range s.entries {
		if entry.TenantID != query.TenantID || entry.ListID != query.ListID || entry.RegionID != query.RegionID {
			continue
		}
		if query.State != "" && entry.State != query.State {
			continue
		}
		if query.MatchType != "" && entry.MatchType != query.MatchType {
			continue
		}
		items = append(items, cloneEntry(entry))
	}
	s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.After(items[j].CreatedAt)
		}
		return items[i].ID < items[j].ID
	})
	total := len(items)
	if query.Page > 0 && query.PageSize > 0 {
		start := (query.Page - 1) * query.PageSize
		if start > total {
			start = total
		}
		end := start + query.PageSize
		if end > total {
			end = total
		}
		items = items[start:end]
	}
	page, pageSize := query.Page, query.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = total
		if pageSize < 1 {
			pageSize = 1
		}
	}
	return Page[Entry]{Items: items, Page: page, PageSize: pageSize, Total: total}, nil
}

// RevokeEntries 将区域内 ACTIVE 条目批量置为 DISABLED。
func (s *MemoryStore) RevokeEntries(_ context.Context, query RevokeQuery) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	requested := make(map[string]struct{}, len(query.EntryIDs))
	for _, entryID := range query.EntryIDs {
		requested[entryID] = struct{}{}
	}
	revoked := 0
	for key, entry := range s.entries {
		if entry.TenantID != query.TenantID || entry.ListID != query.ListID || entry.RegionID != query.RegionID {
			continue
		}
		if entry.State != EntryActive {
			continue
		}
		if !query.All {
			if _, ok := requested[entry.ID]; !ok {
				continue
			}
		}
		entry.State = EntryDisabled
		entry.Reason = query.Reason
		entry.UpdatedBy = query.Actor
		entry.UpdatedAt = query.Now
		s.entries[key] = cloneEntry(entry)
		revoked++
	}
	return revoked, nil
}

// ExpireEntries 将区域内已到期或超出生效窗口的 ACTIVE 条目置为 EXPIRED 并返回变更条目。
func (s *MemoryStore) ExpireEntries(_ context.Context, tenantID, listID, regionID string, now time.Time) ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	expired := make([]Entry, 0)
	for key, entry := range s.entries {
		if entry.TenantID != tenantID || entry.ListID != listID || entry.RegionID != regionID {
			continue
		}
		if entry.State != EntryActive {
			continue
		}
		reached := (entry.ExpireAt != nil && !now.Before(*entry.ExpireAt)) ||
			(entry.EffectiveUntil != nil && !now.Before(*entry.EffectiveUntil))
		if !reached {
			continue
		}
		entry.State = EntryExpired
		expiredAt := now.UTC()
		entry.ExpiredAt = &expiredAt
		entry.UpdatedAt = now.UTC()
		s.entries[key] = cloneEntry(entry)
		expired = append(expired, cloneEntry(entry))
	}
	sort.Slice(expired, func(i, j int) bool { return expired[i].ID < expired[j].ID })
	return expired, nil
}

// PutVersionKey 保存名单 DEK 的区域封装记录。
func (s *MemoryStore) PutVersionKey(_ context.Context, key VersionKey) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	identifier := versionKeyID(key.TenantID, key.ListID, key.DEKVersion, key.RegionID)
	if _, exists := s.versionKeys[identifier]; exists {
		return fmt.Errorf("%w: 名单密钥版本已存在", ErrConflict)
	}
	s.versionKeys[identifier] = cloneVersionKey(key)
	return nil
}

// GetVersionKey 读取指定名单 DEK 版本的区域封装记录。
func (s *MemoryStore) GetVersionKey(_ context.Context, tenantID, listID string, dekVersion int, regionID string) (VersionKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key, exists := s.versionKeys[versionKeyID(tenantID, listID, dekVersion, regionID)]
	if !exists {
		return VersionKey{}, ErrNotFound
	}
	return cloneVersionKey(key), nil
}

// SaveImportReport 保存导入结果回执。
func (s *MemoryStore) SaveImportReport(_ context.Context, report ImportReport) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reports[reportKey(report.TenantID, report.ListID, report.ReportID)] = cloneImportReport(report)
	return nil
}

// GetImportReport 按租户/名单/报告 ID 读取导入回执。
func (s *MemoryStore) GetImportReport(_ context.Context, tenantID, listID, reportID string) (ImportReport, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	report, exists := s.reports[reportKey(tenantID, listID, reportID)]
	if !exists {
		return ImportReport{}, ErrNotFound
	}
	return cloneImportReport(report), nil
}

func paginate[T any](items []T, paging Paging) Page[T] {
	total := len(items)
	page := paging.Page
	if page < 1 {
		page = 1
	}
	pageSize := paging.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return Page[T]{Items: items[start:end], Page: page, PageSize: pageSize, Total: total}
}

func cloneList(list List) List {
	cloned := list
	cloned.TargetRegions = append([]string(nil), list.TargetRegions...)
	cloned.EffectiveFrom = copyTime(list.EffectiveFrom)
	cloned.EffectiveUntil = copyTime(list.EffectiveUntil)
	cloned.ExpireAt = copyTime(list.ExpireAt)
	cloned.DeletedAt = copyTime(list.DeletedAt)
	return cloned
}

func cloneEntry(entry Entry) Entry {
	cloned := entry
	cloned.ValueCipher = append([]byte(nil), entry.ValueCipher...)
	cloned.ValueHMAC = append([]byte(nil), entry.ValueHMAC...)
	cloned.ExpireAt = copyTime(entry.ExpireAt)
	cloned.EffectiveFrom = copyTime(entry.EffectiveFrom)
	cloned.EffectiveUntil = copyTime(entry.EffectiveUntil)
	cloned.ExpiredAt = copyTime(entry.ExpiredAt)
	return cloned
}

func cloneVersionKey(key VersionKey) VersionKey {
	cloned := key
	cloned.WrappedDEK = append([]byte(nil), key.WrappedDEK...)
	return cloned
}

func cloneImportReport(report ImportReport) ImportReport {
	cloned := report
	cloned.Errors = append([]RowError(nil), report.Errors...)
	return cloned
}
