package detection

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

// Result 是一条规则对单个事件的评估结果，对应 compliance_result 表。
// DeviceIDHash 为 32 字节 HMAC 的十六进制表示，禁止存放 L3 明文。
type Result struct {
	ResultID             string    `json:"result_id"`
	TenantID             string    `json:"tenant_id"`
	RegionID             string    `json:"region_id"`
	DeviceIDHash         string    `json:"device_id_hash"`
	PreviousDeviceIDHash string    `json:"device_id_hash_previous,omitempty"`
	EventID              string    `json:"event_id"`
	TraceID              string    `json:"trace_id,omitempty"`
	RuleID               string    `json:"rule_id"`
	RuleVersion          string    `json:"rule_version"`
	Verdict              Verdict   `json:"verdict"`
	RiskLevel            RiskLevel `json:"risk_level"`
	// RiskScore 是评估窗口内累计风险分（系统设计 §5.4）；落库时按窗口计算。
	RiskScore        float64 `json:"risk_score,omitempty"`
	Confidence       float64 `json:"-"`
	riskContribution float64
	DeviceGroup      string `json:"device_group,omitempty"`
	ActionType       string `json:"action_type,omitempty"`
	ActionTarget     string `json:"action_target,omitempty"`
	RequireApproval  bool   `json:"require_approval,omitempty"`
	// CooldownMs 是规则冷却窗口（毫秒），仅 FAIL 结果携带，用于动作生成去抖。
	CooldownMs      int64     `json:"cooldown_ms,omitempty"`
	MatchedEvidence []string  `json:"matched_evidence"`
	EvaluatedAt     time.Time `json:"evaluated_at"`
	// CostMs 是单条规则评估耗时（毫秒），用于执行成本观测与 SLO 统计（FR-DET-05）。
	CostMs float64 `json:"cost_ms,omitempty"`
}

// ResultID 按租户 + 区域 + 事件 + 规则 + 版本生成确定性 ID，
// 使同一 event_id 重复消费只产生一条结果（幂等键）。
func ResultID(tenantID, regionID, eventID, ruleID, ruleVersion string) string {
	digest := sha256.Sum256([]byte(strings.Join(
		[]string{tenantID, regionID, eventID, ruleID, ruleVersion}, "\x00")))
	return "res-" + hex.EncodeToString(digest[:16])
}

func (r Result) key() string {
	return strings.Join([]string{r.TenantID, r.RegionID, r.ResultID}, "\x00")
}
