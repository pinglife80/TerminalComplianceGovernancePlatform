package auditarchive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Service 提供审计归档、每日根哈希锚定、失败重试与归档校验能力。
type Service struct {
	cfg        Config
	scope      Scope
	store      ObjectStore
	repo       Repository
	alerts     AlertSink
	reporter   AnchorReporter
	buffer     *FailureBuffer
	clock      func() time.Time
	watermark  string
	chainScope string
	mu         sync.Mutex
}

// NewService 校验配置并创建归档服务。
func NewService(config Config) (*Service, error) {
	if strings.TrimSpace(config.TenantID) == "" || strings.TrimSpace(config.RegionID) == "" {
		return nil, fmt.Errorf("%w: tenantId and regionId are required", ErrInvalidConfig)
	}
	if config.WORMStore == nil || config.Repository == nil {
		return nil, fmt.Errorf("%w: WORM store and repository are required", ErrInvalidConfig)
	}
	hotDays := config.HotRetentionDays
	if hotDays <= 0 {
		hotDays = DefaultHotRetentionDays
	}
	retentionYears := config.ArchiveRetentionYears
	if retentionYears <= 0 {
		retentionYears = DefaultArchiveRetentionYears
	}
	if retentionYears != 1 && retentionYears != 3 {
		return nil, fmt.Errorf("%w: archive retention years must be 1 or 3", ErrInvalidConfig)
	}
	maxBatch := config.MaxBatch
	if maxBatch <= 0 {
		maxBatch = defaultMaxBatch
	}
	maxPending := config.MaxPending
	if maxPending <= 0 {
		maxPending = defaultMaxPending
	}
	buffer := config.Buffer
	if buffer == nil {
		var err error
		buffer, err = NewFailureBuffer(maxPending, "")
		if err != nil {
			return nil, err
		}
	}
	clock := config.Clock
	if clock == nil {
		clock = time.Now
	}
	watermark := strings.TrimSpace(config.Watermark)
	if watermark == "" {
		watermark = DefaultWatermark
	}
	config.HotRetentionDays = hotDays
	config.ArchiveRetentionYears = retentionYears
	config.MaxBatch = maxBatch
	config.MaxPending = maxPending
	config.Clock = clock
	scope := Scope{TenantID: config.TenantID, RegionID: config.RegionID}
	return &Service{
		cfg:        config,
		scope:      scope,
		store:      config.WORMStore,
		repo:       config.Repository,
		alerts:     config.Alerts,
		reporter:   config.Reporter,
		buffer:     buffer,
		clock:      clock,
		watermark:  watermark,
		chainScope: "region:" + config.RegionID,
	}, nil
}

// Scope 返回服务绑定的租户与区域。
func (s *Service) Scope() (string, string) {
	return s.scope.TenantID, s.scope.RegionID
}

