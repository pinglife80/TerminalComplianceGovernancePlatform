package detection

import (
	"context"
	"encoding/json"
	"io"
	"sync"
	"time"
)

// EventType 是检测结果事件的 CloudEvents type。
const EventType = "tcgp.compliance.result.v1"

// CloudEvent 是 compliance.result.v1 的统一信封。
type CloudEvent struct {
	SpecVersion string         `json:"specversion"`
	ID          string         `json:"id"`
	Source      string         `json:"source"`
	Type        string         `json:"type"`
	Time        time.Time      `json:"time"`
	Subject     string         `json:"subject,omitempty"`
	Data        CloudEventData `json:"data"`
}

// CloudEventData 只包含脱敏后的结果字段。
type CloudEventData struct {
	TenantID             string    `json:"tenant_id"`
	RegionID             string    `json:"region_id"`
	DeviceIDHash         string    `json:"device_id_hash"`
	PreviousDeviceIDHash string    `json:"device_id_hash_previous,omitempty"`
	EventID              string    `json:"event_id,omitempty"`
	TraceID              string    `json:"trace_id,omitempty"`
	Verdict              Verdict   `json:"verdict"`
	RiskLevel            RiskLevel `json:"risk_level"`
	RiskScore            float64   `json:"risk_score,omitempty"`
	DeviceGroup          string    `json:"device_group,omitempty"`
	ActionType           string    `json:"action_type,omitempty"`
	ActionTarget         string    `json:"action_target,omitempty"`
	RequireApproval      bool      `json:"require_approval,omitempty"`
	CooldownMs           int64     `json:"cooldown_ms,omitempty"`
	RuleID               string    `json:"rule_id"`
	RuleVersion          string    `json:"rule_version"`
	MatchedEvidence      []string  `json:"matched_evidence,omitempty"`
	EvaluatedAt          time.Time `json:"evaluated_at"`
	CostMs               float64   `json:"cost_ms,omitempty"`
}

// Emitter 投递 compliance.result.v1；后续由 Kafka/Outbox 实现替换。
type Emitter interface {
	Emit(ctx context.Context, result Result) error
}

// DiscardEmitter 用于未配置事件输出时的空实现。
type DiscardEmitter struct{}

func (DiscardEmitter) Emit(context.Context, Result) error {
	return nil
}

// WriterEmitter 以 NDJSON 写出结果事件，字段与 contracts/events/compliance.result.v1.json 一致。
type WriterEmitter struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func NewWriterEmitter(w io.Writer) *WriterEmitter {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return &WriterEmitter{enc: enc}
}

func (e *WriterEmitter) Emit(ctx context.Context, result Result) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	event := NewCloudEvent(result)
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.enc.Encode(event)
}

// NewCloudEvent 将内部结果转换为 compliance.result.v1 事件。
func NewCloudEvent(result Result) CloudEvent {
	return CloudEvent{
		SpecVersion: "1.0",
		ID:          result.ResultID,
		Source:      "region/" + result.RegionID,
		Type:        EventType,
		Time:        result.EvaluatedAt,
		Subject:     result.DeviceIDHash,
		Data: CloudEventData{
			TenantID:             result.TenantID,
			RegionID:             result.RegionID,
			DeviceIDHash:         result.DeviceIDHash,
			PreviousDeviceIDHash: result.PreviousDeviceIDHash,
			EventID:              result.EventID,
			TraceID:              result.TraceID,
			Verdict:              result.Verdict,
			RiskLevel:            result.RiskLevel,
			RiskScore:            result.RiskScore,
			DeviceGroup:          result.DeviceGroup,
			ActionType:           result.ActionType,
			ActionTarget:         result.ActionTarget,
			RequireApproval:      result.RequireApproval,
			CooldownMs:           result.CooldownMs,
			RuleID:               result.RuleID,
			RuleVersion:          result.RuleVersion,
			MatchedEvidence:      result.MatchedEvidence,
			EvaluatedAt:          result.EvaluatedAt,
			CostMs:               result.CostMs,
		},
	}
}
