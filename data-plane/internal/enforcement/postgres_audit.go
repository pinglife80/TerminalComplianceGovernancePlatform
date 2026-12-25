package enforcement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

// CommandAuditWriter 持久化处置终态审计；实现必须按 command_id 幂等。
type CommandAuditWriter interface {
	RecordCommand(context.Context, Command) error
}

// PostgresAuditWriter 将处置终态与审批事件追加到数据面 V5 区域审计哈希链。
type PostgresAuditWriter struct {
	pool   *pgxpool.Pool
	writer *regionaudit.Writer
}

func NewPostgresAuditWriter(pool *pgxpool.Pool) *PostgresAuditWriter {
	writer := &PostgresAuditWriter{pool: pool}
	if pool != nil {
		writer.writer = regionaudit.NewWriter(pool)
	}
	return writer
}

func (w *PostgresAuditWriter) RecordCommand(ctx context.Context, command Command) error {
	if !command.State.Terminal() {
		return errors.New("enforcement: only terminal commands can be audited")
	}
	action := command.Action
	before, err := json.Marshal(map[string]any{"command_id": action.CommandID, "state": "PENDING"})
	if err != nil {
		return fmt.Errorf("enforcement: encode audit before state: %w", err)
	}
	after, err := json.Marshal(map[string]any{
		"command_id": action.CommandID, "state": command.State,
		"attempts": command.Attempts, "last_error": command.LastError,
	})
	if err != nil {
		return fmt.Errorf("enforcement: encode audit after state: %w", err)
	}
	auditResult := "FAILURE"
	if command.State == StateSucceeded {
		auditResult = "SUCCESS"
	}
	occurredAt := command.UpdatedAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	return w.writeAudit(ctx, CommandScope{TenantID: action.TenantID, RegionID: action.RegionID},
		"result-consumer", "command.completed", action.CommandID,
		before, after, auditResult, action.TraceID, occurredAt,
		func(ctx context.Context, tx pgx.Tx) (bool, error) {
			return auditExistsTx(ctx, tx, action.TenantID, "region:"+action.RegionID,
				action.CommandID, "command.completed")
		})
}

func (w *PostgresAuditWriter) RecordApprovalRequest(ctx context.Context, command Command) error {
	action := command.Action
	before, err := json.Marshal(map[string]any{"command_id": action.CommandID})
	if err != nil {
		return fmt.Errorf("enforcement: encode approval request before state: %w", err)
	}
	after, err := json.Marshal(map[string]any{
		"command_id": action.CommandID, "approval_state": command.Approval.State,
		"required_approvals": command.Approval.RequiredApprovals,
		"expires_at":         command.Approval.ExpiresAt.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return fmt.Errorf("enforcement: encode approval request after state: %w", err)
	}
	occurredAt := command.Approval.RequestedAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = command.UpdatedAt.UTC()
	}
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	return w.writeAudit(ctx, CommandScope{TenantID: action.TenantID, RegionID: action.RegionID},
		"result-consumer", "action.approval.requested", action.CommandID,
		before, after, "SUCCESS", action.TraceID, occurredAt,
		func(ctx context.Context, tx pgx.Tx) (bool, error) {
			return auditExistsTx(ctx, tx, action.TenantID, "region:"+action.RegionID,
				action.CommandID, "action.approval.requested")
		})
}

