package alerting

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore 使用区域 PostgreSQL 持久化告警、事件与通知重试任务。
type PostgresStore struct {
	pool              *pgxpool.Pool
	maxNotifyAttempts int
	aggregationWindow time.Duration
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{
		pool:              pool,
		maxNotifyAttempts: 3,
		aggregationWindow: DefaultAggregationWindow,
	}
}

func (s *PostgresStore) SetNotificationMaxAttempts(attempts int) {
	if attempts > 0 {
		s.maxNotifyAttempts = attempts
	}
}

func (s *PostgresStore) SetAggregationWindow(window time.Duration) {
	if window > 0 {
		s.aggregationWindow = window
	}
}

const alertSelectColumns = `id, alert_id, tenant_id::text, region_id::text, source, kind,
	level, state, title, message, COALESCE(encode(device_id_hash, 'hex'), ''),
	COALESCE(device_group, 'default'),
	COALESCE(rule_id, ''), COALESCE(command_id, ''), COALESCE(action_type, ''),
	dedup_key, occurrences,
	COALESCE(owner, ''), COALESCE(acknowledged_by, ''), acknowledged_at,
	COALESCE(escalated_by, ''), escalated_at, escalation_count,
	COALESCE(resolved_by, ''), resolved_at, COALESCE(closed_by, ''), closed_at,
	first_seen_at, last_seen_at, created_at, updated_at, version`

func scanAlert(row pgx.Row) (Alert, error) {
	var alert Alert
	var source, level, state string
	var acknowledgedAt, escalatedAt, resolvedAt, closedAt *time.Time
	if err := row.Scan(
		&alert.ID, &alert.AlertID, &alert.TenantID, &alert.RegionID, &source, &alert.Kind,
		&level, &state, &alert.Title, &alert.Message, &alert.DeviceIDHash, &alert.DeviceGroup,
		&alert.RuleID, &alert.CommandID, &alert.ActionType, &alert.DedupKey, &alert.Occurrences,
		&alert.Owner, &alert.AcknowledgedBy, &acknowledgedAt,
		&alert.EscalatedBy, &escalatedAt, &alert.EscalationCount,
		&alert.ResolvedBy, &resolvedAt, &alert.ClosedBy, &closedAt,
		&alert.FirstSeenAt, &alert.LastSeenAt, &alert.CreatedAt, &alert.UpdatedAt, &alert.Version,
	); err != nil {
		return Alert{}, err
	}
	alert.Source = Source(source)
	alert.Level = Level(level)
	alert.State = State(state)
	alert.AcknowledgedAt = acknowledgedAt
	alert.EscalatedAt = escalatedAt
	alert.ResolvedAt = resolvedAt
	alert.ClosedAt = closedAt
	return alert, nil
}

const alertEventSelectColumns = `id::text, event_type, from_state, to_state, actor, note, occurred_at, COALESCE(trace_id, '')`

func scanAlertEvent(row pgx.Row) (AlertEvent, error) {
	var event AlertEvent
	var eventType, toState string
	var fromState *string
	if err := row.Scan(&event.ID, &eventType, &fromState, &toState,
		&event.Actor, &event.Note, &event.OccurredAt, &event.TraceID); err != nil {
		return AlertEvent{}, err
	}
	event.EventType = EventType(eventType)
	if fromState != nil {
		event.FromState = State(*fromState)
	}
	event.ToState = State(toState)
	return event, nil
}

func setAlertScope(ctx context.Context, tx pgx.Tx, scope Scope) error {
	if scope.TenantID == "" || scope.RegionID == "" {
		return ErrScopeRequired
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return fmt.Errorf("alerting: set tenant and region scope: %w", err)
	}
	return nil
}

func (s *PostgresStore) scopedTx(ctx context.Context, scope Scope, mode pgx.TxAccessMode) (pgx.Tx, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("alerting: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: mode})
	if err != nil {
		return nil, err
	}
	if err := setAlertScope(ctx, tx, scope); err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return tx, nil
}

func normalizeAlertDeviceGroup(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "default"
	}
	if len(trimmed) > 64 {
		return trimmed[:64]
	}
	return trimmed
}

