// Package pipeline 串联限流、标准化、死信与输出，构成采集最小链路。
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

// Normalizer 是标准化能力的最小接口，便于管道独立测试。
type Normalizer interface {
	Normalize(ingest.RawEvent) (ingest.NormalizedEvent, error)
}

type Options struct {
	Normalizer            Normalizer
	Sink                  ingest.Sink
	DeadLetters           ingest.DeadLetterQueue
	PersistentDeadLetters ingest.PersistentDeadLetterQueue
	DeadLetterScope       ingest.Scope
	Stats                 *ingest.Stats
	Limits                *ingest.LimiterRegistry
	Alerts                ingest.Alerter
	ErrorPolicies         ingest.ErrorPolicyResolver
	Dedup                 ingest.Deduplicator
	// Shedding 返回 true 时进入单区域摘流：新事件丢弃并计 ingest.shed，不进入标准化与输出。
	Shedding func() bool
	// Observer 可选观察者（如行为基线监控），在事件成功输出后调用。
	Observer EventObserver
	Now      func() time.Time
}

// EventObserver 接收已成功输出的标准化事件（例如行为基线脱敏监控），不得阻塞或影响主链路。
type EventObserver interface {
	Observe(event ingest.NormalizedEvent)
}

// Processor 对每条原始事件依次执行单源限流、标准化、输出与死信处理。
type Processor struct {
	normalizer            Normalizer
	sink                  ingest.Sink
	deadLetters           ingest.DeadLetterQueue
	persistentDeadLetters ingest.PersistentDeadLetterQueue
	deadLetterScope       ingest.Scope
	stats                 *ingest.Stats
	limits                *ingest.LimiterRegistry
	alerts                ingest.Alerter
	errorPolicies         ingest.ErrorPolicyResolver
	dedup                 ingest.Deduplicator
	shedding              func() bool
	observer              EventObserver
	now                   func() time.Time
}

func New(options Options) *Processor {
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.Stats == nil {
		options.Stats = ingest.NewStats()
	}
	if options.Alerts == nil {
		options.Alerts = ingest.NopAlerter{}
	}
	return &Processor{
		normalizer:            options.Normalizer,
		sink:                  options.Sink,
		deadLetters:           options.DeadLetters,
		persistentDeadLetters: options.PersistentDeadLetters,
		deadLetterScope:       options.DeadLetterScope,
		stats:                 options.Stats,
		limits:                options.Limits,
		alerts:                options.Alerts,
		errorPolicies:         options.ErrorPolicies,
		dedup:                 options.Dedup,
		shedding:              options.Shedding,
		observer:              options.Observer,
		now:                   options.Now,
	}
}

func (p *Processor) observe(event ingest.NormalizedEvent) {
	if p.observer == nil {
		return
	}
	defer func() {
		_ = recover()
	}()
	p.observer.Observe(event)
}

func (p *Processor) Stats() *ingest.Stats {
	return p.stats
}

func (p *Processor) DeadLetters() ingest.DeadLetterQueue {
	return p.deadLetters
}

