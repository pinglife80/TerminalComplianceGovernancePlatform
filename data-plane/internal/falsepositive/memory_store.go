package falsepositive

import (
	"context"
	"sort"
	"strings"
	"sync"
)

type memoryKey struct {
	tenant string
	region string
}

// MemoryStore 是并发安全的内存存储，供单元测试与 handler 测试使用。
type MemoryStore struct {
	mu       sync.RWMutex
	results  map[memoryKey]map[string]ResultSnapshot
	reviews  map[memoryKey][]Review
	samples  map[memoryKey][]Sample
	improves map[memoryKey][]Improvement
}

// NewMemoryStore 创建内存存储。
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		results:  make(map[memoryKey]map[string]ResultSnapshot),
		reviews:  make(map[memoryKey][]Review),
		samples:  make(map[memoryKey][]Sample),
		improves: make(map[memoryKey][]Improvement),
	}
}

// PutResult 预置检测结果（测试用）。
func (s *MemoryStore) PutResult(scope Scope, result ResultSnapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := memoryKey{tenant: scope.TenantID, region: scope.RegionID}
	if s.results[key] == nil {
		s.results[key] = make(map[string]ResultSnapshot)
	}
	if result.TenantID == "" {
		result.TenantID = scope.TenantID
	}
	if result.RegionID == "" {
		result.RegionID = scope.RegionID
	}
	s.results[key][result.ResultID] = result
}

// FindResult 读取检测结果；未命中返回 ErrNotFound。
func (s *MemoryStore) FindResult(_ context.Context, scope Scope, resultID string) (ResultSnapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key := memoryKey{tenant: scope.TenantID, region: scope.RegionID}
	result, ok := s.results[key][strings.TrimSpace(resultID)]
	if !ok {
		return ResultSnapshot{}, ErrNotFound
	}
	result.MatchedEvidence = append([]string(nil), result.MatchedEvidence...)
	return result, nil
}

// Mark 原子写入复核记录、样例与改进项并回写检测结果标记。
func (s *MemoryStore) Mark(
	_ context.Context, scope Scope, review Review, sample Sample, improvement Improvement) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := memoryKey{tenant: scope.TenantID, region: scope.RegionID}
	result, ok := s.results[key][review.ResultID]
	if !ok {
		return false, ErrNotFound
	}
	if result.FalsePositive {
		return false, nil
	}
	for _, existing := range s.reviews[key] {
		if existing.ResultID == review.ResultID {
			return false, nil
		}
	}
	result.FalsePositive = true
	s.results[key][review.ResultID] = result
	s.reviews[key] = append(s.reviews[key], review)
	s.samples[key] = append(s.samples[key], sample)
	s.improves[key] = append(s.improves[key], improvement)
	return true, nil
}

// GetByResult 按检测结果读取复核关联数据。
func (s *MemoryStore) GetByResult(_ context.Context, scope Scope, resultID string) (Bundle, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key := memoryKey{tenant: scope.TenantID, region: scope.RegionID}
	for _, review := range s.reviews[key] {
		if review.ResultID != resultID {
			continue
		}
		bundle := Bundle{Review: review}
		for _, sample := range s.samples[key] {
			if sample.SampleID == review.SampleID {
				bundle.Sample = sample
				break
			}
		}
		for _, improvement := range s.improves[key] {
			if improvement.ImprovementID == review.ImprovementID {
				bundle.Improvement = improvement
				break
			}
		}
		return bundle, true, nil
	}
	return Bundle{}, false, nil
}

// ListReviews 分页查询复核记录，按标记时间倒序。
func (s *MemoryStore) ListReviews(
	_ context.Context, scope Scope, filter ReviewFilter, paging Paging) (Page[Review], error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key := memoryKey{tenant: scope.TenantID, region: scope.RegionID}
	items := make([]Review, 0, len(s.reviews[key]))
	for _, item := range s.reviews[key] {
		if filter.ResultID != "" && item.ResultID != filter.ResultID {
			continue
		}
		if filter.RuleID != "" && item.RuleID != filter.RuleID {
			continue
		}
		if filter.Category != "" && item.Category != filter.Category {
			continue
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].MarkedAt.Equal(items[j].MarkedAt) {
			return items[i].MarkedAt.After(items[j].MarkedAt)
		}
		return items[i].ReviewID > items[j].ReviewID
	})
	return paginate(items, paging), nil
}

// ListSamples 分页查询样例库，按创建时间倒序。
func (s *MemoryStore) ListSamples(
	_ context.Context, scope Scope, filter SampleFilter, paging Paging) (Page[Sample], error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key := memoryKey{tenant: scope.TenantID, region: scope.RegionID}
	items := make([]Sample, 0, len(s.samples[key]))
	for _, item := range s.samples[key] {
		if filter.RuleID != "" && item.RuleID != filter.RuleID {
			continue
		}
		if filter.ResultID != "" && item.ResultID != filter.ResultID {
			continue
		}
		cloned := item
		cloned.MatchedEvidence = append([]string(nil), item.MatchedEvidence...)
		items = append(items, cloned)
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.After(items[j].CreatedAt)
		}
		return items[i].SampleID > items[j].SampleID
	})
	return paginate(items, paging), nil
}

// ListImprovements 分页查询改进项，按创建时间倒序。
func (s *MemoryStore) ListImprovements(
	_ context.Context, scope Scope, filter ImprovementFilter, paging Paging) (Page[Improvement], error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key := memoryKey{tenant: scope.TenantID, region: scope.RegionID}
	items := make([]Improvement, 0, len(s.improves[key]))
	for _, item := range s.improves[key] {
		if filter.RuleID != "" && item.RuleID != filter.RuleID {
			continue
		}
		if filter.Status != "" && item.Status != filter.Status {
			continue
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.After(items[j].CreatedAt)
		}
		return items[i].ImprovementID > items[j].ImprovementID
	})
	return paginate(items, paging), nil
}

func paginate[T any](items []T, paging Paging) Page[T] {
	total := len(items)
	start := (paging.Page - 1) * paging.PageSize
	if start > total {
		start = total
	}
	end := start + paging.PageSize
	if end > total {
		end = total
	}
	pageItems := append([]T(nil), items[start:end]...)
	return Page[T]{Items: pageItems, Page: paging.Page, PageSize: paging.PageSize, Total: total}
}
