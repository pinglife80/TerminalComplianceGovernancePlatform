package auditarchive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func latestPurgeCheckpointTx(
	ctx context.Context, tx pgx.Tx, scope Scope, chainScope string,
) (int64, string, error) {
	var seq int64
	var hash string
	err := tx.QueryRow(ctx, `SELECT hot_checkpoint_seq, COALESCE(hot_checkpoint_hash, '')
		FROM audit_archive_deletion_proof
		WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3 AND hot_checkpoint_seq > 0
		ORDER BY hot_checkpoint_seq DESC, executed_at DESC
		LIMIT 1`,
		scope.TenantID, scope.RegionID, chainScope).Scan(&seq, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", nil
	}
	if err != nil {
		return 0, "", fmt.Errorf("auditarchive: latest purge checkpoint: %w", err)
	}
	return seq, strings.ToLower(strings.TrimSpace(hash)), nil
}

// LatestPurgeCheckpoint 返回当前区域最后一个已审批删除的热链序号检查点。
func (r *PostgresRepository) LatestPurgeCheckpoint(
	ctx context.Context, scope Scope,
) (int64, string, error) {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	seq, hash, err := latestPurgeCheckpointTx(ctx, tx, scope, "region:"+scope.RegionID)
	if err != nil {
		return 0, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, "", err
	}
	return seq, hash, nil
}

// ListExpiredArchives 返回到期且尚未删除的归档清单。
func (r *PostgresRepository) ListExpiredArchives(
	ctx context.Context, scope Scope, now time.Time,
) ([]Manifest, error) {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT `+manifestColumns+`
		FROM audit_archive_index
		WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3
			AND deleted_at IS NULL AND delete_after <= $4
		ORDER BY from_seq`,
		scope.TenantID, scope.RegionID, "region:"+scope.RegionID, now)
	if err != nil {
		return nil, fmt.Errorf("auditarchive: list expired archives: %w", err)
	}
	defer rows.Close()
	manifests := []Manifest{}
	for rows.Next() {
		manifest, scanErr := scanManifest(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		manifests = append(manifests, *manifest)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return manifests, nil
}

// PlanHotPurge 计算可安全删除的过期热数据连续前缀：
// 仅清理已归档覆盖且发生时间早于热保留期的链首连续前缀，避免破坏链连续性。
func (r *PostgresRepository) PlanHotPurge(
	ctx context.Context, scope Scope, cutoff time.Time, maxArchivedSeq int64,
) (HotPurge, error) {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return HotPurge{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	chainScope := "region:" + scope.RegionID
	checkpointSeq, _, err := latestPurgeCheckpointTx(ctx, tx, scope, chainScope)
	if err != nil {
		return HotPurge{}, err
	}
	if maxArchivedSeq <= 0 || maxArchivedSeq <= checkpointSeq {
		return HotPurge{}, nil
	}
	var firstNonExpired int64
	err = tx.QueryRow(ctx, `SELECT seq_no FROM audit_record
		WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3
			AND seq_no <= $4 AND occurred_at > $5
		ORDER BY seq_no LIMIT 1`,
		scope.TenantID, scope.RegionID, chainScope, maxArchivedSeq, cutoff).Scan(&firstNonExpired)
	limitSeq := maxArchivedSeq
	if err == nil && firstNonExpired > 0 {
		limitSeq = firstNonExpired - 1
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return HotPurge{}, fmt.Errorf("auditarchive: plan hot purge boundary: %w", err)
	}
	if limitSeq <= checkpointSeq {
		return HotPurge{}, nil
	}
	var minSeq, maxSeq int64
	var count int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MIN(seq_no), 0), COALESCE(MAX(seq_no), 0), COUNT(*)
		FROM audit_record
		WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3 AND seq_no <= $4`,
		scope.TenantID, scope.RegionID, chainScope, limitSeq).Scan(&minSeq, &maxSeq, &count); err != nil {
		return HotPurge{}, fmt.Errorf("auditarchive: plan hot purge stats: %w", err)
	}
	if count == 0 || maxSeq <= checkpointSeq {
		return HotPurge{}, nil
	}
	var checkpointHash string
	if err := tx.QueryRow(ctx, `SELECT encode(hash, 'hex') FROM audit_record
		WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3 AND seq_no = $4`,
		scope.TenantID, scope.RegionID, chainScope, maxSeq).Scan(&checkpointHash); err != nil {
		return HotPurge{}, fmt.Errorf("auditarchive: plan hot purge checkpoint: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return HotPurge{}, err
	}
	return HotPurge{
		FromSeq:        minSeq,
		ToSeq:          maxSeq,
		DeletedCount:   count,
		CheckpointSeq:  maxSeq,
		CheckpointHash: strings.ToLower(checkpointHash),
	}, nil
}

