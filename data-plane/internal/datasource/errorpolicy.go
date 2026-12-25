package datasource

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/tcgp/data-plane/internal/ingest"
)

const (
	ErrorPolicyBlock   = "BLOCK"
	ErrorPolicySkip    = "SKIP"
	ErrorPolicyDegrade = "DEGRADE"
)

// ParseErrorPolicy 解析数据源 config.errorPolicy（缺省 BLOCK）。
func ParseErrorPolicy(config map[string]any) (ingest.ErrorPolicy, error) {
	if config == nil {
		return ingest.ErrorPolicyBlock, nil
	}
	raw, exists := config["errorPolicy"]
	if !exists || raw == nil {
		return ingest.ErrorPolicyBlock, nil
	}
	text, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("%w: config.errorPolicy 必须为 SKIP/DEGRADE/BLOCK", ErrValidation)
	}
	switch normalized := strings.ToUpper(strings.TrimSpace(text)); normalized {
	case ErrorPolicyBlock:
		return ingest.ErrorPolicyBlock, nil
	case ErrorPolicySkip:
		return ingest.ErrorPolicySkip, nil
	case ErrorPolicyDegrade:
		return ingest.ErrorPolicyDegrade, nil
	default:
		return "", fmt.Errorf("%w: config.errorPolicy 仅支持 SKIP/DEGRADE/BLOCK", ErrValidation)
	}
}

// ErrorPolicyCache 按来源标识缓存数据源错误策略，支持并发读取与原子刷新；
// 未配置或刷新失败时回落 BLOCK（保持死信与告警）。
type ErrorPolicyCache struct {
	mu       sync.RWMutex
	policies map[string]ingest.ErrorPolicy
}

func NewErrorPolicyCache() *ErrorPolicyCache {
	return &ErrorPolicyCache{policies: make(map[string]ingest.ErrorPolicy)}
}

func (c *ErrorPolicyCache) Replace(policies map[string]ingest.ErrorPolicy) {
	copied := make(map[string]ingest.ErrorPolicy, len(policies))
	for sourceID, policy := range policies {
		copied[sourceID] = policy
	}
	c.mu.Lock()
	c.policies = copied
	c.mu.Unlock()
}

func (c *ErrorPolicyCache) PolicyFor(sourceID string) ingest.ErrorPolicy {
	if c == nil {
		return ingest.ErrorPolicyBlock
	}
	c.mu.RLock()
	policy, ok := c.policies[strings.TrimSpace(sourceID)]
	c.mu.RUnlock()
	if !ok {
		return ingest.ErrorPolicyBlock
	}
	switch policy {
	case ingest.ErrorPolicySkip, ingest.ErrorPolicyDegrade, ingest.ErrorPolicyBlock:
		return policy
	default:
		return ingest.ErrorPolicyBlock
	}
}

// Refresh 从区域数据源表加载启用数据源的 errorPolicy；失败时保持现有缓存不变。
func (c *ErrorPolicyCache) Refresh(ctx context.Context, store *PostgresStore, scope Scope) error {
	if c == nil {
		return fmt.Errorf("%w: error policy cache is required", ErrValidation)
	}
	if store == nil {
		return fmt.Errorf("%w: postgres store is required", ErrValidation)
	}
	tx, err := store.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT source_id, config FROM datasource
		WHERE tenant_id = $1 AND region_id = $2 AND enabled = true`,
		scope.TenantID, scope.RegionID)
	if err != nil {
		return fmt.Errorf("datasource: query error policies: %w", err)
	}
	defer rows.Close()
	policies := make(map[string]ingest.ErrorPolicy)
	for rows.Next() {
		var sourceID string
		var configRaw []byte
		if err := rows.Scan(&sourceID, &configRaw); err != nil {
			return fmt.Errorf("datasource: scan error policy: %w", err)
		}
		config := map[string]any{}
		if len(configRaw) > 0 {
			if err := json.Unmarshal(configRaw, &config); err != nil {
				return fmt.Errorf("datasource: decode error policy config: %w", err)
			}
		}
		policy, err := ParseErrorPolicy(config)
		if err != nil {
			return err
		}
		if trimmed := strings.TrimSpace(sourceID); trimmed != "" {
			policies[trimmed] = policy
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("datasource: iterate error policies: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("datasource: commit error policy query: %w", err)
	}
	c.Replace(policies)
	return nil
}
