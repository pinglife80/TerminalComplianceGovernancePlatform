// Package pipeline 串联限流、标准化、死信与输出，构成采集最小链路。
package pipeline

import (
	"context"
	"errors"
	"fmt"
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
	Now                   func() time.Time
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
		now:                   options.Now,
	}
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
	limiter := p.limits.For(raw.SourceID)
	if err := limiter.TryAcquire(); err != nil {
		p.recordLimit(ctx, raw, err)
		return ingest.OutcomeDropped, nil
	}
	defer limiter.Release()

	event, err := p.normalizer.Normalize(raw)
	if err != nil {
		if deadLetterErr := p.deadLetter(ctx, raw, err); deadLetterErr != nil {
			return ingest.OutcomeDropped, deadLetterErr
		}
		return ingest.OutcomeDeadLettered, nil
	}
	if err := p.sink.Emit(ctx, event); err != nil {
		p.stats.MarkSinkError()
		if deadLetterErr := p.deadLetter(ctx, raw, err); deadLetterErr != nil {
			return ingest.OutcomeDropped, errors.Join(err, deadLetterErr)
		}
		return ingest.OutcomeDeadLettered, err
	}
	p.stats.MarkEmitted()
	return ingest.OutcomeEmitted, nil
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
