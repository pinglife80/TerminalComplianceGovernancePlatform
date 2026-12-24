package auditarchive

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// DeleteExpired 执行需审批的到期删除：清理到期归档对象与已归档的过期热数据前缀，
// 写入不可变删除证明并同步审计链索引；任何审批要素缺失均 fail-closed。
func (s *Service) DeleteExpired(ctx context.Context, req DeleteRequest) (DeleteResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	req.ApprovalID = strings.TrimSpace(req.ApprovalID)
	req.Purpose = strings.TrimSpace(req.Purpose)
	req.Actor = strings.TrimSpace(req.Actor)
	if req.ApprovalID == "" || req.Purpose == "" || req.Actor == "" {
		return DeleteResult{}, ErrDeletionApprovalRequired
	}
	now := s.clock().UTC()
	result := DeleteResult{
		ExecutedAt:      now,
		DeletedArchives: []DeletedArchive{},
	}
	archives, err := s.repo.ListExpiredArchives(ctx, s.scope, now)
	if err != nil {
		return result, fmt.Errorf("list expired archives: %w", err)
	}
	allArchives, err := s.repo.ListArchives(ctx, s.scope)
	if err != nil {
		return result, fmt.Errorf("list archives: %w", err)
	}
	var maxArchivedSeq int64
	for _, manifest := range allArchives {
		if manifest.ToSeq > maxArchivedSeq {
			maxArchivedSeq = manifest.ToSeq
		}
	}
	cutoff := now.AddDate(0, 0, -s.cfg.HotRetentionDays)
	plan, err := s.repo.PlanHotPurge(ctx, s.scope, cutoff, maxArchivedSeq)
	if err != nil {
		return result, fmt.Errorf("plan hot purge: %w", err)
	}
	result.HotPurge = plan
	if len(archives) == 0 && plan.DeletedCount == 0 {
		return result, nil
	}
	if len(archives) > 0 {
		if _, ok := s.store.(DeletingObjectStore); !ok {
			return result, ErrDeletionUnsupported
		}
	}
	deletedArchives := make([]DeletedArchive, 0, len(archives))
	for _, manifest := range archives {
		deletedArchives = append(deletedArchives, DeletedArchive{
			ArchiveID:      manifest.ArchiveID,
			FromSeq:        manifest.FromSeq,
			ToSeq:          manifest.ToSeq,
			ObjectKey:      manifest.ObjectKey,
			ObjectChecksum: manifest.ObjectChecksum,
			DeleteAfter:    manifest.DeleteAfter,
			DeletedAt:      now,
		})
	}
	anchors, err := s.repo.ListAnchors(ctx, s.scope)
	if err != nil {
		return result, fmt.Errorf("list anchors: %w", err)
	}
	proof := DeletionProof{
		ProofID:         newDeletionProofID(now),
		TenantID:        s.scope.TenantID,
		RegionID:        s.scope.RegionID,
		ChainScope:      s.chainScope,
		ApprovalID:      req.ApprovalID,
		Purpose:         truncate(req.Purpose, 240),
		Actor:           truncate(req.Actor, 120),
		ExecutedAt:      now,
		DeletedArchives: deletedArchives,
		HotPurge:        plan,
		AnchorSnapshots: collectAnchorSnapshots(anchors, plan, archives),
	}
	data, err := json.Marshal(proof)
	if err != nil {
		return result, fmt.Errorf("encode deletion proof: %w", err)
	}
	checksum := sha256Hex(data)
	key := fmt.Sprintf("proofs/%s/%s/%s.json", s.scope.TenantID, s.scope.RegionID, proof.ProofID)
	if _, err := s.store.Put(ctx, DeletionProofBucket, key, data); err != nil {
		return result, fmt.Errorf("write deletion proof: %w", err)
	}
	if err := s.repo.ApplyDeletion(ctx, s.scope, proof, key, checksum, archives, plan); err != nil {
		return result, fmt.Errorf("apply deletion: %w", err)
	}
	if len(archives) > 0 {
		deleter := s.store.(DeletingObjectStore)
		for _, manifest := range archives {
			if err := deleter.Delete(ctx, ArchiveBucket, manifest.ObjectKey); err != nil {
				return result, fmt.Errorf("delete archive object: %w", err)
			}
			if err := deleter.Delete(ctx, ArchiveBucket, manifest.ObjectKey+".manifest.json"); err != nil {
				return result, fmt.Errorf("delete archive manifest: %w", err)
			}
		}
	}
	result.Executed = true
	result.Proof = &proof
	result.ProofObjectKey = key
	result.ProofChecksum = checksum
	result.DeletedArchives = deletedArchives
	return result, nil
}

