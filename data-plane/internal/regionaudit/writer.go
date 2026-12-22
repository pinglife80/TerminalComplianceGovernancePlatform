// Package regionaudit 追加区域审计哈希链记录，供处置与告警等上下文复用。
// 哈希算法与 query 包校验公式保持一致：SHA256(prev_hash + canonical(record))。
package regionaudit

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

// Scope 是审计写入的租户与区域作用域。
type Scope struct {
	TenantID string
	RegionID string
}

// Entry 是一条待追加的区域审计记录；链域固定为 region:<region_id>。
type Entry struct {
	Scope      Scope
	Actor      string
	Action     string
	Resource   string
	Before     []byte
	After      []byte
	Result     string
	TraceID    string
	OccurredAt time.Time
	Dedupe     func(context.Context, pgx.Tx) (bool, error)
}

// Writer 在短事务内串行追加同一租户/链域的审计记录。
type Writer struct {
	pool *pgxpool.Pool
}

func NewWriter(pool *pgxpool.Pool) *Writer {
	return &Writer{pool: pool}
}

// Append 写入审计记录；Dedupe 返回 true 时幂等跳过，不产生新记录。
func (w *Writer) Append(ctx context.Context, entry Entry) error {
	if w == nil || w.pool == nil {
		return errors.New("regionaudit: writer requires a pool")
	}
	if entry.Scope.TenantID == "" || entry.Scope.RegionID == "" {
		return errors.New("regionaudit: tenant and region scope required")
	}
	chainScope := "region:" + entry.Scope.RegionID
	occurredAt := entry.OccurredAt.UTC().Truncate(time.Microsecond)
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC().Truncate(time.Microsecond)
	}
	tx, err := w.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("regionaudit: begin audit: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, entry.Scope.TenantID, entry.Scope.RegionID); err != nil {
		return fmt.Errorf("regionaudit: set tenant and region scope: %w", err)
	}
	// 链内追加与重复检查必须在同一数据库锁内，覆盖空链的并发首写。
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		entry.Scope.TenantID+":"+chainScope); err != nil {
		return fmt.Errorf("regionaudit: lock audit chain: %w", err)
	}
	if entry.Dedupe != nil {
		exists, err := entry.Dedupe(ctx, tx)
		if err != nil {
			return fmt.Errorf("regionaudit: check audit dedupe: %w", err)
		}
		if exists {
			return tx.Commit(ctx)
		}
	}
	var previousHash []byte
	var sequence int64
	err = tx.QueryRow(ctx, `SELECT seq_no, hash FROM audit_record
		WHERE tenant_id = $1 AND chain_scope = $2 ORDER BY seq_no DESC LIMIT 1`,
		entry.Scope.TenantID, chainScope).Scan(&sequence, &previousHash)
	if errors.Is(err, pgx.ErrNoRows) {
		sequence = 0
		previousHash = make([]byte, sha256.Size)
	} else if err != nil {
		return fmt.Errorf("regionaudit: read audit chain tail: %w", err)
	}
	sequence++
	digest, err := Hash(previousHash, entry, chainScope, sequence, occurredAt)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_record (
			tenant_id, region_id, chain_scope, seq_no, actor, action, resource,
			before_state, after_state, result, trace_id, prev_hash, hash, occurred_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), $12, $13, $14)`,
		entry.Scope.TenantID, entry.Scope.RegionID, chainScope, sequence,
		entry.Actor, entry.Action, entry.Resource, entry.Before, entry.After,
		entry.Result, entry.TraceID, previousHash, digest, occurredAt); err != nil {
		return fmt.Errorf("regionaudit: append audit: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("regionaudit: commit audit: %w", err)
	}
	return nil
}

// Exists 检查同链域内指定资源与动作的审计记录是否已存在，用于幂等写入。
func Exists(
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

// Hash 计算与 query.VerifyAuditChain 一致的审计记录哈希。
func Hash(
	previous []byte,
	entry Entry,
	chainScope string,
	sequence int64,
	occurredAt time.Time,
) ([]byte, error) {
	canonicalBefore, err := canonicalJSON(entry.Before)
	if err != nil {
		return nil, fmt.Errorf("regionaudit: canonicalize audit before state: %w", err)
	}
	canonicalAfter, err := canonicalJSON(entry.After)
	if err != nil {
		return nil, fmt.Errorf("regionaudit: canonicalize audit after state: %w", err)
	}
	digest := sha256.New()
	_, _ = digest.Write(previous)
	for _, part := range [][]byte{
		[]byte(entry.Scope.TenantID), []byte(entry.Scope.RegionID), []byte(chainScope),
		[]byte(fmt.Sprintf("%d", sequence)), []byte(entry.Actor), []byte(entry.Action),
		[]byte(entry.Resource), canonicalBefore, canonicalAfter, []byte(entry.Result),
		[]byte(entry.TraceID), []byte(occurredAt.UTC().Format(time.RFC3339Nano)),
	} {
		writePart(digest, part)
	}
	return digest.Sum(nil), nil
}

func canonicalJSON(raw []byte) ([]byte, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	return json.Marshal(decoded)
}

func writePart(digest hash.Hash, value []byte) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(value)))
	_, _ = digest.Write(size[:])
	_, _ = digest.Write(value)
}
