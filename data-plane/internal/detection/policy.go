package detection

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var policyIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)

// Policy 是策略期望项（FR-POL-01/02、系统设计 §5.6）：按作用域（设备组绑定）、
// 匹配规则/风险级别与生效窗口覆盖规则动作与审批要求。
type Policy struct {
	PolicyID        string      `json:"policyId"`
	Name            string      `json:"name"`
	Priority        int         `json:"priority"`
	MatchRuleIDs    []string    `json:"matchRuleIds"`
	MatchRiskLevels []RiskLevel `json:"matchRiskLevels"`
	ActionType      string      `json:"actionType"`
	ActionTarget    string      `json:"actionTarget"`
	RequireApproval *bool       `json:"requireApproval"`
	DeviceGroup     string      `json:"deviceGroup"`
	EffectiveFrom   *time.Time  `json:"effectiveFrom"`
	EffectiveUntil  *time.Time  `json:"effectiveUntil"`
	Version         int         `json:"version"`
	UpdatedAt       time.Time   `json:"updatedAt"`
	RolloutMode     string      `json:"rolloutMode,omitempty"`
	CanaryPercent   *int        `json:"canaryPercent,omitempty"`
}

// CompiledPolicy 是完成语义校验后的策略；匹配与裁决为纯计算。
type CompiledPolicy struct {
	policyID        string
	name            string
	priority        int
	ruleIDs         map[string]struct{}
	riskLevels      map[RiskLevel]struct{}
	actionType      string
	actionTarget    string
	requireApproval *bool
	deviceGroup     string
	from            *time.Time
	to              *time.Time
	allow           bool
	inherit         bool
	version         int
	updatedAt       time.Time
	rolloutMode     string
	canaryPercent   int
}

// CompilePolicies 校验策略字段并拒绝重复绑定键（policyId + deviceGroup）。
func CompilePolicies(policies []Policy) ([]*CompiledPolicy, error) {
	compiled := make([]*CompiledPolicy, 0, len(policies))
	seen := make(map[string]struct{}, len(policies))
	for index, policy := range policies {
		item, err := compilePolicy(policy)
		if err != nil {
			return nil, fmt.Errorf("detection: policy[%d] %s: %w", index, policy.PolicyID, err)
		}
		key := item.policyID + "|" + item.deviceGroup
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("detection: duplicate policy binding %s", key)
		}
		seen[key] = struct{}{}
		compiled = append(compiled, item)
	}
	return compiled, nil
}

func compilePolicy(policy Policy) (*CompiledPolicy, error) {
	policyID := strings.TrimSpace(policy.PolicyID)
	if !policyIDPattern.MatchString(policyID) {
		return nil, fmt.Errorf("invalid policyId")
	}
	if policy.Priority < 1 || policy.Priority > 1000 {
		return nil, fmt.Errorf("priority must be between 1 and 1000")
	}
	actionType := strings.ToUpper(strings.TrimSpace(policy.ActionType))
	switch actionType {
	case "INHERIT", "ALLOW", "BLOCK", "QUARANTINE", "RATE_LIMIT", "PORT_ISOLATE", "VLAN_MOVE":
	default:
		return nil, fmt.Errorf("unsupported actionType %q", policy.ActionType)
	}
	target := strings.TrimSpace(policy.ActionTarget)
	if target != "" && !actionTargetPattern.MatchString(target) {
		return nil, fmt.Errorf("invalid actionTarget")
	}
	if (actionType == "INHERIT" || actionType == "ALLOW") && target != "" {
		return nil, fmt.Errorf("actionTarget is not allowed for %s", actionType)
	}
	if actionType == "ALLOW" && policy.RequireApproval != nil && *policy.RequireApproval {
		return nil, fmt.Errorf("ALLOW policy must not require approval")
	}
	deviceGroup := strings.TrimSpace(policy.DeviceGroup)
	if deviceGroup == "" {
		deviceGroup = "*"
	}
	if deviceGroup != "*" && !deviceGroupRegexp.MatchString(deviceGroup) {
		return nil, fmt.Errorf("invalid deviceGroup")
	}
	if policy.EffectiveFrom != nil && policy.EffectiveUntil != nil &&
		!policy.EffectiveUntil.After(*policy.EffectiveFrom) {
		return nil, fmt.Errorf("effectiveUntil must be after effectiveFrom")
	}
	rolloutMode := strings.ToUpper(strings.TrimSpace(policy.RolloutMode))
	if rolloutMode == "" {
		rolloutMode = "FULL"
	}
	switch rolloutMode {
	case "FULL", "INCREMENTAL", "CANARY", "SCHEDULED":
	default:
		return nil, fmt.Errorf("unsupported rolloutMode %q", policy.RolloutMode)
	}
	canaryPercent := 0
	if rolloutMode == "CANARY" || rolloutMode == "INCREMENTAL" {
		if policy.CanaryPercent == nil || *policy.CanaryPercent < 1 || *policy.CanaryPercent > 100 {
			return nil, fmt.Errorf("canaryPercent must be between 1 and 100 for %s", rolloutMode)
		}
		canaryPercent = *policy.CanaryPercent
	} else if policy.CanaryPercent != nil {
		return nil, fmt.Errorf("canaryPercent is only allowed for CANARY or INCREMENTAL")
	}
	if rolloutMode == "SCHEDULED" && policy.EffectiveFrom == nil {
		return nil, fmt.Errorf("SCHEDULED policy requires effectiveFrom")
	}
	ruleIDs := make(map[string]struct{}, len(policy.MatchRuleIDs))
	for _, raw := range policy.MatchRuleIDs {
		ruleID := strings.TrimSpace(raw)
		if !policyIDPattern.MatchString(ruleID) {
			return nil, fmt.Errorf("invalid matchRuleId %q", raw)
		}
		ruleIDs[ruleID] = struct{}{}
	}
	riskLevels := make(map[RiskLevel]struct{}, len(policy.MatchRiskLevels))
	for _, raw := range policy.MatchRiskLevels {
		level := RiskLevel(strings.ToUpper(strings.TrimSpace(string(raw))))
		switch level {
		case RiskLow, RiskMedium, RiskHigh, RiskCritical:
			riskLevels[level] = struct{}{}
		default:
			return nil, fmt.Errorf("invalid matchRiskLevel %q", raw)
		}
	}
	var approval *bool
	if policy.RequireApproval != nil {
		value := *policy.RequireApproval
		approval = &value
	}
	if actionType == "ALLOW" {
		falseValue := false
		approval = &falseValue
	}
	return &CompiledPolicy{
		policyID:        policyID,
		name:            policy.Name,
		priority:        policy.Priority,
		ruleIDs:         ruleIDs,
		riskLevels:      riskLevels,
		actionType:      actionType,
		actionTarget:    target,
		requireApproval: approval,
		deviceGroup:     deviceGroup,
		from:            clonePolicyTime(policy.EffectiveFrom),
		to:              clonePolicyTime(policy.EffectiveUntil),
		allow:           actionType == "ALLOW",
		inherit:         actionType == "INHERIT",
		version:         policy.Version,
		updatedAt:       policy.UpdatedAt,
		rolloutMode:     rolloutMode,
		canaryPercent:   canaryPercent,
	}, nil
}

func clonePolicyTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copied := value.UTC()
	return &copied
}

func (p *CompiledPolicy) applies(rule *CompiledRule, resultRisk RiskLevel, fields map[string]any, now time.Time, deviceHash string) bool {
	if p.from != nil && now.Before(*p.from) {
		return false
	}
	if p.to != nil && !now.Before(*p.to) {
		return false
	}
	if !rolloutAllows(p.rolloutMode, p.canaryPercent, p.policyID, deviceHash) {
		return false
	}
	if p.deviceGroup != "" && p.deviceGroup != "*" {
		value, ok := lookupField(fields, "device.group")
		if !ok || stringify(value) != p.deviceGroup {
			return false
		}
	}
	if len(p.ruleIDs) > 0 {
		if _, ok := p.ruleIDs[rule.ID]; !ok {
			return false
		}
	}
	if len(p.riskLevels) > 0 {
		if _, ok := p.riskLevels[resultRisk]; !ok {
			return false
		}
	}
	return true
}

// outranks 实现冲突裁决：优先级数值小者优先；同优先级拒绝优先于放行（ALLOW）；
// 同优先级同类别按最后修改时间新者优先；再按 policyId/deviceGroup 稳定排序。
func (p *CompiledPolicy) outranks(other *CompiledPolicy) bool {
	if p.priority != other.priority {
		return p.priority < other.priority
	}
	if p.allow != other.allow {
		return !p.allow
	}
	if !p.updatedAt.Equal(other.updatedAt) {
		return p.updatedAt.After(other.updatedAt)
	}
	if p.policyID != other.policyID {
		return p.policyID < other.policyID
	}
	return p.deviceGroup < other.deviceGroup
}

func selectPolicy(policies []*CompiledPolicy, rule *CompiledRule, resultRisk RiskLevel, fields map[string]any, now time.Time, deviceHash string) *CompiledPolicy {
	var selected *CompiledPolicy
	for _, policy := range policies {
		if !policy.applies(rule, resultRisk, fields, now, deviceHash) {
			continue
		}
		if selected == nil || policy.outranks(selected) {
			selected = policy
		}
	}
	return selected
}

func applyPolicy(policy *CompiledPolicy, result *Result) {
	if policy == nil {
		return
	}
	switch {
	case policy.allow:
		result.ActionType = "ALLOW"
		result.ActionTarget = ""
		result.RequireApproval = false
	case policy.inherit:
		if policy.requireApproval != nil {
			result.RequireApproval = *policy.requireApproval
		}
	default:
		result.ActionType = policy.actionType
		result.ActionTarget = policy.actionTarget
		if policy.requireApproval != nil {
			result.RequireApproval = *policy.requireApproval
		}
	}
}
