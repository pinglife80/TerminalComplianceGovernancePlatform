// Package inspection 实现每日自动巡检报告（证书、磁盘、积压、对账、备份），
// 设计依据：系统设计 §11.4 运维能力。巡检报告仅包含脱敏/聚合信息，不包含 L3 明文与凭据。
package inspection

import (
	"context"
	"errors"
	"time"
)

// Status 是单项检查与报告的结论等级。
type Status string

const (
	StatusPass    Status = "PASS"
	StatusWarn    Status = "WARN"
	StatusFail    Status = "FAIL"
	StatusSkipped Status = "SKIPPED"
)

const (
	CheckCertificate = "certificate"
	CheckDisk        = "disk"
	CheckBacklog     = "backlog"
	CheckReconcile   = "reconcile"
	CheckBackup      = "backup"
)

// ErrReportNotFound 表示指定日期或最新巡检报告不存在。
var ErrReportNotFound = errors.New("inspection: report not found")

// Check 是单项巡检结果。
type Check struct {
	Name      string         `json:"name"`
	Status    Status         `json:"status"`
	Summary   string         `json:"summary"`
	Details   map[string]any `json:"details,omitempty"`
	CheckedAt time.Time      `json:"checkedAt"`
}

// Report 是单日区域巡检报告。
type Report struct {
	ReportID    string    `json:"reportId"`
	TenantID    string    `json:"tenantId"`
	RegionID    string    `json:"regionId"`
	Date        string    `json:"date"`
	GeneratedAt time.Time `json:"generatedAt"`
	Overall     Status    `json:"overall"`
	Checks      []Check   `json:"checks"`
}

// Backlog 是积压检查输入（仅计数，不包含原始报文或设备身份）。
type Backlog struct {
	OutboxPending             int64 `json:"outboxPending"`
	IngestDeadLetters         int64 `json:"ingestDeadLetters"`
	ActionDeadLetters         int64 `json:"actionDeadLetters"`
	AlertNotificationsPending int64 `json:"alertNotificationsPending"`
}

// Total 返回所有待处理积压总数。
func (b Backlog) Total() int64 {
	return b.OutboxPending + b.IngestDeadLetters + b.ActionDeadLetters + b.AlertNotificationsPending
}

// ReconcileSnapshot 是对账检查输入（来自区域自治最近一次对账报告摘要）。
type ReconcileSnapshot struct {
	State               string     `json:"state"`
	InSync              bool       `json:"inSync"`
	Diffs               int        `json:"diffs"`
	ConsecutiveFailures int        `json:"consecutiveFailures"`
	ReconciledAt        *time.Time `json:"reconciledAt,omitempty"`
}

// CertificateTarget 是证书到期检查目标。
type CertificateTarget struct {
	Label    string
	CertFile string
}

// AuditEntry 是巡检报告生成审计条目（写入区域审计哈希链）。
type AuditEntry struct {
	TenantID   string
	RegionID   string
	Actor      string
	Action     string
	Resource   string
	After      []byte
	OccurredAt time.Time
}

// AuditSink 接收巡检报告审计；生产接入区域审计哈希链。
type AuditSink interface {
	Append(ctx context.Context, entry AuditEntry) error
}

// Options 配置巡检服务；各 Checker 输入为空时对应项标记 SKIPPED。
type Options struct {
	TenantID             string
	RegionID             string
	ReportDir            string
	CertTargets          []CertificateTarget
	CertWarning          time.Duration
	DiskPaths            []string
	DiskWarningRatio     float64
	DiskCriticalRatio    float64
	BacklogWarnThreshold int
	BacklogFailThreshold int
	BacklogProvider      func(ctx context.Context) (Backlog, error)
	ReconcileProvider    func() (ReconcileSnapshot, bool)
	BackupDir            string
	BackupMaxAge         time.Duration
	CollectDisks         func(paths []string) []DiskUsage
	Audit                AuditSink
	Now                  func() time.Time
}

// DiskUsage 是磁盘使用率检查结果（与告警模块采集结构一致）。
type DiskUsage struct {
	Path       string  `json:"path"`
	UsedBytes  uint64  `json:"usedBytes"`
	TotalBytes uint64  `json:"totalBytes"`
	UsageRatio float64 `json:"usageRatio"`
}
