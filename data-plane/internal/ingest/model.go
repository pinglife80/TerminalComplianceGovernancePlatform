// Package ingest 定义采集接入与标准化链路的共享模型、限流、死信与统计。
package ingest

import (
	"context"
	"time"
)

const (
	SourceTypeSyslog     = "syslog"
	SourceTypeHTTPPull   = "http_pull"
	SourceTypeHTTPPush   = "http_push"
	SourceTypeDHCP       = "dhcp"
	SourceTypeDNS        = "dns"
	SourceTypeRADIUS     = "radius"
	SourceTypeSNMP       = "snmp"
	SourceTypeFlow       = "flow"
	SourceTypeTACACS     = "tacacs"
	SourceTypePrometheus = "prometheus"
	SourceTypeOTel       = "otel"
	SourceTypeInflux     = "influx"
	SourceTypeFluent     = "fluent"
	SourceTypeBeats      = "beats"
)

// RawEvent 是接入层收到、尚未解析的原始事件。
type RawEvent struct {
	EventID    string            `json:"event_id"`
	SourceID   string            `json:"source_id"`
	SourceType string            `json:"source_type"`
	Protocol   string            `json:"protocol"`
	ReceivedAt time.Time         `json:"received_at"`
	TraceID    string            `json:"trace_id,omitempty"`
	Payload    []byte            `json:"payload"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

// DeviceKey 是设备身份候选键；Priority 越小优先级越高，0 表示仅作会话属性。
type DeviceKey struct {
	Type     string `json:"type"`
	Value    string `json:"value"`
	Priority int    `json:"priority"`
}

// Quality 对应系统设计 §5.2 的质量分：完整度、时效性与来源可信度。
type Quality struct {
	Completeness float64 `json:"completeness"`
	Timeliness   float64 `json:"timeliness"`
	SourceTrust  float64 `json:"source_trust"`
	Score        float64 `json:"score"`
}

// NormalizedEvent 是标准化输出，关键字段对应 normalized.event.v1。
type NormalizedEvent struct {
	EventID    string         `json:"event_id"`
	SourceID   string         `json:"source_id"`
	SourceType string         `json:"source_type"`
	Time       time.Time      `json:"time"`
	IngestTime time.Time      `json:"ingest_time"`
	TraceID    string         `json:"trace_id,omitempty"`
	Source     string         `json:"source"`
	DeviceKeys []DeviceKey    `json:"device_candidate_keys"`
	Fields     map[string]any `json:"fields,omitempty"`
	Quality    Quality        `json:"quality"`
}

// Outcome 表示单条原始事件在管道中的处理结果。
type Outcome string

const (
	OutcomeEmitted      Outcome = "emitted"
	OutcomeDeadLettered Outcome = "dead_lettered"
	OutcomeDropped      Outcome = "dropped"
)

// Handler 接收原始事件并返回处理结果；接入端只依赖该接口。
type Handler interface {
	Handle(ctx context.Context, raw RawEvent) (Outcome, error)
}
