package fingerprint

import (
	"context"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// MemoryStore 是并发安全的内存指纹规则与复核存储，用于单测与无数据库场景。
type MemoryStore struct {
	mu      sync.RWMutex
	rules   map[string]Rule   // fingerprintID -> Rule
	reviews map[string]Review // reviewID -> Review
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		rules:   make(map[string]Rule),
		reviews: make(map[string]Review),
	}
}

func (s *MemoryStore) SaveRule(_ context.Context, scope Scope, rule Rule) (Rule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, existing := range s.rules {
		if id == rule.FingerprintID || existing.TenantID != scope.TenantID ||
			existing.RegionID != scope.RegionID {
			continue
		}
		if existing.SignalType == rule.SignalType && existing.MatchType == rule.MatchType &&
			strings.EqualFold(canonicalRulePattern(existing.SignalType, existing.Pattern),
				canonicalRulePattern(rule.SignalType, rule.Pattern)) {
			return Rule{}, ErrConflict
		}
	}
	stored := rule
	s.rules[stored.FingerprintID] = stored
	return stored, nil
}

func (s *MemoryStore) ListRules(_ context.Context, scope Scope) ([]Rule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]Rule, 0)
	for _, rule := range s.rules {
		if rule.TenantID == scope.TenantID && rule.RegionID == scope.RegionID {
			items = append(items, rule)
		}
	}
	sortRules(items)
	return items, nil
}

func (s *MemoryStore) RecordReview(_ context.Context, scope Scope, review Review) (Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.reviews {
		if existing.TenantID != scope.TenantID || existing.RegionID != scope.RegionID {
			continue
		}
		if existing.Status == ReviewOpen && existing.DeviceIDHash == review.DeviceIDHash &&
			existing.SignalType == review.SignalType && existing.ObservedType == review.ObservedType {
			return existing, nil
		}
	}
	stored := review
	s.reviews[stored.ReviewID] = stored
	return stored, nil
}

func (s *MemoryStore) RecordReviewTx(
	ctx context.Context, _ pgx.Tx, scope Scope, review Review,
) (Review, error) {
	return s.RecordReview(ctx, scope, review)
}

func (s *MemoryStore) ListReviews(_ context.Context, scope Scope, status string) ([]Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]Review, 0)
	for _, review := range s.reviews {
		if review.TenantID != scope.TenantID || review.RegionID != scope.RegionID {
			continue
		}
		if status != "" && review.Status != status {
			continue
		}
		items = append(items, review)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ReviewID > items[j].ReviewID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items, nil
}

func (s *MemoryStore) ResolveReview(
	_ context.Context,
	scope Scope,
	reviewID, decision, reviewedType, note, actor string,
	at time.Time,
) (Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	review, ok := s.reviews[reviewID]
	if !ok || review.TenantID != scope.TenantID || review.RegionID != scope.RegionID {
		return Review{}, ErrNotFound
	}
	if review.Status != ReviewOpen {
		return Review{}, ErrConflict
	}
	review.Status = decision
	review.ReviewedBy = actor
	review.ReviewNote = note
	review.ReviewedAt = &at
	if decision == ReviewCorrected {
		review.ReviewedType = reviewedType
	} else if reviewedType != "" {
		review.ReviewedType = reviewedType
	} else if decision == ReviewConfirmed {
		review.ReviewedType = review.ObservedType
	}
	s.reviews[reviewID] = review
	return review, nil
}

func (s *MemoryStore) Accuracy(_ context.Context, scope Scope) (AccuracyStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stats := AccuracyStats{ByDeviceType: []TypeAccuracy{}}
	for _, rule := range s.rules {
		if rule.TenantID != scope.TenantID || rule.RegionID != scope.RegionID {
			continue
		}
		stats.RuleCount++
		if rule.Enabled {
			stats.EnabledRuleCount++
		}
	}
	byType := make(map[string]*TypeAccuracy)
	for _, review := range s.reviews {
		if review.TenantID != scope.TenantID || review.RegionID != scope.RegionID {
			continue
		}
		entry, ok := byType[review.ObservedType]
		if !ok {
			entry = &TypeAccuracy{DeviceType: review.ObservedType}
			byType[review.ObservedType] = entry
		}
		entry.Total++
		switch review.Status {
		case ReviewOpen:
			stats.OpenReviewCount++
			entry.Open++
		case ReviewConfirmed:
			stats.ReviewedCount++
			stats.ConfirmedCount++
			entry.Confirmed++
		case ReviewCorrected:
			stats.ReviewedCount++
			stats.CorrectedCount++
			entry.Corrected++
		case ReviewDismissed:
			stats.ReviewedCount++
			stats.DismissedCount++
			entry.Dismissed++
		}
	}
	stats.Accuracy = reviewAccuracy(stats.ConfirmedCount, stats.CorrectedCount)
	for _, entry := range byType {
		entry.Accuracy = reviewAccuracy(entry.Confirmed, entry.Corrected)
		stats.ByDeviceType = append(stats.ByDeviceType, *entry)
	}
	sort.Slice(stats.ByDeviceType, func(i, j int) bool {
		return stats.ByDeviceType[i].DeviceType < stats.ByDeviceType[j].DeviceType
	})
	return stats, nil
}

func reviewAccuracy(confirmed, corrected int) float64 {
	denominator := confirmed + corrected
	if denominator == 0 {
		return 0
	}
	return math.Round(float64(confirmed)/float64(denominator)*10000) / 10000
}
