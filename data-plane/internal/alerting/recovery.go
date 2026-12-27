package alerting

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// DedupeRecoveryStore 支持按去重键自动恢复活跃告警（NEW/ACKNOWLEDGED/ESCALATED → RESOLVED）。
type DedupeRecoveryStore interface {
	ResolveActiveByDedupe(
		ctx context.Context, scope Scope, dedupeKey, actor, note string, now time.Time,
	) (Alert, AlertEvent, bool, error)
}

// ResolveByDedupe 供内部告警记录端点按去重键恢复活跃告警并写审计（无活跃告警幂等返回 false）。
func (s *Service) ResolveByDedupe(
	ctx context.Context, scope Scope, dedupeKey, actor, note string,
) (bool, error) {
	resolver, ok := s.store.(DedupeRecoveryStore)
	if !ok {
		return false, nil
	}
	now := s.now().UTC()
	alert, event, resolved, err := resolver.ResolveActiveByDedupe(
		ctx, scope, dedupeKey, actor, note, now)
	if err != nil || !resolved {
		return resolved, err
	}
	if s.audit != nil {
		if err := s.auditEvent(ctx, scope, event, alert.AlertID, actor, note, ""); err != nil {
			return true, err
		}
	}
	return true, nil
}

// ResolveActiveByDedupe 在平台运维条件恢复后自动把对应活跃告警迁移到 RESOLVED，
// 写入 RESOLVED 事件并入队恢复通知；无活跃告警时幂等返回 false（系统设计 §5.8）。
func (s *PostgresStore) ResolveActiveByDedupe(
	ctx context.Context, scope Scope, dedupeKey, actor, note string, now time.Time,
) (Alert, AlertEvent, bool, error) {
	dedupeKey = strings.TrimSpace(dedupeKey)
	if dedupeKey == "" || len(dedupeKey) > 256 {
		return Alert{}, AlertEvent{}, false, invalidInput("dedupeKey 长度必须在 1 到 256 之间")
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "system"
	}
	if len(actor) > 128 {
		return Alert{}, AlertEvent{}, false, invalidInput("actor 不能超过 128 字符")
	}
	note = truncateRunes(strings.TrimSpace(note), 500)
	if note == "" {
		note = "auto recovered"
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return Alert{}, AlertEvent{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, err := scanAlert(tx.QueryRow(ctx, `SELECT `+alertSelectColumns+` FROM alert
		WHERE tenant_id = $1 AND region_id = $2 AND dedup_key = $3
		  AND state IN ('NEW', 'ACKNOWLEDGED', 'ESCALATED')
		ORDER BY last_seen_at DESC, id LIMIT 1 FOR UPDATE`,
		scope.TenantID, scope.RegionID, dedupeKey))
	if errors.Is(err, pgx.ErrNoRows) {
		return Alert{}, AlertEvent{}, false, nil
	}
	if err != nil {
		return Alert{}, AlertEvent{}, false, fmt.Errorf("alerting: load active alert for recovery: %w", err)
	}
	target, eventType, err := TransitionState(current.State, ActionResolve)
	if err != nil {
		return Alert{}, AlertEvent{}, false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE alert SET state = $3, resolved_by = $4, resolved_at = $5,
		updated_by = $4, updated_at = $5, version = version + 1
		WHERE tenant_id = $1 AND region_id = $2 AND id = $6`,
		scope.TenantID, scope.RegionID, string(target), actor, now, current.ID); err != nil {
		return Alert{}, AlertEvent{}, false, fmt.Errorf("alerting: auto resolve alert: %w", err)
	}
	updated, err := scanAlert(tx.QueryRow(ctx, `SELECT `+alertSelectColumns+` FROM alert
		WHERE tenant_id = $1 AND region_id = $2 AND id = $3`,
		scope.TenantID, scope.RegionID, current.ID))
	if err != nil {
		return Alert{}, AlertEvent{}, false, fmt.Errorf("alerting: reload resolved alert: %w", err)
	}
	event, err := insertAlertEventTx(ctx, tx, scope, updated.ID, eventType,
		current.State, target, actor, note, "", now)
	if err != nil {
		return Alert{}, AlertEvent{}, false, err
	}
	if err := s.enqueueNotificationTx(ctx, tx, scope, updated, event, now, "", "primary"); err != nil {
		return Alert{}, AlertEvent{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Alert{}, AlertEvent{}, false, fmt.Errorf("alerting: commit auto resolved alert: %w", err)
	}
	return updated, event, true, nil
}
