package detection

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/ingest"
)

const (
	defaultBudget      = 2 * time.Second
	defaultRuleTimeout = 200 * time.Millisecond
	maxEvidenceLen     = 20
)

const (
	evidenceBudgetExceeded = "evaluation_budget_exceeded"
	evidenceCancelled      = "evaluation_cancelled"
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
	// RuleTimeout 为单规则评估超时（默认 200ms）；超时规则标记 UNKNOWN 且不阻塞整体评估。
	RuleTimeout time.Duration
	Now         func() time.Time
}

// Engine 对标准化事件执行规则评估；推理过程不产生副作用。
type Engine struct {
	tenantID    string
	regionID    string
	mu          sync.RWMutex
	rules       []*CompiledRule
	policies    []*CompiledPolicy
	deriver     *identity.Deriver
	lists       ListCatalog
	history     History
	budget      time.Duration
	ruleTimeout time.Duration
	now         func() time.Time
}

// sortRulesForExecution 按成本升序、优先级降序、规则 ID 升序排列规则（FR-DET-05）。
func sortRulesForExecution(rules []*CompiledRule) []*CompiledRule {
	copied := append([]*CompiledRule(nil), rules...)
	sort.SliceStable(copied, func(left, right int) bool {
		if copied[left].Cost != copied[right].Cost {
			return copied[left].Cost < copied[right].Cost
		}
		if copied[left].Priority != copied[right].Priority {
			return copied[left].Priority > copied[right].Priority
		}
		return copied[left].ID < copied[right].ID
	})
	return copied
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
	if options.RuleTimeout <= 0 {
		options.RuleTimeout = defaultRuleTimeout
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	return &Engine{
		tenantID:    options.TenantID,
		regionID:    options.RegionID,
		rules:       sortRulesForExecution(options.Rules),
		deriver:     options.Deriver,
		lists:       options.Lists,
		history:     options.History,
		budget:      options.Budget,
		ruleTimeout: options.RuleTimeout,
		now:         options.Now,
	}, nil
}

// SetListCatalog 在服务装配完成后注入名单快照目录（支持延迟装配数据面名单服务）。
func (e *Engine) SetListCatalog(lists ListCatalog) {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.lists = lists
	e.mu.Unlock()
}

// ReplaceRules 原子热替换引擎当前生效规则；按执行成本与优先级排序，
// 正在评估的调用继续使用旧切片，新事件使用新规则。
func (e *Engine) ReplaceRules(rules []*CompiledRule) {
	copied := sortRulesForExecution(rules)
	e.mu.Lock()
	e.rules = copied
	e.mu.Unlock()
}

// Rules 返回当前生效规则切片的只读副本，供规则同步初始化基础规则与诊断使用。
func (e *Engine) Rules() []*CompiledRule {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return append([]*CompiledRule(nil), e.rules...)
}

// ReplacePolicies 原子热替换当前生效策略；正在评估的调用继续使用旧切片。
func (e *Engine) ReplacePolicies(policies []*CompiledPolicy) {
	copied := append([]*CompiledPolicy(nil), policies...)
	e.mu.Lock()
	e.policies = copied
	e.mu.Unlock()
}

// Policies 返回当前生效策略切片的只读副本。
func (e *Engine) Policies() []*CompiledPolicy {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return append([]*CompiledPolicy(nil), e.policies...)
}

// RuleIDs 返回当前生效规则 ID 的只读快照，用于下发状态展示与测试。
func (e *Engine) RuleIDs() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	ids := make([]string, 0, len(e.rules))
	for _, rule := range e.rules {
		ids = append(ids, rule.ID)
	}
	return ids
}

// Evaluate 返回该事件在每个适用规则下的结果。无稳定身份键时返回
// identity.ErrNoStableKey，由调用方决定是否跳过。
func (e *Engine) Evaluate(ctx context.Context, event ingest.NormalizedEvent) ([]Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	deviceAttested, natObserved := identity.ObservationFlags(event.Fields)
	derived, err := e.deriver.DeriveContext(ctx, identity.Input{
		TenantID:       e.tenantID,
		RegionID:       e.regionID,
		Keys:           event.DeviceKeys,
		DeviceAttested: deviceAttested,
		NATObserved:    natObserved,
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

	e.mu.RLock()
	rules := e.rules
	policies := e.policies
	e.mu.RUnlock()
	started := time.Now()
	var budgetDeadline time.Time
	if e.budget > 0 {
		budgetDeadline = started.Add(e.budget)
	}
	results := make([]Result, 0, len(rules))
	for _, rule := range rules {
		if !rule.applies(e.tenantID, e.regionID, fields, evaluatedAt, deviceHash) {
			continue
		}
		ruleStarted := time.Now()
		var outcome evaluation
		if e.budget > 0 && time.Since(started) > e.budget {
			outcome = evaluation{
				verdict:  verdictUnknown,
				evidence: []string{evidenceBudgetExceeded},
			}
		} else {
			outcome = e.evaluateRule(ctx, rule, evalCtx, budgetDeadline)
		}
		result := buildResult(e.tenantID, e.regionID, deviceHash, previousDeviceHash, event.EventID,
			event.TraceID, rule, outcome, evaluatedAt)
		if result.Verdict == VerdictFail {
			result.Confidence = NormalizeConfidence(event.Quality.Score)
			result.RiskScore = RiskContribution(result.RiskLevel, result.Confidence)
		}
		result.CostMs = float64(time.Since(ruleStarted).Microseconds()) / 1000.0
		if group, ok := lookupField(fields, "device.group"); ok {
			result.DeviceGroup = stringify(group)
		}
		if result.Verdict == VerdictFail && len(policies) > 0 {
			applyPolicy(selectPolicy(policies, rule, result.RiskLevel, fields, evaluatedAt, deviceHash), &result)
		}
		results = append(results, result)
	}
	if memory, ok := e.history.(*MemoryHistory); ok {
		memory.Record(e.tenantID, e.regionID, deviceHash, event.Time, fields)
	}
	return results, nil
}

// evaluateRule 在单规则超时与整体预算约束下评估一条规则；
// 规则评估在工作协程中执行，超时（含依赖阻塞）不阻塞后续规则（FR-DET-05、TC-DET-02）。
func (e *Engine) evaluateRule(
	ctx context.Context, rule *CompiledRule, base *evalContext, budgetDeadline time.Time,
) evaluation {
	timeout := e.ruleTimeout
	if timeout <= 0 {
		timeout = defaultRuleTimeout
	}
	ruleDeadline := time.Now().Add(timeout)
	if !budgetDeadline.IsZero() && budgetDeadline.Before(ruleDeadline) {
		ruleDeadline = budgetDeadline
	}
	ruleCtx := *base
	ruleCtx.deadline = ruleDeadline
	wait := time.Until(ruleDeadline)
	if wait <= 0 {
		return timeoutEvaluation()
	}
	outcomes := make(chan evaluation, 1)
	go func() {
		outcomes <- rule.when.evaluate(&ruleCtx)
	}()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case outcome := <-outcomes:
		return outcome
	case <-timer.C:
		return timeoutEvaluation()
	case <-ctx.Done():
		return evaluation{verdict: verdictUnknown, evidence: []string{evidenceCancelled}}
	}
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
		result.CooldownMs = rule.Cooldown.Milliseconds()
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
