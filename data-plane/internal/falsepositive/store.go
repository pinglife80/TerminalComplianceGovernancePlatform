package falsepositive

import (
	"context"
	"time"
)

// Store 是误报复核记录、样例库与改进项的持久化接口。
type Store interface {
	// FindResult 读取数据域内检测结果最小视图，用于校验 verdict 与构造复核/样例。
	FindResult(ctx context.Context, scope Scope, resultID string) (ResultSnapshot, error)
	// Mark 在同一事务内写入误报标记、复核记录、样例与改进项；
	// 返回 false 表示同一结果已被并发标记（幂等命中）。
	Mark(ctx context.Context, scope Scope, review Review, sample Sample, improvement Improvement) (bool, error)
	// GetByResult 按检测结果读取既有复核关联数据。
	GetByResult(ctx context.Context, scope Scope, resultID string) (Bundle, bool, error)
	ListReviews(ctx context.Context, scope Scope, filter ReviewFilter, paging Paging) (Page[Review], error)
	ListSamples(ctx context.Context, scope Scope, filter SampleFilter, paging Paging) (Page[Sample], error)
	ListImprovements(ctx context.Context, scope Scope, filter ImprovementFilter, paging Paging) (Page[Improvement], error)
}

// ListUnblocker 是名单误命中动态解封依赖，由名单服务适配。
type ListUnblocker interface {
	UnblockEntry(ctx context.Context, scope Scope, actor, listID, entryID, reason string) (int, error)
}

// AuditSink 是误报复核审计写入接口。
type AuditSink interface {
	Record(ctx context.Context, event AuditEvent) error
}

// AuditEvent 是误报复核审计事件；Detail 只记录 ID、计数、状态等元数据，禁止明文。
type AuditEvent struct {
	Scope    Scope
	Actor    string
	Action   string
	Resource string
	Result   string
	Reason   string
	Detail   map[string]any
	At       time.Time
}
