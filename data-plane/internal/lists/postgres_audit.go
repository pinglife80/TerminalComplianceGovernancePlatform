package lists

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

// PostgresAuditLog 将名单变更审计接入区域 audit_record 哈希链。
//
// 设计依据：系统设计 §5.6、§8.3；STD-DATA-001 §9（名单变更必须审计且哈希链可校验）。
// 写入复用 regionaudit.Writer（链域固定 region:<region_id>，与处置/告警/准入共用区域链），
// 读取与校验按租户/区域 RLS 会话上下文过滤，详情只记录计数、ID、状态等元数据，禁止明文/密钥。
type PostgresAuditLog struct {
	pool   *pgxpool.Pool
	writer *regionaudit.Writer
	now    func() time.Time
	idGen  func(prefix string) string
}

// NewPostgresAuditLog 创建区域审计链支持的名单审计日志。
func NewPostgresAuditLog(pool *pgxpool.Pool) *PostgresAuditLog {
	return &PostgresAuditLog{
		pool:   pool,
		writer: regionaudit.NewWriter(pool),
		now:    time.Now,
		idGen:  randomID,
	}
}

type listAuditPayload struct {
	ID         string         `json:"id"`
	ChainScope string         `json:"chainScope"`
	Reason     string         `json:"reason,omitempty"`
	Detail     map[string]any `json:"detail,omitempty"`
}

// Append 追加名单审计记录到区域哈希链。
func (l *PostgresAuditLog) Append(ctx context.Context, event AuditEvent) (AuditEvent, error) {
	if l == nil || l.pool == nil {
		return AuditEvent{}, fmt.Errorf("%w: 审计日志缺少数据库连接", ErrValidation)
	}
	scope := Scope{TenantID: event.TenantID, RegionID: event.RegionID}
	if !scope.Valid() {
		return AuditEvent{}, fmt.Errorf("%w: 审计缺少租户或区域", ErrValidation)
	}
	if strings.TrimSpace(event.Action) == "" || strings.TrimSpace(event.Resource) == "" {
		return AuditEvent{}, fmt.Errorf("%w: 审计缺少 action 或 resource", ErrValidation)
	}
	result := strings.ToUpper(strings.TrimSpace(event.Result))
	if result == "" {
		result = "SUCCESS"
	}
	if result != "SUCCESS" && result != "FAILURE" && result != "DENIED" {
		return AuditEvent{}, fmt.Errorf("%w: 审计结果必须为 SUCCESS、FAILURE 或 DENIED", ErrValidation)
	}
	if event.ID == "" {
		event.ID = l.idGen("aud")
	}
	if event.Detail != nil {
		detail := make(map[string]any, len(event.Detail))
		for key, value := range event.Detail {
			detail[key] = value
		}
		event.Detail = detail
	}
	occurredAt := event.OccurredAt.UTC().Truncate(time.Microsecond)
	if event.OccurredAt.IsZero() {
		now := time.Now
		if l.now != nil {
			now = l.now
		}
		occurredAt = now().UTC().Truncate(time.Microsecond)
	}
	chainScope := "region:" + event.RegionID
	payload, err := json.Marshal(listAuditPayload{
		ID: event.ID, ChainScope: chainScope, Reason: event.Reason, Detail: event.Detail,
	})
	if err != nil {
		return AuditEvent{}, fmt.Errorf("lists: encode audit payload: %w", err)
	}
	if err := l.writer.Append(ctx, regionaudit.Entry{
		Scope:      regionaudit.Scope{TenantID: event.TenantID, RegionID: event.RegionID},
		Actor:      event.Actor,
		Action:     event.Action,
		Resource:   event.Resource,
		After:      payload,
		Result:     result,
		OccurredAt: occurredAt,
	}); err != nil {
		return AuditEvent{}, err
	}
	event.ChainScope = chainScope
	event.Result = result
	event.OccurredAt = occurredAt
	return event, nil
}

