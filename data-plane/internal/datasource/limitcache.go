package datasource

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/tcgp/data-plane/internal/ingest"
)

// LimitCache 按来源标识缓存数据源独立限流配置（FR-ING-04/06），支持并发读取与原子刷新；
// 未配置或刷新失败时由调用方回落全局默认限流。
type LimitCache struct {
	mu     sync.RWMutex
	limits map[string]ingest.Limit
}

func NewLimitCache() *LimitCache {
	return &LimitCache{limits: make(map[string]ingest.Limit)}
}

func (c *LimitCache) Replace(limits map[string]ingest.Limit) {
	copied := make(map[string]ingest.Limit, len(limits))
	for sourceID, limit := range limits {
		trimmed := strings.TrimSpace(sourceID)
		if trimmed == "" || !validLimit(limit) {
			continue
		}
		copied[trimmed] = limit
	}
	c.mu.Lock()
	c.limits = copied
	c.mu.Unlock()
}

// LimitFor 实现 ingest.LimitResolver。
func (c *LimitCache) LimitFor(sourceID string) (ingest.Limit, bool) {
	if c == nil {
		return ingest.Limit{}, false
	}
	c.mu.RLock()
	limit, ok := c.limits[strings.TrimSpace(sourceID)]
	c.mu.RUnlock()
	return limit, ok
}

func validLimit(limit ingest.Limit) bool {
	return limit.RatePerSecond > 0 && limit.Burst > 0 && limit.MaxInFlight > 0
}

// Refresh 从区域数据源表加载启用数据源的限流配置；失败时保持现有缓存不变。
func (c *LimitCache) Refresh(ctx context.Context, store *PostgresStore, scope Scope) error {
	if c == nil {
		return fmt.Errorf("%w: limit cache is required", ErrValidation)
	}
	if store == nil {
		return fmt.Errorf("%w: postgres store is required", ErrValidation)
	}
	tx, err := store.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT source_id, rate_per_second, burst, max_in_flight FROM datasource
		WHERE tenant_id = $1 AND region_id = $2 AND enabled = true`,
		scope.TenantID, scope.RegionID)
	if err != nil {
		return fmt.Errorf("datasource: query rate limits: %w", err)
	}
	defer rows.Close()
	limits := make(map[string]ingest.Limit)
	for rows.Next() {
		var sourceID string
		var limit ingest.Limit
		if err := rows.Scan(&sourceID, &limit.RatePerSecond, &limit.Burst, &limit.MaxInFlight); err != nil {
			return fmt.Errorf("datasource: scan rate limit: %w", err)
		}
		trimmed := strings.TrimSpace(sourceID)
		if trimmed == "" || !validLimit(limit) {
			continue
		}
		limits[trimmed] = limit
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("datasource: iterate rate limits: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("datasource: commit rate limit query: %w", err)
	}
	c.Replace(limits)
	return nil
}
