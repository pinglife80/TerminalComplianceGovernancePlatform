package enforcement

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// DecideApproval 在单事务内记录审批决定并推进动作审批状态。
// 同名审批人重复相同决定幂等；冲突决定、已终结动作返回 ErrApprovalConflict。
func (s *PostgresCommandStore) DecideApproval(
	ctx context.Context,
	scope CommandScope,
	actionID, approver string,
	request ApprovalRequest,
	policy ApprovalPolicy,
	now time.Time,
) (Command, ApprovalDecision, error) {
	if s == nil || s.pool == nil {
		return Command{}, ApprovalDecision{}, errors.New("enforcement: postgres command store requires a pool")
	}
	policy = policy.Normalize()
	now = now.UTC()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Command{}, ApprovalDecision{}, fmt.Errorf("enforcement: begin approval: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setCommandScope(ctx, tx, scope); err != nil {
		return Command{}, ApprovalDecision{}, err
	}
	command, err := scanCommand(tx.QueryRow(ctx, `SELECT `+commandSelectColumns+` FROM action
		WHERE tenant_id = $1 AND region_id = $2 AND action_id = $3 FOR UPDATE`,
		scope.TenantID, scope.RegionID, actionID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Command{}, ApprovalDecision{}, fmt.Errorf("%w: %s", ErrCommandNotFound, actionID)
	}
	if err != nil {
		return Command{}, ApprovalDecision{}, fmt.Errorf("enforcement: load action for approval: %w", err)
	}
	if !command.Approval.Required {
		return Command{}, ApprovalDecision{}, fmt.Errorf("%w: 动作未要求审批", ErrApprovalInvalid)
	}
	if !scope.AllowsDeviceGroup(command.DeviceGroup) {
		return Command{}, ApprovalDecision{}, fmt.Errorf("%w: deviceGroup=%s", ErrDeviceGroupForbidden, command.DeviceGroup)
	}
	var requestedBy string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(requested_by, '') FROM action
		WHERE tenant_id = $1 AND region_id = $2 AND action_id = $3`,
		scope.TenantID, scope.RegionID, actionID).Scan(&requestedBy); err != nil {
		return Command{}, ApprovalDecision{}, fmt.Errorf("enforcement: load action requester: %w", err)
	}
	if requestedBy != "" && requestedBy == approver {
		return Command{}, ApprovalDecision{}, fmt.Errorf("%w: 申请人不得审批自己的动作", ErrApprovalInvalid)
	}
	decisionValue := "REJECTED"
	if request.Approved {
		decisionValue = "APPROVED"
	}
	existing, found, err := approvalByApproverTx(ctx, tx, scope, command.RecordID, approver)
	if err != nil {
		return Command{}, ApprovalDecision{}, err
	}
	if found {
		if existing.Decision != decisionValue {
			return Command{}, ApprovalDecision{}, fmt.Errorf("%w: 同一审批人已提交不同决定", ErrApprovalConflict)
		}
		approvals, err := listApprovalsTx(ctx, tx, scope, command.RecordID)
		if err != nil {
			return Command{}, ApprovalDecision{}, err
		}
		command.Approvals = approvals
		if err := tx.Commit(ctx); err != nil {
			return Command{}, ApprovalDecision{}, fmt.Errorf("enforcement: commit approval replay: %w", err)
		}
		return command, ApprovalDecision{
			Approver: existing.Approver, Decision: existing.Decision, Note: existing.Note,
			ChangeTicket: existing.ChangeTicket, SingleOperator: existing.SingleOperator,
			DecidedAt: existing.DecidedAt,
		}, nil
	}
	if command.Approval.State != ApprovalPending {
		return Command{}, ApprovalDecision{}, fmt.Errorf("%w: 动作审批状态为 %s", ErrApprovalConflict, command.Approval.State)
	}
	singleOperator := request.Approved && policy.SingleOperatorMode && command.Approval.RequiredApprovals == 1
	if singleOperator && strings.TrimSpace(request.ChangeTicket) == "" {
		return Command{}, ApprovalDecision{}, fmt.Errorf("%w: 单人替代双人复核必须提供变更单号", ErrApprovalInvalid)
	}
	var changeTicket any
	if request.ChangeTicket != "" {
		changeTicket = request.ChangeTicket
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO action_approval (
			tenant_id, region_id, action_id, approver, decision, note,
			change_ticket, single_operator, decided_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		scope.TenantID, scope.RegionID, command.RecordID, approver, decisionValue,
		request.Note, changeTicket, singleOperator, now); err != nil {
		return Command{}, ApprovalDecision{}, fmt.Errorf("enforcement: insert approval: %w", err)
	}
	if decisionValue == "REJECTED" {
		if _, err := tx.Exec(ctx, `
			UPDATE action SET state = 'REJECTED', approval_state = 'REJECTED',
				approval_note = $4, last_error = 'approval rejected', updated_at = $5,
				version = version + 1
			WHERE tenant_id = $1 AND region_id = $2 AND action_id = $3`,
			scope.TenantID, scope.RegionID, actionID, request.Note, now); err != nil {
			return Command{}, ApprovalDecision{}, fmt.Errorf("enforcement: reject action: %w", err)
		}
	} else {
		approvals, err := listApprovalsTx(ctx, tx, scope, command.RecordID)
		if err != nil {
			return Command{}, ApprovalDecision{}, err
		}
		approvedCount := 0
		approvers := make([]string, 0, len(approvals))
		for _, item := range approvals {
			if item.Decision != "APPROVED" {
				continue
			}
			approvedCount++
			approvers = append(approvers, item.Approver)
		}
		if approvedCount >= command.Approval.RequiredApprovals {
			effectiveFrom := now
			effectiveUntil := request.ValidUntil.UTC()
			if effectiveUntil.IsZero() {
				effectiveUntil = now.Add(policy.EffectiveWindow)
			}
			if _, err := tx.Exec(ctx, `
				UPDATE action SET state = 'APPROVED', approval_state = 'APPROVED',
					approved_by = $4, approved_at = $5, approval_note = $6,
					effective_from = $7, effective_until = $8, updated_at = $5,
					version = version + 1
				WHERE tenant_id = $1 AND region_id = $2 AND action_id = $3`,
				scope.TenantID, scope.RegionID, actionID, strings.Join(approvers, ","),
				now, request.Note, effectiveFrom, effectiveUntil); err != nil {
				return Command{}, ApprovalDecision{}, fmt.Errorf("enforcement: approve action: %w", err)
			}
		} else if _, err := tx.Exec(ctx, `
			UPDATE action SET approval_note = $4, updated_at = $5, version = version + 1
			WHERE tenant_id = $1 AND region_id = $2 AND action_id = $3`,
			scope.TenantID, scope.RegionID, actionID, request.Note, now); err != nil {
			return Command{}, ApprovalDecision{}, fmt.Errorf("enforcement: update approval progress: %w", err)
		}
	}
	updated, err := scanCommand(tx.QueryRow(ctx, `SELECT `+commandSelectColumns+` FROM action
		WHERE tenant_id = $1 AND region_id = $2 AND action_id = $3`,
		scope.TenantID, scope.RegionID, actionID))
	if err != nil {
		return Command{}, ApprovalDecision{}, fmt.Errorf("enforcement: reload approved action: %w", err)
	}
	approvals, err := listApprovalsTx(ctx, tx, scope, updated.RecordID)
	if err != nil {
		return Command{}, ApprovalDecision{}, err
	}
	updated.Approvals = approvals
	if err := tx.Commit(ctx); err != nil {
		return Command{}, ApprovalDecision{}, fmt.Errorf("enforcement: commit approval: %w", err)
	}
	decision := ApprovalDecision{
		Approver: approver, Decision: decisionValue, Note: request.Note,
		ChangeTicket: request.ChangeTicket, SingleOperator: singleOperator,
		DecidedAt: now,
	}
	if request.Approved && !request.ValidUntil.IsZero() {
		decision.ValidUntil = request.ValidUntil.UTC()
	}
	return updated, decision, nil
}

func approvalByApproverTx(
	ctx context.Context,
	tx pgx.Tx,
	scope CommandScope,
	recordID, approver string,
) (ApprovalRecord, bool, error) {
	var record ApprovalRecord
	err := tx.QueryRow(ctx, `
		SELECT approver, decision, note, COALESCE(change_ticket, ''), single_operator, decided_at
		FROM action_approval
		WHERE tenant_id = $1 AND region_id = $2 AND action_id = $3 AND approver = $4`,
		scope.TenantID, scope.RegionID, recordID, approver).Scan(
		&record.Approver, &record.Decision, &record.Note, &record.ChangeTicket,
		&record.SingleOperator, &record.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ApprovalRecord{}, false, nil
	}
	if err != nil {
		return ApprovalRecord{}, false, fmt.Errorf("enforcement: load approval: %w", err)
	}
	return record, true, nil
}

func listApprovalsTx(
	ctx context.Context,
	tx pgx.Tx,
	scope CommandScope,
	recordID string,
) ([]ApprovalRecord, error) {
	rows, err := tx.Query(ctx, `
		SELECT approver, decision, note, COALESCE(change_ticket, ''), single_operator, decided_at
		FROM action_approval
		WHERE tenant_id = $1 AND region_id = $2 AND action_id = $3
		ORDER BY decided_at, approver`,
		scope.TenantID, scope.RegionID, recordID)
	if err != nil {
		return nil, fmt.Errorf("enforcement: list approvals: %w", err)
	}
	defer rows.Close()
	records := []ApprovalRecord{}
	for rows.Next() {
		var record ApprovalRecord
		if err := rows.Scan(&record.Approver, &record.Decision, &record.Note,
			&record.ChangeTicket, &record.SingleOperator, &record.DecidedAt); err != nil {
			return nil, fmt.Errorf("enforcement: scan approval: %w", err)
		}
		records = append(records, record)
	}
	return records, rows.Err()
}

// ExpirePendingApprovals 将逾期的待审批动作与超出生效窗口的未执行动作标记为失效。
func (s *PostgresCommandStore) ExpirePendingApprovals(
	ctx context.Context,
	scope CommandScope,
	now time.Time,
	limit int,
) ([]ExpiredAction, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("enforcement: postgres command store requires a pool")
	}
	if limit <= 0 || limit > 200 {
		return nil, errors.New("enforcement: approval expiry limit must be between 1 and 200")
	}
	now = now.UTC()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("enforcement: begin approval expiry: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setCommandScope(ctx, tx, scope); err != nil {
		return nil, err
	}
	expired := []ExpiredAction{}
	queries := []struct {
		kind string
		sql  string
	}{
		{
			kind: "APPROVAL_EXPIRED",
			sql: `
				WITH candidate AS (
					SELECT id FROM action
					WHERE tenant_id = $1 AND region_id = $2
					  AND approval_state = 'PENDING'
					  AND approval_expires_at IS NOT NULL AND approval_expires_at <= $3
					ORDER BY approval_expires_at, id
					FOR UPDATE SKIP LOCKED LIMIT $4
				)
				UPDATE action AS target SET
					state = 'REJECTED', approval_state = 'EXPIRED',
					approval_note = 'approval expired', expired_at = $3,
					last_error = 'approval expired', updated_at = $3,
					version = target.version + 1
				FROM candidate WHERE target.id = candidate.id
				RETURNING ` + qualifiedCommandColumns("target"),
		},
		{
			kind: "WINDOW_EXPIRED",
			sql: `
				WITH candidate AS (
					SELECT id FROM action
					WHERE tenant_id = $1 AND region_id = $2
					  AND approval_state = 'APPROVED' AND state = 'APPROVED'
					  AND effective_until IS NOT NULL AND effective_until <= $3
					ORDER BY effective_until, id
					FOR UPDATE SKIP LOCKED LIMIT $4
				)
				UPDATE action AS target SET
					state = 'REJECTED', approval_state = 'EXPIRED',
					approval_note = COALESCE(target.approval_note, 'effective window expired'),
					expired_at = $3, last_error = 'effective window expired',
					updated_at = $3, version = target.version + 1
				FROM candidate WHERE target.id = candidate.id
				RETURNING ` + qualifiedCommandColumns("target"),
		},
	}
	for _, query := range queries {
		rows, err := tx.Query(ctx, query.sql, scope.TenantID, scope.RegionID, now, limit-len(expired))
		if err != nil {
			return nil, fmt.Errorf("enforcement: expire %s: %w", query.kind, err)
		}
		for rows.Next() {
			command, err := scanCommand(rows)
			if err != nil {
				rows.Close()
				return nil, err
			}
			expired = append(expired, ExpiredAction{Command: command, Kind: query.kind})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		if len(expired) >= limit {
			break
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("enforcement: commit approval expiry: %w", err)
	}
	return expired, nil
}

// ListUnauditedTerminal 返回缺少 command.completed 审计的终态动作，供工作循环补齐审计。
func (s *PostgresCommandStore) ListUnauditedTerminal(
	ctx context.Context, scope CommandScope, limit int,
) ([]Command, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("enforcement: postgres command store requires a pool")
	}
	if limit <= 0 || limit > 200 {
		return nil, errors.New("enforcement: unaudited terminal limit must be between 1 and 200")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("enforcement: begin unaudited terminal: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setCommandScope(ctx, tx, scope); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+commandSelectColumns+` FROM action
		WHERE tenant_id = $1 AND region_id = $2
		  AND state IN ('EFFECTIVE', 'FAILED', 'ROLLED_BACK')
		  AND NOT EXISTS (
		      SELECT 1 FROM audit_record ar
		      WHERE ar.tenant_id = action.tenant_id AND ar.region_id = action.region_id
		        AND ar.resource = action.command_id AND ar.action = 'command.completed'
		  )
		ORDER BY updated_at, id LIMIT $3`, scope.TenantID, scope.RegionID, limit)
	if err != nil {
		return nil, fmt.Errorf("enforcement: list unaudited terminal: %w", err)
	}
	defer rows.Close()
	commands := []Command{}
	for rows.Next() {
		command, err := scanCommand(rows)
		if err != nil {
			return nil, err
		}
		commands = append(commands, command)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("enforcement: commit unaudited terminal: %w", err)
	}
	return commands, nil
}

// ClaimExpiredEffective 原子领取生效窗口到期的 EFFECTIVE 动作进入补偿流程。
func (s *PostgresCommandStore) ClaimExpiredEffective(
	ctx context.Context,
	scope CommandScope,
	owner string,
	lease time.Duration,
) (Command, bool, error) {
	if owner == "" || lease <= 0 {
		return Command{}, false, errors.New("enforcement: claim requires an owner and positive lease")
	}
	if s == nil || s.pool == nil {
		return Command{}, false, errors.New("enforcement: postgres command store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Command{}, false, fmt.Errorf("enforcement: begin claim expired effective: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setCommandScope(ctx, tx, scope); err != nil {
		return Command{}, false, err
	}
	var deviceHex string
	err = tx.QueryRow(ctx, `
		SELECT encode(device_id_hash, 'hex') FROM action
		WHERE tenant_id = $1 AND region_id = $2
		  AND state = 'EFFECTIVE' AND approval_state = 'APPROVED'
		  AND effective_until IS NOT NULL AND effective_until <= now()
		  AND (lease_until IS NULL OR lease_until <= now())
		  AND `+noActiveDeviceLeaseSQL+`
		ORDER BY effective_until, id
		LIMIT 1`, scope.TenantID, scope.RegionID).Scan(&deviceHex)
	if errors.Is(err, pgx.ErrNoRows) {
		return Command{}, false, nil
	}
	if err != nil {
		return Command{}, false, fmt.Errorf("enforcement: select expired effective candidate: %w", err)
	}
	if err := lockDeviceTx(ctx, tx, scope, deviceHex); err != nil {
		return Command{}, false, err
	}
	row := tx.QueryRow(ctx, `
		WITH candidate AS (
			SELECT id FROM action
			WHERE tenant_id = $1 AND region_id = $2
			  AND device_id_hash = decode($5, 'hex')
			  AND state = 'EFFECTIVE' AND approval_state = 'APPROVED'
			  AND effective_until IS NOT NULL AND effective_until <= now()
			  AND (lease_until IS NULL OR lease_until <= now())
			  AND `+noActiveDeviceLeaseSQL+`
			ORDER BY effective_until, id
			FOR UPDATE SKIP LOCKED LIMIT 1
		)
		UPDATE action AS target SET
			state = 'COMPENSATING', lease_owner = $3,
			lease_until = now() + make_interval(secs => $4),
			last_error = 'effective window expired',
			updated_at = now(), version = target.version + 1
		FROM candidate WHERE target.id = candidate.id
		RETURNING `+qualifiedCommandColumns("target"),
		scope.TenantID, scope.RegionID, owner, lease.Seconds(), deviceHex)
	command, err := scanCommand(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Command{}, false, nil
	}
	if err != nil {
		return Command{}, false, fmt.Errorf("enforcement: claim expired effective command: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Command{}, false, fmt.Errorf("enforcement: commit expired effective claim: %w", err)
	}
	return command, true, nil
}
