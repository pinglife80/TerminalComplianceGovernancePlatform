package detection

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/ingest"
)

// ResultObserver 接收已落库/投递的检测结果（如 FR-POL-05 自动拉黑链路），实现不得阻塞或反向影响检测。
type ResultObserver interface {
	ObserveResults(ctx context.Context, event ingest.NormalizedEvent, results []Result)
}

// Runtime 组合评估、幂等落库与事件投递，供采集管道调用。
type Runtime struct {
	engine   *Engine
	store    ResultStore
	emitter  Emitter
	stats    *Stats
	mu       sync.RWMutex
	observer ResultObserver
	auditor  ResultObserver
}

func NewRuntime(engine *Engine, store ResultStore, emitter Emitter, stats *Stats) *Runtime {
	if store == nil {
		store = NewMemoryStore()
	}
	if emitter == nil {
		emitter = DiscardEmitter{}
	}
	if stats == nil {
		stats = NewStats(0)
	}
	return &Runtime{engine: engine, store: store, emitter: emitter, stats: stats}
}

// SetResultObserver 在服务装配完成后注入结果观察者（支持重复设置）。
func (r *Runtime) SetResultObserver(observer ResultObserver) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.observer = observer
	r.mu.Unlock()
}

// SetResultAuditor 注入检测审计观察者（FR-AUD-02），与业务观察者相互独立。
func (r *Runtime) SetResultAuditor(auditor ResultObserver) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.auditor = auditor
	r.mu.Unlock()
}

func (r *Runtime) Stats() *Stats {
	return r.stats
}

// Evaluate 对单个标准化事件执行评估。结果先落库再投递事件；重复结果只计数不重发。
// 无稳定身份键时跳过检测但不阻塞采集链路。
func (r *Runtime) Evaluate(ctx context.Context, event ingest.NormalizedEvent) error {
	_, err := r.EvaluateResults(ctx, event)
	return err
}

// EvaluateResults 执行评估并返回结果，供演示旅程复用同一持久化与投递链路。
func (r *Runtime) EvaluateResults(ctx context.Context, event ingest.NormalizedEvent) ([]Result, error) {
	started := time.Now()
	results, err := r.engine.Evaluate(ctx, event)
	r.stats.Observe(time.Since(started))
	if err != nil {
		if errors.Is(err, identity.ErrNoStableKey) {
			r.stats.MarkSkippedNoIdentity()
			return nil, nil
		}
		r.stats.MarkError()
		return nil, err
	}
	r.stats.MarkEvaluated()
	produced := make([]Result, 0, len(results))
	for index := range results {
		saved, enriched, err := saveOnce(ctx, r.store, results[index])
		if err != nil {
			r.stats.MarkError()
			return nil, err
		}
		results[index] = enriched
		if !saved {
			r.stats.MarkDeduplicated()
			continue
		}
		if err := r.emitter.Emit(ctx, enriched); err != nil {
			r.stats.MarkError()
			return nil, err
		}
		r.stats.MarkProduced()
		produced = append(produced, enriched)
	}
	if len(produced) > 0 && r != nil {
		r.mu.RLock()
		observer := r.observer
		auditor := r.auditor
		r.mu.RUnlock()
		if observer != nil {
			observer.ObserveResults(ctx, event, produced)
		}
		if auditor != nil {
			auditor.ObserveResults(ctx, event, produced)
		}
	}
	return results, nil
}

// Sink 是标准化事件的下游装饰器：先检测，再交给原有 Sink。
type Sink struct {
	next    ingest.Sink
	runtime *Runtime
}

func NewSink(next ingest.Sink, runtime *Runtime) *Sink {
	return &Sink{next: next, runtime: runtime}
}

func (s *Sink) Emit(ctx context.Context, event ingest.NormalizedEvent) error {
	if s.runtime != nil {
		if err := s.runtime.Evaluate(ctx, event); err != nil {
			return err
		}
	}
	if s.next == nil {
		return nil
	}
	return s.next.Emit(ctx, event)
}
