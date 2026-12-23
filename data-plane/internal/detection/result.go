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
	ActionType           string    `json:"action_type,omitempty"`
	ActionTarget         string    `json:"action_target,omitempty"`
	RequireApproval      bool      `json:"require_approval,omitempty"`
	MatchedEvidence      []string  `json:"matched_evidence"`
	EvaluatedAt          time.Time `json:"evaluated_at"`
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
