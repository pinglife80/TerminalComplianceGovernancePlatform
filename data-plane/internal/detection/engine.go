package detection

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/ingest"
)

const (
	defaultBudget  = 2 * time.Second
	maxEvidenceLen = 20
)

// EngineOptions 是检测引擎的依赖与作用域配置。
type EngineOptions struct {
	TenantID string
	RegionID string
	Rules    []*CompiledRule
	Deriver  *identity.Deriver
	Lists    ListCatalog
	History  History
	Budget   time.Duration
	Now      func() time.Time
}

// Engine 对标准化事件执行规则评估；推理过程不产生副作用。
type Engine struct {
	tenantID string
	regionID string
	rules    []*CompiledRule
	deriver  *identity.Deriver
	lists    ListCatalog
	history  History
	budget   time.Duration
	now      func() time.Time
}

func NewEngine(options EngineOptions) (*Engine, error) {
	if options.TenantID == "" {
		return nil, errors.New("detection: tenant id is required")
	}
	if options.RegionID == "" {
		return nil, errors.New("detection: region id is required")
	}
	if options.Deriver == nil {
		return nil, errors.New("detection: identity deriver is required")
	}
	if options.Budget <= 0 {
		options.Budget = defaultBudget
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	return &Engine{
		tenantID: options.TenantID,
		regionID: options.RegionID,
		rules:    options.Rules,
		deriver:  options.Deriver,
		lists:    options.Lists,
		history:  options.History,
		budget:   options.Budget,
		now:      options.Now,
	}, nil
}

// Evaluate 返回该事件在每个适用规则下的结果。无稳定身份键时返回
// identity.ErrNoStableKey，由调用方决定是否跳过。
func (e *Engine) Evaluate(ctx context.Context, event ingest.NormalizedEvent) ([]Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	derived, err := e.deriver.DeriveContext(ctx, identity.Input{
		TenantID: e.tenantID,
		RegionID: e.regionID,
		Keys:     event.DeviceKeys,
	})
	if err != nil {
		return nil, err
	}
	deviceHash := hex.EncodeToString(derived.KeyHash)
	previousDeviceHash := ""
	if len(derived.PreviousKeyHash) > 0 {
		previousDeviceHash = hex.EncodeToString(derived.PreviousKeyHash)
	}
	evaluatedAt := e.now().UTC()
	fields := event.Fields
	evalCtx := &evalContext{
		fields:     fields,
		event:      &event,
		lists:      e.lists,
		history:    e.history,
		tenantID:   e.tenantID,
		regionID:   e.regionID,
		deviceHash: deviceHash,
	}

	started := time.Now()
	results := make([]Result, 0, len(e.rules))
	for _, rule := range e.rules {
		if !rule.applies(e.tenantID, e.regionID, fields, evaluatedAt) {
			continue
		}
		var outcome evaluation
		if e.budget > 0 && time.Since(started) > e.budget {
			outcome = evaluation{
				verdict:  verdictUnknown,
				evidence: []string{"evaluation_budget_exceeded"},
			}
		} else {
			outcome = rule.when.evaluate(evalCtx)
		}
		results = append(results, buildResult(e.tenantID, e.regionID, deviceHash, previousDeviceHash, event.EventID,
			event.TraceID, rule, outcome, evaluatedAt))
	}
	return results, nil
}

func buildResult(tenantID, regionID, deviceHash, previousDeviceHash, eventID, traceID string, rule *CompiledRule,
	outcome evaluation, evaluatedAt time.Time,
) Result {
	verdict := VerdictUnknown
	risk := rule.Risk
	var evidence []string
	switch outcome.verdict {
	case verdictMatch:
		verdict = VerdictFail
		evidence = outcome.evidence
	case verdictNoMatch:
		verdict = VerdictPass
		risk = RiskLow
	case verdictUnknown:
		evidence = outcome.evidence
	}
	version := fmt.Sprintf("%d", rule.Version)
	result := Result{
		ResultID:             ResultID(tenantID, regionID, eventID, rule.ID, version),
		TenantID:             tenantID,
		RegionID:             regionID,
		DeviceIDHash:         deviceHash,
		PreviousDeviceIDHash: previousDeviceHash,
		EventID:              eventID,
		TraceID:              traceID,
		RuleID:               rule.ID,
		RuleVersion:          version,
		Verdict:              verdict,
		RiskLevel:            risk,
		MatchedEvidence:      capEvidence(evidence),
		EvaluatedAt:          evaluatedAt,
	}
	if verdict == VerdictFail {
		result.ActionType = rule.ActionType
		result.ActionTarget = rule.ActionTarget
		result.RequireApproval = rule.RequireApproval
	}
	return result
}

func capEvidence(evidence []string) []string {
	if len(evidence) == 0 {
		return nil
	}
	unique := make([]string, 0, len(evidence))
	seen := make(map[string]struct{}, len(evidence))
	for _, item := range evidence {
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		unique = append(unique, item)
		if len(unique) == maxEvidenceLen {
			break
		}
	}
	return unique
}
