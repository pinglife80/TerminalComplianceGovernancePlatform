package falsepositive

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

// MemoryAuditSink 是并发安全的进程内审计收集器，供单元测试与本地开发使用。
type MemoryAuditSink struct {
	mu     sync.Mutex
	events []AuditEvent
	fail   error
}

// NewMemoryAuditSink 创建内存审计收集器。
func NewMemoryAuditSink() *MemoryAuditSink {
	return &MemoryAuditSink{}
}

// Record 记录审计事件；配置了 fail 时返回错误用于验证 fail-closed。
func (s *MemoryAuditSink) Record(_ context.Context, event AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return s.fail
	}
	cloned := event
	if event.Detail != nil {
		cloned.Detail = make(map[string]any, len(event.Detail))
		for key, value := range event.Detail {
			cloned.Detail[key] = value
		}
	}
	s.events = append(s.events, cloned)
	return nil
}

// SetFailure 注入审计写入错误（测试用）。
func (s *MemoryAuditSink) SetFailure(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = err
}

// Events 返回已记录审计事件副本。
func (s *MemoryAuditSink) Events() []AuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]AuditEvent(nil), s.events...)
}

// PostgresAuditSink 将误报复核审计接入区域 audit_record 哈希链（链域 region:<region_id>）。
// 同一资源与动作幂等写入，避免重试产生重复审计。
type PostgresAuditSink struct {
	writer *regionaudit.Writer
	pool   *pgxpool.Pool
}

// NewPostgresAuditSink 创建区域审计链写入器。
func NewPostgresAuditSink(pool *pgxpool.Pool) *PostgresAuditSink {
	return &PostgresAuditSink{writer: regionaudit.NewWriter(pool), pool: pool}
}

type falsePositiveAuditPayload struct {
	Reason string         `json:"reason,omitempty"`
	Detail map[string]any `json:"detail,omitempty"`
}

// Record 追加误报复核审计记录。
func (s *PostgresAuditSink) Record(ctx context.Context, event AuditEvent) error {
	if s == nil || s.writer == nil || s.pool == nil {
		return fmt.Errorf("%w: 审计日志缺少数据库连接", ErrValidation)
	}
	if !event.Scope.Valid() {
		return fmt.Errorf("%w: 审计缺少租户或区域", ErrValidation)
	}
	payload, err := json.Marshal(falsePositiveAuditPayload{
		Reason: event.Reason, Detail: event.Detail,
	})
	if err != nil {
		return fmt.Errorf("falsepositive: encode audit payload: %w", err)
	}
	resource := event.Resource
	action := event.Action
	return s.writer.Append(ctx, regionaudit.Entry{
		Scope:      regionaudit.Scope{TenantID: event.Scope.TenantID, RegionID: event.Scope.RegionID},
		Actor:      event.Actor,
		Action:     action,
		Resource:   resource,
		After:      payload,
		Result:     "SUCCESS",
		OccurredAt: event.At,
		Dedupe: func(ctx context.Context, tx pgx.Tx) (bool, error) {
			return regionaudit.Exists(
				ctx, tx, event.Scope.TenantID, "region:"+event.Scope.RegionID, resource, action)
		},
	})
}
