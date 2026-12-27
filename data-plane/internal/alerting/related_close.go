package alerting

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// CloseRelatedByDeviceRule 在单个事务内关闭同设备同规则的活跃告警。
// 状态机按 NEW/ACKNOWLEDGED/ESCALATED → RESOLVED → CLOSED 迁移并写入事件；
// 待发送的旧通知置为 DROPPED，仅入队最终 CLOSED 通知，供下游感知解封结果。
func (s *PostgresStore) CloseRelatedByDeviceRule(
	ctx context.Context,
	scope Scope,
	deviceIDHash, ruleID, actor, note string,
	now time.Time,
) ([]RelatedAlertClosure, error) {
	actor = strings.TrimSpace(actor)
	note = strings.TrimSpace(note)
	if actor == "" || len(actor) > 128 {
		return nil, invalidInput("actor 不能为空且不超过 128 字符")
	}
	if len([]rune(note)) > 500 {
		return nil, invalidInput("note 不能超过 500 字符")
	}
	ruleID = strings.TrimSpace(ruleID)
	if ruleID == "" || len(ruleID) > 128 {
		return nil, invalidInput("ruleId 不能为空且不超过 128 字符")
	}
	deviceHash, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(deviceIDHash)))
	if err != nil || len(deviceHash) != 32 {
		return nil, invalidInput("deviceIdHash 必须为 64 位十六进制")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT `+alertSelectColumns+` FROM alert
		WHERE tenant_id = $1 AND region_id = $2 AND device_id_hash = $3 AND rule_id = $4
		  AND state IN ('NEW', 'ACKNOWLEDGED', 'ESCALATED')
		ORDER BY created_at, id FOR UPDATE`,
		scope.TenantID, scope.RegionID, deviceHash, ruleID)
	if err != nil {
		return nil, fmt.Errorf("alerting: list related alerts: %w", err)
	}
	alerts := []Alert{}
	for rows.Next() {
		alert, scanErr := scanAlert(rows)
		if scanErr != nil {
			rows.Close()
			return nil, fmt.Errorf("alerting: scan related alert: %w", scanErr)
		}
		alerts = append(alerts, alert)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("alerting: iterate related alerts: %w", err)
	}
	rows.Close()
	closures := make([]RelatedAlertClosure, 0, len(alerts))
	for _, alert := range alerts {
		if _, _, transitionErr := TransitionState(alert.State, ActionResolve); transitionErr != nil {
			return nil, transitionErr
		}
		if _, err := tx.Exec(ctx, `UPDATE alert SET
			state = 'CLOSED', resolved_by = $3, resolved_at = $4,
			closed_by = $3, closed_at = $4, updated_by = $3, updated_at = $4,
			version = version + 1
			WHERE tenant_id = $1 AND region_id = $2 AND alert_id = $5`,
			scope.TenantID, scope.RegionID, actor, now, alert.AlertID); err != nil {
			return nil, fmt.Errorf("alerting: close related alert: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE alert_notification SET
			state = 'DROPPED', last_error = 'alert closed by dynamic unblock', updated_at = $4
			WHERE tenant_id = $1 AND region_id = $2 AND alert_id = $3 AND state = 'PENDING'`,
			scope.TenantID, scope.RegionID, alert.ID, now); err != nil {
			return nil, fmt.Errorf("alerting: drop pending notifications: %w", err)
		}
		resolvedEvent, err := insertAlertEventTx(ctx, tx, scope, alert.ID, EventResolved,
			alert.State, StateResolved, actor, note, "", now)
		if err != nil {
			return nil, err
		}
		closedEvent, err := insertAlertEventTx(ctx, tx, scope, alert.ID, EventClosed,
			StateResolved, StateClosed, actor, note, "", now)
		if err != nil {
			return nil, err
		}
		updated, found, err := getAlertByIDTx(ctx, tx, scope, alert.AlertID)
		if err != nil || !found {
			return nil, fmt.Errorf("alerting: reload closed alert: %w", err)
		}
		if err := s.enqueueNotificationTx(ctx, tx, scope, updated, closedEvent, now, "", "primary"); err != nil {
			return nil, err
		}
		closures = append(closures, RelatedAlertClosure{
			Alert:         updated,
			ResolvedEvent: resolvedEvent,
			ClosedEvent:   closedEvent,
		})
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("alerting: commit related alert closure: %w", err)
	}
	return closures, nil
}