// ApplyDeletion 在同一事务内删除过期热数据前缀、标记归档已删除并写入删除证明索引。
// 事务前再次核对热数据计数与检查点哈希，防止并发追加导致计划漂移。
func (r *PostgresRepository) ApplyDeletion(
	ctx context.Context,
	scope Scope,
	proof DeletionProof,
	proofObjectKey string,
	proofChecksum string,
	archives []Manifest,
	plan HotPurge,
) error {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	chainScope := "region:" + scope.RegionID
	if plan.DeletedCount > 0 {
		var minSeq, maxSeq int64
		var count int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MIN(seq_no), 0), COALESCE(MAX(seq_no), 0), COUNT(*)
			FROM audit_record
			WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3 AND seq_no <= $4`,
			scope.TenantID, scope.RegionID, chainScope, plan.ToSeq).Scan(&minSeq, &maxSeq, &count); err != nil {
			return fmt.Errorf("auditarchive: verify hot purge plan: %w", err)
		}
		if count != plan.DeletedCount || minSeq != plan.FromSeq || maxSeq != plan.CheckpointSeq {
			return fmt.Errorf("%w: 热数据删除计划已变化", ErrChainInvalid)
		}
		var actualHash string
		if err := tx.QueryRow(ctx, `SELECT encode(hash, 'hex') FROM audit_record
			WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3 AND seq_no = $4`,
			scope.TenantID, scope.RegionID, chainScope, maxSeq).Scan(&actualHash); err != nil {
			return fmt.Errorf("auditarchive: verify hot purge checkpoint: %w", err)
		}
		if !strings.EqualFold(actualHash, plan.CheckpointHash) {
			return fmt.Errorf("%w: 热数据删除检查点哈希不一致", ErrChainInvalid)
		}
		result, err := tx.Exec(ctx, `DELETE FROM audit_record
			WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3 AND seq_no <= $4`,
			scope.TenantID, scope.RegionID, chainScope, plan.ToSeq)
		if err != nil {
			return fmt.Errorf("auditarchive: purge expired hot records: %w", err)
		}
		if result.RowsAffected() != int64(plan.DeletedCount) {
			return fmt.Errorf("%w: 热数据删除行数不一致", ErrChainInvalid)
		}
	}
	if len(archives) > 0 {
		ids := make([]string, 0, len(archives))
		for _, manifest := range archives {
			ids = append(ids, manifest.ArchiveID)
		}
		result, err := tx.Exec(ctx, `UPDATE audit_archive_index
			SET deleted_at = $4, deletion_proof_id = $5
			WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3
				AND archive_id = ANY($6::text[]) AND deleted_at IS NULL`,
			scope.TenantID, scope.RegionID, chainScope, proof.ExecutedAt, proof.ProofID, ids)
		if err != nil {
			return fmt.Errorf("auditarchive: mark archives deleted: %w", err)
		}
		if result.RowsAffected() != int64(len(archives)) {
			return fmt.Errorf("%w: 归档删除状态与计划不一致", ErrChainInvalid)
		}
	}
	deletedArchives, err := json.Marshal(proof.DeletedArchives)
	if err != nil {
		return fmt.Errorf("auditarchive: encode deleted archives: %w", err)
	}
	anchorSnapshots, err := json.Marshal(proof.AnchorSnapshots)
	if err != nil {
		return fmt.Errorf("auditarchive: encode anchor snapshots: %w", err)
	}
	var checkpointHash any
	if plan.CheckpointHash != "" {
		checkpointHash = plan.CheckpointHash
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_archive_deletion_proof (
		proof_id, tenant_id, region_id, chain_scope, approval_id, purpose, actor,
		proof_object_key, proof_checksum, deleted_archive_count, deleted_archives,
		hot_from_seq, hot_to_seq, hot_deleted_count, hot_checkpoint_seq, hot_checkpoint_hash,
		anchor_snapshots, executed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
		proof.ProofID, scope.TenantID, scope.RegionID, chainScope, proof.ApprovalID, proof.Purpose,
		proof.Actor, proofObjectKey, proofChecksum, len(proof.DeletedArchives), deletedArchives,
		plan.FromSeq, plan.ToSeq, plan.DeletedCount, plan.CheckpointSeq, checkpointHash,
		anchorSnapshots, proof.ExecutedAt); err != nil {
		return fmt.Errorf("auditarchive: insert deletion proof: %w", err)
	}
	return tx.Commit(ctx)
}

// ListDeletionProofs 返回当前区域删除证明索引。
func (r *PostgresRepository) ListDeletionProofs(
	ctx context.Context, scope Scope,
) ([]DeletionProofRecord, error) {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT proof_id, tenant_id::text, region_id::text, chain_scope,
		approval_id, purpose, actor, proof_object_key, proof_checksum,
		deleted_archives, hot_from_seq, hot_to_seq, hot_deleted_count, hot_checkpoint_seq,
		COALESCE(hot_checkpoint_hash, ''), anchor_snapshots, executed_at
		FROM audit_archive_deletion_proof
		WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3
		ORDER BY executed_at DESC, proof_id DESC`,
		scope.TenantID, scope.RegionID, "region:"+scope.RegionID)
	if err != nil {
		return nil, fmt.Errorf("auditarchive: list deletion proofs: %w", err)
	}
	defer rows.Close()
	records := []DeletionProofRecord{}
	for rows.Next() {
		var record DeletionProofRecord
		var deletedArchives, anchorSnapshots []byte
		if err := rows.Scan(
			&record.ProofID, &record.TenantID, &record.RegionID, &record.ChainScope,
			&record.ApprovalID, &record.Purpose, &record.Actor, &record.ObjectKey, &record.ObjectChecksum,
			&deletedArchives, &record.HotPurge.FromSeq, &record.HotPurge.ToSeq,
			&record.HotPurge.DeletedCount, &record.HotPurge.CheckpointSeq,
			&record.HotPurge.CheckpointHash, &anchorSnapshots, &record.ExecutedAt,
		); err != nil {
			return nil, fmt.Errorf("auditarchive: scan deletion proof: %w", err)
		}
		record.HotPurge.CheckpointHash = strings.ToLower(record.HotPurge.CheckpointHash)
		if err := json.Unmarshal(deletedArchives, &record.DeletedArchives); err != nil {
			return nil, fmt.Errorf("auditarchive: decode deletion archives: %w", err)
		}
		if err := json.Unmarshal(anchorSnapshots, &record.AnchorSnapshots); err != nil {
			return nil, fmt.Errorf("auditarchive: decode deletion anchors: %w", err)
		}
		if record.DeletedArchives == nil {
			record.DeletedArchives = []DeletedArchive{}
		}
		if record.AnchorSnapshots == nil {
			record.AnchorSnapshots = []AnchorSnapshot{}
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return records, nil
}