// Run 启动每日归档/锚定循环；启动时立即执行一次，随后按 interval 周期执行。
func (s *Service) Run(
	ctx context.Context,
	interval time.Duration,
	onResult func(RunResult),
	onError func(error),
) {
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	run := func() {
		result, err := s.RunOnce(ctx)
		if onResult != nil {
			onResult(result)
		}
		if err != nil && onError != nil {
			onError(err)
		}
	}
	run()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

// RunOnce 先重试缓冲任务，再执行一次归档、锚定与锚点上报。
func (s *Service) RunOnce(ctx context.Context) (RunResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock().UTC()
	result := RunResult{Archived: []Manifest{}, ExecutedAt: now}
	var failures []error
	anchorDate := now.Format("2006-01-02")

	s.retryPendingLocked(ctx, now, &result, &failures)

	if manifest, err := s.archiveLocked(ctx, now); err != nil {
		s.failLocked(ctx, "ARCHIVE", "", now, err)
		failures = append(failures, fmt.Errorf("archive: %w", err))
	} else if manifest != nil {
		result.Archived = append(result.Archived, *manifest)
		_ = s.buffer.Remove("ARCHIVE", "")
	}

	anchor, err := s.anchorLocked(ctx, now, anchorDate)
	if err != nil {
		s.failLocked(ctx, "ANCHOR", anchorDate, now, err)
		failures = append(failures, fmt.Errorf("anchor: %w", err))
	} else {
		result.Anchor = anchor
		_ = s.buffer.Remove("ANCHOR", anchorDate)
		if !anchor.ReportedToCenter {
			if reportErr := s.reportLocked(ctx, anchor, now); reportErr != nil {
				s.failLocked(ctx, "ANCHOR_REPORT", anchorDate, now, reportErr)
				failures = append(failures, fmt.Errorf("anchor report: %w", reportErr))
			} else {
				_ = s.buffer.Remove("ANCHOR_REPORT", anchorDate)
			}
		}
	}
	result.Pending = s.buffer.Len()
	result.Dropped = s.buffer.Dropped()
	return result, errors.Join(failures...)
}

func (s *Service) retryPendingLocked(
	ctx context.Context, now time.Time, result *RunResult, failures *[]error,
) {
	for _, task := range s.buffer.List() {
		var err error
		switch task.Operation {
		case "ARCHIVE":
			var manifest *Manifest
			manifest, err = s.archiveLocked(ctx, now)
			if err == nil && manifest != nil && result != nil {
				result.Archived = append(result.Archived, *manifest)
			}
		case "ANCHOR":
			_, err = s.anchorLocked(ctx, now, task.AnchorDate)
		case "ANCHOR_REPORT":
			err = s.retryReportLocked(ctx, task.AnchorDate, now)
		default:
			err = fmt.Errorf("未知缓冲任务操作: %s", task.Operation)
		}
		if err == nil {
			_ = s.buffer.Remove(task.Operation, task.AnchorDate)
			continue
		}
		task.Attempts++
		task.LastError = truncate(err.Error(), 240)
		_ = s.buffer.Update(task)
		*failures = append(*failures, fmt.Errorf("retry %s: %w", task.Operation, err))
	}
}

func (s *Service) retryReportLocked(ctx context.Context, anchorDate string, now time.Time) error {
	if s.reporter == nil {
		return nil
	}
	anchors, err := s.repo.ListAnchors(ctx, s.scope)
	if err != nil {
		return err
	}
	for _, anchor := range anchors {
		if anchor.AnchorDate != anchorDate {
			continue
		}
		return s.reportLocked(ctx, &anchor, now)
	}
	return nil
}

func (s *Service) archiveLocked(ctx context.Context, now time.Time) (*Manifest, error) {
	cutoff := now.AddDate(0, 0, -s.cfg.HotRetentionDays)
	lastSeq, err := s.repo.LastArchivedSequence(ctx, s.scope)
	if err != nil {
		return nil, fmt.Errorf("read archived sequence: %w", err)
	}
	records, err := s.repo.ListArchiveCandidates(ctx, s.scope, cutoff, lastSeq, s.cfg.MaxBatch)
	if err != nil {
		return nil, fmt.Errorf("list archive candidates: %w", err)
	}
	if len(records) == 0 {
		return nil, nil
	}
	first, last := records[0], records[len(records)-1]
	for _, record := range records {
		if record.TenantID != s.scope.TenantID || record.RegionID != s.scope.RegionID ||
			record.ChainScope != s.chainScope {
			return nil, fmt.Errorf("%w: 归档记录数据域不一致 seq=%d", ErrChainInvalid, record.Sequence)
		}
	}
	rootHash, problems := verifyRecordSegment(records)
	if len(problems) > 0 {
		for _, record := range records {
			if record.Sequence == 0 {
				return nil, fmt.Errorf("%w: seq_no 非法", ErrChainInvalid)
			}
		}
		return nil, fmt.Errorf("%w: %s", ErrChainInvalid, strings.Join(problems, "; "))
	}
	if existing, err := s.repo.FindArchive(ctx, s.scope, first.Sequence, last.Sequence); err != nil {
		return nil, fmt.Errorf("find existing archive: %w", err)
	} else if existing != nil {
		return existing, nil
	}
	data, err := EncodeRecords(records, s.watermark)
	if err != nil {
		return nil, err
	}
	checksum := sha256Hex(data)
	key := fmt.Sprintf(
		"audit/%s/%s/%s/%s-%d-%d.csv.gz",
		s.scope.TenantID,
		s.scope.RegionID,
		now.Format("2006/01/02"),
		safePathPart(s.chainScope),
		first.Sequence,
		last.Sequence,
	)
	object, err := s.store.Put(ctx, ArchiveBucket, key, data)
	if err != nil {
		return nil, fmt.Errorf("write archive object: %w", err)
	}
	manifest := Manifest{
		ArchiveID:        fmt.Sprintf("%s|%d|%d", s.chainScope, first.Sequence, last.Sequence),
		TenantID:         s.scope.TenantID,
		RegionID:         s.scope.RegionID,
		ChainScope:       s.chainScope,
		ArchiveDate:      now.Format("2006-01-02"),
		FromSeq:          first.Sequence,
		ToSeq:            last.Sequence,
		RecordCount:      len(records),
		PrevHash:         first.PreviousHash,
		RootHash:         rootHash,
		ObjectKey:        key,
		ObjectChecksum:   checksum,
		ObjectSize:       object.Size,
		Format:           FormatCSVGZ,
		HotRetentionDays: s.cfg.HotRetentionDays,
		RetentionYears:   s.cfg.ArchiveRetentionYears,
		DeleteAfter:      now.AddDate(s.cfg.ArchiveRetentionYears, 0, 0),
		Watermark:        s.watermark,
		ArchivedAt:       now,
	}
	manifestData, err := json.Marshal(manifest)
	if err != nil {
		return nil, fmt.Errorf("encode archive manifest: %w", err)
	}
	if _, err := s.store.Put(ctx, ArchiveBucket, key+".manifest.json", manifestData); err != nil {
		return nil, fmt.Errorf("write archive manifest: %w", err)
	}
	if err := s.repo.InsertArchive(ctx, manifest); err != nil {
		if existing, findErr := s.repo.FindArchive(ctx, s.scope, first.Sequence, last.Sequence); findErr == nil && existing != nil {
			return existing, nil
		}
		return nil, fmt.Errorf("insert archive index: %w", err)
	}
	return &manifest, nil
}

func (s *Service) anchorLocked(ctx context.Context, now time.Time, anchorDate string) (*Anchor, error) {
	chain, err := s.repo.VerifyChain(ctx, s.scope)
	if err != nil {
		return nil, fmt.Errorf("verify chain: %w", err)
	}
	if !chain.Valid {
		message := strings.Join(chain.Problems, "; ")
		s.alertLocked(ctx, "AUDIT_CHAIN_TAMPERED", "CRITICAL", "审计链校验失败，拒绝写入根哈希锚点: "+message, now)
		return nil, fmt.Errorf("%w: %s", ErrChainInvalid, message)
	}
	anchors, err := s.repo.ListAnchors(ctx, s.scope)
	if err != nil {
		return nil, fmt.Errorf("list anchors: %w", err)
	}
	var previous *Anchor
	for index := range anchors {
		anchor := &anchors[index]
		if anchor.AnchorDate == anchorDate && anchor.ChainLength == chain.Length &&
			strings.EqualFold(anchor.RootHash, chain.RootHash) {
			return anchor, nil
		}
		if anchor.AnchorDate < anchorDate && (previous == nil || anchor.AnchorDate > previous.AnchorDate) {
			previous = anchor
		}
	}
	anchor := Anchor{
		TenantID:    s.scope.TenantID,
		RegionID:    s.scope.RegionID,
		ChainScope:  s.chainScope,
		AnchorDate:  anchorDate,
		ChainLength: chain.Length,
		RootHash:    chain.RootHash,
		AnchoredAt:  now,
	}
	if previous != nil {
		anchor.PreviousAnchorDate = previous.AnchorDate
		anchor.PreviousRootHash = previous.RootHash
	}
	key := fmt.Sprintf(
		"anchors/%s/%s/%s/%d.json",
		s.scope.TenantID, s.scope.RegionID, anchorDate, chain.Length,
	)
	anchor.ObjectKey = key
	payload, err := json.Marshal(anchor)
	if err != nil {
		return nil, fmt.Errorf("encode anchor object: %w", err)
	}
	object, err := s.store.Put(ctx, AnchorBucket, key, payload)
	if err != nil {
		return nil, fmt.Errorf("write anchor object: %w", err)
	}
	anchor.ObjectChecksum = object.Checksum
	if err := s.repo.SaveAnchor(ctx, anchor); err != nil {
		return nil, fmt.Errorf("save anchor index: %w", err)
	}
	return &anchor, nil
}

func (s *Service) reportLocked(ctx context.Context, anchor *Anchor, now time.Time) error {
	if s.reporter == nil {
		return nil
	}
	if err := s.reporter.ReportAnchor(ctx, *anchor); err != nil {
		return err
	}
	reportedAt := now.UTC()
	if err := s.repo.MarkAnchorReported(ctx, s.scope, anchor.AnchorDate, reportedAt); err != nil {
		return fmt.Errorf("mark anchor reported: %w", err)
	}
	anchor.ReportedToCenter = true
	anchor.ReportedAt = &reportedAt
	return nil
}

// Verify 校验当前热链、全部归档对象与每日锚点的完整性、连续性与热链匹配。
func (s *Service) Verify(ctx context.Context) (VerifyReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock().UTC()
	report := VerifyReport{
		Archives:       []ArchiveVerification{},
		Anchors:        []AnchorVerification{},
		DeletionProofs: []DeletionProofVerification{},
		Problems:       []string{},
		CheckedAt:      now,
	}
	chain, err := s.repo.VerifyChain(ctx, s.scope)
	if err != nil {
		return report, fmt.Errorf("verify chain: %w", err)
	}
	report.Chain = chain
	if !chain.Valid {
		report.Problems = append(report.Problems, "审计热链校验失败")
	}

	proofRecords, err := s.repo.ListDeletionProofs(ctx, s.scope)
	if err != nil {
		return report, fmt.Errorf("list deletion proofs: %w", err)
	}
	deletionValid := true
	deletedArchiveByID := map[string]DeletedArchive{}
	proofAnchorBySeq := map[int64]string{}
	for _, record := range proofRecords {
		item := DeletionProofVerification{
			ProofID:   record.ProofID,
			ObjectKey: record.ObjectKey,
			Problems:  []string{},
		}
		data, getErr := s.store.Get(ctx, DeletionProofBucket, record.ObjectKey)
		if getErr != nil {
			item.Problems = append(item.Problems, "删除证明对象不可读: "+getErr.Error())
		} else {
			item.ChecksumValid = sha256Hex(data) == record.ObjectChecksum
			if !item.ChecksumValid {
				item.Problems = append(item.Problems, "删除证明对象校验和不一致")
			}
			var stored DeletionProof
			if unmarshalErr := json.Unmarshal(data, &stored); unmarshalErr != nil {
				item.Problems = append(item.Problems, "删除证明对象 JSON 非法")
			} else {
				problems := compareDeletionProof(stored, record.DeletionProof)
				item.ContentValid = len(problems) == 0
				if len(problems) > 0 {
					item.Problems = append(item.Problems, problems...)
				}
			}
		}
		item.Valid = item.ChecksumValid && item.ContentValid && len(item.Problems) == 0
		if !item.Valid {
			deletionValid = false
			report.Problems = append(report.Problems, fmt.Sprintf("删除证明 %s 校验失败", record.ProofID))
		} else {
			for _, archive := range record.DeletedArchives {
				deletedArchiveByID[archive.ArchiveID] = archive
			}
			for _, snapshot := range record.AnchorSnapshots {
				if snapshot.ChainLength > 0 && snapshot.RootHash != "" {
					proofAnchorBySeq[snapshot.ChainLength] = snapshot.RootHash
				}
			}
		}
		report.DeletionProofs = append(report.DeletionProofs, item)
	}

	archives, err := s.repo.ListArchives(ctx, s.scope)
	if err != nil {
		return report, fmt.Errorf("list archives: %w", err)
	}
	archiveValid := true
	archiveHashBySeq := map[int64]string{}
	for _, manifest := range archives {
		item := ArchiveVerification{
			ArchiveID:       manifest.ArchiveID,
			ObjectKey:       manifest.ObjectKey,
			Deleted:         manifest.DeletionProofID != "",
			DeletionProofID: manifest.DeletionProofID,
			Problems:        []string{},
		}
		if item.Deleted {
			deleted, covered := deletedArchiveByID[manifest.ArchiveID]
			if !covered {
				item.Problems = append(item.Problems, "删除证明未覆盖已删除归档")
			} else {
				if deleted.ObjectKey != manifest.ObjectKey ||
					!strings.EqualFold(deleted.ObjectChecksum, manifest.ObjectChecksum) ||
					deleted.FromSeq != manifest.FromSeq || deleted.ToSeq != manifest.ToSeq {
					item.Problems = append(item.Problems, "删除证明归档条目与归档索引不一致")
				} else {
					item.ChecksumValid = true
				}
			}
			item.ChainValid = len(item.Problems) == 0
			item.Valid = item.ChecksumValid && item.ChainValid
			if !item.Valid {
				archiveValid = false
				report.Problems = append(report.Problems, fmt.Sprintf("已删除归档 %s 的删除证明校验失败", manifest.ArchiveID))
			}
			report.Archives = append(report.Archives, item)
			continue
		}
		data, getErr := s.store.Get(ctx, ArchiveBucket, manifest.ObjectKey)
		if getErr != nil {
			item.Problems = append(item.Problems, "归档对象不可读: "+getErr.Error())
		} else {
			item.ChecksumValid = sha256Hex(data) == manifest.ObjectChecksum && int64(len(data)) == manifest.ObjectSize
			if !item.ChecksumValid {
				item.Problems = append(item.Problems, "归档对象校验和不一致")
			}
			records, watermark, decodeErr := DecodeRecords(data)
			if decodeErr != nil {
				item.Problems = append(item.Problems, decodeErr.Error())
			} else {
				if watermark != manifest.Watermark {
					item.Problems = append(item.Problems, "归档水印不一致")
				}
				if len(records) != manifest.RecordCount {
					item.Problems = append(item.Problems, fmt.Sprintf("归档记录数不一致: 期望 %d 实际 %d", manifest.RecordCount, len(records)))
				}
				if len(records) > 0 {
					if records[0].Sequence != manifest.FromSeq || records[len(records)-1].Sequence != manifest.ToSeq {
						item.Problems = append(item.Problems, "归档序号边界与索引不一致")
					}
					if !strings.EqualFold(records[0].PreviousHash, manifest.PrevHash) {
						item.Problems = append(item.Problems, "归档首条 prev_hash 与清单不一致")
					}
					root, problems := verifyRecordSegment(records)
					if !strings.EqualFold(root, manifest.RootHash) {
						item.Problems = append(item.Problems, "归档根哈希与清单不一致")
					}
					item.Problems = append(item.Problems, problems...)
					for _, record := range records {
						if record.TenantID != manifest.TenantID || record.RegionID != manifest.RegionID ||
							record.ChainScope != manifest.ChainScope {
							item.Problems = append(item.Problems, fmt.Sprintf("归档记录链域不一致: seq=%d", record.Sequence))
							break
						}
						archiveHashBySeq[record.Sequence] = record.Hash
					}
				}
			}
		}
		item.ChainValid = len(item.Problems) == 0
		item.Valid = item.ChecksumValid && item.ChainValid
		if !item.Valid {
			archiveValid = false
			report.Problems = append(report.Problems, fmt.Sprintf("归档 %s 校验失败", manifest.ArchiveID))
		}
		report.Archives = append(report.Archives, item)
	}

	anchors, err := s.repo.ListAnchors(ctx, s.scope)
	if err != nil {
		return report, fmt.Errorf("list anchors: %w", err)
	}
	anchorValid := true
	zeroHash := strings.Repeat("0", sha256.Size*2)
	for index := range anchors {
		anchor := anchors[index]
		item := AnchorVerification{
			AnchorDate:  anchor.AnchorDate,
			ChainLength: anchor.ChainLength,
			RootHash:    anchor.RootHash,
			Problems:    []string{},
		}
		data, getErr := s.store.Get(ctx, AnchorBucket, anchor.ObjectKey)
		if getErr != nil {
			item.Problems = append(item.Problems, "锚点对象不可读: "+getErr.Error())
		} else {
			item.ChecksumValid = sha256Hex(data) == anchor.ObjectChecksum
			if !item.ChecksumValid {
				item.Problems = append(item.Problems, "锚点对象校验和不一致")
			}
			var stored Anchor
			if unmarshalErr := json.Unmarshal(data, &stored); unmarshalErr != nil {
				item.Problems = append(item.Problems, "锚点对象 JSON 非法")
			} else if stored.TenantID != anchor.TenantID || stored.RegionID != anchor.RegionID ||
				stored.ChainScope != anchor.ChainScope || stored.AnchorDate != anchor.AnchorDate ||
				stored.ChainLength != anchor.ChainLength || !strings.EqualFold(stored.RootHash, anchor.RootHash) ||
				stored.ObjectKey != anchor.ObjectKey {
				item.Problems = append(item.Problems, "锚点对象内容与索引不一致")
			}
		}
		if anchor.ChainLength == 0 {
			item.ChainMatch = anchor.RootHash == zeroHash
		} else {
			hash, hashErr := s.repo.HashAtSequence(ctx, s.scope, anchor.ChainLength)
			if errors.Is(hashErr, ErrSequenceNotFound) {
				if archivedHash, ok := archiveHashBySeq[anchor.ChainLength]; ok {
					hash, hashErr = archivedHash, nil
				} else if proofHash, ok := proofAnchorBySeq[anchor.ChainLength]; ok {
					hash, hashErr = proofHash, nil
				}
			}
			if hashErr != nil {
				item.Problems = append(item.Problems, "热链缺少锚点序号记录: "+hashErr.Error())
			} else {
				item.ChainMatch = strings.EqualFold(hash, anchor.RootHash)
				if !item.ChainMatch {
					item.Problems = append(item.Problems, "锚点根哈希与热链同序号记录不一致")
				}
			}
		}
		if index > 0 {
			prev := anchors[index-1]
			if anchor.AnchorDate <= prev.AnchorDate {
				item.Problems = append(item.Problems, "锚点日期未单调递增")
			}
			if anchor.ChainLength < prev.ChainLength {
				item.Problems = append(item.Problems, "锚点链长度回退")
			}
			if anchor.ChainLength == prev.ChainLength && !strings.EqualFold(anchor.RootHash, prev.RootHash) {
				item.Problems = append(item.Problems, "相同链长度的锚点根哈希不一致")
			}
			if anchor.PreviousAnchorDate != "" && anchor.PreviousAnchorDate != prev.AnchorDate {
				item.Problems = append(item.Problems, "前序锚点日期不连续")
			}
			if anchor.PreviousRootHash != "" && !strings.EqualFold(anchor.PreviousRootHash, prev.RootHash) {
				item.Problems = append(item.Problems, "前序锚点根哈希不一致")
			}
		}
		item.Valid = item.ChecksumValid && item.ChainMatch && len(item.Problems) == 0
		if !item.Valid {
			anchorValid = false
			report.Problems = append(report.Problems, fmt.Sprintf("锚点 %s 校验失败", anchor.AnchorDate))
		}
		report.Anchors = append(report.Anchors, item)
	}
	report.Valid = chain.Valid && archiveValid && anchorValid && deletionValid
	return report, nil
}

func (s *Service) failLocked(
	ctx context.Context, operation, anchorDate string, now time.Time, cause error,
) {
	task := PendingTask{
		Operation:   operation,
		AnchorDate:  anchorDate,
		RequestedAt: now,
		Attempts:    1,
		LastError:   truncate(cause.Error(), 240),
	}
	dropped, _ := s.buffer.Add(task)
	if dropped {
		s.alertLocked(ctx, "AUDIT_ARCHIVE_BUFFER_FULL", "CRITICAL",
			fmt.Sprintf("归档失败缓冲已达上限 %d，最旧任务被丢弃", s.cfg.MaxPending), now)
	}
	code := "AUDIT_ARCHIVE_FAILED"
	if operation == "ANCHOR_REPORT" {
		code = "AUDIT_ANCHOR_REPORT_FAILED"
	}
	s.alertLocked(ctx, code, "CRITICAL",
		fmt.Sprintf("%s 操作失败: %s", operation, truncate(cause.Error(), 800)), now)
}

func (s *Service) alertLocked(ctx context.Context, code, severity, message string, now time.Time) {
	if s.alerts == nil {
		return
	}
	_ = s.alerts.Raise(ctx, Alert{
		Code:     code,
		Severity: severity,
		Message:  message,
		TenantID: s.scope.TenantID,
		RegionID: s.scope.RegionID,
		At:       now,
	})
}

func safePathPart(value string) string {
	replacer := strings.NewReplacer(":", "_", "/", "_", "\\", "_", " ", "_")
	return replacer.Replace(value)
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}

// HexSHA256 计算数据校验和，供外部测试与调用方复用。
func HexSHA256(data []byte) string {
	return hex.EncodeToString(sha256Sum(data))
}

func sha256Sum(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}