// List 按资源返回区域链中名单相关审计事件（action 前缀 list.）；resource 为空时返回全部名单事件。
func (l *PostgresAuditLog) List(ctx context.Context, scope Scope, resource string) ([]AuditEvent, error) {
	if l == nil || l.pool == nil || !scope.Valid() {
		return []AuditEvent{}, nil
	}
	tx, err := l.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("lists: begin audit list: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return nil, fmt.Errorf("lists: set audit scope: %w", err)
	}
	query := `SELECT chain_scope, seq_no, actor, action, resource, after_state,
		result, prev_hash, hash, occurred_at FROM audit_record
		WHERE tenant_id = $1 AND region_id = $2 AND action LIKE 'list.%'`
	args := []any{scope.TenantID, scope.RegionID}
	if strings.TrimSpace(resource) != "" {
		query += ` AND resource = $3`
		args = append(args, resource)
	}
	query += ` ORDER BY seq_no ASC`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("lists: query audit events: %w", err)
	}
	defer rows.Close()
	events := make([]AuditEvent, 0)
	for rows.Next() {
		var (
			chainScope string
			sequence   int64
			actor      string
			action     string
			eventRes   string
			afterState []byte
			result     string
			prevHash   []byte
			hash       []byte
			occurredAt time.Time
			payload    listAuditPayload
		)
		if err := rows.Scan(&chainScope, &sequence, &actor, &action, &eventRes, &afterState,
			&result, &prevHash, &hash, &occurredAt); err != nil {
			return nil, fmt.Errorf("lists: scan audit event: %w", err)
		}
		if len(afterState) > 0 {
			if err := json.Unmarshal(afterState, &payload); err != nil {
				return nil, fmt.Errorf("lists: decode audit payload: %w", err)
			}
		}
		eventID := payload.ID
		if eventID == "" {
			eventID = fmt.Sprintf("audit-%d", sequence)
		}
		events = append(events, AuditEvent{
			ID: eventID, TenantID: scope.TenantID, RegionID: scope.RegionID,
			ChainScope: chainScope, Sequence: sequence, Actor: actor, Action: action,
			Resource: eventRes, Result: result, Reason: payload.Reason, Detail: payload.Detail,
			OccurredAt: occurredAt.UTC(), PreviousHash: hex.EncodeToString(prevHash),
			Hash: hex.EncodeToString(hash),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lists: iterate audit events: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("lists: commit audit list: %w", err)
	}
	return events, nil
}

// Verify 按区域链域重算哈希并校验序号、前序哈希与内容完整性。
func (l *PostgresAuditLog) Verify(ctx context.Context, scope Scope) (AuditVerification, error) {
	verification := AuditVerification{
		Valid:      true,
		ChainScope: "region:" + scope.RegionID,
		RootHash:   strings.Repeat("0", sha256.Size*2),
		Problems:   []string{},
	}
	if l == nil || l.pool == nil || !scope.Valid() {
		return verification, nil
	}
	tx, err := l.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return AuditVerification{}, fmt.Errorf("lists: begin audit verify: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return AuditVerification{}, fmt.Errorf("lists: set audit verify scope: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT tenant_id::text, region_id::text, chain_scope, seq_no,
		actor, action, resource, before_state, after_state, result, COALESCE(trace_id, ''),
		prev_hash, hash, occurred_at FROM audit_record
		WHERE tenant_id = $1 AND region_id = $2 ORDER BY seq_no ASC`,
		scope.TenantID, scope.RegionID)
	if err != nil {
		return AuditVerification{}, fmt.Errorf("lists: query audit chain: %w", err)
	}
	defer rows.Close()
	previousHash := make([]byte, sha256.Size)
	expectedSequence := int64(1)
	for rows.Next() {
		var (
			tenantID, regionID string
			chainScope         string
			sequence           int64
			actor, action      string
			resource           string
			beforeState        []byte
			afterState         []byte
			result             string
			traceID            string
			prevHash           []byte
			hash               []byte
			occurredAt         time.Time
		)
		if err := rows.Scan(&tenantID, &regionID, &chainScope, &sequence, &actor, &action,
			&resource, &beforeState, &afterState, &result, &traceID, &prevHash, &hash,
			&occurredAt); err != nil {
			return AuditVerification{}, fmt.Errorf("lists: scan audit chain: %w", err)
		}
		verification.Length++
		if chainScope != verification.ChainScope {
			verification.Problems = append(verification.Problems,
				fmt.Sprintf("chain_scope 不一致: seq=%d scope=%s", sequence, chainScope))
		}
		if sequence != expectedSequence {
			verification.Problems = append(verification.Problems,
				fmt.Sprintf("seq_no 不连续: 期望 %d, 实际 %d", expectedSequence, sequence))
		}
		if !bytes.Equal(prevHash, previousHash) {
			verification.Problems = append(verification.Problems,
				fmt.Sprintf("prev_hash 断裂: seq=%d", sequence))
		}
		computed, hashErr := regionaudit.Hash(previousHash, regionaudit.Entry{
			Scope:      regionaudit.Scope{TenantID: tenantID, RegionID: regionID},
			Actor:      actor,
			Action:     action,
			Resource:   resource,
			Before:     beforeState,
			After:      afterState,
			Result:     result,
			TraceID:    traceID,
			OccurredAt: occurredAt,
		}, chainScope, sequence, occurredAt)
		if hashErr != nil {
			verification.Problems = append(verification.Problems,
				fmt.Sprintf("状态 JSON 非法: seq=%d %v", sequence, hashErr))
		} else if !bytes.Equal(computed, hash) {
			verification.Problems = append(verification.Problems,
				fmt.Sprintf("hash 不匹配: seq=%d", sequence))
		}
		previousHash = hash
		verification.RootHash = hex.EncodeToString(hash)
		expectedSequence = sequence + 1
	}
	if err := rows.Err(); err != nil {
		return AuditVerification{}, fmt.Errorf("lists: iterate audit chain: %w", err)
	}
	verification.Valid = len(verification.Problems) == 0
	if err := tx.Commit(ctx); err != nil {
		return AuditVerification{}, fmt.Errorf("lists: commit audit verify: %w", err)
	}
	return verification, nil
}
