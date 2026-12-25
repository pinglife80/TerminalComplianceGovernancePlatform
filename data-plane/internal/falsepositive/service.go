package falsepositive

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Options 是 Service 的可选配置；零值回落到安全默认值。
type Options struct {
	Now         func() time.Time
	IDGenerator func(prefix string) string
	Audit       AuditSink
	Unblocker   ListUnblocker
	AlertCloser AlertCloser
}

// Service 实现误报标记、名单误命中动态解封联动、样例反馈与改进项生成。
type Service struct {
	store       Store
	audit       AuditSink
	unblocker   ListUnblocker
	alertCloser AlertCloser
	now         func() time.Time
	idGen       func(prefix string) string
	mu          sync.Mutex
}

// NewService 创建误报复核服务；store 必填。
func NewService(store Store, options Options) (*Service, error) {
	if store == nil {
		return nil, errors.New("falsepositive: store is required")
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.IDGenerator == nil {
		options.IDGenerator = randomID
	}
	if options.Audit == nil {
		options.Audit = NewMemoryAuditSink()
	}
	return &Service{
		store:       store,
		audit:       options.Audit,
		unblocker:   options.Unblocker,
		alertCloser: options.AlertCloser,
		now:         options.Now,
		idGen:       options.IDGenerator,
	}, nil
}

// Mark 标记检测结果为独立误报并完成复核闭环。
func (s *Service) Mark(ctx context.Context, scope Scope, actor string, req MarkRequest) (MarkResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !scope.Valid() {
		return MarkResult{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "system"
	}
	if len(actor) > MaxActorLength {
		return MarkResult{}, fmt.Errorf("%w: actor 不能超过 %d 字符", ErrValidation, MaxActorLength)
	}
	resultID := strings.TrimSpace(req.ResultID)
	if err := validateRef("resultId", resultID); err != nil {
		return MarkResult{}, err
	}
	reason := strings.TrimSpace(req.Reason)
	if err := ValidateReason(reason); err != nil {
		return MarkResult{}, err
	}
	listID := strings.TrimSpace(req.ListID)
	entryID := strings.TrimSpace(req.EntryID)
	unblockRequested := listID != "" || entryID != ""
	if unblockRequested {
		if listID == "" || entryID == "" {
			return MarkResult{}, fmt.Errorf("%w: 名单误命中解封必须同时提供 listId 与 entryId", ErrValidation)
		}
		if err := validateRef("listId", listID); err != nil {
			return MarkResult{}, err
		}
		if err := validateRef("entryId", entryID); err != nil {
			return MarkResult{}, err
		}
	}
	category, err := normalizeCategory(req.Category, unblockRequested)
	if err != nil {
		return MarkResult{}, err
	}

	snapshot, err := s.store.FindResult(ctx, scope, resultID)
	if err != nil {
		return MarkResult{}, err
	}
	if snapshot.FalsePositive {
		bundle, ok, err := s.store.GetByResult(ctx, scope, resultID)
		if err != nil {
			return MarkResult{}, err
		}
		if !ok {
			return MarkResult{}, fmt.Errorf("%w: 检测结果已标记误报但缺少复核记录", ErrValidation)
		}
		return MarkResult{
			AlreadyMarked: true,
			Review:        bundle.Review,
			Sample:        bundle.Sample,
			Improvement:   bundle.Improvement,
		}, nil
	}
	if snapshot.Verdict != "FAIL" {
		return MarkResult{}, fmt.Errorf("%w: 仅 FAIL 检测结果可标记误报", ErrValidation)
	}

	now := s.now().UTC().Truncate(time.Microsecond)
	reviewID := s.idGen("fp")
	sampleID := s.idGen("smp")
	improvementID := s.idGen("imp")
	listUnblocked := false
	listUnblockCount := 0
	alertsClosed := 0
	if unblockRequested {
		if s.unblocker == nil {
			return MarkResult{}, fmt.Errorf("%w: 名单误命中解封能力未启用", ErrUnblock)
		}
		unblockReason := truncateRunes("误报误命中解封 "+reviewID+"："+reason, MaxReasonLength)
		updated, err := s.unblocker.UnblockEntry(ctx, scope, actor, listID, entryID, unblockReason)
		if err != nil {
			return MarkResult{}, fmt.Errorf("%w: %v", ErrUnblock, err)
		}
		listUnblocked = true
		listUnblockCount = updated
		if s.alertCloser != nil && snapshot.DeviceIDHash != "" && snapshot.RuleID != "" {
			alertNote := truncateRunes("动态解封自动关闭关联告警 "+reviewID+"："+reason, MaxReasonLength)
			closed, err := s.alertCloser.CloseRelatedByDeviceRule(
				ctx, scope.TenantID, scope.RegionID,
				snapshot.DeviceIDHash, snapshot.RuleID, actor, alertNote)
			if err != nil {
				return MarkResult{}, fmt.Errorf("%w: %v", ErrAlertClose, err)
			}
			alertsClosed = closed
		}
	}

	review := Review{
		ReviewID: reviewID, TenantID: scope.TenantID, RegionID: scope.RegionID,
		ResultID: resultID, RuleID: snapshot.RuleID, RuleVersion: snapshot.RuleVersion,
		DeviceIDHash: snapshot.DeviceIDHash, Category: category, Reason: reason,
		ListUnblockRequested: unblockRequested, ListID: listID, EntryID: entryID,
		ListUnblocked: listUnblocked, ListUnblockCount: listUnblockCount,
		SampleID: sampleID, ImprovementID: improvementID, MarkedBy: actor, MarkedAt: now,
	}
	sample := Sample{
		SampleID: sampleID, TenantID: scope.TenantID, RegionID: scope.RegionID,
		RuleID: snapshot.RuleID, RuleVersion: snapshot.RuleVersion, ResultID: resultID,
		EventID: snapshot.EventID, DeviceIDHash: snapshot.DeviceIDHash,
		ExpectedVerdict: "PASS",
		MatchedEvidence: append([]string(nil), snapshot.MatchedEvidence...),
		Source:          SampleSourceFalsePositive, Reason: reason, CreatedBy: actor, CreatedAt: now,
	}
	if sample.MatchedEvidence == nil {
		sample.MatchedEvidence = []string{}
	}
	improvement := Improvement{
		ImprovementID: improvementID, TenantID: scope.TenantID, RegionID: scope.RegionID,
		RuleID: snapshot.RuleID, RuleVersion: snapshot.RuleVersion, Category: category,
		Status: ImprovementStatusOpen,
		Summary: truncateRunes(
			"规则 "+snapshot.RuleID+"@"+snapshot.RuleVersion+" 误报复核："+reason, MaxSummaryLength),
		SourceReviewID: reviewID, CreatedBy: actor, CreatedAt: now, UpdatedAt: now,
	}

	created, err := s.store.Mark(ctx, scope, review, sample, improvement)
	if err != nil {
		return MarkResult{}, err
	}
	result := MarkResult{
		AlreadyMarked: !created,
		Review:        review,
		Sample:        sample,
		Improvement:   improvement,
	}
	if !created {
		bundle, ok, err := s.store.GetByResult(ctx, scope, resultID)
		if err != nil {
			return MarkResult{}, err
		}
		if ok {
			result.Review = bundle.Review
			result.Sample = bundle.Sample
			result.Improvement = bundle.Improvement
		}
	}
	if err := s.audit.Record(ctx, AuditEvent{
		Scope:    scope,
		Actor:    actor,
		Action:   AuditActionMarked,
		Resource: "compliance_result:" + resultID,
		Result:   "SUCCESS",
		Reason:   reason,
		Detail: map[string]any{
			"reviewId":             result.Review.ReviewID,
			"resultId":             resultID,
			"ruleId":               result.Review.RuleID,
			"ruleVersion":          result.Review.RuleVersion,
			"category":             result.Review.Category,
			"listUnblockRequested": result.Review.ListUnblockRequested,
			"listId":               result.Review.ListID,
			"entryId":              result.Review.EntryID,
			"listUnblocked":        result.Review.ListUnblocked,
			"listUnblockCount":     result.Review.ListUnblockCount,
			"alertsClosed":         alertsClosed,
			"sampleId":             result.Review.SampleID,
			"improvementId":        result.Review.ImprovementID,
			"alreadyMarked":        result.AlreadyMarked,
		},
		At: now,
	}); err != nil {
		return MarkResult{}, err
	}
	return result, nil
}

// ListReviews 分页查询误报复核记录。
func (s *Service) ListReviews(
	ctx context.Context, scope Scope, filter ReviewFilter, paging Paging) (Page[Review], error) {
	if !scope.Valid() {
		return Page[Review]{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	normalized, err := normalizePaging(paging)
	if err != nil {
		return Page[Review]{}, err
	}
	filter.ResultID = strings.TrimSpace(filter.ResultID)
	filter.RuleID = strings.TrimSpace(filter.RuleID)
	filter.Category = strings.ToUpper(strings.TrimSpace(filter.Category))
	if filter.Category != "" && !ValidateCategory(filter.Category) {
		return Page[Review]{}, fmt.Errorf("%w: category 必须为 RULE、LIST、EVIDENCE 或 OTHER", ErrValidation)
	}
	return s.store.ListReviews(ctx, scope, filter, normalized)
}

// ListSamples 分页查询规则样例库。
func (s *Service) ListSamples(
	ctx context.Context, scope Scope, filter SampleFilter, paging Paging) (Page[Sample], error) {
	if !scope.Valid() {
		return Page[Sample]{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	normalized, err := normalizePaging(paging)
	if err != nil {
		return Page[Sample]{}, err
	}
	filter.RuleID = strings.TrimSpace(filter.RuleID)
	filter.ResultID = strings.TrimSpace(filter.ResultID)
	return s.store.ListSamples(ctx, scope, filter, normalized)
}

// ListImprovements 分页查询改进项。
func (s *Service) ListImprovements(
	ctx context.Context, scope Scope, filter ImprovementFilter, paging Paging) (Page[Improvement], error) {
	if !scope.Valid() {
		return Page[Improvement]{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	normalized, err := normalizePaging(paging)
	if err != nil {
		return Page[Improvement]{}, err
	}
	filter.RuleID = strings.TrimSpace(filter.RuleID)
	filter.Status = strings.ToUpper(strings.TrimSpace(filter.Status))
	if filter.Status != "" && filter.Status != ImprovementStatusOpen &&
		filter.Status != "IN_PROGRESS" && filter.Status != "CLOSED" {
		return Page[Improvement]{}, fmt.Errorf("%w: status 必须为 OPEN、IN_PROGRESS 或 CLOSED", ErrValidation)
	}
	return s.store.ListImprovements(ctx, scope, filter, normalized)
}

func randomID(prefix string) string {
	var buffer [8]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(buffer[:])
}
