package enforcement

import (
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

// PostgresAuditWriter 将处置终态追加到数据面 V5 区域审计哈希链。
type PostgresAuditWriter struct {
	pool *pgxpool.Pool
}

func NewPostgresAuditWriter(pool *pgxpool.Pool) *PostgresAuditWriter {
	return &PostgresAuditWriter{pool: pool}
}

func (w *PostgresAuditWriter) RecordCommand(ctx context.Context, command Command) error {
	if w == nil || w.pool == nil {
		return errors.New("enforcement: postgres audit writer requires a pool")
	}
	if !command.State.Terminal() {
		return errors.New("enforcement: only terminal commands can be audited")
	}
	action := command.Action
	chainScope := "region:" + action.RegionID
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

	tx, err := w.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("enforcement: begin command audit: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setCommandScope(ctx, tx, CommandScope{TenantID: action.TenantID, RegionID: action.RegionID}); err != nil {
		return err
	}
	// 链内追加与重复检查必须在同一数据库锁内，覆盖空链的并发首写。
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		action.TenantID+":"+chainScope); err != nil {
		return fmt.Errorf("enforcement: lock audit chain: %w", err)
	}
	var existing int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM audit_record
		WHERE tenant_id = $1 AND chain_scope = $2 AND resource = $3 AND action = 'command.completed'`,
		action.TenantID, chainScope, action.CommandID).Scan(&existing); err != nil {
		return fmt.Errorf("enforcement: check command audit: %w", err)
	}
	if existing > 0 {
		return tx.Commit(ctx)
	}

	var previousHash []byte
	var sequence int64
	err = tx.QueryRow(ctx, `SELECT seq_no, hash FROM audit_record
		WHERE tenant_id = $1 AND chain_scope = $2 ORDER BY seq_no DESC LIMIT 1`,
		action.TenantID, chainScope).Scan(&sequence, &previousHash)
	if errors.Is(err, pgx.ErrNoRows) {
		sequence = 0
		previousHash = make([]byte, sha256.Size)
	} else if err != nil {
		return fmt.Errorf("enforcement: read audit chain tail: %w", err)
	}
	sequence++
	digest := commandAuditHash(previousHash, command, chainScope, sequence,
		before, after, auditResult, occurredAt)
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_record (
			tenant_id, region_id, chain_scope, seq_no, actor, action, resource,
			before_state, after_state, result, trace_id, prev_hash, hash, occurred_at
		) VALUES ($1, $2, $3, $4, 'result-consumer', 'command.completed', $5,
			$6, $7, $8, NULLIF($9, ''), $10, $11, $12)`,
		action.TenantID, action.RegionID, chainScope, sequence, action.CommandID,
		before, after, auditResult, action.TraceID, previousHash, digest, occurredAt); err != nil {
		return fmt.Errorf("enforcement: append command audit: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("enforcement: commit command audit: %w", err)
	}
	return nil
}

func commandAuditHash(previous []byte, command Command, chainScope string, sequence int64,
	before, after []byte, result string, occurredAt time.Time) []byte {
	digest := sha256.New()
	_, _ = digest.Write(previous)
	action := command.Action
	for _, part := range [][]byte{
		[]byte(action.TenantID), []byte(action.RegionID), []byte(chainScope),
		[]byte(fmt.Sprintf("%d", sequence)), []byte("result-consumer"), []byte("command.completed"),
		[]byte(action.CommandID), before, after, []byte(result), []byte(action.TraceID),
		[]byte(occurredAt.UTC().Format(time.RFC3339Nano)),
	} {
		writeAuditPart(digest, part)
	}
	return digest.Sum(nil)
}

func writeAuditPart(digest hash.Hash, value []byte) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(value)))
	_, _ = digest.Write(size[:])
	_, _ = digest.Write(value)
}