// ListDeletionProofs 返回当前区域删除证明索引。
func (s *Service) ListDeletionProofs(ctx context.Context) ([]DeletionProofRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	proofs, err := s.repo.ListDeletionProofs(ctx, s.scope)
	if err != nil {
		return nil, err
	}
	if proofs == nil {
		proofs = []DeletionProofRecord{}
	}
	return proofs, nil
}

func newDeletionProofID(now time.Time) string {
	var random [6]byte
	_, _ = rand.Read(random[:])
	return fmt.Sprintf("del-%s-%s", now.UTC().Format("20060102T150405Z"), hex.EncodeToString(random[:]))
}

func collectAnchorSnapshots(anchors []Anchor, plan HotPurge, archives []Manifest) []AnchorSnapshot {
	snapshots := []AnchorSnapshot{}
	for _, anchor := range anchors {
		if anchor.ChainLength <= 0 {
			continue
		}
		affected := plan.ToSeq > 0 && anchor.ChainLength <= plan.ToSeq
		if !affected {
			for _, manifest := range archives {
				if anchor.ChainLength >= manifest.FromSeq && anchor.ChainLength <= manifest.ToSeq {
					affected = true
					break
				}
			}
		}
		if affected {
			snapshots = append(snapshots, AnchorSnapshot{
				AnchorDate:  anchor.AnchorDate,
				ChainLength: anchor.ChainLength,
				RootHash:    anchor.RootHash,
			})
		}
	}
	return snapshots
}

func compareDeletionProof(stored, indexed DeletionProof) []string {
	problems := []string{}
	if stored.ProofID != indexed.ProofID || stored.TenantID != indexed.TenantID ||
		stored.RegionID != indexed.RegionID || stored.ChainScope != indexed.ChainScope ||
		stored.ApprovalID != indexed.ApprovalID || stored.Purpose != indexed.Purpose ||
		stored.Actor != indexed.Actor {
		problems = append(problems, "删除证明字段与索引不一致")
	}
	if !stored.ExecutedAt.Equal(indexed.ExecutedAt) {
		problems = append(problems, "删除证明执行时间与索引不一致")
	}
	if stored.HotPurge.FromSeq != indexed.HotPurge.FromSeq ||
		stored.HotPurge.ToSeq != indexed.HotPurge.ToSeq ||
		stored.HotPurge.DeletedCount != indexed.HotPurge.DeletedCount ||
		stored.HotPurge.CheckpointSeq != indexed.HotPurge.CheckpointSeq ||
		!strings.EqualFold(stored.HotPurge.CheckpointHash, indexed.HotPurge.CheckpointHash) {
		problems = append(problems, "删除证明热数据检查点与索引不一致")
	}
	if len(stored.DeletedArchives) != len(indexed.DeletedArchives) {
		problems = append(problems, "删除证明归档清单数量与索引不一致")
	} else {
		for index := range stored.DeletedArchives {
			left, right := stored.DeletedArchives[index], indexed.DeletedArchives[index]
			if left.ArchiveID != right.ArchiveID || left.FromSeq != right.FromSeq ||
				left.ToSeq != right.ToSeq || left.ObjectKey != right.ObjectKey ||
				!strings.EqualFold(left.ObjectChecksum, right.ObjectChecksum) ||
				!left.DeleteAfter.Equal(right.DeleteAfter) || !left.DeletedAt.Equal(right.DeletedAt) {
				problems = append(problems, "删除证明归档条目与索引不一致")
				break
			}
		}
	}
	if len(stored.AnchorSnapshots) != len(indexed.AnchorSnapshots) {
		problems = append(problems, "删除证明锚点快照数量与索引不一致")
	} else {
		for index := range stored.AnchorSnapshots {
			left, right := stored.AnchorSnapshots[index], indexed.AnchorSnapshots[index]
			if left.AnchorDate != right.AnchorDate || left.ChainLength != right.ChainLength ||
				!strings.EqualFold(left.RootHash, right.RootHash) {
				problems = append(problems, "删除证明锚点快照与索引不一致")
				break
			}
		}
	}
	return problems
}