func (w *PostgresAuditWriter) RecordApprovalDecision(
	ctx context.Context, command Command, decision ApprovalDecision,
) error {
	action := command.Action
	event := "action.approval.rejected"
	if decision.Decision == "APPROVED" {
		event = "action.approval.approved"
	}
	before, err := json.Marshal(map[string]any{"command_id": action.CommandID, "approval_state": ApprovalPending})
	if err != nil {
		return fmt.Errorf("enforcement: encode approval decision before state: %w", err)
	}
	after, err := json.Marshal(map[string]any{
		"command_id": action.CommandID, "approval_state": command.Approval.State,
		"decision": decision.Decision, "approver": decision.Approver, "note": decision.Note,
		"change_ticket": decision.ChangeTicket, "single_operator": decision.SingleOperator,
		"required_approvals": command.Approval.RequiredApprovals,
		"approved_by":        command.Approval.ApprovedBy,
		"effective_from":     command.Approval.EffectiveFrom.UTC().Format(time.RFC3339),
		"effective_until":    command.Approval.EffectiveUntil.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return fmt.Errorf("enforcement: encode approval decision after state: %w", err)
	}
	occurredAt := decision.DecidedAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	return w.writeAudit(ctx, CommandScope{TenantID: action.TenantID, RegionID: action.RegionID},
		decision.Approver, event, action.CommandID,
		before, after, "SUCCESS", action.TraceID, occurredAt,
		func(ctx context.Context, tx pgx.Tx) (bool, error) {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (
				SELECT 1 FROM audit_record
				WHERE tenant_id = $1 AND chain_scope = $2 AND resource = $3 AND action = $4
				  AND actor = $5 AND after_state->>'decision' = $6)`,
				action.TenantID, "region:"+action.RegionID, action.CommandID,
				event, decision.Approver, decision.Decision).Scan(&exists); err != nil {
				return false, err
			}
			return exists, nil
		})
}

func (w *PostgresAuditWriter) RecordApprovalExpired(
	ctx context.Context, command Command, kind string,
) error {
	action := command.Action
	event := "action.window.expired"
	previousState := "APPROVED"
	previousActionState := "APPROVED"
	if kind == "APPROVAL_EXPIRED" {
		event = "action.approval.expired"
		previousState = "PENDING"
		previousActionState = "CREATED"
	}
	before, err := json.Marshal(map[string]any{
		"command_id": action.CommandID, "approval_state": previousState,
		"state": previousActionState,
	})
	if err != nil {
		return fmt.Errorf("enforcement: encode approval expiry before state: %w", err)
	}
	expiredAt := command.Approval.ExpiredAt.UTC()
	if expiredAt.IsZero() {
		expiredAt = command.UpdatedAt.UTC()
	}
	if expiredAt.IsZero() {
		expiredAt = time.Now().UTC()
	}
	after, err := json.Marshal(map[string]any{
		"command_id": action.CommandID, "approval_state": command.Approval.State,
		"state": command.State, "expired_at": expiredAt.Format(time.RFC3339),
		"last_error": command.LastError,
	})
	if err != nil {
		return fmt.Errorf("enforcement: encode approval expiry after state: %w", err)
	}
	return w.writeAudit(ctx, CommandScope{TenantID: action.TenantID, RegionID: action.RegionID},
		"system", event, action.CommandID, before, after, "SUCCESS", action.TraceID, expiredAt,
		func(ctx context.Context, tx pgx.Tx) (bool, error) {
			return auditExistsTx(ctx, tx, action.TenantID, "region:"+action.RegionID,
				action.CommandID, event)
		})
}

func (w *PostgresAuditWriter) RecordEffectiveExpired(
	ctx context.Context, command Command, now time.Time,
) error {
	action := command.Action
	before, err := json.Marshal(map[string]any{
		"command_id": action.CommandID, "state": StateSucceeded,
		"effective_until": command.Approval.EffectiveUntil.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return fmt.Errorf("enforcement: encode effective expiry before state: %w", err)
	}
	after, err := json.Marshal(map[string]any{
		"command_id": action.CommandID, "state": command.State,
		"approval_state": command.Approval.State, "last_error": command.LastError,
	})
	if err != nil {
		return fmt.Errorf("enforcement: encode effective expiry after state: %w", err)
	}
	auditResult := "FAILURE"
	if command.State == StateRolledBack {
		auditResult = "SUCCESS"
	}
	occurredAt := command.UpdatedAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = now.UTC()
	}
	return w.writeAudit(ctx, CommandScope{TenantID: action.TenantID, RegionID: action.RegionID},
		"system", "action.window.expired", action.CommandID, before, after,
		auditResult, action.TraceID, occurredAt,
		func(ctx context.Context, tx pgx.Tx) (bool, error) {
			return auditExistsTx(ctx, tx, action.TenantID, "region:"+action.RegionID,
				action.CommandID, "action.window.expired")
		})
}

func auditExistsTx(
	ctx context.Context, tx pgx.Tx, tenantID, chainScope, resource, action string,
) (bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM audit_record
		WHERE tenant_id = $1 AND chain_scope = $2 AND resource = $3 AND action = $4)`,
		tenantID, chainScope, resource, action).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

func (w *PostgresAuditWriter) writeAudit(
	ctx context.Context,
	scope CommandScope,
	actor, event, resource string,
	before, after []byte,
	result, traceID string,
	occurredAt time.Time,
	dedupe func(context.Context, pgx.Tx) (bool, error),
) error {
	if w == nil || w.pool == nil {
		return errors.New("enforcement: postgres audit writer requires a pool")
	}
	if w.writer == nil {
		w.writer = regionaudit.NewWriter(w.pool)
	}
	return w.writer.Append(ctx, regionaudit.Entry{
		Scope: regionaudit.Scope{TenantID: scope.TenantID, RegionID: scope.RegionID},
		Actor: actor, Action: event, Resource: resource,
		Before: before, After: after, Result: result, TraceID: traceID,
		OccurredAt: occurredAt, Dedupe: dedupe,
	})
}
