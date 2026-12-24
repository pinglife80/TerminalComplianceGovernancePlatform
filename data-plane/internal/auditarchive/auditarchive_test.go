package auditarchive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

const (
	testTenant = "11111111-1111-4111-8111-111111111111"
	testRegion = "22222222-2222-4222-8222-222222222222"
)

func testScope() Scope {
	return Scope{TenantID: testTenant, RegionID: testRegion}
}

func buildChain(start time.Time, count int) []Record {
	records := make([]Record, 0, count)
	previous := make([]byte, sha256.Size)
	for index := 0; index < count; index++ {
		record := Record{
			ID:           fmt.Sprintf("audit-%04d", index+1),
			TenantID:     testTenant,
			RegionID:     testRegion,
			ChainScope:   "region:" + testRegion,
			Sequence:     int64(index + 1),
			Actor:        "operator",
			Action:       "command.completed",
			Resource:     fmt.Sprintf("cmd-%d", index+1),
			BeforeState:  `{"state":"PENDING"}`,
			AfterState:   `{"state":"EFFECTED"}`,
			Result:       "SUCCESS",
			TraceID:      fmt.Sprintf("trace-%d", index+1),
			PreviousHash: hex.EncodeToString(previous),
			OccurredAt:   start.Add(time.Duration(index) * time.Minute).UTC(),
		}
		hash, err := recordHash(previous, record)
		if err != nil {
			panic(err)
		}
		record.Hash = hex.EncodeToString(hash)
		previous = hash
		records = append(records, record)
	}
	return records
}

type memoryRepo struct {
	records  []Record
	archives []Manifest
	anchors  []Anchor
	proofs   []DeletionProofRecord
}

func (r *memoryRepo) ListArchiveCandidates(
	_ context.Context, scope Scope, before time.Time, afterSeq int64, limit int,
) ([]Record, error) {
	result := []Record{}
	for _, record := range r.records {
		if record.TenantID != scope.TenantID || record.RegionID != scope.RegionID {
			continue
		}
		if record.Sequence > afterSeq && !record.OccurredAt.After(before) {
			result = append(result, record)
			if len(result) >= limit {
				break
			}
		}
	}
	return result, nil
}

func (r *memoryRepo) LastArchivedSequence(_ context.Context, _ Scope) (int64, error) {
	var last int64
	for _, manifest := range r.archives {
		if manifest.ToSeq > last {
			last = manifest.ToSeq
		}
	}
	return last, nil
}

func (r *memoryRepo) FindArchive(_ context.Context, _ Scope, fromSeq, toSeq int64) (*Manifest, error) {
	for index := range r.archives {
		if r.archives[index].FromSeq == fromSeq && r.archives[index].ToSeq == toSeq {
			manifest := r.archives[index]
			return &manifest, nil
		}
	}
	return nil, nil
}

func (r *memoryRepo) InsertArchive(_ context.Context, manifest Manifest) error {
	r.archives = append(r.archives, manifest)
	return nil
}

func (r *memoryRepo) ListArchives(_ context.Context, _ Scope) ([]Manifest, error) {
	result := append([]Manifest(nil), r.archives...)
	sort.Slice(result, func(i, j int) bool {
		if result[i].ArchiveDate != result[j].ArchiveDate {
			return result[i].ArchiveDate > result[j].ArchiveDate
		}
		return result[i].FromSeq > result[j].FromSeq
	})
	return result, nil
}

func (r *memoryRepo) latestCheckpoint() (int64, string) {
	var seq int64
	var hash string
	for _, proof := range r.proofs {
		if proof.HotPurge.CheckpointSeq > seq {
			seq = proof.HotPurge.CheckpointSeq
			hash = proof.HotPurge.CheckpointHash
		}
	}
	return seq, hash
}

