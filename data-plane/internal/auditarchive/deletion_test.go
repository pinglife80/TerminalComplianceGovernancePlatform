package auditarchive

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newDeletionService(
	t *testing.T, repo Repository, store ObjectStore, clock func() time.Time,
) *Service {
	t.Helper()
	service, err := NewService(Config{
		TenantID:              testTenant,
		RegionID:              testRegion,
		HotRetentionDays:      30,
		ArchiveRetentionYears: 1,
		MaxBatch:              100,
		MaxPending:            10,
		WORMStore:             store,
		Repository:            repo,
		Clock:                 clock,
	})
	if err != nil {
		t.Fatalf("new deletion service: %v", err)
	}
	return service
}

func TestDeleteExpiredApprovalProofAndVerification(t *testing.T) {
	ctx := context.Background()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	records := buildChain(base, 4)
	repo := &memoryRepo{records: append([]Record(nil), records...)}
	store, err := NewFileWORMStore(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	current := base.AddDate(0, 0, 40)
	service := newDeletionService(t, repo, store, func() time.Time { return current })

	run, err := service.RunOnce(ctx)
	if err != nil {
		t.Fatalf("run once: %v", err)
	}
	if len(run.Archived) != 1 || run.Anchor == nil {
		t.Fatalf("expected one archive and anchor, got %+v", run)
	}
	archive := run.Archived[0]

	// 缺少审批要素必须 fail-closed。
	if _, err := service.DeleteExpired(ctx, DeleteRequest{Purpose: "到期清理", Actor: "admin"}); !errors.Is(err, ErrDeletionApprovalRequired) {
		t.Fatalf("missing approval should fail, got %v", err)
	}
	if _, err := service.DeleteExpired(ctx, DeleteRequest{ApprovalID: "ap-1", Actor: "admin"}); !errors.Is(err, ErrDeletionApprovalRequired) {
		t.Fatalf("missing purpose should fail, got %v", err)
	}

	// 到期热数据删除：已归档且超过 30 天热保留期的连续前缀被删除并写删除证明。
	deleted, err := service.DeleteExpired(ctx, DeleteRequest{
		ApprovalID: "ap-2026-001", Purpose: "超过在线热保留期 180 天到期清理", Actor: "audit-admin",
	})
	if err != nil {
		t.Fatalf("delete expired hot: %v", err)
	}
	if !deleted.Executed || deleted.Proof == nil || deleted.HotPurge.DeletedCount != 4 ||
		deleted.HotPurge.CheckpointSeq != 4 || len(deleted.DeletedArchives) != 0 {
		t.Fatalf("unexpected hot purge result: %+v", deleted)
	}
	if len(repo.records) != 0 {
		t.Fatalf("expired hot records should be purged, remaining=%d", len(repo.records))
	}
	verified, err := service.Verify(ctx)
	if err != nil || !verified.Valid {
		t.Fatalf("verify after hot purge: err=%v problems=%v", err, verified.Problems)
	}
	if len(verified.DeletionProofs) != 1 || !verified.DeletionProofs[0].Valid {
		t.Fatalf("deletion proof should verify: %+v", verified.DeletionProofs)
	}
	if len(verified.Archives) != 1 || verified.Archives[0].Deleted || !verified.Archives[0].Valid {
		t.Fatalf("archive should remain valid before expiry: %+v", verified.Archives)
	}
	proofs, err := service.ListDeletionProofs(ctx)
	if err != nil || len(proofs) != 1 || proofs[0].ApprovalID != "ap-2026-001" {
		t.Fatalf("list deletion proofs: %+v err=%v", proofs, err)
	}

	// 归档到期删除：删除 WORM 归档对象/清单，保留不可变删除证明并继续通过校验。
	current = archive.DeleteAfter.Add(24 * time.Hour)
	deletedArchive, err := service.DeleteExpired(ctx, DeleteRequest{
		ApprovalID: "ap-2027-001", Purpose: "归档保留 1 年到期清理", Actor: "audit-admin",
	})
	if err != nil {
		t.Fatalf("delete expired archive: %v", err)
	}
	if !deletedArchive.Executed || deletedArchive.Proof == nil || len(deletedArchive.DeletedArchives) != 1 ||
		deletedArchive.HotPurge.DeletedCount != 0 {
		t.Fatalf("unexpected archive deletion result: %+v", deletedArchive)
	}
	if _, err := store.Get(ctx, ArchiveBucket, archive.ObjectKey); err == nil {
		t.Fatalf("expired archive object should be deleted")
	}
	if _, err := store.Get(ctx, DeletionProofBucket, deletedArchive.ProofObjectKey); err != nil {
		t.Fatalf("deletion proof object must remain readable: %v", err)
	}
	verified, err = service.Verify(ctx)
	if err != nil || !verified.Valid {
		t.Fatalf("verify after archive deletion: err=%v problems=%v deletion=%+v", err, verified.Problems, verified.DeletionProofs)
	}
	if len(verified.Archives) != 1 || !verified.Archives[0].Deleted || !verified.Archives[0].Valid {
		t.Fatalf("deleted archive should be valid via proof: %+v", verified.Archives)
	}

	// 无到期内容时再次执行不应产生新证明或删除。
	noop, err := service.DeleteExpired(ctx, DeleteRequest{
		ApprovalID: "ap-2027-002", Purpose: "重复执行幂等检查", Actor: "audit-admin",
	})
	if err != nil || noop.Executed || noop.Proof != nil {
		t.Fatalf("noop deletion should not execute: %+v err=%v", noop, err)
	}
}

func TestDeletionHandlerValidationAndRole(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &memoryRepo{records: buildChain(base, 2)}
	store, _ := NewFileWORMStore(t.TempDir())
	service := newDeletionService(t, repo, store, func() time.Time { return base.AddDate(0, 0, 40) })
	handler := NewHandler(service)

	post := func(role, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/audit-archives:delete", strings.NewReader(body))
		request.Header.Set("X-Tenant-Id", testTenant)
		request.Header.Set("X-Region-Id", testRegion)
		request.Header.Set("X-Roles", role)
		request.Header.Set("X-User-Id", "audit-admin")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}

	if recorder := post("OPERATOR", `{"approvalId":"ap-1","purpose":"到期清理"}`); recorder.Code != http.StatusForbidden {
		t.Fatalf("non-admin should be forbidden, got %d", recorder.Code)
	}
	if recorder := post("ADMIN", `{"approvalId":"","purpose":"到期清理"}`); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing approval should be 422, got %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("ADMIN", `{"approvalId":"ap-1","purpose":"到期清理"}`); recorder.Code != http.StatusOK {
		t.Fatalf("valid request should succeed with noop, got %d body=%s", recorder.Code, recorder.Body.String())
	}
}