// Record 创建或聚合告警；AlertID 非空时按 alert_id 幂等创建，不聚合计数。
// SourceKey 非空时按来源事件键幂等；无 AlertID 时在聚合窗口内按去重键或
// 同来源/类型/设备/规则维度合并计数（系统设计 §5.8、FR-ALT-03）。
func (s *PostgresStore) Record(
	ctx context.Context, scope Scope, input AlertInput,
) (Alert, AlertEvent, bool, error) {
	if err := input.Validate(); err != nil {
		return Alert{}, AlertEvent{}, false, err
	}
	if input.OccurredAt.IsZero() {
		input.OccurredAt = time.Now().UTC()
	}
	if strings.TrimSpace(input.Actor) == "" {
		input.Actor = "system"
	}
	occurred := input.OccurredAt.UTC()
	window := s.aggregationWindow
	if window <= 0 {
		window = DefaultAggregationWindow
	}
	cutoff := occurred.Add(-window)
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return Alert{}, AlertEvent{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var deviceHash any
	var deviceHashBytes []byte
	if input.DeviceIDHash != "" {
		raw, err := hex.DecodeString(strings.ToLower(input.DeviceIDHash))
		if err != nil || len(raw) != 32 {
			return Alert{}, AlertEvent{}, false, invalidInput("deviceIdHash 必须为 64 位十六进制")
		}
		deviceHash = raw
		deviceHashBytes = raw
	}
	lockKeys := alertLockKeys(scope, input, deviceHashBytes)
	for _, lockKey := range lockKeys {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lockKey); err != nil {
			return Alert{}, AlertEvent{}, false, fmt.Errorf("alerting: lock alert dedupe: %w", err)
		}
	}
	if input.SourceKey != "" {
		existing, found, err := getAlertBySourceKeyTx(ctx, tx, scope, input.SourceKey)
		if err != nil {
			return Alert{}, AlertEvent{}, false, err
		}
		if found {
			if err := tx.Commit(ctx); err != nil {
				return Alert{}, AlertEvent{}, false, fmt.Errorf("alerting: commit existing occurrence: %w", err)
			}
			return existing, AlertEvent{}, false, nil
		}
	}
	if input.AlertID != "" {
		existing, found, err := getAlertByIDTx(ctx, tx, scope, input.AlertID)
		if err != nil {
			return Alert{}, AlertEvent{}, false, err
		}
		if found {
			if err := tx.Commit(ctx); err != nil {
				return Alert{}, AlertEvent{}, false, fmt.Errorf("alerting: commit existing alert: %w", err)
			}
			return existing, AlertEvent{}, false, nil
		}
	} else {
		existing, found, err := activeAlertByDedupTx(ctx, tx, scope, input.DedupKey, cutoff)
		if err != nil {
			return Alert{}, AlertEvent{}, false, err
		}
		if !found && deviceHashBytes != nil && strings.TrimSpace(input.RuleID) != "" {
			existing, found, err = activeAlertByDeviceRuleTx(
				ctx, tx, scope, input, deviceHashBytes, cutoff)
			if err != nil {
				return Alert{}, AlertEvent{}, false, err
			}
		}
		if found {
			updated, event, err := s.aggregateAlertTx(ctx, tx, scope, existing, input, occurred)
			if err != nil {
				return Alert{}, AlertEvent{}, false, err
			}
			if err := recordOccurrenceTx(ctx, tx, scope, input.SourceKey, updated.ID, occurred); err != nil {
				return Alert{}, AlertEvent{}, false, err
			}
			if err := tx.Commit(ctx); err != nil {
				return Alert{}, AlertEvent{}, false, fmt.Errorf("alerting: commit aggregated alert: %w", err)
			}
			return updated, event, false, nil
		}
	}
	alertID := input.AlertID
	if alertID == "" {
		generated, err := newAlertID()
		if err != nil {
			return Alert{}, AlertEvent{}, false, err
		}
		alertID = generated
	}
	row := tx.QueryRow(ctx, `
		INSERT INTO alert (
			alert_id, tenant_id, region_id, source, kind, level, state,
			title, message, device_id_hash, device_group, rule_id, command_id, action_type,
			dedup_key, occurrences, first_seen_at, last_seen_at, created_at, updated_at,
			created_by, updated_by
		) VALUES (
			$1, $2, $3, $4, $5, $6, 'NEW', $7, $8, $9, $16, NULLIF($10, ''),
			NULLIF($11, ''), $12, $13, 1, $14, $14, $14, $14, $15, $15
		) RETURNING `+alertSelectColumns,
		alertID, scope.TenantID, scope.RegionID, string(input.Source), input.Kind,
		string(input.Level), input.Title, input.Message, deviceHash, input.RuleID,
		input.CommandID, input.ActionType, input.DedupKey, occurred, input.Actor,
		normalizeAlertDeviceGroup(input.DeviceGroup))
	created, err := scanAlert(row)
	if err != nil {
		return Alert{}, AlertEvent{}, false, fmt.Errorf("alerting: insert alert: %w", err)
	}
	event, err := insertAlertEventTx(ctx, tx, scope, created.ID, EventCreated,
		"", created.State, input.Actor, input.Title, input.TraceID, occurred)
	if err != nil {
		return Alert{}, AlertEvent{}, false, err
	}
	if !input.SuppressNotification {
		if err := s.enqueueNotificationTx(ctx, tx, scope, created, event, occurred, "", "primary"); err != nil {
			return Alert{}, AlertEvent{}, false, err
		}
	}
	if err := recordOccurrenceTx(ctx, tx, scope, input.SourceKey, created.ID, occurred); err != nil {
		return Alert{}, AlertEvent{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Alert{}, AlertEvent{}, false, fmt.Errorf("alerting: commit create alert: %w", err)
	}
	created.Events = []AlertEvent{event}
	return created, event, true, nil
}

func (s *PostgresStore) aggregateAlertTx(
	ctx context.Context, tx pgx.Tx, scope Scope, existing Alert,
	input AlertInput, occurred time.Time,
) (Alert, AlertEvent, error) {
	row := tx.QueryRow(ctx, `
		UPDATE alert SET occurrences = occurrences + 1,
			last_seen_at = GREATEST(last_seen_at, $3),
			updated_at = GREATEST(updated_at, $3), version = version + 1
		WHERE id = $1 AND tenant_id = $2 AND region_id = $4
		RETURNING `+alertSelectColumns,
		existing.ID, scope.TenantID, occurred, scope.RegionID)
	updated, err := scanAlert(row)
	if err != nil {
		return Alert{}, AlertEvent{}, fmt.Errorf("alerting: aggregate alert: %w", err)
	}
	event, err := insertAlertEventTx(ctx, tx, scope, updated.ID, EventRecurred,
		updated.State, updated.State, input.Actor, "aggregated", input.TraceID, occurred)
	if err != nil {
		return Alert{}, AlertEvent{}, err
	}
	return updated, event, nil
}

func recordOccurrenceTx(
	ctx context.Context, tx pgx.Tx, scope Scope, sourceKey string, alertID any, occurred time.Time,
) error {
	if sourceKey == "" {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO alert_occurrence (tenant_id, region_id, source_key, alert_id, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (tenant_id, region_id, source_key) DO NOTHING`,
		scope.TenantID, scope.RegionID, sourceKey, alertID, occurred); err != nil {
		return fmt.Errorf("alerting: record alert occurrence: %w", err)
	}
	return nil
}

func getAlertBySourceKeyTx(ctx context.Context, tx pgx.Tx, scope Scope, sourceKey string) (Alert, bool, error) {
	alert, err := scanAlert(tx.QueryRow(ctx, `SELECT `+alertSelectColumns+` FROM alert
		WHERE tenant_id = $1 AND region_id = $2 AND id = (
			SELECT alert_id FROM alert_occurrence
			WHERE tenant_id = $1 AND region_id = $2 AND source_key = $3
		)`, scope.TenantID, scope.RegionID, sourceKey))
	if errors.Is(err, pgx.ErrNoRows) {
		return Alert{}, false, nil
	}
	if err != nil {
		return Alert{}, false, fmt.Errorf("alerting: load alert by occurrence: %w", err)
	}
	return alert, true, nil
}

func activeAlertByDeviceRuleTx(
	ctx context.Context, tx pgx.Tx, scope Scope, input AlertInput,
	deviceHash []byte, cutoff time.Time,
) (Alert, bool, error) {
	alert, err := scanAlert(tx.QueryRow(ctx, `SELECT `+alertSelectColumns+` FROM alert
		WHERE tenant_id = $1 AND region_id = $2 AND source = $3 AND kind = $4
		  AND device_id_hash = $5 AND rule_id = $6
		  AND state IN ('NEW', 'ACKNOWLEDGED', 'ESCALATED')
		  AND last_seen_at >= $7
		ORDER BY last_seen_at DESC, id LIMIT 1 FOR UPDATE`,
		scope.TenantID, scope.RegionID, string(input.Source), input.Kind,
		deviceHash, strings.TrimSpace(input.RuleID), cutoff))
	if errors.Is(err, pgx.ErrNoRows) {
		return Alert{}, false, nil
	}
	if err != nil {
		return Alert{}, false, fmt.Errorf("alerting: load device-rule alert: %w", err)
	}
	return alert, true, nil
}

// alertLockKeys 返回按字典序排序后的锁键，避免多键加锁产生死锁。
// 同一来源键/去重键串行化幂等写入，同设备同规则串行化聚合窗口合并。
func alertLockKeys(scope Scope, input AlertInput, deviceHash []byte) []string {
	prefix := scope.TenantID + ":" + scope.RegionID + ":alert:"
	if input.AlertID != "" {
		return []string{prefix + "id:" + input.AlertID}
	}
	keys := []string{}
	dedupe := firstNonEmpty(input.SourceKey, input.DedupKey)
	if dedupe != "" {
		keys = append(keys, prefix+"dedupe:"+dedupe)
	}
	if len(deviceHash) > 0 && strings.TrimSpace(input.RuleID) != "" {
		keys = append(keys, prefix+"device-rule:"+string(input.Source)+":"+input.Kind+
			":"+hex.EncodeToString(deviceHash)+":"+strings.TrimSpace(input.RuleID))
	}
	sort.Strings(keys)
	return keys
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func newAlertID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("alerting: generate alert id: %w", err)
	}
	return "alt-" + hex.EncodeToString(raw[:]), nil
}

func getAlertByIDTx(ctx context.Context, tx pgx.Tx, scope Scope, alertID string) (Alert, bool, error) {
	alert, err := scanAlert(tx.QueryRow(ctx, `SELECT `+alertSelectColumns+` FROM alert
		WHERE tenant_id = $1 AND region_id = $2 AND alert_id = $3`,
		scope.TenantID, scope.RegionID, alertID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Alert{}, false, nil
	}
	if err != nil {
		return Alert{}, false, fmt.Errorf("alerting: load alert: %w", err)
	}
	return alert, true, nil
}

func activeAlertByDedupTx(
	ctx context.Context, tx pgx.Tx, scope Scope, dedupKey string, cutoff time.Time,
) (Alert, bool, error) {
	alert, err := scanAlert(tx.QueryRow(ctx, `SELECT `+alertSelectColumns+` FROM alert
		WHERE tenant_id = $1 AND region_id = $2 AND dedup_key = $3
		  AND state IN ('NEW', 'ACKNOWLEDGED', 'ESCALATED')
		  AND last_seen_at >= $4
		ORDER BY last_seen_at DESC, id LIMIT 1 FOR UPDATE`,
		scope.TenantID, scope.RegionID, dedupKey, cutoff))
	if errors.Is(err, pgx.ErrNoRows) {
		return Alert{}, false, nil
	}
	if err != nil {
		return Alert{}, false, fmt.Errorf("alerting: load active alert: %w", err)
	}
	return alert, true, nil
}

func insertAlertEventTx(
	ctx context.Context, tx pgx.Tx, scope Scope, alertUUID string, eventType EventType,
	fromState, toState State, actor, note, traceID string, occurredAt time.Time,
) (AlertEvent, error) {
	var from any
	if fromState != "" {
		from = string(fromState)
	}
	var trace any
	if traceID != "" {
		trace = traceID
	}
	event, err := scanAlertEvent(tx.QueryRow(ctx, `
		INSERT INTO alert_event (
			tenant_id, region_id, alert_id, event_type, from_state, to_state,
			actor, note, trace_id, occurred_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING `+alertEventSelectColumns,
		scope.TenantID, scope.RegionID, alertUUID, string(eventType), from,
		string(toState), actor, note, trace, occurredAt.UTC()))
	if err != nil {
		return AlertEvent{}, fmt.Errorf("alerting: insert alert event: %w", err)
	}
	return event, nil
}

func (s *PostgresStore) enqueueNotificationTx(
	ctx context.Context, tx pgx.Tx, scope Scope, alert Alert, event AlertEvent, now time.Time,
	target, channel string,
) error {
	payloadMap := map[string]any{
		"alert_id": alert.AlertID, "event_type": event.EventType,
		"source": alert.Source, "kind": alert.Kind, "level": alert.Level,
		"state": alert.State, "title": alert.Title, "message": alert.Message,
		"occurrences": alert.Occurrences, "event_id": event.ID,
	}
	if trimmedTarget := strings.TrimSpace(target); trimmedTarget != "" {
		payloadMap["target"] = trimmedTarget
		payloadMap["escalation_target"] = trimmedTarget
	}
	if normalizedChannel := strings.TrimSpace(channel); normalizedChannel != "" && !strings.EqualFold(normalizedChannel, "primary") {
		payloadMap["channels"] = normalizedChannel
	}
	payload, err := json.Marshal(payloadMap)
	if err != nil {
		return fmt.Errorf("alerting: encode notification payload: %w", err)
	}
	if strings.TrimSpace(channel) == "" {
		channel = "primary"
	}
	if len(channel) > 32 {
		channel = channel[:32]
	}
	var targetValue any
	if trimmed := strings.TrimSpace(target); trimmed != "" {
		targetValue = trimmed
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO alert_notification (
			tenant_id, region_id, alert_id, alert_event_id, channel, target,
			state, attempts, max_attempts, next_attempt_at, payload, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, 'PENDING', 0, $7, $8, $9, $8, $8)`,
		scope.TenantID, scope.RegionID, alert.ID, event.ID, channel, targetValue,
		s.maxNotifyAttempts, now.UTC(), payload)
	if err != nil {
		return fmt.Errorf("alerting: enqueue alert notification: %w", err)
	}
	return nil
}

// Transition 按合法状态机推进告警并写入事件与通知任务。
func (s *PostgresStore) Transition(
	ctx context.Context,
	scope Scope,
	alertID string,
	action Action,
	actor, note, traceID string,
	now time.Time,
) (Alert, AlertEvent, error) {
	actor = strings.TrimSpace(actor)
	note = strings.TrimSpace(note)
	if actor == "" || len(actor) > 128 {
		return Alert{}, AlertEvent{}, invalidInput("actor 不能为空且不超过 128 字符")
	}
	if len([]rune(note)) > 500 {
		return Alert{}, AlertEvent{}, invalidInput("note 不能超过 500 字符")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return Alert{}, AlertEvent{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, found, err := getAlertByIDTxForUpdateTx(ctx, tx, scope, alertID)
	if err != nil {
		return Alert{}, AlertEvent{}, err
	}
	if !found {
		return Alert{}, AlertEvent{}, fmt.Errorf("%w: %s", ErrAlertNotFound, alertID)
	}
	if !scope.AllowsDeviceGroup(current.DeviceGroup) {
		return Alert{}, AlertEvent{}, fmt.Errorf("%w: deviceGroup=%s", ErrAlertForbidden, current.DeviceGroup)
	}
	target, eventType, err := TransitionState(current.State, action)
	if err != nil {
		return Alert{}, AlertEvent{}, err
	}
	query := ""
	switch action {
	case ActionAck:
		query = `UPDATE alert SET state = 'ACKNOWLEDGED', owner = COALESCE(owner, $3),
			acknowledged_by = $3, acknowledged_at = $4, updated_by = $3,
			updated_at = $4, version = version + 1
			WHERE tenant_id = $1 AND region_id = $2 AND alert_id = $5`
	case ActionEscalate:
		query = `UPDATE alert SET state = 'ESCALATED', escalated_by = $3, escalated_at = $4,
			escalation_count = escalation_count + 1, updated_by = $3,
			updated_at = $4, version = version + 1
			WHERE tenant_id = $1 AND region_id = $2 AND alert_id = $5`
	case ActionResolve:
		query = `UPDATE alert SET state = 'RESOLVED', resolved_by = $3, resolved_at = $4,
			updated_by = $3, updated_at = $4, version = version + 1
			WHERE tenant_id = $1 AND region_id = $2 AND alert_id = $5`
	case ActionClose:
		query = `UPDATE alert SET state = 'CLOSED', closed_by = $3, closed_at = $4,
			updated_by = $3, updated_at = $4, version = version + 1
			WHERE tenant_id = $1 AND region_id = $2 AND alert_id = $5`
	}
	if _, err := tx.Exec(ctx, query, scope.TenantID, scope.RegionID, actor, now, alertID); err != nil {
		return Alert{}, AlertEvent{}, fmt.Errorf("alerting: update alert state: %w", err)
	}
	updated, found, err := getAlertByIDTx(ctx, tx, scope, alertID)
	if err != nil || !found {
		return Alert{}, AlertEvent{}, fmt.Errorf("alerting: reload alert: %w", err)
	}
	event, err := insertAlertEventTx(ctx, tx, scope, updated.ID, eventType,
		current.State, target, actor, note, traceID, now)
	if err != nil {
		return Alert{}, AlertEvent{}, err
	}
	if err := s.enqueueNotificationTx(ctx, tx, scope, updated, event, now, "", "primary"); err != nil {
		return Alert{}, AlertEvent{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Alert{}, AlertEvent{}, fmt.Errorf("alerting: commit alert transition: %w", err)
	}
	return updated, event, nil
}

func getAlertByIDTxForUpdateTx(
	ctx context.Context, tx pgx.Tx, scope Scope, alertID string,
) (Alert, bool, error) {
	alert, err := scanAlert(tx.QueryRow(ctx, `SELECT `+alertSelectColumns+` FROM alert
		WHERE tenant_id = $1 AND region_id = $2 AND alert_id = $3 FOR UPDATE`,
		scope.TenantID, scope.RegionID, alertID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Alert{}, false, nil
	}
	if err != nil {
		return Alert{}, false, fmt.Errorf("alerting: lock alert: %w", err)
	}
	return alert, true, nil
}

// AlertEscalation 是自动升级结果与对应事件。
type AlertEscalation struct {
	Alert Alert
	Event AlertEvent
}

// EscalateOverdue 将超过阈值仍未确认的 NEW 告警自动升级。
func (s *PostgresStore) EscalateOverdue(
	ctx context.Context, scope Scope, policy EscalationPolicy, now time.Time,
) ([]AlertEscalation, error) {
	policy = policy.Normalize()
	now = now.UTC()
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	results := []AlertEscalation{}
	for _, level := range []Level{LevelCritical, LevelHigh, LevelMedium, LevelLow} {
		threshold := policy.Thresholds[level]
		if threshold <= 0 {
			continue
		}
		cutoff := now.Add(-threshold)
		targetAlias := strings.TrimSpace(policy.Targets[level])
		channel := strings.TrimSpace(policy.Channels[level])
		if channel == "" {
			channel = "primary"
		}
		rows, err := tx.Query(ctx, `
			WITH candidate AS (
				SELECT id FROM alert
				WHERE tenant_id = $1 AND region_id = $2 AND state = 'NEW'
				  AND level = $3 AND created_at <= $4
				ORDER BY created_at, id
				FOR UPDATE SKIP LOCKED LIMIT 100
			), updated AS (
				UPDATE alert AS target SET
					state = 'ESCALATED',
					owner = CASE WHEN $6 <> '' THEN $6 ELSE target.owner END,
					escalated_by = 'system', escalated_at = $5,
					escalation_count = target.escalation_count + 1,
					updated_by = 'system', updated_at = $5, version = target.version + 1
				FROM candidate WHERE target.id = candidate.id
				RETURNING target.id
			)
			SELECT `+alertSelectColumns+` FROM (
				SELECT alert.* FROM alert JOIN updated ON alert.id = updated.id
			) AS alert
			ORDER BY alert.created_at, alert.id`, scope.TenantID, scope.RegionID,
			string(level), cutoff, now, targetAlias)
		if err != nil {
			return nil, fmt.Errorf("alerting: escalate overdue alerts: %w", err)
		}
		escalatedAlerts := []Alert{}
		for rows.Next() {
			alert, err := scanAlert(rows)
			if err != nil {
				rows.Close()
				return nil, err
			}
			escalatedAlerts = append(escalatedAlerts, alert)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		for _, alert := range escalatedAlerts {
			note := "auto escalation threshold exceeded"
			if targetAlias != "" {
				note += "; target=" + targetAlias
			}
			event, err := insertAlertEventTx(ctx, tx, scope, alert.ID, EventEscalated,
				StateNew, StateEscalated, "system", note, "", now)
			if err != nil {
				return nil, err
			}
			if err := s.enqueueNotificationTx(ctx, tx, scope, alert, event, now, targetAlias, channel); err != nil {
				return nil, err
			}
			results = append(results, AlertEscalation{Alert: alert, Event: event})
		}
	}
	for _, level := range []Level{LevelCritical, LevelHigh, LevelMedium, LevelLow} {
		secondThreshold := policy.SecondThresholds[level]
		if secondThreshold <= 0 || policy.Thresholds[level] <= 0 {
			continue
		}
		cutoff := now.Add(-secondThreshold)
		targetAlias := strings.TrimSpace(policy.SecondTargets[level])
		channel := strings.TrimSpace(policy.SecondChannels[level])
		if channel == "" {
			channel = "primary"
		}
		rows, err := tx.Query(ctx, `
			WITH candidate AS (
				SELECT id FROM alert
				WHERE tenant_id = $1 AND region_id = $2 AND state = 'ESCALATED'
				  AND escalation_count = 1 AND level = $3
				  AND COALESCE(escalated_at, created_at) <= $4
				ORDER BY COALESCE(escalated_at, created_at), id
				FOR UPDATE SKIP LOCKED LIMIT 100
			), updated AS (
				UPDATE alert AS target SET
					owner = CASE WHEN $6 <> '' THEN $6 ELSE target.owner END,
					escalated_by = 'system', escalated_at = $5,
					escalation_count = target.escalation_count + 1,
					updated_by = 'system', updated_at = $5, version = target.version + 1
				FROM candidate WHERE target.id = candidate.id
				RETURNING target.id
			)
			SELECT `+alertSelectColumns+` FROM (
				SELECT alert.* FROM alert JOIN updated ON alert.id = updated.id
			) AS alert
			ORDER BY alert.created_at, alert.id`, scope.TenantID, scope.RegionID,
			string(level), cutoff, now, targetAlias)
		if err != nil {
			return nil, fmt.Errorf("alerting: escalate overdue alerts second level: %w", err)
		}
		escalatedAlerts := []Alert{}
		for rows.Next() {
			alert, err := scanAlert(rows)
			if err != nil {
				rows.Close()
				return nil, err
			}
			escalatedAlerts = append(escalatedAlerts, alert)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		for _, alert := range escalatedAlerts {
			note := "second-level escalation threshold exceeded"
			if targetAlias != "" {
				note += "; target=" + targetAlias
			}
			event, err := insertAlertEventTx(ctx, tx, scope, alert.ID, EventEscalated,
				StateEscalated, StateEscalated, "system", note, "", now)
			if err != nil {
				return nil, err
			}
			if err := s.enqueueNotificationTx(ctx, tx, scope, alert, event, now, targetAlias, channel); err != nil {
				return nil, err
			}
			results = append(results, AlertEscalation{Alert: alert, Event: event})
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("alerting: commit auto escalation: %w", err)
	}
	return results, nil
}

// ListAlerts 分页查询告警，不返回事件明细。
func (s *PostgresStore) ListAlerts(
	ctx context.Context, scope Scope, filter AlertFilter, paging Paging,
) (AlertPage, error) {
	if paging.Page < 1 || paging.PageSize < 1 || paging.PageSize > 200 {
		return AlertPage{}, invalidInput("分页参数非法")
	}
	if filter.State != "" && !filter.State.Valid() {
		return AlertPage{}, invalidInput("state 非法")
	}
	if filter.Level != "" && !filter.Level.Valid() {
		return AlertPage{}, invalidInput("level 非法")
	}
	if filter.Source != "" && !filter.Source.Valid() {
		return AlertPage{}, invalidInput("source 非法")
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return AlertPage{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	conditions := []string{"tenant_id = $1", "region_id = $2"}
	args := []any{scope.TenantID, scope.RegionID}
	if filter.State != "" {
		args = append(args, string(filter.State))
		conditions = append(conditions, fmt.Sprintf("state = $%d", len(args)))
	}
	if filter.Level != "" {
		args = append(args, string(filter.Level))
		conditions = append(conditions, fmt.Sprintf("level = $%d", len(args)))
	}
	if filter.Source != "" {
		args = append(args, string(filter.Source))
		conditions = append(conditions, fmt.Sprintf("source = $%d", len(args)))
	}
	if len(scope.DeviceGroups) > 0 {
		args = append(args, scope.DeviceGroups)
		conditions = append(conditions, fmt.Sprintf("device_group::text = ANY($%d::text[])", len(args)))
	}
	if explicit := strings.TrimSpace(filter.DeviceGroup); explicit != "" {
		if !scope.AllowsDeviceGroup(explicit) {
			return AlertPage{}, fmt.Errorf("%w: deviceGroup=%s", ErrAlertForbidden, explicit)
		}
		args = append(args, explicit)
		conditions = append(conditions, fmt.Sprintf("device_group = $%d", len(args)))
	}
	where := strings.Join(conditions, " AND ")
	var total int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM alert WHERE `+where, args...).Scan(&total); err != nil {
		return AlertPage{}, fmt.Errorf("alerting: count alerts: %w", err)
	}
	queryArgs := append(append([]any{}, args...), paging.PageSize, (paging.Page-1)*paging.PageSize)
	rows, err := tx.Query(ctx, `SELECT `+alertSelectColumns+` FROM alert WHERE `+where+
		` ORDER BY created_at DESC, alert_id LIMIT $`+fmt.Sprint(len(args)+1)+
		` OFFSET $`+fmt.Sprint(len(args)+2), queryArgs...)
	if err != nil {
		return AlertPage{}, fmt.Errorf("alerting: list alerts: %w", err)
	}
	items := []Alert{}
	for rows.Next() {
		item, err := scanAlert(rows)
		if err != nil {
			rows.Close()
			return AlertPage{}, fmt.Errorf("alerting: scan alert: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return AlertPage{}, err
	}
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
		return AlertPage{}, err
	}
	return AlertPage{Items: items, Page: paging.Page, PageSize: paging.PageSize, Total: total}, nil
}

// GetAlert 返回告警详情与事件列表。
func (s *PostgresStore) GetAlert(ctx context.Context, scope Scope, alertID string) (Alert, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return Alert{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	alert, found, err := getAlertByIDTx(ctx, tx, scope, alertID)
	if err != nil {
		return Alert{}, err
	}
	if !found {
		return Alert{}, fmt.Errorf("%w: %s", ErrAlertNotFound, alertID)
	}
	if !scope.AllowsDeviceGroup(alert.DeviceGroup) {
		return Alert{}, fmt.Errorf("%w: deviceGroup=%s", ErrAlertForbidden, alert.DeviceGroup)
	}
	rows, err := tx.Query(ctx, `SELECT `+alertEventSelectColumns+` FROM alert_event
		WHERE tenant_id = $1 AND region_id = $2 AND alert_id = $3
		ORDER BY occurred_at, seq, id`, scope.TenantID, scope.RegionID, alert.ID)
	if err != nil {
		return Alert{}, fmt.Errorf("alerting: list alert events: %w", err)
	}
	events := []AlertEvent{}
	for rows.Next() {
		event, err := scanAlertEvent(rows)
		if err != nil {
			rows.Close()
			return Alert{}, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Alert{}, err
	}
	rows.Close()
	alert.Events = events
	if err := tx.Commit(ctx); err != nil {
		return Alert{}, err
	}
	return alert, nil
}

// DeliveryFailure 是 outbox 投递失败监控记录。
type DeliveryFailure struct {
	OutboxID  string
	LastError string
	CreatedAt time.Time
}

// ListDeliveryFailures 返回仍待投递且已出现失败记录的 outbox 事件。
func (s *PostgresStore) ListDeliveryFailures(
	ctx context.Context, scope Scope, limit int,
) ([]DeliveryFailure, error) {
	if limit <= 0 || limit > 200 {
		return nil, invalidInput("limit 必须在 1 到 200 之间")
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `
		SELECT id::text, COALESCE(last_error, ''), created_at
		FROM outbox
		WHERE tenant_id = $1 AND region_id = $2 AND published_at IS NULL
		  AND (attempts > 0 OR last_error IS NOT NULL)
		ORDER BY created_at DESC, id LIMIT $3`, scope.TenantID, scope.RegionID, limit)
	if err != nil {
		return nil, fmt.Errorf("alerting: list delivery failures: %w", err)
	}
	defer rows.Close()
	failures := []DeliveryFailure{}
	for rows.Next() {
		var item DeliveryFailure
		if err := rows.Scan(&item.OutboxID, &item.LastError, &item.CreatedAt); err != nil {
			return nil, err
		}
		failures = append(failures, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return failures, nil
}

// ClaimNotification 原子领取一条到期通知任务并增加尝试计数。
func (s *PostgresStore) ClaimNotification(
	ctx context.Context, scope Scope, owner string, lease time.Duration, now time.Time,
) (Notification, bool, error) {
	if owner == "" || lease <= 0 {
		return Notification{}, false, invalidInput("通知领取需要 owner 与正租约")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return Notification{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var notification Notification
	var parentAlertID, title, level, state, message, source, kind string
	var payload []byte
	var alertUUID, regionID, tenantID, channel, eventType string
	err = tx.QueryRow(ctx, `
		WITH candidate AS (
			SELECT id FROM alert_notification
			WHERE tenant_id = $1 AND region_id = $2 AND state = 'PENDING'
			  AND (next_attempt_at IS NULL OR next_attempt_at <= $3)
			  AND (lease_until IS NULL OR lease_until <= $3)
			ORDER BY created_at, id
			FOR UPDATE SKIP LOCKED LIMIT 1
		), claimed AS (
			UPDATE alert_notification AS target SET
				lease_owner = $4, lease_until = $5,
				attempts = target.attempts + 1, updated_at = $3
			FROM candidate WHERE target.id = candidate.id
			RETURNING target.*
		)
		SELECT claimed.id::text, claimed.tenant_id::text, claimed.region_id::text,
		       claimed.alert_id::text, claimed.channel, COALESCE(claimed.target, ''),
		       claimed.attempts, claimed.max_attempts,
		       claimed.payload, parent.alert_id, parent.title, parent.level, parent.state,
		       parent.message, COALESCE(ev.event_type, ''), parent.source, parent.kind
		FROM claimed
		JOIN alert AS parent ON parent.id = claimed.alert_id
		LEFT JOIN alert_event AS ev ON ev.id = claimed.alert_event_id`,
		scope.TenantID, scope.RegionID, now, owner, now.Add(lease)).Scan(
		&notification.ID, &tenantID, &regionID, &alertUUID, &channel, &notification.Target,
		&notification.Attempts, &notification.MaxAttempts, &payload,
		&parentAlertID, &title, &level, &state, &message, &eventType, &source, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return Notification{}, false, nil
	}
	if err != nil {
		return Notification{}, false, fmt.Errorf("alerting: claim notification: %w", err)
	}
	notification.TenantID = tenantID
	notification.RegionID = regionID
	notification.AlertUUID = alertUUID
	notification.AlertID = parentAlertID
	notification.AlertTitle = title
	notification.AlertLevel = Level(level)
	notification.AlertState = State(state)
	notification.AlertMessage = message
	notification.AlertSource = Source(source)
	notification.AlertKind = kind
	notification.EventType = EventType(eventType)
	notification.Channel = channel
	notification.Payload = payload
	if err := tx.Commit(ctx); err != nil {
		return Notification{}, false, fmt.Errorf("alerting: commit claim notification: %w", err)
	}
	return notification, true, nil
}

// DeferNotification 在维护窗口内释放已领取的通知并延后到窗口结束；不消耗重试次数。
func (s *PostgresStore) DeferNotification(
	ctx context.Context,
	scope Scope,
	notificationID string,
	until time.Time,
	window string,
	now time.Time,
) (bool, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()
	until = until.UTC()
	if until.Before(now) {
		until = now
	}
	window = strings.TrimSpace(window)
	if window == "" {
		window = "maintenance"
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE alert_notification SET state = 'PENDING',
			attempts = GREATEST(attempts - 1, 0),
			next_attempt_at = $3::timestamptz,
			lease_owner = NULL, lease_until = NULL,
			payload = CASE WHEN payload IS NULL THEN NULL
				ELSE jsonb_set(payload, '{maintenance_window}', to_jsonb($4::text), true) END,
			updated_at = $5::timestamptz
		WHERE tenant_id = $1 AND region_id = $2 AND id = $6 AND state = 'PENDING'`,
		scope.TenantID, scope.RegionID, until, window, now, notificationID)
	if err != nil {
		return false, fmt.Errorf("alerting: defer notification: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, ErrNotificationLease
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("alerting: commit deferred notification: %w", err)
	}
	return true, nil
}

func (s *PostgresStore) MarkNotificationSent(
	ctx context.Context, scope Scope, notificationID string, now time.Time,
) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE alert_notification SET state = 'SENT', sent_at = $3,
			lease_owner = NULL, lease_until = NULL, last_error = NULL, updated_at = $3
		WHERE tenant_id = $1 AND region_id = $2 AND id = $4 AND state = 'PENDING'`,
		scope.TenantID, scope.RegionID, now, notificationID)
	if err != nil {
		return fmt.Errorf("alerting: mark notification sent: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotificationLease
	}
	return tx.Commit(ctx)
}

// MarkNotificationFailed 记录失败并按尝试次数决定重试或终结；返回是否已达最大次数。
func (s *PostgresStore) MarkNotificationFailed(
	ctx context.Context, scope Scope, notificationID, failure string,
	backoff time.Duration, now time.Time,
) (bool, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()
	if len(failure) > 500 {
		failure = failure[:500]
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var final bool
	var attempts, maxAttempts int
	err = tx.QueryRow(ctx, `
		UPDATE alert_notification SET
			state = CASE WHEN attempts >= max_attempts THEN 'FAILED' ELSE 'PENDING' END,
			next_attempt_at = CASE WHEN attempts >= max_attempts THEN NULL ELSE $4::timestamptz END,
			lease_owner = NULL, lease_until = NULL,
			last_error = $3, updated_at = $5::timestamptz
		WHERE tenant_id = $1 AND region_id = $2 AND id = $6 AND state = 'PENDING'
		RETURNING attempts, max_attempts, state = 'FAILED'`,
		scope.TenantID, scope.RegionID, failure, now.Add(backoff), now, notificationID).
		Scan(&attempts, &maxAttempts, &final)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotificationLease
	}
	if err != nil {
		return false, fmt.Errorf("alerting: mark notification failed: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("alerting: commit notification failure: %w", err)
	}
	return final, nil
}