func (r *memoryRepo) VerifyChain(_ context.Context, scope Scope) (ChainVerification, error) {
	chainScope := "region:" + scope.RegionID
	zero := strings.Repeat("0", sha256.Size*2)
	root := zero
	problems := []string{}
	previous := zero
	expectedSeq := int64(1)
	length := int64(0)
	checkpointSeq, checkpointHash := r.latestCheckpoint()
	if checkpointSeq > 0 {
		if len(checkpointHash) != sha256.Size*2 {
			return ChainVerification{}, fmt.Errorf("%w: 删除检查点哈希非法", ErrChainInvalid)
		}
		root = checkpointHash
		previous = checkpointHash
		expectedSeq = checkpointSeq + 1
		length = checkpointSeq
	}
	for _, record := range r.records {
		if record.Sequence <= checkpointSeq {
			continue
		}
		if record.Sequence != expectedSeq {
			problems = append(problems, fmt.Sprintf("seq_no 不连续: 期望 %d, 实际 %d", expectedSeq, record.Sequence))
		}
		if !strings.EqualFold(record.PreviousHash, previous) {
			problems = append(problems, fmt.Sprintf("prev_hash 断裂: seq=%d", record.Sequence))
		}
		previousBytes, err := hex.DecodeString(record.PreviousHash)
		if err != nil || len(previousBytes) != sha256.Size {
			problems = append(problems, fmt.Sprintf("prev_hash 非法: seq=%d", record.Sequence))
			previousBytes = make([]byte, sha256.Size)
		}
		computed, err := recordHash(previousBytes, record)
		if err != nil || !strings.EqualFold(hex.EncodeToString(computed), record.Hash) {
			problems = append(problems, fmt.Sprintf("hash 不匹配: seq=%d", record.Sequence))
		}
		previous = record.Hash
		root = record.Hash
		expectedSeq = record.Sequence + 1
		length++
	}
	return ChainVerification{
		Valid:      len(problems) == 0,
		ChainScope: chainScope,
		Length:     length,
		RootHash:   root,
		Problems:   problems,
	}, nil
}

func (r *memoryRepo) ListExpiredArchives(_ context.Context, _ Scope, now time.Time) ([]Manifest, error) {
	result := []Manifest{}
	for _, manifest := range r.archives {
		if manifest.DeletionProofID == "" && !manifest.DeleteAfter.After(now) {
			result = append(result, manifest)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].FromSeq < result[j].FromSeq })
	return result, nil
}

func (r *memoryRepo) PlanHotPurge(
	_ context.Context, _ Scope, cutoff time.Time, maxArchivedSeq int64,
) (HotPurge, error) {
	checkpointSeq, _ := r.latestCheckpoint()
	if maxArchivedSeq <= 0 || maxArchivedSeq <= checkpointSeq {
		return HotPurge{}, nil
	}
	limitSeq := maxArchivedSeq
	for _, record := range r.records {
		if record.Sequence > checkpointSeq && record.Sequence <= maxArchivedSeq && record.OccurredAt.After(cutoff) {
			limitSeq = record.Sequence - 1
			break
		}
	}
	if limitSeq <= checkpointSeq {
		return HotPurge{}, nil
	}
	var minSeq, maxSeq int64
	var count int
	var checkpointHash string
	for _, record := range r.records {
		if record.Sequence <= checkpointSeq || record.Sequence > limitSeq {
			continue
		}
		if count == 0 || record.Sequence < minSeq {
			minSeq = record.Sequence
		}
		if record.Sequence > maxSeq {
			maxSeq = record.Sequence
			checkpointHash = record.Hash
		}
		count++
	}
	if count == 0 {
		return HotPurge{}, nil
	}
	return HotPurge{
		FromSeq:        minSeq,
		ToSeq:          maxSeq,
		DeletedCount:   count,
		CheckpointSeq:  maxSeq,
		CheckpointHash: checkpointHash,
	}, nil
}

