// Package fingerprint 实现被动指纹提取、设备类型分类、指纹库运营与误识别复核
// （FR-IDN-03/FR-IDN-05、系统设计 §5.3）。
package fingerprint

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// 分类匹配方式与人工复核状态。
const (
	MatchExact    = "EXACT"
	MatchPrefix   = "PREFIX"
	MatchContains = "CONTAINS"

	ReviewOpen      = "OPEN"
	ReviewConfirmed = "CONFIRMED"
	ReviewCorrected = "CORRECTED"
	ReviewDismissed = "DISMISSED"

	// ReviewConfidenceThreshold 是低置信度人工复核阈值（系统设计 §5.3）。
	ReviewConfidenceThreshold = 0.6
)

var (
	// ErrInvalid 表示指纹规则或复核请求参数非法。
	ErrInvalid = errors.New("fingerprint: invalid request")
	// ErrNotFound 表示指纹规则或复核记录不存在。
	ErrNotFound = errors.New("fingerprint: not found")
	// ErrConflict 表示规则模式冲突或复核记录已处理。
	ErrConflict = errors.New("fingerprint: conflict")
)

// Scope 限制一次数据库操作只能访问一个租户与区域。
type Scope struct {
	TenantID string
	RegionID string
}

// Rule 是设备指纹分类规则。
type Rule struct {
	FingerprintID string    `json:"fingerprintId"`
	TenantID      string    `json:"tenantId"`
	RegionID      string    `json:"regionId"`
	Name          string    `json:"name"`
	SignalType    string    `json:"signalType"`
	MatchType     string    `json:"matchType"`
	Pattern       string    `json:"pattern"`
	DeviceType    string    `json:"deviceType"`
	Vendor        string    `json:"vendor,omitempty"`
	Model         string    `json:"model,omitempty"`
	OSType        string    `json:"osType,omitempty"`
	Confidence    float64   `json:"confidence"`
	Priority      int       `json:"priority"`
	Enabled       bool      `json:"enabled"`
	Version       int       `json:"version"`
	CreatedBy     string    `json:"createdBy"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedBy     string    `json:"updatedBy"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// UpsertRuleInput 是新增或更新指纹规则的参数。
type UpsertRuleInput struct {
	FingerprintID string
	Name          string
	SignalType    string
	MatchType     string
	Pattern       string
	DeviceType    string
	Vendor        string
	Model         string
	OSType        string
	Confidence    float64
	Priority      int
	Enabled       *bool
	Actor         string
}

// Classification 是一次事件指纹分类结果。
type Classification struct {
	Matched        bool    `json:"matched"`
	DeviceType     string  `json:"deviceType,omitempty"`
	Confidence     float64 `json:"confidence"`
	FingerprintID  string  `json:"fingerprintId,omitempty"`
	Vendor         string  `json:"vendor,omitempty"`
	Model          string  `json:"model,omitempty"`
	OSType         string  `json:"osType,omitempty"`
	SignalType     string  `json:"signalType,omitempty"`
	SignalValue    string  `json:"signalValue,omitempty"`
	ReviewRequired bool    `json:"reviewRequired"`
}

// Review 是低置信度分类或误识别的人工复核记录。
type Review struct {
	ReviewID           string     `json:"reviewId"`
	TenantID           string     `json:"tenantId"`
	RegionID           string     `json:"regionId"`
	DeviceID           string     `json:"deviceId,omitempty"`
	DeviceIDHash       string     `json:"deviceIdHash"`
	EventID            string     `json:"eventId,omitempty"`
	FingerprintID      string     `json:"fingerprintId,omitempty"`
	ObservedType       string     `json:"observedType"`
	ObservedConfidence float64    `json:"observedConfidence"`
	SignalType         string     `json:"signalType,omitempty"`
	SignalValue        string     `json:"signalValue,omitempty"`
	Status             string     `json:"status"`
	ReviewedType       string     `json:"reviewedType,omitempty"`
	ReviewedBy         string     `json:"reviewedBy,omitempty"`
	ReviewNote         string     `json:"reviewNote,omitempty"`
	ReviewedAt         *time.Time `json:"reviewedAt,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
}

// ReviewInput 是创建复核记录的参数。
type ReviewInput struct {
	DeviceID           string
	DeviceIDHash       string
	EventID            string
	FingerprintID      string
	ObservedType       string
	ObservedConfidence float64
	SignalType         string
	SignalValue        string
}

// ResolutionInput 是人工处理复核记录的参数。
type ResolutionInput struct {
	Decision     string
	ReviewedType string
	Note         string
	Actor        string
}

// TypeAccuracy 是按设备类型聚合的复核准确率。
type TypeAccuracy struct {
	DeviceType string  `json:"deviceType"`
	Total      int     `json:"total"`
	Confirmed  int     `json:"confirmed"`
	Corrected  int     `json:"corrected"`
	Dismissed  int     `json:"dismissed"`
	Open       int     `json:"open"`
	Accuracy   float64 `json:"accuracy"`
}

// AccuracyStats 是指纹库与分类复核准确率统计。
type AccuracyStats struct {
	RuleCount        int            `json:"ruleCount"`
	EnabledRuleCount int            `json:"enabledRuleCount"`
	ReviewedCount    int            `json:"reviewedCount"`
	ConfirmedCount   int            `json:"confirmedCount"`
	CorrectedCount   int            `json:"correctedCount"`
	DismissedCount   int            `json:"dismissedCount"`
	OpenReviewCount  int            `json:"openReviewCount"`
	Accuracy         float64        `json:"accuracy"`
	ByDeviceType     []TypeAccuracy `json:"byDeviceType"`
}

// Store 持久化指纹规则、复核记录并计算准确率统计。
type Store interface {
	SaveRule(context.Context, Scope, Rule) (Rule, error)
	ListRules(context.Context, Scope) ([]Rule, error)
	RecordReview(context.Context, Scope, Review) (Review, error)
	ListReviews(context.Context, Scope, string) ([]Review, error)
	ResolveReview(context.Context, Scope, string, string, string, string, string, time.Time) (Review, error)
	Accuracy(context.Context, Scope) (AccuracyStats, error)
}

// txReviewStore 允许事件入库事务内创建复核记录，保证与设备分类同一事务原子提交。
type txReviewStore interface {
	RecordReviewTx(context.Context, pgx.Tx, Scope, Review) (Review, error)
}

// AuditWriter 将指纹库运营操作追加到区域审计链。
type AuditWriter interface {
	Record(ctx context.Context, scope Scope, actor, action, resource string,
		before, after map[string]any, result string, occurredAt time.Time) error
}

type cachedRules struct {
	rules  []Rule
	loaded time.Time
}

// Service 提供指纹规则管理、事件指纹分类、复核与准确率统计。
type Service struct {
	store      Store
	audit      AuditWriter
	extractors []SignalExtractor
	now        func() time.Time
	cacheTTL   time.Duration
	cacheMu    sync.RWMutex
	cache      map[string]cachedRules
}

// ServiceOption 覆盖指纹服务默认行为。
type ServiceOption func(*Service)

// WithClock 注入确定性时钟。
func WithClock(now func() time.Time) ServiceOption {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

// WithCacheTTL 设置规则缓存有效期；<=0 时使用默认 30 秒。
func WithCacheTTL(ttl time.Duration) ServiceOption {
	return func(s *Service) {
		if ttl > 0 {
			s.cacheTTL = ttl
		}
	}
}

// NewService 构建指纹库服务并注册默认提取器（UA/JA3/DHCP Option 55/SNMP 描述）。
func NewService(store Store, audit AuditWriter, options ...ServiceOption) *Service {
	service := &Service{
		store:      store,
		audit:      audit,
		extractors: defaultExtractors(),
		now:        time.Now,
		cacheTTL:   30 * time.Second,
		cache:      make(map[string]cachedRules),
	}
	for _, option := range options {
		option(service)
	}
	return service
}

// ListRules 返回当前租户/区域的指纹规则（优先级降序、置信度降序）。
func (s *Service) ListRules(ctx context.Context, scope Scope) ([]Rule, error) {
	if err := validateScope(scope); err != nil {
		return nil, err
	}
	rules, err := s.store.ListRules(ctx, scope)
	if err != nil {
		return nil, err
	}
	if rules == nil {
		rules = []Rule{}
	}
	sortRules(rules)
	return rules, nil
}

// UpsertRule 新增或更新指纹规则，写区域审计并立即刷新分类缓存。
func (s *Service) UpsertRule(ctx context.Context, scope Scope, input UpsertRuleInput) (Rule, error) {
	if err := validateScope(scope); err != nil {
		return Rule{}, err
	}
	normalized, err := normalizeUpsertInput(input)
	if err != nil {
		return Rule{}, err
	}
	actor := normalizeActor(normalized.Actor)
	now := s.now().UTC()
	existingRules, err := s.store.ListRules(ctx, scope)
	if err != nil {
		return Rule{}, err
	}
	var existing *Rule
	if normalized.FingerprintID != "" {
		for index := range existingRules {
			if existingRules[index].FingerprintID == normalized.FingerprintID {
				copied := existingRules[index]
				existing = &copied
				break
			}
		}
		if existing == nil {
			return Rule{}, ErrNotFound
		}
	}
	rule := Rule{
		FingerprintID: normalized.FingerprintID,
		TenantID:      scope.TenantID,
		RegionID:      scope.RegionID,
		Name:          normalized.Name,
		SignalType:    normalized.SignalType,
		MatchType:     normalized.MatchType,
		Pattern:       normalized.Pattern,
		DeviceType:    normalized.DeviceType,
		Vendor:        normalized.Vendor,
		Model:         normalized.Model,
		OSType:        normalized.OSType,
		Confidence:    normalized.Confidence,
		Priority:      normalized.Priority,
		Enabled:       true,
		Version:       1,
		CreatedBy:     actor,
		CreatedAt:     now,
		UpdatedBy:     actor,
		UpdatedAt:     now,
	}
	if normalized.Enabled != nil {
		rule.Enabled = *normalized.Enabled
	}
	var before map[string]any
	if existing != nil {
		rule.FingerprintID = existing.FingerprintID
		rule.Enabled = existing.Enabled
		if normalized.Enabled != nil {
			rule.Enabled = *normalized.Enabled
		}
		rule.Version = existing.Version + 1
		rule.CreatedBy = existing.CreatedBy
		rule.CreatedAt = existing.CreatedAt
		before = ruleAuditState(*existing)
	} else {
		rule.FingerprintID = newFingerprintID()
	}
	saved, err := s.store.SaveRule(ctx, scope, rule)
	if err != nil {
		return Rule{}, err
	}
	s.invalidate(scope)
	if s.audit != nil {
		if auditErr := s.audit.Record(ctx, scope, actor, "fingerprint.upsert",
			"fingerprint:"+saved.FingerprintID, before, ruleAuditState(saved), "SUCCESS", now); auditErr != nil {
			return Rule{}, auditErr
		}
	}
	return saved, nil
}

// Classify 从事件字段提取被动指纹并匹配规则，输出设备类型与置信度。
// 置信度低于 0.6 时 ReviewRequired=true，由调用方记录人工复核。
func (s *Service) Classify(
	ctx context.Context, scope Scope, fields map[string]any,
) (Classification, bool, error) {
	if err := validateScope(scope); err != nil {
		return Classification{}, false, err
	}
	signals := s.extract(fields)
	if len(signals) == 0 {
		return Classification{}, false, nil
	}
	rules, err := s.rulesForScope(ctx, scope)
	if err != nil {
		return Classification{}, false, err
	}
	var best *Classification
	bestPriority := -1
	bestSpecificity := -1
	for _, signal := range signals {
		for _, rule := range rules {
			if !rule.Enabled || rule.SignalType != signal.Type || !rule.matches(signal.Value) {
				continue
			}
			candidate := Classification{
				Matched:       true,
				DeviceType:    rule.DeviceType,
				Confidence:    rule.Confidence,
				FingerprintID: rule.FingerprintID,
				Vendor:        rule.Vendor,
				Model:         rule.Model,
				OSType:        rule.OSType,
				SignalType:    signal.Type,
				SignalValue:   truncateText(signal.Value, 512),
			}
			specificity := matchSpecificity(rule.MatchType)
			if best == nil || candidate.Confidence > best.Confidence ||
				(candidate.Confidence == best.Confidence && rule.Priority > bestPriority) ||
				(candidate.Confidence == best.Confidence && rule.Priority == bestPriority &&
					specificity > bestSpecificity) ||
				(candidate.Confidence == best.Confidence && rule.Priority == bestPriority &&
					specificity == bestSpecificity && rule.FingerprintID < best.FingerprintID) {
				copied := candidate
				best = &copied
				bestPriority = rule.Priority
				bestSpecificity = specificity
			}
		}
	}
	if best == nil {
		return Classification{}, false, nil
	}
	best.ReviewRequired = best.Confidence < ReviewConfidenceThreshold
	return *best, true, nil
}

// RecordReviewTx 在调用方事务内创建 OPEN 复核记录（同一设备/信号/类型幂等）。
func (s *Service) RecordReviewTx(
	ctx context.Context, tx pgx.Tx, scope Scope, input ReviewInput,
) (Review, error) {
	review, err := s.buildReview(scope, input)
	if err != nil {
		return Review{}, err
	}
	if txStore, ok := s.store.(txReviewStore); ok && tx != nil {
		return txStore.RecordReviewTx(ctx, tx, scope, review)
	}
	return s.store.RecordReview(ctx, scope, review)
}

// RecordReview 创建 OPEN 复核记录（无外部事务场景）。
func (s *Service) RecordReview(ctx context.Context, scope Scope, input ReviewInput) (Review, error) {
	return s.RecordReviewTx(ctx, nil, scope, input)
}

// ListReviews 返回人工复核记录，status 为空时返回全部。
func (s *Service) ListReviews(ctx context.Context, scope Scope, status string) ([]Review, error) {
	if err := validateScope(scope); err != nil {
		return nil, err
	}
	status = strings.ToUpper(strings.TrimSpace(status))
	if status != "" && !validReviewStatus(status) {
		return nil, fmt.Errorf("%w: invalid review status", ErrInvalid)
	}
	reviews, err := s.store.ListReviews(ctx, scope, status)
	if err != nil {
		return nil, err
	}
	if reviews == nil {
		reviews = []Review{}
	}
	return reviews, nil
}

// ResolveReview 处理 OPEN 复核记录；CORRECTED 时同步修正设备类型并写审计。
func (s *Service) ResolveReview(
	ctx context.Context, scope Scope, reviewID string, input ResolutionInput,
) (Review, error) {
	if err := validateScope(scope); err != nil {
		return Review{}, err
	}
	reviewID = strings.TrimSpace(reviewID)
	if !validUUID(reviewID) {
		return Review{}, fmt.Errorf("%w: review_id must be UUID", ErrInvalid)
	}
	decision := strings.ToUpper(strings.TrimSpace(input.Decision))
	if decision != ReviewConfirmed && decision != ReviewCorrected && decision != ReviewDismissed {
		return Review{}, fmt.Errorf("%w: decision must be CONFIRMED/CORRECTED/DISMISSED", ErrInvalid)
	}
	reviewedType := strings.TrimSpace(input.ReviewedType)
	if decision == ReviewCorrected {
		if reviewedType == "" || len([]rune(reviewedType)) > 64 {
			return Review{}, fmt.Errorf("%w: reviewed deviceType is required and <=64 chars", ErrInvalid)
		}
	} else if len([]rune(reviewedType)) > 64 {
		return Review{}, fmt.Errorf("%w: reviewed deviceType exceeds 64 chars", ErrInvalid)
	}
	note := strings.TrimSpace(input.Note)
	if len([]rune(note)) > 512 {
		return Review{}, fmt.Errorf("%w: note exceeds 512 chars", ErrInvalid)
	}
	actor := normalizeActor(input.Actor)
	now := s.now().UTC()
	review, err := s.store.ResolveReview(ctx, scope, reviewID, decision, reviewedType, note, actor, now)
	if err != nil {
		return Review{}, err
	}
	if s.audit != nil {
		before := map[string]any{
			"review_id":     reviewID,
			"status":        ReviewOpen,
			"observed_type": review.ObservedType,
			"device_id":     review.DeviceID,
			"observed_conf": review.ObservedConfidence,
		}
		after := map[string]any{
			"review_id":     review.ReviewID,
			"status":        review.Status,
			"decision":      decision,
			"observed_type": review.ObservedType,
			"reviewed_type": review.ReviewedType,
			"device_id":     review.DeviceID,
			"note":          review.ReviewNote,
		}
		if auditErr := s.audit.Record(ctx, scope, actor, "fingerprint.review.resolve",
			"fingerprint-review:"+review.ReviewID, before, after, "SUCCESS", now); auditErr != nil {
			return Review{}, auditErr
		}
	}
	return review, nil
}

// Accuracy 返回指纹库规则与复核准确率统计。
func (s *Service) Accuracy(ctx context.Context, scope Scope) (AccuracyStats, error) {
	if err := validateScope(scope); err != nil {
		return AccuracyStats{}, err
	}
	stats, err := s.store.Accuracy(ctx, scope)
	if err != nil {
		return AccuracyStats{}, err
	}
	if stats.ByDeviceType == nil {
		stats.ByDeviceType = []TypeAccuracy{}
	}
	sort.Slice(stats.ByDeviceType, func(i, j int) bool {
		return stats.ByDeviceType[i].DeviceType < stats.ByDeviceType[j].DeviceType
	})
	return stats, nil
}

func (s *Service) buildReview(scope Scope, input ReviewInput) (Review, error) {
	if err := validateScope(scope); err != nil {
		return Review{}, err
	}
	deviceHash := strings.ToLower(strings.TrimSpace(input.DeviceIDHash))
	if len(deviceHash) != 64 {
		return Review{}, fmt.Errorf("%w: device_id_hash must be 64 hex chars", ErrInvalid)
	}
	if _, err := hex.DecodeString(deviceHash); err != nil {
		return Review{}, fmt.Errorf("%w: device_id_hash must be hex", ErrInvalid)
	}
	observedType := strings.TrimSpace(input.ObservedType)
	if observedType == "" || len([]rune(observedType)) > 64 {
		return Review{}, fmt.Errorf("%w: observed_type is required and <=64 chars", ErrInvalid)
	}
	if math.IsNaN(input.ObservedConfidence) || input.ObservedConfidence < 0 || input.ObservedConfidence > 1 {
		return Review{}, fmt.Errorf("%w: observed_confidence must be between 0 and 1", ErrInvalid)
	}
	deviceID := strings.TrimSpace(input.DeviceID)
	if deviceID != "" && !validUUID(deviceID) {
		return Review{}, fmt.Errorf("%w: device_id must be UUID", ErrInvalid)
	}
	signalType := strings.ToUpper(strings.TrimSpace(input.SignalType))
	if signalType != "" && !validSignalType(signalType) {
		return Review{}, fmt.Errorf("%w: invalid signal_type", ErrInvalid)
	}
	return Review{
		ReviewID:           newUUID(),
		TenantID:           scope.TenantID,
		RegionID:           scope.RegionID,
		DeviceID:           deviceID,
		DeviceIDHash:       deviceHash,
		EventID:            truncateText(strings.TrimSpace(input.EventID), 128),
		FingerprintID:      truncateText(strings.TrimSpace(input.FingerprintID), 64),
		ObservedType:       observedType,
		ObservedConfidence: input.ObservedConfidence,
		SignalType:         signalType,
		SignalValue:        truncateText(collapseSpaces(input.SignalValue), 512),
		Status:             ReviewOpen,
		CreatedAt:          s.now().UTC(),
	}, nil
}

func (s *Service) extract(fields map[string]any) []Signal {
	if len(fields) == 0 {
		return nil
	}
	signals := make([]Signal, 0, 4)
	for _, extractor := range s.extractors {
		if signal, ok := extractor.Extract(fields); ok && signal.Type != "" && signal.Value != "" {
			signals = append(signals, signal)
		}
	}
	return signals
}

func (s *Service) rulesForScope(ctx context.Context, scope Scope) ([]Rule, error) {
	key := scope.TenantID + "|" + scope.RegionID
	now := s.now()
	s.cacheMu.RLock()
	cached, ok := s.cache[key]
	s.cacheMu.RUnlock()
	if ok && now.Sub(cached.loaded) < s.cacheTTL {
		return append([]Rule(nil), cached.rules...), nil
	}
	rules, err := s.store.ListRules(ctx, scope)
	if err != nil {
		if ok {
			return append([]Rule(nil), cached.rules...), nil
		}
		return nil, err
	}
	if rules == nil {
		rules = []Rule{}
	}
	s.cacheMu.Lock()
	s.cache[key] = cachedRules{rules: append([]Rule(nil), rules...), loaded: now}
	s.cacheMu.Unlock()
	return rules, nil
}

func (s *Service) invalidate(scope Scope) {
	key := scope.TenantID + "|" + scope.RegionID
	s.cacheMu.Lock()
	delete(s.cache, key)
	s.cacheMu.Unlock()
}

func (r Rule) matches(signalValue string) bool {
	pattern := canonicalRulePattern(r.SignalType, r.Pattern)
	value := canonicalRulePattern(r.SignalType, signalValue)
	pattern = strings.ToLower(pattern)
	value = strings.ToLower(value)
	switch r.MatchType {
	case MatchExact:
		return value == pattern
	case MatchPrefix:
		return strings.HasPrefix(value, pattern)
	case MatchContains:
		return strings.Contains(value, pattern)
	default:
		return false
	}
}

func matchSpecificity(matchType string) int {
	switch matchType {
	case MatchExact:
		return 3
	case MatchPrefix:
		return 2
	case MatchContains:
		return 1
	default:
		return 0
	}
}

func normalizeUpsertInput(input UpsertRuleInput) (UpsertRuleInput, error) {
	input.FingerprintID = strings.TrimSpace(input.FingerprintID)
	input.Name = strings.TrimSpace(input.Name)
	input.SignalType = strings.ToUpper(strings.TrimSpace(input.SignalType))
	input.MatchType = strings.ToUpper(strings.TrimSpace(input.MatchType))
	input.DeviceType = strings.TrimSpace(input.DeviceType)
	input.Vendor = strings.TrimSpace(input.Vendor)
	input.Model = strings.TrimSpace(input.Model)
	input.OSType = strings.TrimSpace(input.OSType)
	input.Pattern = canonicalRulePattern(input.SignalType, input.Pattern)
	if input.Name == "" || len([]rune(input.Name)) > 128 {
		return UpsertRuleInput{}, fmt.Errorf("%w: name is required and <=128 chars", ErrInvalid)
	}
	if !validSignalType(input.SignalType) {
		return UpsertRuleInput{}, fmt.Errorf("%w: signalType must be UA/JA3/DHCP_OPTION55/SNMP_DESC", ErrInvalid)
	}
	if input.MatchType != MatchExact && input.MatchType != MatchPrefix && input.MatchType != MatchContains {
		return UpsertRuleInput{}, fmt.Errorf("%w: matchType must be EXACT/PREFIX/CONTAINS", ErrInvalid)
	}
	if input.Pattern == "" || len([]rune(input.Pattern)) > 256 {
		return UpsertRuleInput{}, fmt.Errorf("%w: pattern is required and <=256 chars", ErrInvalid)
	}
	if input.DeviceType == "" || len([]rune(input.DeviceType)) > 64 {
		return UpsertRuleInput{}, fmt.Errorf("%w: deviceType is required and <=64 chars", ErrInvalid)
	}
	for field, value := range map[string]string{
		"vendor": input.Vendor, "model": input.Model, "osType": input.OSType,
	} {
		if len([]rune(value)) > 64 {
			return UpsertRuleInput{}, fmt.Errorf("%w: %s exceeds 64 chars", ErrInvalid, field)
		}
	}
	if math.IsNaN(input.Confidence) || input.Confidence < 0 || input.Confidence > 1 {
		return UpsertRuleInput{}, fmt.Errorf("%w: confidence must be between 0 and 1", ErrInvalid)
	}
	if input.Priority < 0 || input.Priority > 1000 {
		return UpsertRuleInput{}, fmt.Errorf("%w: priority must be between 0 and 1000", ErrInvalid)
	}
	return input, nil
}

func validateScope(scope Scope) error {
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.RegionID) == "" {
		return fmt.Errorf("%w: tenant and region scope are required", ErrInvalid)
	}
	return nil
}

func validSignalType(value string) bool {
	switch value {
	case SignalUA, SignalJA3, SignalDHCPOption55, SignalSNMPDesc:
		return true
	default:
		return false
	}
}

func validReviewStatus(value string) bool {
	switch value {
	case ReviewOpen, ReviewConfirmed, ReviewCorrected, ReviewDismissed:
		return true
	default:
		return false
	}
}

func normalizeActor(actor string) string {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return "unknown"
	}
	if len([]rune(actor)) > 128 {
		runes := []rune(actor)
		actor = string(runes[:128])
	}
	return actor
}

func sortRules(rules []Rule) {
	sort.SliceStable(rules, func(i, j int) bool {
		if rules[i].Priority != rules[j].Priority {
			return rules[i].Priority > rules[j].Priority
		}
		if rules[i].Confidence != rules[j].Confidence {
			return rules[i].Confidence > rules[j].Confidence
		}
		return rules[i].FingerprintID < rules[j].FingerprintID
	})
}

func ruleAuditState(rule Rule) map[string]any {
	return map[string]any{
		"fingerprint_id": rule.FingerprintID,
		"name":           rule.Name,
		"signal_type":    rule.SignalType,
		"match_type":     rule.MatchType,
		"pattern":        rule.Pattern,
		"device_type":    rule.DeviceType,
		"confidence":     rule.Confidence,
		"priority":       rule.Priority,
		"enabled":        rule.Enabled,
		"version":        rule.Version,
	}
}

func truncateText(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func newFingerprintID() string {
	var raw [8]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		copy(raw[:], []byte(fmt.Sprintf("%016x", time.Now().UnixNano())))
	}
	return "fp-" + hex.EncodeToString(raw[:])
}

func newUUID() string {
	var raw [16]byte
	_, _ = cryptorand.Read(raw[:])
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	encoded := hex.EncodeToString(raw[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" +
		encoded[16:20] + "-" + encoded[20:32]
}

func validUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index, ch := range value {
		switch index {
		case 8, 13, 18, 23:
			if ch != '-' {
				return false
			}
		default:
			if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') && (ch < 'A' || ch > 'F') {
				return false
			}
		}
	}
	return true
}
