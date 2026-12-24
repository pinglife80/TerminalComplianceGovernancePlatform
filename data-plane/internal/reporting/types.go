// Package reporting 实现区域运营报表聚合（合规率、覆盖率、处置率、误报率与规则维度），
// 全部在只读事务内设置租户/区域上下文并由 RLS 强制数据域隔离；仅返回聚合指标，不含明细与 L3 明文。
// 设计依据：FR-RPT-01/02、系统设计 §5.12、§7.3；STD-DATA-001；STD-API-001。
package reporting

import (
	"context"
	"time"
)

// Scope 是租户与区域数据域。
type Scope struct {
	TenantID string `json:"tenantId"`
	RegionID string `json:"regionId"`
}

// Query 是报表聚合查询条件。
type Query struct {
	From     time.Time
	To       time.Time
	RuleID   string
	Timezone string
}

// Metrics 是区域汇总指标。比率字段取值范围 0..1。
type Metrics struct {
	TotalDevices      int     `json:"totalDevices"`
	EvaluatedDevices  int     `json:"evaluatedDevices"`
	CoverageRate      float64 `json:"coverageRate"`
	ComplianceTotal   int     `json:"complianceTotal"`
	Pass              int     `json:"pass"`
	Fail              int     `json:"fail"`
	Unknown           int     `json:"unknown"`
	ComplianceRate    float64 `json:"complianceRate"`
	ActionTotal       int     `json:"actionTotal"`
	Effective         int     `json:"effective"`
	Failed            int     `json:"failed"`
	RolledBack        int     `json:"rolledBack"`
	OtherActions      int     `json:"otherActions"`
	EnforcementRate   float64 `json:"enforcementRate"`
	FalsePositiveRate float64 `json:"falsePositiveRate"`
	AlertTotal        int     `json:"alertTotal"`
	AlertOpen         int     `json:"alertOpen"`
	AlertResolved     int     `json:"alertResolved"`
	AlertClosed       int     `json:"alertClosed"`
}

// RuleReport 是按规则 ID 与规则版本聚合的维度指标。
type RuleReport struct {
	RuleID            string  `json:"ruleId"`
	RuleVersion       string  `json:"ruleVersion"`
	Total             int     `json:"total"`
	Pass              int     `json:"pass"`
	Fail              int     `json:"fail"`
	Unknown           int     `json:"unknown"`
	ComplianceRate    float64 `json:"complianceRate"`
	ActionTotal       int     `json:"actionTotal"`
	Effective         int     `json:"effective"`
	Failed            int     `json:"failed"`
	RolledBack        int     `json:"rolledBack"`
	EnforcementRate   float64 `json:"enforcementRate"`
	FalsePositiveRate float64 `json:"falsePositiveRate"`
}

// Report 是区域合规运营报表响应；所有字段均为聚合指标，不包含设备/IP/MAC/主机名等明细。
type Report struct {
	TenantID          string            `json:"tenantId"`
	RegionID          string            `json:"regionId"`
	From              time.Time         `json:"from"`
	To                time.Time         `json:"to"`
	FromLocal         string            `json:"fromLocal"`
	ToLocal           string            `json:"toLocal"`
	Timezone          string            `json:"timezone"`
	GeneratedAt       time.Time         `json:"generatedAt"`
	MetricDefinitions map[string]string `json:"metricDefinitions"`
	Summary           Metrics           `json:"summary"`
	ByRule            []RuleReport      `json:"byRule"`
}

// Store 是区域报表聚合查询接口。
type Store interface {
	Report(ctx context.Context, scope Scope, query Query) (Report, error)
}