func (r *memoryRepo) ApplyDeletion(
	_ context.Context, scope Scope, proof DeletionProof, proofObjectKey, proofChecksum string,
	archives []Manifest, plan HotPurge,
) error {
	if plan.DeletedCount > 0 {
		var count int
		var minSeq, maxSeq int64
		var hash string
		for _, record := range r.records {
			if record.Sequence <= plan.ToSeq {
				if count == 0 || record.Sequence < minSeq {
					minSeq = record.Sequence
				}
				if record.Sequence > maxSeq {
					maxSeq = record.Sequence
					hash = record.Hash
				}
				count++
			}
		}
		if count != plan.DeletedCount || minSeq != plan.FromSeq || maxSeq != plan.CheckpointSeq ||
			!strings.EqualFold(hash, plan.CheckpointHash) {
			return fmt.Errorf("%w: 热数据删除计划已变化", ErrChainInvalid)
		}
		kept := r.records[:0]
		for _, record := range r.records {
			if record.Sequence > plan.ToSeq {
				kept = append(kept, record)
			}
		}
		r.records = append([]Record(nil), kept...)
	}
	for index := range r.archives {
		for _, manifest := range archives {
			if r.archives[index].ArchiveID == manifest.ArchiveID {
				deletedAt := proof.ExecutedAt
				r.archives[index].DeletedAt = &deletedAt
				r.archives[index].DeletionProofID = proof.ProofID
			}
		}
	}
	record := DeletionProofRecord{
		DeletionProof:  proof,
		ObjectKey:      proofObjectKey,
		ObjectChecksum: proofChecksum,
	}
	r.proofs = append(r.proofs, record)
	_ = scope
	return nil
}

func (r *memoryRepo) ListDeletionProofs(_ context.Context, _ Scope) ([]DeletionProofRecord, error) {
	result := append([]DeletionProofRecord(nil), r.proofs...)
	sort.Slice(result, func(i, j int) bool { return result[i].ExecutedAt.After(result[j].ExecutedAt) })
	return result, nil
}

func (r *memoryRepo) LatestPurgeCheckpoint(_ context.Context, _ Scope) (int64, string, error) {
	seq, hash := r.latestCheckpoint()
	return seq, hash, nil
}

func (r *memoryRepo) HashAtSequence(_ context.Context, _ Scope, seq int64) (string, error) {
	for _, record := range r.records {
		if record.Sequence == seq {
			return record.Hash, nil
		}
	}
	return "", ErrSequenceNotFound
}

func (r *memoryRepo) SaveAnchor(_ context.Context, anchor Anchor) error {
	for index := range r.anchors {
		if r.anchors[index].AnchorDate == anchor.AnchorDate {
			r.anchors[index] = anchor
			return nil
		}
	}
	r.anchors = append(r.anchors, anchor)
	return nil
}

func (r *memoryRepo) ListAnchors(_ context.Context, _ Scope) ([]Anchor, error) {
	result := append([]Anchor(nil), r.anchors...)
	sort.Slice(result, func(i, j int) bool { return result[i].AnchorDate < result[j].AnchorDate })
	return result, nil
}

func (r *memoryRepo) MarkAnchorReported(
	_ context.Context, _ Scope, anchorDate string, reportedAt time.Time,
) error {
	for index := range r.anchors {
		if r.anchors[index].AnchorDate == anchorDate {
			r.anchors[index].ReportedToCenter = true
			r.anchors[index].ReportedAt = &reportedAt
		}
	}
	return nil
}

type recordingAlerts struct {
	alerts []Alert
}

func (a *recordingAlerts) Raise(_ context.Context, alert Alert) error {
	a.alerts = append(a.alerts, alert)
	return nil
}

type recordingReporter struct {
	calls  int
	anchor []Anchor
	err    error
}

func (r *recordingReporter) ReportAnchor(_ context.Context, anchor Anchor) error {
	r.calls++
	r.anchor = append(r.anchor, anchor)
	return r.err
}

type toggleStore struct {
	inner ObjectStore
	fail  bool
}

func (s *toggleStore) Put(ctx context.Context, bucket, key string, data []byte) (Object, error) {
	if s.fail {
		return Object{}, errors.New("object store unavailable")
	}
	return s.inner.Put(ctx, bucket, key, data)
}

func (s *toggleStore) Get(ctx context.Context, bucket, key string) ([]byte, error) {
	return s.inner.Get(ctx, bucket, key)
}

type corruptStore struct {
	inner ObjectStore
	key   string
}

func (s *corruptStore) Put(ctx context.Context, bucket, key string, data []byte) (Object, error) {
	return s.inner.Put(ctx, bucket, key, data)
}

func (s *corruptStore) Get(ctx context.Context, bucket, key string) ([]byte, error) {
	data, err := s.inner.Get(ctx, bucket, key)
	if err != nil || key != s.key || len(data) == 0 {
		return data, err
	}
	corrupted := append([]byte(nil), data...)
	corrupted[0] ^= 0xff
	return corrupted, nil
}

