package enforcement

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CommandAuditWriter 持久化处置终态审计；实现必须按 command_id 幂等。
type CommandAuditWriter interface {
	RecordCommand(context.Context, Command) error
}

// PostgresAuditWriter 将处置终态与审批事件追加到数据面 V5 区域审计哈希链。
type PostgresAuditWriter struct {
	pool *pgxpool.Pool
}

func NewPostgresAuditWriter(pool *pgxpool.Pool) *PostgresAuditWriter {
	return &PostgresAuditWriter{pool: pool}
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
	if scope.TenantID == "" || scope.RegionID == "" {
		return ErrScopeRequired
	}
	chainScope := "region:" + scope.RegionID
	occurredAt = occurredAt.UTC().Truncate(time.Microsecond)
	tx, err := w.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("enforcement: begin audit: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setCommandScope(ctx, tx, scope); err != nil {
		return err
	}
	// 链内追加与重复检查必须在同一数据库锁内，覆盖空链的并发首写。
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		scope.TenantID+":"+chainScope); err != nil {
		return fmt.Errorf("enforcement: lock audit chain: %w", err)
	}
	if dedupe != nil {
		exists, err := dedupe(ctx, tx)
		if err != nil {
			return fmt.Errorf("enforcement: check audit dedupe: %w", err)
		}
		if exists {
			return tx.Commit(ctx)
		}
	}
	var previousHash []byte
	var sequence int64
	err = tx.QueryRow(ctx, `SELECT seq_no, hash FROM audit_record
		WHERE tenant_id = $1 AND chain_scope = $2 ORDER BY seq_no DESC LIMIT 1`,
		scope.TenantID, chainScope).Scan(&sequence, &previousHash)
	if errors.Is(err, pgx.ErrNoRows) {
		sequence = 0
		previousHash = make([]byte, sha256.Size)
	} else if err != nil {
		return fmt.Errorf("enforcement: read audit chain tail: %w", err)
	}
	sequence++
	digest, err := auditHash(previousHash, scope, chainScope, sequence, actor, event, resource,
		before, after, result, traceID, occurredAt)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_record (
			tenant_id, region_id, chain_scope, seq_no, actor, action, resource,
			before_state, after_state, result, trace_id, prev_hash, hash, occurred_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), $12, $13, $14)`,
		scope.TenantID, scope.RegionID, chainScope, sequence, actor, event, resource,
		before, after, result, traceID, previousHash, digest, occurredAt.UTC()); err != nil {
		return fmt.Errorf("enforcement: append audit: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("enforcement: commit audit: %w", err)
	}
	return nil
}

func auditHash(
	previous []byte,
	scope CommandScope,
	chainScope string,
	sequence int64,
	actor, event, resource string,
	before, after []byte,
	result, traceID string,
	occurredAt time.Time,
) ([]byte, error) {
	canonicalBefore, err := canonicalAuditJSON(before)
	if err != nil {
		return nil, fmt.Errorf("enforcement: canonicalize audit before state: %w", err)
	}
	canonicalAfter, err := canonicalAuditJSON(after)
	if err != nil {
		return nil, fmt.Errorf("enforcement: canonicalize audit after state: %w", err)
	}
	digest := sha256.New()
	_, _ = digest.Write(previous)
	for _, part := range [][]byte{
		[]byte(scope.TenantID), []byte(scope.RegionID), []byte(chainScope),
		[]byte(fmt.Sprintf("%d", sequence)), []byte(actor), []byte(event),
		[]byte(resource), canonicalBefore, canonicalAfter, []byte(result), []byte(traceID),
		[]byte(occurredAt.UTC().Format(time.RFC3339Nano)),
	} {
		writeAuditPart(digest, part)
	}
	return digest.Sum(nil), nil
}

func canonicalAuditJSON(raw []byte) ([]byte, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	return json.Marshal(decoded)
}

func writeAuditPart(digest hash.Hash, value []byte) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(value)))
	_, _ = digest.Write(size[:])
	_, _ = digest.Write(value)
}