func (p *Processor) Handle(ctx context.Context, raw ingest.RawEvent) (ingest.Outcome, error) {
	if err := ctx.Err(); err != nil {
		return ingest.OutcomeDropped, err
	}
	p.stats.MarkReceived()
	if p.shedding != nil && p.shedding() {
		p.stats.MarkShed()
		return ingest.OutcomeDropped, nil
	}
	var dedupLease ingest.DedupLease
	if p.dedup != nil && strings.TrimSpace(raw.EventID) != "" {
		acquired, lease, err := p.dedup.Acquire(ctx, raw.EventID)
		if err == nil {
			if !acquired {
				p.stats.MarkDuplicate()
				return ingest.OutcomeDropped, nil
			}
			dedupLease = lease
		}
	}
	defer func() {
		if dedupLease != nil {
			_ = dedupLease.Release(ctx)
		}
	}()
	keepDedup := func() { dedupLease = nil }
	releaseDedup := func() {
		if dedupLease != nil {
			_ = dedupLease.Release(ctx)
			dedupLease = nil
		}
	}

	limiter := p.limits.For(raw.SourceID)
	if err := limiter.TryAcquire(); err != nil {
		releaseDedup()
		p.recordLimit(ctx, raw, err)
		return ingest.OutcomeDropped, nil
	}
	defer limiter.Release()

	event, err := p.normalizer.Normalize(raw)
	if err != nil {
		switch p.errorPolicy(raw.SourceID) {
		case ingest.ErrorPolicySkip:
			p.stats.MarkSkipped()
			keepDedup()
			return ingest.OutcomeDropped, nil
		case ingest.ErrorPolicyDegrade:
			if degraded, ok := p.degradeEvent(raw, err); ok {
				p.stats.MarkDegraded()
				if sinkErr := p.sink.Emit(ctx, degraded); sinkErr != nil {
					p.stats.MarkSinkError()
					releaseDedup()
					if deadLetterErr := p.deadLetter(ctx, raw, sinkErr); deadLetterErr != nil {
						return ingest.OutcomeDropped, errors.Join(sinkErr, deadLetterErr)
					}
					return ingest.OutcomeDeadLettered, sinkErr
				}
				p.stats.MarkEmitted()
				p.observe(degraded)
				keepDedup()
				return ingest.OutcomeEmitted, nil
			}
		}
		p.alerts.Alert(ctx, ingest.Alert{
			SourceID: raw.SourceID,
			Kind:     "normalize_blocked",
			Message:  "normalization failed; event dead-lettered",
			At:       p.now().UTC(),
		})
		releaseDedup()
		if deadLetterErr := p.deadLetter(ctx, raw, err); deadLetterErr != nil {
			return ingest.OutcomeDropped, deadLetterErr
		}
		return ingest.OutcomeDeadLettered, nil
	}
	if err := p.sink.Emit(ctx, event); err != nil {
		p.stats.MarkSinkError()
		releaseDedup()
		if deadLetterErr := p.deadLetter(ctx, raw, err); deadLetterErr != nil {
			return ingest.OutcomeDropped, errors.Join(err, deadLetterErr)
		}
		return ingest.OutcomeDeadLettered, err
	}
	p.stats.MarkEmitted()
	p.observe(event)
	keepDedup()
	return ingest.OutcomeEmitted, nil
}

func (p *Processor) errorPolicy(sourceID string) ingest.ErrorPolicy {
	if p.errorPolicies == nil {
		return ingest.ErrorPolicyBlock
	}
	switch policy := p.errorPolicies.PolicyFor(sourceID); policy {
	case ingest.ErrorPolicySkip, ingest.ErrorPolicyDegrade, ingest.ErrorPolicyBlock:
		return policy
	default:
		return ingest.ErrorPolicyBlock
	}
}

func (p *Processor) degradeEvent(raw ingest.RawEvent, cause error) (ingest.NormalizedEvent, bool) {
	degrader, ok := p.normalizer.(ingest.DegradingNormalizer)
	if !ok {
		return ingest.NormalizedEvent{}, false
	}
	degraded, err := degrader.NormalizeDegraded(raw, cause)
	if err != nil {
		return ingest.NormalizedEvent{}, false
	}
	return degraded, true
}

func (p *Processor) recordLimit(ctx context.Context, raw ingest.RawEvent, err error) {
	kind := "rate_limit"
	if errors.Is(err, ingest.ErrBackpressure) {
		p.stats.MarkBackpressured()
		kind = "backpressure"
	} else {
		p.stats.MarkRateLimited()
	}
	p.alerts.Alert(ctx, ingest.Alert{
		SourceID: raw.SourceID,
		Kind:     kind,
		Message:  err.Error(),
		At:       p.now().UTC(),
	})
}

func (p *Processor) deadLetter(ctx context.Context, raw ingest.RawEvent, cause error) error {
	item := ingest.DeadLetter{
		EventID:    raw.EventID,
		TenantID:   p.deadLetterScope.TenantID,
		RegionID:   p.deadLetterScope.RegionID,
		SourceID:   raw.SourceID,
		SourceType: raw.SourceType,
		Protocol:   raw.Protocol,
		Reason:     cause.Error(),
		RawSample:  string(raw.Payload),
		FailedAt:   p.now().UTC(),
	}
	var err error
	if p.persistentDeadLetters != nil {
		_, err = p.persistentDeadLetters.Add(ctx, item)
	} else {
		p.deadLetters.Add(item)
	}
	if err != nil {
		return fmt.Errorf("pipeline: persist dead letter: %w", err)
	}
	p.stats.MarkDeadLettered()
	return nil
}
