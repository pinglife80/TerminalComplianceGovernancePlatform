package auditarchive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRepository 使用区域 PostgreSQL 读写审计热链、归档索引与锚点索引。
// 所有事务都先设置 tcgp.tenant_id / tcgp.region_id，由 RLS 强制数据域隔离。
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) begin(ctx context.Context, scope Scope) (pgx.Tx, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("auditarchive: begin transaction: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("auditarchive: set tenant and region scope: %w", err)
	}
	return tx, nil
}

func (r *PostgresRepository) ListArchiveCandidates(
	ctx context.Context, scope Scope, before time.Time, afterSeq int64, limit int,
) ([]Record, error) {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT id::text, tenant_id::text, region_id::text, chain_scope, seq_no,
		actor, action, resource, before_state, after_state, result, COALESCE(trace_id, ''),
		encode(prev_hash, 'hex'), encode(hash, 'hex'), occurred_at
		FROM audit_record
		WHERE tenant_id = $1 AND region_id = $2 AND seq_no > $3 AND occurred_at <= $4
		ORDER BY seq_no LIMIT $5`,
		scope.TenantID, scope.RegionID, afterSeq, before, limit)
	if err != nil {
		return nil, fmt.Errorf("auditarchive: list archive candidates: %w", err)
	}
	defer rows.Close()
	records := []Record{}
	for rows.Next() {
		record, err := scanRecord(rows)
		if err != nil {
			return nil, err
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

func scanRecord(rows pgx.Rows) (Record, error) {
	var record Record
	var before, after []byte
	if err := rows.Scan(
		&record.ID, &record.TenantID, &record.RegionID, &record.ChainScope, &record.Sequence,
		&record.Actor, &record.Action, &record.Resource, &before, &after, &record.Result,
		&record.TraceID, &record.PreviousHash, &record.Hash, &record.OccurredAt,
	); err != nil {
		return Record{}, fmt.Errorf("auditarchive: scan audit record: %w", err)
	}
	record.BeforeState = string(before)
	record.AfterState = string(after)
	return record, nil
}

func (r *PostgresRepository) LastArchivedSequence(ctx context.Context, scope Scope) (int64, error) {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var seq int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(to_seq), 0) FROM audit_archive_index
		WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3`,
		scope.TenantID, scope.RegionID, "region:"+scope.RegionID).Scan(&seq); err != nil {
		return 0, fmt.Errorf("auditarchive: last archived sequence: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return seq, nil
}

const manifestColumns = `archive_id, tenant_id::text, region_id::text, chain_scope,
	to_char(archive_date, 'YYYY-MM-DD'), from_seq, to_seq, record_count, prev_hash, root_hash,
	object_key, object_checksum, object_size, format, hot_retention_days, retention_years,
	delete_after, watermark, archived_at, deleted_at, COALESCE(deletion_proof_id, '')`

func scanManifest(row pgx.Row) (*Manifest, error) {
	var manifest Manifest
	err := row.Scan(
		&manifest.ArchiveID, &manifest.TenantID, &manifest.RegionID, &manifest.ChainScope,
		&manifest.ArchiveDate, &manifest.FromSeq, &manifest.ToSeq, &manifest.RecordCount,
		&manifest.PrevHash, &manifest.RootHash, &manifest.ObjectKey, &manifest.ObjectChecksum,
		&manifest.ObjectSize, &manifest.Format, &manifest.HotRetentionDays, &manifest.RetentionYears,
		&manifest.DeleteAfter, &manifest.Watermark, &manifest.ArchivedAt,
		&manifest.DeletedAt, &manifest.DeletionProofID,
	)
	if err != nil {
		return nil, err
	}
	return &manifest, nil
}

func (r *PostgresRepository) FindArchive(
	ctx context.Context, scope Scope, fromSeq, toSeq int64,
) (*Manifest, error) {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	manifest, err := scanManifest(tx.QueryRow(ctx, `SELECT `+manifestColumns+`
		FROM audit_archive_index
		WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3 AND from_seq = $4 AND to_seq = $5`,
		scope.TenantID, scope.RegionID, "region:"+scope.RegionID, fromSeq, toSeq))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("auditarchive: find archive: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return manifest, nil
}

func (r *PostgresRepository) InsertArchive(ctx context.Context, manifest Manifest) error {
	tx, err := r.begin(ctx, scopeOfManifest(manifest))
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	archiveDate, err := time.Parse("2006-01-02", manifest.ArchiveDate)
	if err != nil {
		return fmt.Errorf("auditarchive: invalid archive date: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_archive_index (
		archive_id, tenant_id, region_id, chain_scope, archive_date, from_seq, to_seq,
		record_count, prev_hash, root_hash, object_key, object_checksum, object_size,
		format, hot_retention_days, retention_years, delete_after, watermark, archived_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)`,
		manifest.ArchiveID, manifest.TenantID, manifest.RegionID, manifest.ChainScope, archiveDate,
		manifest.FromSeq, manifest.ToSeq, manifest.RecordCount, manifest.PrevHash, manifest.RootHash,
		manifest.ObjectKey, manifest.ObjectChecksum, manifest.ObjectSize, manifest.Format,
		manifest.HotRetentionDays, manifest.RetentionYears, manifest.DeleteAfter, manifest.Watermark,
		manifest.ArchivedAt); err != nil {
		return fmt.Errorf("auditarchive: insert archive index: %w", err)
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) ListArchives(ctx context.Context, scope Scope) ([]Manifest, error) {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT `+manifestColumns+`
		FROM audit_archive_index
		WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3
		ORDER BY archive_date DESC, from_seq DESC`,
		scope.TenantID, scope.RegionID, "region:"+scope.RegionID)
	if err != nil {
		return nil, fmt.Errorf("auditarchive: list archives: %w", err)
	}
	defer rows.Close()
	manifests := []Manifest{}
	for rows.Next() {
		manifest, err := scanManifest(rows)
		if err != nil {
			return nil, err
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

func (r *PostgresRepository) VerifyChain(ctx context.Context, scope Scope) (ChainVerification, error) {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return ChainVerification{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	chainScope := "region:" + scope.RegionID
	zeroHash := strings.Repeat("0", sha256.Size*2)
	checkpointSeq, checkpointHash, err := latestPurgeCheckpointTx(ctx, tx, scope, chainScope)
	if err != nil {
		return ChainVerification{}, err
	}
	rows, err := tx.Query(ctx, `SELECT id::text, tenant_id::text, region_id::text, chain_scope, seq_no,
		actor, action, resource, before_state, after_state, result, COALESCE(trace_id, ''),
		encode(prev_hash, 'hex'), encode(hash, 'hex'), occurred_at
		FROM audit_record
		WHERE tenant_id = $1 AND region_id = $2 AND seq_no > $3
		ORDER BY seq_no`,
		scope.TenantID, scope.RegionID, checkpointSeq)
	if err != nil {
		return ChainVerification{}, fmt.Errorf("auditarchive: verify chain query: %w", err)
	}
	defer rows.Close()
	rootHash := zeroHash
	previousHash := zeroHash
	expectedSeq := int64(1)
	length := int64(0)
	if checkpointSeq > 0 {
		if len(checkpointHash) != sha256.Size*2 {
			return ChainVerification{}, fmt.Errorf("%w: 删除检查点哈希非法", ErrChainInvalid)
		}
		rootHash = checkpointHash
		previousHash = checkpointHash
		expectedSeq = checkpointSeq + 1
		length = checkpointSeq
	}
	problems := []string{}
	for rows.Next() {
		record, scanErr := scanRecord(rows)
		if scanErr != nil {
			return ChainVerification{}, scanErr
		}
		if record.ChainScope != chainScope {
			problems = append(problems, fmt.Sprintf("chain_scope 不一致: seq=%d scope=%s", record.Sequence, record.ChainScope))
		}
		if record.Sequence != expectedSeq {
			problems = append(problems, fmt.Sprintf("seq_no 不连续: 期望 %d, 实际 %d", expectedSeq, record.Sequence))
		}
		if !strings.EqualFold(record.PreviousHash, previousHash) {
			problems = append(problems, fmt.Sprintf("prev_hash 断裂: seq=%d", record.Sequence))
		}
		previousBytes, decodeErr := hex.DecodeString(record.PreviousHash)
		if decodeErr != nil || len(previousBytes) != sha256.Size {
			problems = append(problems, fmt.Sprintf("prev_hash 非法: seq=%d", record.Sequence))
			previousBytes = make([]byte, sha256.Size)
		}
		computed, hashErr := recordHash(previousBytes, record)
		if hashErr != nil {
			problems = append(problems, fmt.Sprintf("状态 JSON 非法: seq=%d %v", record.Sequence, hashErr))
		} else if !strings.EqualFold(hex.EncodeToString(computed), record.Hash) {
			problems = append(problems, fmt.Sprintf("hash 不匹配: seq=%d", record.Sequence))
		}
		previousHash = record.Hash
		rootHash = record.Hash
		expectedSeq = record.Sequence + 1
		length++
	}
	if err := rows.Err(); err != nil {
		return ChainVerification{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ChainVerification{}, err
	}
	return ChainVerification{
		Valid:      len(problems) == 0,
		ChainScope: chainScope,
		Length:     length,
		RootHash:   rootHash,
		Problems:   problems,
	}, nil
}

func (r *PostgresRepository) HashAtSequence(ctx context.Context, scope Scope, seq int64) (string, error) {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var hash string
	err = tx.QueryRow(ctx, `SELECT encode(hash, 'hex') FROM audit_record
		WHERE tenant_id = $1 AND region_id = $2 AND seq_no = $3`,
		scope.TenantID, scope.RegionID, seq).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrSequenceNotFound
	}
	if err != nil {
		return "", fmt.Errorf("auditarchive: hash at sequence: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return hash, nil
}

const anchorColumns = `tenant_id::text, region_id::text, chain_scope, to_char(anchor_date, 'YYYY-MM-DD'),
	chain_length, root_hash, object_key, object_checksum, COALESCE(previous_anchor_date::text, ''),
	COALESCE(previous_root_hash, ''), anchored_at, reported_to_center, reported_at`

func scanAnchor(row pgx.Row) (*Anchor, error) {
	var anchor Anchor
	err := row.Scan(
		&anchor.TenantID, &anchor.RegionID, &anchor.ChainScope, &anchor.AnchorDate,
		&anchor.ChainLength, &anchor.RootHash, &anchor.ObjectKey, &anchor.ObjectChecksum,
		&anchor.PreviousAnchorDate, &anchor.PreviousRootHash, &anchor.AnchoredAt,
		&anchor.ReportedToCenter, &anchor.ReportedAt,
	)
	if err != nil {
		return nil, err
	}
	return &anchor, nil
}

func (r *PostgresRepository) SaveAnchor(ctx context.Context, anchor Anchor) error {
	tx, err := r.begin(ctx, Scope{TenantID: anchor.TenantID, RegionID: anchor.RegionID})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO audit_archive_anchor (
		tenant_id, region_id, chain_scope, anchor_date, chain_length, root_hash,
		object_key, object_checksum, previous_anchor_date, previous_root_hash,
		anchored_at, reported_to_center, reported_at)
		VALUES ($1, $2, $3, $4::date, $5, $6, $7, $8, NULLIF($9, '')::date, NULLIF($10, ''),
		        $11, false, NULL)
		ON CONFLICT (tenant_id, chain_scope, anchor_date) DO UPDATE SET
			region_id = EXCLUDED.region_id,
			chain_length = EXCLUDED.chain_length,
			root_hash = EXCLUDED.root_hash,
			object_key = EXCLUDED.object_key,
			object_checksum = EXCLUDED.object_checksum,
			previous_anchor_date = EXCLUDED.previous_anchor_date,
			previous_root_hash = EXCLUDED.previous_root_hash,
			anchored_at = EXCLUDED.anchored_at`,
		anchor.TenantID, anchor.RegionID, anchor.ChainScope, anchor.AnchorDate,
		anchor.ChainLength, anchor.RootHash, anchor.ObjectKey, anchor.ObjectChecksum,
		anchor.PreviousAnchorDate, anchor.PreviousRootHash, anchor.AnchoredAt); err != nil {
		return fmt.Errorf("auditarchive: save anchor: %w", err)
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) ListAnchors(ctx context.Context, scope Scope) ([]Anchor, error) {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT `+anchorColumns+`
		FROM audit_archive_anchor
		WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3
		ORDER BY anchor_date`,
		scope.TenantID, scope.RegionID, "region:"+scope.RegionID)
	if err != nil {
		return nil, fmt.Errorf("auditarchive: list anchors: %w", err)
	}
	defer rows.Close()
	anchors := []Anchor{}
	for rows.Next() {
		anchor, err := scanAnchor(rows)
		if err != nil {
			return nil, err
		}
		anchors = append(anchors, *anchor)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return anchors, nil
}

func (r *PostgresRepository) MarkAnchorReported(
	ctx context.Context, scope Scope, anchorDate string, reportedAt time.Time,
) error {
	tx, err := r.begin(ctx, scope)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE audit_archive_anchor
		SET reported_to_center = true, reported_at = $4
		WHERE tenant_id = $1 AND region_id = $2 AND chain_scope = $3 AND anchor_date = $5::date`,
		scope.TenantID, scope.RegionID, "region:"+scope.RegionID, reportedAt, anchorDate); err != nil {
		return fmt.Errorf("auditarchive: mark anchor reported: %w", err)
	}
	return tx.Commit(ctx)
}

func scopeOfManifest(manifest Manifest) Scope {
	return Scope{TenantID: manifest.TenantID, RegionID: manifest.RegionID}
}
