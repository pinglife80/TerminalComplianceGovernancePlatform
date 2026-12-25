package detection

import (
	"context"
	"encoding/json"
	"io"
	"sync"
	"time"
)

// ResultStore 是区域检测结果的写入点。Save 返回 false 表示该结果已存在，
// 调用方不得重复投递事件。后续由 Postgres 实现替换。
type ResultStore interface {
	Save(ctx context.Context, result Result) (bool, error)
}

// RiskEnrichedResultStore 在落库时按评估窗口累计风险并返回增强后的结果，
// 使事件投递与返回值包含 risk_score 与累计后的 risk_level（系统设计 §5.4）。
type RiskEnrichedResultStore interface {
	SaveResult(ctx context.Context, result Result) (bool, Result, error)
}

// StoreOption 配置检测结果存储的窗口参数。
type StoreOption func(*storeSettings)

type storeSettings struct {
	riskWindow time.Duration
}

// WithRiskWindow 设置风险累计评估窗口；非正值回落默认 5 分钟。
func WithRiskWindow(window time.Duration) StoreOption {
	return func(settings *storeSettings) {
		if window > 0 {
			settings.riskWindow = window
		}
	}
}

func resolveStoreSettings(options []StoreOption) storeSettings {
	settings := storeSettings{riskWindow: DefaultRiskWindow}
	for _, option := range options {
		option(&settings)
	}
	if settings.riskWindow <= 0 {
		settings.riskWindow = DefaultRiskWindow
	}
	return settings
}

// MemoryStore 是进程内幂等存储，用于本地运行与测试。
type MemoryStore struct {
	mu         sync.Mutex
	results    map[string]Result
	riskWindow time.Duration
}

func NewMemoryStore(options ...StoreOption) *MemoryStore {
	settings := resolveStoreSettings(options)
	return &MemoryStore{results: make(map[string]Result), riskWindow: settings.riskWindow}
}

func (s *MemoryStore) Save(ctx context.Context, result Result) (bool, error) {
	inserted, _, err := s.SaveResult(ctx, result)
	return inserted, err
}

func (s *MemoryStore) SaveResult(ctx context.Context, result Result) (bool, Result, error) {
	if err := ctx.Err(); err != nil {
		return false, result, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.results == nil {
		s.results = make(map[string]Result)
	}
	key := result.key()
	if existing, exists := s.results[key]; exists {
		return false, existing, nil
	}
	if result.Verdict == VerdictFail {
		history := make([]RiskRecord, 0, len(s.results))
		for _, stored := range s.results {
			if stored.TenantID == result.TenantID && stored.RegionID == result.RegionID &&
				stored.DeviceIDHash == result.DeviceIDHash && stored.Verdict == VerdictFail {
				history = append(history, riskRecordFor(stored))
			}
		}
		enrichRisk(&result, history, s.riskWindow)
	}
	s.results[key] = result
	return true, result, nil
}

// Len 返回已保存结果数，供测试与本地排查使用。
func (s *MemoryStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.results)
}

// WriterStore 以 NDJSON 写出结果并在进程内做幂等去重，
// 与 ingest.WriterSink 的本地受控输出方式保持一致。
type WriterStore struct {
	mu         sync.Mutex
	results    map[string]Result
	enc        *json.Encoder
	riskWindow time.Duration
}

func NewWriterStore(w io.Writer, options ...StoreOption) *WriterStore {
	settings := resolveStoreSettings(options)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return &WriterStore{results: make(map[string]Result), enc: enc, riskWindow: settings.riskWindow}
}

func (s *WriterStore) Save(ctx context.Context, result Result) (bool, error) {
	inserted, _, err := s.SaveResult(ctx, result)
	return inserted, err
}

func (s *WriterStore) SaveResult(ctx context.Context, result Result) (bool, Result, error) {
	if err := ctx.Err(); err != nil {
		return false, result, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.results == nil {
		s.results = make(map[string]Result)
	}
	key := result.key()
	if existing, exists := s.results[key]; exists {
		return false, existing, nil
	}
	if result.Verdict == VerdictFail {
		history := make([]RiskRecord, 0, len(s.results))
		for _, stored := range s.results {
			if stored.TenantID == result.TenantID && stored.RegionID == result.RegionID &&
				stored.DeviceIDHash == result.DeviceIDHash && stored.Verdict == VerdictFail {
				history = append(history, riskRecordFor(stored))
			}
		}
		enrichRisk(&result, history, s.riskWindow)
	}
	if err := s.enc.Encode(result); err != nil {
		return false, result, err
	}
	s.results[key] = result
	return true, result, nil
}
