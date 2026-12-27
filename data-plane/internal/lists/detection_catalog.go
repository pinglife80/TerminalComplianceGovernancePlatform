package lists

import (
	"context"
	"sync"
)

// DetectionCatalog 提供区域内生效名单的只读精确值快照，供规则引擎 in_list 谓词使用。
// 快照由 Refresh 周期性重建；刷新失败时保留上一版快照，避免瞬时依赖故障导致规则误判为 UNKNOWN。
type DetectionCatalog struct {
	service *Service
	scope   Scope
	mu      sync.RWMutex
	values  map[string]map[string]struct{}
}

// NewDetectionCatalog 创建面向规则检测的名单快照目录。
func NewDetectionCatalog(service *Service, scope Scope) *DetectionCatalog {
	return &DetectionCatalog{service: service, scope: scope, values: map[string]map[string]struct{}{}}
}

// Refresh 从区域名单存储重建当前生效名单快照；名单缺失/禁用/过期/非目标区域不进入快照。
func (c *DetectionCatalog) Refresh(ctx context.Context) error {
	if c == nil || c.service == nil || !c.scope.Valid() {
		return nil
	}
	lists, err := c.service.store.ListListsForRegion(ctx, c.scope.TenantID, c.scope.RegionID)
	if err != nil {
		return err
	}
	now := c.service.now()
	snapshot := make(map[string]map[string]struct{}, len(lists))
	for _, list := range lists {
		if !list.ActiveAt(now) || !list.TargetsRegion(c.scope.RegionID) {
			continue
		}
		index, err := c.service.resolveIndex(ctx, list, c.scope.RegionID)
		if err != nil {
			return err
		}
		values := make(map[string]struct{}, len(index.entries))
		for _, item := range index.entries {
			if item.entry.ActiveAt(now) {
				values[item.value] = struct{}{}
			}
		}
		snapshot[list.Name] = values
	}
	c.mu.Lock()
	c.values = snapshot
	c.mu.Unlock()
	return nil
}

// Entries 返回指定名单快照副本；名单不存在或未生效时返回 false。
func (c *DetectionCatalog) Entries(name string) (map[string]struct{}, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	values, ok := c.values[name]
	if !ok {
		return nil, false
	}
	copied := make(map[string]struct{}, len(values))
	for value := range values {
		copied[value] = struct{}{}
	}
	return copied, true
}
