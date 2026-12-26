package enforcement

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresCommandStore 使用 action/action_attempt 保存共享执行状态。
type PostgresCommandStore struct {
	pool *pgxpool.Pool
}

func NewPostgresCommandStore(pool *pgxpool.Pool) *PostgresCommandStore {
	return &PostgresCommandStore{pool: pool}
}

func (s *PostgresCommandStore) Create(ctx context.Context, command Command) (Command, bool, error) {
	if s == nil || s.pool == nil {
		return Command{}, false, errors.New("enforcement: postgres command store requires a pool")
	}
	deviceHash, err := hex.DecodeString(command.Action.DeviceIDHash)
	if err != nil || len(deviceHash) != 32 {
		return Command{}, false, fmt.Errorf("%w: device_id_hash must be a SHA-256 hex string", ErrInvalidAction)
	}
	var previousDeviceHash any
	if command.Action.DeviceIDHashPrevious != "" {
		raw, decodeErr := hex.DecodeString(command.Action.DeviceIDHashPrevious)
		if decodeErr != nil || len(raw) != 32 {
			return Command{}, false, fmt.Errorf("%w: device_id_hash_previous must be a SHA-256 hex string", ErrInvalidAction)
		}
		previousDeviceHash = raw
	}
	snapshot, err := marshalSnapshot(command)
	if err != nil {
		return Command{}, false, err
	}
	result, err := marshalResult(command.Result)
	if err != nil {
		return Command{}, false, err
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Command{}, false, fmt.Errorf("enforcement: begin create command: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setCommandScope(ctx, tx, CommandScope{TenantID: command.Action.TenantID, RegionID: command.Action.RegionID}); err != nil {
		return Command{}, false, err
	}
	approval := command.Approval
	if approval.State == "" {
		approval.State = ApprovalNotRequired
	}
	if approval.RequiredApprovals <= 0 {
		approval.RequiredApprovals = 1
	}
	approval.Required = approval.State != ApprovalNotRequired
	row := tx.QueryRow(ctx, `
		INSERT INTO action (
			action_id, tenant_id, region_id, device_id_hash, action_type, target,
			state, rule_version, command_id, idempotency_key, requested_by,
			created_at, updated_at, requested_at, trace_id, attempts, snapshot,
			snapshot_taken, execution_result, last_error, next_attempt_at,
			attempt_started_at, attempt_finished_at,
			require_approval, approval_state, required_approvals,
			approval_expires_at, approval_requested_at, approved_by, approved_at,
			approval_note, effective_from, effective_until, expired_at,
			device_id_hash_previous, rule_id, device_group
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $1, $9, 'orchestrator',
			$10, $11, $12, NULLIF($13, ''), $14, $15, $16, $17, NULLIF($18, ''),
			$19, $20, $21,
			$22, $23, $24, $25, $26, NULLIF($27, ''), $28, NULLIF($29, ''),
			$30, $31, $32, $33, NULLIF($34, ''), $35
		)
		ON CONFLICT (tenant_id, region_id, command_id) DO NOTHING
		RETURNING `+commandSelectColumns,
		command.Action.CommandID, command.Action.TenantID, command.Action.RegionID,
		deviceHash, command.Action.ActionType, command.Action.Target, databaseState(command.State),
		command.Action.RuleVersion, command.Action.IdempotencyKey, command.CreatedAt,
		command.UpdatedAt, command.Action.RequestedAt, command.Action.TraceID, command.Attempts,
		snapshot, command.SnapshotTaken, result, command.LastError, timePointer(command.NextAttemptAt),
		timePointer(command.AttemptStartedAt), timePointer(command.AttemptFinishedAt),
		approval.Required, string(approval.State), approval.RequiredApprovals,
		timePointer(approval.ExpiresAt), timePointer(approval.RequestedAt),
		approval.ApprovedBy, timePointer(approval.ApprovedAt), approval.Note,
		timePointer(approval.EffectiveFrom), timePointer(approval.EffectiveUntil),
		timePointer(approval.ExpiredAt), previousDeviceHash, command.Action.RuleID,
		normalizeActionDeviceGroup(command.Action.DeviceGroup))
	created, err := scanCommand(row)
	if errors.Is(err, pgx.ErrNoRows) {
		existing, getErr := getCommandTx(ctx, tx, CommandScope{TenantID: command.Action.TenantID, RegionID: command.Action.RegionID}, command.Action.CommandID)
		if getErr != nil {
			return Command{}, false, getErr
		}
		if err := tx.Commit(ctx); err != nil {
			return Command{}, false, fmt.Errorf("enforcement: commit duplicate command: %w", err)
		}
		return existing, false, nil
	}
	if err != nil {
		return Command{}, false, fmt.Errorf("enforcement: insert command: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Command{}, false, fmt.Errorf("enforcement: commit command: %w", err)
	}
	return created, true, nil
}

func normalizeActionDeviceGroup(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "default"
	}
	if len(trimmed) > 64 {
		return trimmed[:64]
	}
	return trimmed
}

// HasRecentAction 查询同租户/区域、同设备与规则在冷却窗口内是否存在其他动作。
func (s *PostgresCommandStore) HasRecentAction(
	ctx context.Context,
	scope CommandScope,
	deviceIDHash, ruleID, excludeCommandID string,
	from, to time.Time,
) (bool, error) {
	deviceHash, err := hex.DecodeString(deviceIDHash)
	if err != nil || len(deviceHash) != 32 {
		return false, fmt.Errorf("%w: device_id_hash must be a SHA-256 hex string", ErrInvalidAction)
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM action
			WHERE tenant_id = $1 AND region_id = $2
			  AND device_id_hash = $3 AND rule_id = $4
			  AND requested_at >= $5 AND requested_at <= $6
			  AND command_id <> $7
		)`, scope.TenantID, scope.RegionID, deviceHash, ruleID,
		from.UTC(), to.UTC(), excludeCommandID).Scan(&exists); err != nil {
		return false, fmt.Errorf("enforcement: check recent action: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("enforcement: commit recent action check: %w", err)
	}
	return exists, nil
}

func (s *PostgresCommandStore) Get(ctx context.Context, scope CommandScope, commandID string) (Command, bool, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return Command{}, false, fmt.Errorf("enforcement: begin get command: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setCommandScope(ctx, tx, scope); err != nil {
		return Command{}, false, err
	}
	command, err := getCommandTx(ctx, tx, scope, commandID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Command{}, false, nil
	}
	if err != nil {
		return Command{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Command{}, false, fmt.Errorf("enforcement: commit get command: %w", err)
	}
	return command, true, nil
}

func (s *PostgresCommandStore) Claim(ctx context.Context, scope CommandScope, commandID, owner string, lease time.Duration) (Command, bool, error) {
	return s.claim(ctx, scope, commandID, owner, lease)
}

func (s *PostgresCommandStore) ClaimPending(ctx context.Context, scope CommandScope, owner string, lease time.Duration) (Command, bool, error) {
	return s.claim(ctx, scope, "", owner, lease)
}

const claimableCommandSQL = `
	(
		(approval_state = 'NOT_REQUIRED'
		  AND state IN ('CREATED', 'DISPATCHING', 'VERIFYING', 'RETRYING', 'COMPENSATING'))
		OR (approval_state = 'APPROVED'
		  AND state IN ('DISPATCHING', 'VERIFYING', 'RETRYING', 'COMPENSATING'))
		OR (approval_state = 'APPROVED'
		  AND state = 'APPROVED'
		  AND (effective_from IS NULL OR effective_from <= now())
		  AND (effective_until IS NULL OR effective_until > now()))
	)
	AND (lease_until IS NULL OR lease_until <= now())
	AND (next_attempt_at IS NULL OR next_attempt_at <= now())`

// noActiveDeviceLeaseSQL 保证同设备任一时刻只有一个有效租约（系统设计 §5.7）。
const noActiveDeviceLeaseSQL = `
	NOT EXISTS (
		SELECT 1 FROM action busy
		WHERE busy.tenant_id = action.tenant_id
		  AND busy.region_id = action.region_id
		  AND busy.device_id_hash = action.device_id_hash
		  AND busy.id <> action.id
		  AND busy.lease_owner IS NOT NULL
		  AND busy.lease_until > now()
	)`

// lockDeviceTx 使用事务级咨询锁串行化同设备领取，不同设备互不阻塞；
// 锁在事务提交后自动释放，设备执行期间由 action.lease_until 租约控制超时。
func lockDeviceTx(ctx context.Context, tx pgx.Tx, scope CommandScope, deviceHex string) error {
	digest := fnv.New64a()
	_, _ = digest.Write([]byte(scope.TenantID))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(scope.RegionID))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(deviceHex))
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(digest.Sum64())); err != nil {
		return fmt.Errorf("enforcement: lock device execution: %w", err)
	}
	return nil
}

func (s *PostgresCommandStore) claim(ctx context.Context, scope CommandScope, commandID, owner string, lease time.Duration) (Command, bool, error) {
	if owner == "" || lease <= 0 {
		return Command{}, false, errors.New("enforcement: claim requires an owner and positive lease")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Command{}, false, fmt.Errorf("enforcement: begin claim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setCommandScope(ctx, tx, scope); err != nil {
		return Command{}, false, err
	}
	// 无指定 command_id 时，多个副本可能同时选中同一设备候选；拿到设备事务锁后若该设备
	// 已被其他副本领取，则继续选择下一个可领取设备，避免空跑导致跨设备并行退化。
	for attempt := 0; attempt < maxClaimCandidateAttempts; attempt++ {
		var deviceHex string
		if commandID != "" {
			err = tx.QueryRow(ctx, `
				SELECT encode(device_id_hash, 'hex') FROM action
				WHERE tenant_id = $1 AND region_id = $2 AND command_id = $3`,
				scope.TenantID, scope.RegionID, commandID).Scan(&deviceHex)
		} else {
			err = tx.QueryRow(ctx, `
				SELECT encode(device_id_hash, 'hex') FROM action
				WHERE tenant_id = $1 AND region_id = $2
				  AND `+claimableCommandSQL+`
				  AND `+noActiveDeviceLeaseSQL+`
				ORDER BY updated_at, id
				LIMIT 1`, scope.TenantID, scope.RegionID).Scan(&deviceHex)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return Command{}, false, nil
		}
		if err != nil {
			return Command{}, false, fmt.Errorf("enforcement: select claim candidate: %w", err)
		}
		if err := lockDeviceTx(ctx, tx, scope, deviceHex); err != nil {
			return Command{}, false, err
		}
		filter := "AND device_id_hash = decode($5, 'hex')"
		candidate := deviceHex
		if commandID != "" {
			filter = "AND command_id = $5"
			candidate = commandID
		}
		row := tx.QueryRow(ctx, `
			WITH candidate AS (
				SELECT id FROM action
				WHERE tenant_id = $1 AND region_id = $2
				  `+filter+`
				  AND `+claimableCommandSQL+`
				  AND `+noActiveDeviceLeaseSQL+`
				ORDER BY updated_at, id
				FOR UPDATE SKIP LOCKED
				LIMIT 1
			)
			UPDATE action AS target
			SET lease_owner = $3,
			    lease_until = now() + make_interval(secs => $4),
			    version = target.version + 1,
			    updated_at = now()
			FROM candidate
			WHERE target.id = candidate.id
			RETURNING `+qualifiedCommandColumns("target"),
			scope.TenantID, scope.RegionID, owner, lease.Seconds(), candidate)
		command, err := scanCommand(row)
		if errors.Is(err, pgx.ErrNoRows) {
			if commandID == "" {
				continue
			}
			return Command{}, false, nil
		}
		if err != nil {
			return Command{}, false, fmt.Errorf("enforcement: claim command: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return Command{}, false, fmt.Errorf("enforcement: commit claim: %w", err)
		}
		return command, true, nil
	}
	return Command{}, false, nil
}

const maxClaimCandidateAttempts = 16

func (s *PostgresCommandStore) Save(ctx context.Context, command *Command) error {
	return s.Finalize(ctx, command, nil, nil)
}

// Finalize 将命令、当前 attempt、可选 DLQ 与告警置于同一短事务，重复终结保持幂等。
func (s *PostgresCommandStore) Finalize(ctx context.Context, command *Command, deadLetter *DeadLetter, alert *Alert) error {
	if command == nil || command.RecordID == "" {
		return errors.New("enforcement: persistent command requires its record id")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("enforcement: begin save command: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	scope := CommandScope{TenantID: command.Action.TenantID, RegionID: command.Action.RegionID}
	if err := setCommandScope(ctx, tx, scope); err != nil {
		return err
	}
	if err := updateCommandTx(ctx, tx, command); err != nil {
		return err
	}
	if deadLetter != nil {
		deviceHash, _ := hex.DecodeString(command.Action.DeviceIDHash)
		if _, err := tx.Exec(ctx, `
			INSERT INTO action_dead_letter (
				tenant_id, region_id, action_id, command_id, device_id_hash,
				action_type, attempts, reason, last_error, failed_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10)
			ON CONFLICT (tenant_id, region_id, command_id) DO NOTHING`,
			scope.TenantID, scope.RegionID, command.RecordID, command.Action.CommandID,
			deviceHash, command.Action.ActionType, deadLetter.Attempts, deadLetter.Reason,
			deadLetter.LastError, deadLetter.FailedAt); err != nil {
			return fmt.Errorf("enforcement: insert action dead letter: %w", err)
		}
	}
	if alert != nil {
		deviceHash, _ := hex.DecodeString(command.Action.DeviceIDHash)
		if _, err := tx.Exec(ctx, `
			INSERT INTO action_alert (
				tenant_id, region_id, action_id, command_id, device_id_hash,
				kind, message, alerted_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (tenant_id, region_id, command_id, kind) DO NOTHING`,
			scope.TenantID, scope.RegionID, command.RecordID, command.Action.CommandID,
			deviceHash, alert.Kind, alert.Message, alert.At); err != nil {
			return fmt.Errorf("enforcement: insert action alert: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("enforcement: commit save command: %w", err)
	}
	return nil
}

// CommandAttempt 是 action_attempt 的受控只读视图。
type CommandAttempt struct {
	AttemptNo    int
	Result       string
	ErrorCode    string
	ErrorMessage string
	StartedAt    time.Time
	FinishedAt   time.Time
}

func (s *PostgresCommandStore) ListAttempts(ctx context.Context, scope CommandScope, commandID string) ([]CommandAttempt, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `
		SELECT attempt.attempt_no, attempt.result, COALESCE(attempt.error_code, ''),
		       COALESCE(attempt.error_message, ''), attempt.started_at, attempt.finished_at
		FROM action_attempt AS attempt
		JOIN action AS parent ON parent.id = attempt.action_id
		WHERE parent.tenant_id = $1 AND parent.region_id = $2 AND parent.command_id = $3
		ORDER BY attempt.attempt_no`, scope.TenantID, scope.RegionID, commandID)
	if err != nil {
		return nil, fmt.Errorf("enforcement: list attempts: %w", err)
	}
	defer rows.Close()
	attempts := []CommandAttempt{}
	for rows.Next() {
		var item CommandAttempt
		var finished *time.Time
		if err := rows.Scan(&item.AttemptNo, &item.Result, &item.ErrorCode, &item.ErrorMessage, &item.StartedAt, &finished); err != nil {
			return nil, fmt.Errorf("enforcement: scan attempt: %w", err)
		}
		if finished != nil {
			item.FinishedAt = *finished
		}
		attempts = append(attempts, item)
	}
	return attempts, rows.Err()
}

func (s *PostgresCommandStore) ListDeadLetters(ctx context.Context, scope CommandScope, limit int) ([]DeadLetter, error) {
	if limit <= 0 || limit > 200 {
		return nil, errors.New("enforcement: dead letter limit must be between 1 and 200")
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `
		SELECT command_id, encode(device_id_hash, 'hex'), action_type, attempts,
		       reason, COALESCE(last_error, ''), failed_at
		FROM action_dead_letter
		ORDER BY failed_at DESC, id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("enforcement: list action dead letters: %w", err)
	}
	defer rows.Close()
	items := []DeadLetter{}
	for rows.Next() {
		var item DeadLetter
		if err := rows.Scan(&item.CommandID, &item.DeviceIDHash, &item.ActionType, &item.Attempts, &item.Reason, &item.LastError, &item.FailedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresCommandStore) ListAlerts(ctx context.Context, scope CommandScope, limit int) ([]Alert, error) {
	if limit <= 0 || limit > 200 {
		return nil, errors.New("enforcement: alert limit must be between 1 and 200")
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `
		SELECT aa.kind, aa.command_id, encode(aa.device_id_hash, 'hex'),
		       COALESCE(a.rule_id, ''), COALESCE(a.action_type, ''), aa.message, aa.alerted_at
		FROM action_alert aa
		LEFT JOIN action a ON a.id = aa.action_id
		ORDER BY aa.alerted_at DESC, aa.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("enforcement: list action alerts: %w", err)
	}
	defer rows.Close()
	items := []Alert{}
	for rows.Next() {
		var item Alert
		if err := rows.Scan(&item.Kind, &item.CommandID, &item.DeviceIDHash, &item.RuleID, &item.ActionType, &item.Message, &item.At); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresCommandStore) scopedTx(ctx context.Context, scope CommandScope, mode pgx.TxAccessMode) (pgx.Tx, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("enforcement: postgres command store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: mode})
	if err != nil {
		return nil, err
	}
	if err := setCommandScope(ctx, tx, scope); err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return tx, nil
}

func updateCommandTx(ctx context.Context, tx pgx.Tx, command *Command) error {
	snapshot, err := marshalSnapshot(*command)
	if err != nil {
		return err
	}
	result, err := marshalResult(command.Result)
	if err != nil {
		return err
	}
	retainLease := command.State == StateRunning || command.State == StateRetrying ||
		command.State == StateVerifying || command.State == StateCompensating ||
		command.State == StateApproved ||
		(command.State == StatePending && !command.LeaseUntil.IsZero())
	oldVersion := command.Version
	row := tx.QueryRow(ctx, `
		UPDATE action SET
			state = $2, attempts = $3, snapshot = $4, snapshot_taken = $5,
			execution_result = $6, last_error = NULLIF($7, ''), next_attempt_at = $8,
			updated_at = $9, attempt_started_at = $10, attempt_finished_at = $11,
			lease_owner = CASE WHEN $12 THEN $13::varchar ELSE NULL END,
			lease_until = CASE WHEN $12 THEN $14::timestamptz ELSE NULL END,
			version = version + 1
		WHERE id = $1 AND version = $15 AND lease_owner = $16
		RETURNING `+commandSelectColumns,
		command.RecordID, databaseState(command.State), command.Attempts, snapshot,
		command.SnapshotTaken, result, command.LastError, timePointer(command.NextAttemptAt),
		command.UpdatedAt, timePointer(command.AttemptStartedAt), timePointer(command.AttemptFinishedAt),
		retainLease, command.LeaseOwner, timePointer(command.LeaseUntil), oldVersion, command.LeaseOwner)
	updated, err := scanCommand(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrClaimLost
	}
	if err != nil {
		return fmt.Errorf("enforcement: update command: %w", err)
	}
	if command.Attempts > 0 && !command.AttemptStartedAt.IsZero() {
		attemptResult := "RETRYING"
		if !command.AttemptFinishedAt.IsZero() {
			switch {
			case command.State == StateSucceeded:
				attemptResult = "SUCCESS"
			case command.State == StateRolledBack:
				attemptResult = "ROLLED_BACK"
			case command.Result.OK() && command.LastError == "":
				attemptResult = "SUCCESS"
			default:
				attemptResult = "FAILED"
			}
		}
		errorCode := string(command.Result.ErrorKind)
		if errorCode == string(ErrorKindNone) {
			errorCode = ""
		}
		errorMessage := command.LastError
		if errorMessage == "" {
			errorMessage = command.Result.Message
		}
		errorMessage = truncateRunes(errorMessage, 500)
		if _, err := tx.Exec(ctx, `
			INSERT INTO action_attempt (
				tenant_id, region_id, action_id, attempt_no, result,
				error_code, error_message, started_at, finished_at
			) VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''), $8, $9)
			ON CONFLICT (tenant_id, region_id, action_id, attempt_no) DO UPDATE SET
				result = EXCLUDED.result, error_code = EXCLUDED.error_code,
				error_message = EXCLUDED.error_message, finished_at = EXCLUDED.finished_at`,
			command.Action.TenantID, command.Action.RegionID, command.RecordID, command.Attempts,
			attemptResult, errorCode, errorMessage, command.AttemptStartedAt, timePointer(command.AttemptFinishedAt)); err != nil {
			return fmt.Errorf("enforcement: upsert action attempt: %w", err)
		}
	}
	*command = updated
	return nil
}

const commandSelectColumns = `id, action_id, tenant_id, region_id, encode(device_id_hash, 'hex'),
	action_type, COALESCE(target, ''), state, rule_version, command_id, idempotency_key,
	COALESCE(trace_id, ''), created_at, updated_at, requested_at, attempts, snapshot,
	snapshot_taken, execution_result, COALESCE(last_error, ''), next_attempt_at,
	COALESCE(lease_owner, ''), lease_until, attempt_started_at, attempt_finished_at,
	require_approval, approval_state, required_approvals, approval_expires_at,
	approval_requested_at, COALESCE(approved_by, ''), approved_at, COALESCE(approval_note, ''),
	effective_from, effective_until, expired_at, version, COALESCE(rule_id, ''), COALESCE(device_group, 'default')`

func qualifiedCommandColumns(alias string) string {
	return `target.id, target.action_id, target.tenant_id, target.region_id, encode(target.device_id_hash, 'hex'),
	target.action_type, COALESCE(target.target, ''), target.state, target.rule_version, target.command_id, target.idempotency_key,
	COALESCE(target.trace_id, ''), target.created_at, target.updated_at, target.requested_at, target.attempts, target.snapshot,
	target.snapshot_taken, target.execution_result, COALESCE(target.last_error, ''), target.next_attempt_at,
	COALESCE(target.lease_owner, ''), target.lease_until, target.attempt_started_at, target.attempt_finished_at,
	target.require_approval, target.approval_state, target.required_approvals, target.approval_expires_at,
	target.approval_requested_at, COALESCE(target.approved_by, ''), target.approved_at, COALESCE(target.approval_note, ''),
	target.effective_from, target.effective_until, target.expired_at, target.version, COALESCE(target.rule_id, ''),
	COALESCE(target.device_group, 'default')`
}

func getCommandTx(ctx context.Context, tx pgx.Tx, scope CommandScope, commandID string) (Command, error) {
	row := tx.QueryRow(ctx, `SELECT `+commandSelectColumns+` FROM action
		WHERE tenant_id = $1 AND region_id = $2 AND command_id = $3`, scope.TenantID, scope.RegionID, commandID)
	command, err := scanCommand(row)
	if err != nil {
		return Command{}, err
	}
	return command, nil
}

func scanCommand(row pgx.Row) (Command, error) {
	var command Command
	var state, approvalState string
	var snapshot, result []byte
	var requiredApprovals int32
	var requestedAt, nextAttempt, leaseUntil, started, finished *time.Time
	var approvalExpiresAt, approvalRequestedAt, approvedAt *time.Time
	var effectiveFrom, effectiveUntil, expiredAt *time.Time
	err := row.Scan(&command.RecordID, &command.Action.CommandID, &command.Action.TenantID,
		&command.Action.RegionID, &command.Action.DeviceIDHash, &command.Action.ActionType,
		&command.Action.Target, &state, &command.Action.RuleVersion, &command.Action.CommandID,
		&command.Action.IdempotencyKey, &command.Action.TraceID, &command.CreatedAt, &command.UpdatedAt,
		&requestedAt, &command.Attempts, &snapshot, &command.SnapshotTaken, &result, &command.LastError,
		&nextAttempt, &command.LeaseOwner, &leaseUntil, &started, &finished,
		&command.Approval.Required, &approvalState, &requiredApprovals, &approvalExpiresAt,
		&approvalRequestedAt, &command.Approval.ApprovedBy, &approvedAt, &command.Approval.Note,
		&effectiveFrom, &effectiveUntil, &expiredAt, &command.Version, &command.Action.RuleID,
		&command.DeviceGroup)
	if err != nil {
		return Command{}, err
	}
	command.Action.RequestedAt = valueTime(requestedAt)
	command.State = goState(state)
	command.Approval.State = ApprovalState(approvalState)
	command.Approval.RequiredApprovals = int(requiredApprovals)
	command.Approval.ExpiresAt = valueTime(approvalExpiresAt)
	command.Approval.RequestedAt = valueTime(approvalRequestedAt)
	command.Approval.ApprovedAt = valueTime(approvedAt)
	command.Approval.EffectiveFrom = valueTime(effectiveFrom)
	command.Approval.EffectiveUntil = valueTime(effectiveUntil)
	command.Approval.ExpiredAt = valueTime(expiredAt)
	command.NextAttemptAt = valueTime(nextAttempt)
	command.LeaseUntil = valueTime(leaseUntil)
	command.AttemptStartedAt = valueTime(started)
	command.AttemptFinishedAt = valueTime(finished)
	if len(snapshot) > 0 {
		if err := json.Unmarshal(snapshot, &command.Snapshot); err != nil {
			return Command{}, fmt.Errorf("enforcement: decode snapshot: %w", err)
		}
	}
	if len(result) > 0 {
		if err := json.Unmarshal(result, &command.Result); err != nil {
			return Command{}, fmt.Errorf("enforcement: decode execution result: %w", err)
		}
	}
	return command, nil
}

func setCommandScope(ctx context.Context, tx pgx.Tx, scope CommandScope) error {
	if scope.TenantID == "" || scope.RegionID == "" {
		return ErrScopeRequired
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true), set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return fmt.Errorf("enforcement: set tenant and region scope: %w", err)
	}
	return nil
}

func marshalSnapshot(command Command) ([]byte, error) {
	if !command.SnapshotTaken {
		return nil, nil
	}
	entries := command.Snapshot
	if entries == nil {
		entries = []ACLEntry{}
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		return nil, fmt.Errorf("enforcement: encode snapshot: %w", err)
	}
	return encoded, nil
}

func marshalResult(result ExecutionResult) ([]byte, error) {
	if result.CommandID == "" && result.AppliedAt.IsZero() {
		return nil, nil
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("enforcement: encode execution result: %w", err)
	}
	return encoded, nil
}

func databaseState(state State) string {
	switch state {
	case StatePending:
		return "CREATED"
	case StateRunning:
		return "DISPATCHING"
	case StateSucceeded:
		return "EFFECTIVE"
	default:
		return string(state)
	}
}

func goState(state string) State {
	switch state {
	case "CREATED", "DISPATCHING":
		if state == "DISPATCHING" {
			return StateRunning
		}
		return StatePending
	case "EFFECTIVE":
		return StateSucceeded
	default:
		return State(state)
	}
}

func timePointer(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

func valueTime(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return *value
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
