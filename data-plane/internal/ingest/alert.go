package ingest

import (
	"context"
	"log"
	"time"
)

// Alert 是限流与背压等接入异常的运维告警，不携带原始报文。
type Alert struct {
	SourceID string    `json:"source_id"`
	Kind     string    `json:"kind"`
	Message  string    `json:"message"`
	At       time.Time `json:"at"`
}

type Alerter interface {
	Alert(ctx context.Context, alert Alert)
}

// LogAlerter 将告警写入日志，后续替换为统一告警中心适配器。
type LogAlerter struct {
	Logger *log.Logger
}

func NewLogAlerter(logger *log.Logger) *LogAlerter {
	return &LogAlerter{Logger: logger}
}

func (a *LogAlerter) Alert(_ context.Context, alert Alert) {
	logger := a.Logger
	if logger == nil {
		logger = log.Default()
	}
	logger.Printf("ingest alert kind=%s source=%s message=%s", alert.Kind, alert.SourceID, alert.Message)
}

// NopAlerter 用于不需要告警的测试或离线场景。
type NopAlerter struct{}

func (NopAlerter) Alert(context.Context, Alert) {}