func newTestService(
	t *testing.T, repo Repository, store ObjectStore, alerts AlertSink, reporter AnchorReporter,
	now time.Time, maxPending int,
) *Service {
	t.Helper()
	buffer, err := NewFailureBuffer(maxPending, "")
	if err != nil {
		t.Fatalf("new failure buffer: %v", err)
	}
	service, err := NewService(Config{
		TenantID:              testTenant,
		RegionID:              testRegion,
		HotRetentionDays:      180,
		ArchiveRetentionYears: 3,
		MaxBatch:              100,
		MaxPending:            maxPending,
		WORMStore:             store,
		Repository:            repo,
		Alerts:                alerts,
		Reporter:              reporter,
		Buffer:                buffer,
		Clock:                 func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return service
}

func TestFileWORMStoreIsImmutableAndIdempotent(t *testing.T) {
	store, err := NewFileWORMStore(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	ctx := context.Background()
	first, err := store.Put(ctx, ArchiveBucket, "audit/a.csv.gz", []byte("payload"))
	if err != nil {
		t.Fatalf("first put: %v", err)
	}
	if first.Checksum != sha256Hex([]byte("payload")) || first.Size != 7 {
		t.Fatalf("object=%+v", first)
	}
	again, err := store.Put(ctx, ArchiveBucket, "audit/a.csv.gz", []byte("payload"))
	if err != nil || again.Checksum != first.Checksum {
		t.Fatalf("idempotent put object=%+v err=%v", again, err)
	}
	if _, err := store.Put(ctx, ArchiveBucket, "audit/a.csv.gz", []byte("different")); !errors.Is(err, ErrObjectExists) {
		t.Fatalf("overwrite err=%v, want ErrObjectExists", err)
	}
	data, err := store.Get(ctx, ArchiveBucket, "audit/a.csv.gz")
	if err != nil || string(data) != "payload" {
		t.Fatalf("get data=%q err=%v", data, err)
	}
	path := filepath.Join(store.root, ArchiveBucket, "audit", "a.csv.gz")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm()&0o222 != 0 {
		t.Fatalf("worm object mode=%v should be read-only", info.Mode().Perm())
	}
}

func TestArchiveAnchorVerifyAndIdempotentRun(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	records := buildChain(now.AddDate(0, 0, -200), 3)
	repo := &memoryRepo{records: records}
	store, err := NewFileWORMStore(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	alerts := &recordingAlerts{}
	reporter := &recordingReporter{}
	service := newTestService(t, repo, store, alerts, reporter, now, 10)
	ctx := context.Background()

	result, err := service.RunOnce(ctx)
	if err != nil {
		t.Fatalf("run once: %v", err)
	}
	if len(result.Archived) != 1 {
		t.Fatalf("archived=%d, want 1", len(result.Archived))
	}
	manifest := result.Archived[0]
	if manifest.FromSeq != 1 || manifest.ToSeq != 3 || manifest.RecordCount != 3 {
		t.Fatalf("manifest range=%+v", manifest)
	}
	if manifest.RootHash != records[2].Hash || manifest.PrevHash != records[0].PreviousHash {
		t.Fatalf("manifest hash root=%s prev=%s", manifest.RootHash, manifest.PrevHash)
	}
	if manifest.RetentionYears != 3 || manifest.HotRetentionDays != 180 {
		t.Fatalf("manifest retention=%+v", manifest)
	}
	if !manifest.DeleteAfter.Equal(now.AddDate(3, 0, 0)) {
		t.Fatalf("deleteAfter=%s", manifest.DeleteAfter)
	}
	if manifest.Watermark != DefaultWatermark {
		t.Fatalf("watermark=%s", manifest.Watermark)
	}
	if result.Anchor == nil || result.Anchor.ChainLength != 3 ||
		result.Anchor.RootHash != records[2].Hash || !result.Anchor.ReportedToCenter {
		t.Fatalf("anchor=%+v", result.Anchor)
	}
	if reporter.calls != 1 || len(reporter.anchor) != 1 {
		t.Fatalf("reporter calls=%d anchors=%d", reporter.calls, len(reporter.anchor))
	}
	if len(alerts.alerts) != 0 {
		t.Fatalf("alerts=%+v", alerts.alerts)
	}

	second, err := service.RunOnce(ctx)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(second.Archived) != 0 || reporter.calls != 1 {
		t.Fatalf("second run archived=%d reporter=%d", len(second.Archived), reporter.calls)
	}
	if second.Anchor == nil || !second.Anchor.ReportedToCenter {
		t.Fatalf("second anchor=%+v", second.Anchor)
	}

	report, err := service.Verify(ctx)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !report.Valid || !report.Chain.Valid || len(report.Archives) != 1 || len(report.Anchors) != 1 {
		t.Fatalf("verify report=%+v", report)
	}
	if !report.Archives[0].Valid || !report.Anchors[0].Valid || !report.Anchors[0].ChainMatch {
		t.Fatalf("verify details=%+v", report)
	}
}

func TestArchiveOnlyExportsExpiredHotRecords(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	old := buildChain(now.AddDate(0, 0, -200), 1)
	recentChain := buildChain(old[0].OccurredAt.Add(time.Minute), 1)
	recentChain[0].Sequence = 2
	recentChain[0].PreviousHash = old[0].Hash
	recentChain[0].OccurredAt = now.AddDate(0, 0, -10)
	hash, err := recordHash(mustHex(t, recentChain[0].PreviousHash), recentChain[0])
	if err != nil {
		t.Fatalf("hash recent: %v", err)
	}
	recentChain[0].Hash = hex.EncodeToString(hash)
	repo := &memoryRepo{records: []Record{old[0], recentChain[0]}}
	store, _ := NewFileWORMStore(t.TempDir())
	service := newTestService(t, repo, store, &recordingAlerts{}, nil, now, 10)

	result, err := service.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("run once: %v", err)
	}
	if len(result.Archived) != 1 || result.Archived[0].FromSeq != 1 || result.Archived[0].ToSeq != 1 {
		t.Fatalf("archived=%+v", result.Archived)
	}
	if result.Anchor == nil || result.Anchor.ChainLength != 2 || result.Anchor.RootHash != recentChain[0].Hash {
		t.Fatalf("anchor=%+v", result.Anchor)
	}
	report, err := service.Verify(context.Background())
	if err != nil || !report.Valid {
		t.Fatalf("verify report=%+v err=%v", report, err)
	}
}

func TestArchiveFailureBuffersRetriesAndAlerts(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	repo := &memoryRepo{records: buildChain(now.AddDate(0, 0, -200), 2)}
	inner, _ := NewFileWORMStore(t.TempDir())
	store := &toggleStore{inner: inner, fail: true}
	alerts := &recordingAlerts{}
	reporter := &recordingReporter{}
	service := newTestService(t, repo, store, alerts, reporter, now, 2)
	ctx := context.Background()

	if _, err := service.RunOnce(ctx); err == nil {
		t.Fatal("expected archive error when object store unavailable")
	}
	if service.buffer.Len() != 2 {
		t.Fatalf("pending tasks=%d, want 2", service.buffer.Len())
	}
	if len(alerts.alerts) < 2 {
		t.Fatalf("alerts=%+v, want failure alerts", alerts.alerts)
	}
	for _, alert := range alerts.alerts {
		if alert.Code != "AUDIT_ARCHIVE_FAILED" {
			t.Fatalf("alert code=%s", alert.Code)
		}
	}
	if reporter.calls != 0 {
		t.Fatalf("reporter should not be called on failure, calls=%d", reporter.calls)
	}

	store.fail = false
	result, err := service.RunOnce(ctx)
	if err != nil {
		t.Fatalf("retry run: %v", err)
	}
	if len(result.Archived) != 1 || result.Anchor == nil || !result.Anchor.ReportedToCenter {
		t.Fatalf("retry result=%+v", result)
	}
	if service.buffer.Len() != 0 || reporter.calls != 1 {
		t.Fatalf("buffer=%d reporter=%d", service.buffer.Len(), reporter.calls)
	}
	report, err := service.Verify(ctx)
	if err != nil || !report.Valid {
		t.Fatalf("verify after retry report=%+v err=%v", report, err)
	}
}

func TestAnchorReportFailureIsBufferedAndRetried(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	repo := &memoryRepo{records: buildChain(now.AddDate(0, 0, -200), 1)}
	store, _ := NewFileWORMStore(t.TempDir())
	reporter := &recordingReporter{err: errors.New("control plane unavailable")}
	alerts := &recordingAlerts{}
	service := newTestService(t, repo, store, alerts, reporter, now, 5)
	ctx := context.Background()

	result, err := service.RunOnce(ctx)
	if err == nil {
		t.Fatal("expected anchor report error")
	}
	if result.Anchor == nil || result.Anchor.ReportedToCenter {
		t.Fatalf("anchor=%+v", result.Anchor)
	}
	if service.buffer.Len() != 1 || service.buffer.List()[0].Operation != "ANCHOR_REPORT" {
		t.Fatalf("buffer=%+v", service.buffer.List())
	}
	if len(alerts.alerts) == 0 || alerts.alerts[0].Code != "AUDIT_ANCHOR_REPORT_FAILED" {
		t.Fatalf("alerts=%+v", alerts.alerts)
	}
	reporter.err = nil
	if _, err := service.RunOnce(ctx); err != nil {
		t.Fatalf("retry report: %v", err)
	}
	if reporter.calls != 2 || service.buffer.Len() != 0 {
		t.Fatalf("reporter calls=%d buffer=%d", reporter.calls, service.buffer.Len())
	}
	anchors, _ := repo.ListAnchors(ctx, testScope())
	if len(anchors) != 1 || !anchors[0].ReportedToCenter {
		t.Fatalf("anchors=%+v", anchors)
	}
}

func TestVerifyDetectsArchiveTampering(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	repo := &memoryRepo{records: buildChain(now.AddDate(0, 0, -200), 2)}
	inner, _ := NewFileWORMStore(t.TempDir())
	store := &corruptStore{inner: inner}
	service := newTestService(t, repo, store, &recordingAlerts{}, nil, now, 10)
	ctx := context.Background()
	result, err := service.RunOnce(ctx)
	if err != nil {
		t.Fatalf("run once: %v", err)
	}
	store.key = result.Archived[0].ObjectKey
	report, err := service.Verify(ctx)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.Valid || report.Archives[0].ChecksumValid || report.Archives[0].Valid {
		t.Fatalf("tampered report=%+v", report)
	}
}

func TestFailureBufferIsBoundedAndPersistent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pending.json")
	buffer, err := NewFailureBuffer(2, path)
	if err != nil {
		t.Fatalf("new buffer: %v", err)
	}
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	if dropped, err := buffer.Add(PendingTask{Operation: "ARCHIVE", RequestedAt: now}); err != nil || dropped {
		t.Fatalf("add archive dropped=%v err=%v", dropped, err)
	}
	if dropped, err := buffer.Add(PendingTask{Operation: "ANCHOR", AnchorDate: "2026-12-23", RequestedAt: now}); err != nil || dropped {
		t.Fatalf("add anchor dropped=%v err=%v", dropped, err)
	}
	if dropped, err := buffer.Add(PendingTask{Operation: "ANCHOR_REPORT", AnchorDate: "2026-12-23", RequestedAt: now}); err != nil || !dropped {
		t.Fatalf("add report dropped=%v err=%v, want dropped", dropped, err)
	}
	if buffer.Len() != 2 || buffer.Dropped() != 1 {
		t.Fatalf("len=%d dropped=%d", buffer.Len(), buffer.Dropped())
	}
	reloaded, err := NewFailureBuffer(2, path)
	if err != nil {
		t.Fatalf("reload buffer: %v", err)
	}
	tasks := reloaded.List()
	if len(tasks) != 2 || tasks[0].Operation != "ANCHOR" || tasks[1].Operation != "ANCHOR_REPORT" {
		t.Fatalf("reloaded tasks=%+v", tasks)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read buffer: %v", err)
	}
	var decoded []PendingTask
	if err := json.Unmarshal(raw, &decoded); err != nil || len(decoded) != 2 {
		t.Fatalf("decoded buffer=%+v err=%v", decoded, err)
	}
}

func TestHandlerRoleScopeAndRunEndpoints(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	repo := &memoryRepo{records: buildChain(now.AddDate(0, 0, -200), 1)}
	store, _ := NewFileWORMStore(t.TempDir())
	service := newTestService(t, repo, store, &recordingAlerts{}, nil, now, 10)
	handler := NewHandler(service)

	do := func(method, path, roles, tenant, region string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, nil)
		if roles != "" {
			request.Header.Set("X-Roles", roles)
		}
		if tenant != "" {
			request.Header.Set("X-Tenant-Id", tenant)
		}
		if region != "" {
			request.Header.Set("X-Region-Id", region)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}

	if recorder := do(http.MethodPost, "/api/v1/audit-archives:run", "VIEWER", testTenant, testRegion); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer run status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := do(http.MethodPost, "/api/v1/audit-archives:run", "ADMIN", testTenant, ""); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing scope status=%d", recorder.Code)
	}
	if recorder := do(http.MethodGet, "/api/v1/audit-archives", "OPERATOR", "44444444-4444-4444-8444-444444444444", testRegion); recorder.Code != http.StatusForbidden {
		t.Fatalf("wrong scope status=%d", recorder.Code)
	}
	run := do(http.MethodPost, "/api/v1/audit-archives:run", "ADMIN", testTenant, testRegion)
	if run.Code != http.StatusOK {
		t.Fatalf("admin run status=%d body=%s", run.Code, run.Body.String())
	}
	var result RunResult
	if err := json.Unmarshal(run.Body.Bytes(), &result); err != nil || len(result.Archived) != 1 || result.Anchor == nil {
		t.Fatalf("run result=%+v err=%v", result, err)
	}
	verify := do(http.MethodGet, "/api/v1/audit-archives:verify", "AUDITOR", testTenant, testRegion)
	if verify.Code != http.StatusOK {
		t.Fatalf("verify status=%d body=%s", verify.Code, verify.Body.String())
	}
	var report VerifyReport
	if err := json.Unmarshal(verify.Body.Bytes(), &report); err != nil || !report.Valid {
		t.Fatalf("verify report=%+v err=%v", report, err)
	}
	anchors := do(http.MethodGet, "/api/v1/audit-anchors", "OPERATOR", testTenant, testRegion)
	if anchors.Code != http.StatusOK || !strings.Contains(anchors.Body.String(), "2026-12-24") {
		t.Fatalf("anchors status=%d body=%s", anchors.Code, anchors.Body.String())
	}
}

func TestHTTPAnchorReporterSendsScopedHeadersAndIdempotencyKey(t *testing.T) {
	var captured map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = map[string]string{
			"path":        r.URL.Path,
			"method":      r.Method,
			"tenant":      r.Header.Get("X-Tenant-Id"),
			"region":      r.Header.Get("X-Region-Id"),
			"roles":       r.Header.Get("X-Roles"),
			"user":        r.Header.Get("X-User-Id"),
			"idempotency": r.Header.Get("Idempotency-Key"),
			"requestId":   r.Header.Get("X-Request-Id"),
			"contentType": r.Header.Get("Content-Type"),
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	reporter := NewHTTPAnchorReporter(server.URL, testTenant, testRegion)
	anchor := Anchor{
		TenantID: testTenant, RegionID: testRegion, ChainScope: "region:" + testRegion,
		AnchorDate: "2026-12-24", ChainLength: 3, RootHash: strings.Repeat("a", 64),
		ObjectKey: "anchors/k", ObjectChecksum: strings.Repeat("b", 64),
		AnchoredAt: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
	}
	if err := reporter.ReportAnchor(context.Background(), anchor); err != nil {
		t.Fatalf("report anchor: %v", err)
	}
	if captured["path"] != "/api/v1/audit:region-anchors" || captured["method"] != http.MethodPost {
		t.Fatalf("captured=%+v", captured)
	}
	if captured["tenant"] != testTenant || captured["region"] != testRegion || captured["roles"] != "ADMIN" {
		t.Fatalf("captured headers=%+v", captured)
	}
	if captured["idempotency"] == "" || captured["user"] != "data-plane-audit-archive" {
		t.Fatalf("captured idempotency=%+v", captured)
	}
}

func mustHex(t *testing.T, value string) []byte {
	t.Helper()
	decoded, err := hex.DecodeString(value)
	if err != nil {
		t.Fatalf("decode hex: %v", err)
	}
	return decoded
}
