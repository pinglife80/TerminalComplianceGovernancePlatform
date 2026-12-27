package alerting

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BacklogSnapshot 是平台积压视图（Outbox、接入/处置死信与待发告警通知），不含 L3 明细。
type BacklogSnapshot struct {
	OutboxPending             int64 `json:"outboxPending"`
	IngestDeadLetters         int64 `json:"ingestDeadLetters"`
	ActionDeadLetters         int64 `json:"actionDeadLetters"`
	AlertNotificationsPending int64 `json:"alertNotificationsPending"`
}

// ThresholdBreached 判断积压总量是否达到阈值；threshold<=0 时使用默认 1000。
func (b BacklogSnapshot) ThresholdBreached(threshold int64) bool {
	if threshold <= 0 {
		threshold = 1000
	}
	return b.OutboxPending+b.IngestDeadLetters+b.ActionDeadLetters+b.AlertNotificationsPending >= threshold
}

// LoadPostgresBacklog 在租户/区域 RLS 作用域内查询积压计数，仅用于平台运维告警评估。
func LoadPostgresBacklog(ctx context.Context, pool *pgxpool.Pool, tenantID, regionID string) (BacklogSnapshot, error) {
	if pool == nil {
		return BacklogSnapshot{}, errors.New("alerting: postgres pool is required")
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return BacklogSnapshot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		return BacklogSnapshot{}, err
	}
	var snapshot BacklogSnapshot
	queries := []struct {
		sql    string
		target *int64
	}{
		{`SELECT count(*) FROM outbox WHERE tenant_id = $1 AND region_id = $2 AND published_at IS NULL`, &snapshot.OutboxPending},
		{`SELECT count(*) FROM ingest_dead_letter WHERE tenant_id = $1 AND region_id = $2 AND replay_state IN ('PENDING', 'FAILED')`, &snapshot.IngestDeadLetters},
		{`SELECT count(*) FROM action_dead_letter WHERE tenant_id = $1 AND region_id = $2`, &snapshot.ActionDeadLetters},
		{`SELECT count(*) FROM alert_notification WHERE tenant_id = $1 AND region_id = $2 AND state = 'PENDING'`, &snapshot.AlertNotificationsPending},
	}
	for _, item := range queries {
		if err := tx.QueryRow(ctx, item.sql, tenantID, regionID).Scan(item.target); err != nil {
			return BacklogSnapshot{}, fmt.Errorf("alerting: load backlog: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return BacklogSnapshot{}, err
	}
	return snapshot, nil
}

// EvaluateBacklog 将积压纳入统一告警中心；未达到阈值时收敛已有积压告警。
func (s *Service) EvaluateBacklog(ctx context.Context, scope Scope, snapshot BacklogSnapshot, threshold int64, now time.Time) (int, error) {
	if now.IsZero() {
		now = s.now().UTC()
	}
	if snapshot.ThresholdBreached(threshold) {
		level := LevelHigh
		if threshold <= 0 {
			threshold = 1000
		}
		total := snapshot.OutboxPending + snapshot.IngestDeadLetters + snapshot.ActionDeadLetters + snapshot.AlertNotificationsPending
		if total >= threshold*2 {
			level = LevelCritical
		}
		input := AlertInput{
			Source: SourceCapacity, Kind: "PLATFORM_BACKLOG", Level: level,
			Title: "平台队列积压超过阈值",
			Message: fmt.Sprintf("outbox=%d ingest_dlq=%d action_dlq=%d notifications=%d threshold=%d",
				snapshot.OutboxPending, snapshot.IngestDeadLetters, snapshot.ActionDeadLetters,
				snapshot.AlertNotificationsPending, threshold),
			DedupKey: "platform:backlog", OccurredAt: now, Actor: "system",
		}
		_, _, created, err := s.recordAndAudit(ctx, scope, input)
		if err != nil {
			return 0, err
		}
		if created {
			return 1, nil
		}
		return 0, nil
	}
	if resolver, ok := s.store.(DedupeRecoveryStore); ok {
		_, _, _, err := resolver.ResolveActiveByDedupe(
			ctx, scope, "platform:backlog", "system", "platform backlog recovered", now)
		return 0, err
	}
	return 0, nil
}
