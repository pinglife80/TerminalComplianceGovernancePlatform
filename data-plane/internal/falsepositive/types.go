// Package falsepositive 实现 M3-08 独立误报标记闭环（UC-05）：
// 分析员标记 FAIL 检测结果为误报 → 写入复核记录 → 名单误命中动态解封并记录原因 →
// 反馈至规则样例库 → 生成改进项；同时回写 compliance_result 独立误报字段供报表口径聚合。
//
// 设计依据：系统设计 §3.4 UC-05、§5.7 报表与误报口径、FR-RPT-01/02、
// 规则 DSL 与规则运营规范（误报记录规则版本、证据、影响终端、处置结果与改进项）。
//
// 约束：
//   - 不修改原始检测 verdict 与证据，误报仅作为独立标记字段/复核记录存在；
//   - 复核原因、样例证据与改进项只保存脱敏摘要，禁止 L3 明文/凭证；
//   - 所有存储访问携带租户/区域数据域并启用 RLS。
package falsepositive

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// MaxResultIDLength 是检测结果 ID 最大长度。
	MaxResultIDLength = 128
	// MaxReasonLength 是误报原因最大字符数。
	MaxReasonLength = 500
	// MaxListRefLength 是名单/条目引用 ID 最大长度。
	MaxListRefLength = 128
	// MaxActorLength 是操作者标识最大长度。
	MaxActorLength = 128
	// MaxSummaryLength 是改进项摘要最大字符数。
	MaxSummaryLength = 500
	// MaxPageSize 是分页上限。
	MaxPageSize = 200
	// DefaultPageSize 是默认分页大小。
	DefaultPageSize = 20

	// AuditActionMarked 是误报复核审计动作。
	AuditActionMarked = "false_positive.marked"
	// SampleSourceFalsePositive 表示样例来自误报复核反馈。
	SampleSourceFalsePositive = "FALSE_POSITIVE"
	// ImprovementStatusOpen 表示改进项初始状态。
	ImprovementStatusOpen = "OPEN"
)

// 误报分类。
const (
	CategoryRule     = "RULE"
	CategoryList     = "LIST"
	CategoryEvidence = "EVIDENCE"
	CategoryOther    = "OTHER"
)

var (
	// ErrNotFound 表示检测结果或复核记录不存在（含跨租户/区域不可见）。
	ErrNotFound = errors.New("falsepositive: not found")
	// ErrValidation 表示请求字段或状态校验失败。
	ErrValidation = errors.New("falsepositive: validation failed")
	// ErrUnblock 表示名单误命中动态解封失败。
	ErrUnblock = errors.New("falsepositive: list unblock failed")
	// ErrAlertClose 表示动态解封后关闭关联告警失败。
	ErrAlertClose = errors.New("falsepositive: related alert close failed")
)

// AlertCloser 是动态解封后关闭关联告警的能力，生产由 alerting.Service 适配实现。
type AlertCloser interface {
	CloseRelatedByDeviceRule(
		ctx context.Context,
		tenantID, regionID, deviceIDHash, ruleID, actor, note string,
	) (int, error)
}

// Scope 是请求的租户与区域数据域。
type Scope struct {
	TenantID string `json:"tenantId"`
	RegionID string `json:"regionId"`
}

// Valid 判断作用域是否完整。
func (s Scope) Valid() bool {
	return strings.TrimSpace(s.TenantID) != "" && strings.TrimSpace(s.RegionID) != ""
}

// Paging 是统一页码分页参数，Page 从 1 开始。
type Paging struct {
	Page     int
	PageSize int
}

// Page 是统一分页响应。
type Page[T any] struct {
	Items    []T `json:"items"`
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
	Total    int `json:"total"`
}

// ResultSnapshot 是标记误报时读取的检测结果最小视图。
type ResultSnapshot struct {
	ResultID        string
	TenantID        string
	RegionID        string
	DeviceIDHash    string
	EventID         string
	RuleID          string
	RuleVersion     string
	Verdict         string
	MatchedEvidence []string
	FalsePositive   bool
}

// Review 是一次误报复核记录。
type Review struct {
	ReviewID             string    `json:"reviewId"`
	TenantID             string    `json:"tenantId"`
	RegionID             string    `json:"regionId"`
	ResultID             string    `json:"resultId"`
	RuleID               string    `json:"ruleId"`
	RuleVersion          string    `json:"ruleVersion"`
	DeviceIDHash         string    `json:"deviceIdHash"`
	Category             string    `json:"category"`
	Reason               string    `json:"reason"`
	ListUnblockRequested bool      `json:"listUnblockRequested"`
	ListID               string    `json:"listId,omitempty"`
	EntryID              string    `json:"entryId,omitempty"`
	ListUnblocked        bool      `json:"listUnblocked"`
	ListUnblockCount     int       `json:"listUnblockCount"`
	SampleID             string    `json:"sampleId"`
	ImprovementID        string    `json:"improvementId"`
	MarkedBy             string    `json:"markedBy"`
	MarkedAt             time.Time `json:"markedAt"`
}

// Sample 是反馈至规则样例库的样例。
type Sample struct {
	SampleID        string    `json:"sampleId"`
	TenantID        string    `json:"tenantId"`
	RegionID        string    `json:"regionId"`
	RuleID          string    `json:"ruleId"`
	RuleVersion     string    `json:"ruleVersion"`
	ResultID        string    `json:"resultId"`
	EventID         string    `json:"eventId,omitempty"`
	DeviceIDHash    string    `json:"deviceIdHash"`
	ExpectedVerdict string    `json:"expectedVerdict"`
	MatchedEvidence []string  `json:"matchedEvidence"`
	Source          string    `json:"source"`
	Reason          string    `json:"reason"`
	CreatedBy       string    `json:"createdBy"`
	CreatedAt       time.Time `json:"createdAt"`
}

// Improvement 是误报复核生成的改进项。
type Improvement struct {
	ImprovementID  string    `json:"improvementId"`
	TenantID       string    `json:"tenantId"`
	RegionID       string    `json:"regionId"`
	RuleID         string    `json:"ruleId"`
	RuleVersion    string    `json:"ruleVersion"`
	Category       string    `json:"category"`
	Status         string    `json:"status"`
	Summary        string    `json:"summary"`
	SourceReviewID string    `json:"sourceReviewId"`
	CreatedBy      string    `json:"createdBy"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// Bundle 是一次误报标记关联的复核记录、样例与改进项。
type Bundle struct {
	Review      Review      `json:"review"`
	Sample      Sample      `json:"sample"`
	Improvement Improvement `json:"improvement"`
}

// MarkRequest 是标记误报请求；提供 listId 与 entryId 时触发名单误命中动态解封。
type MarkRequest struct {
	ResultID string
	Reason   string
	Category string
	ListID   string
	EntryID  string
}

// MarkResult 是标记误报结果；AlreadyMarked 为 true 表示幂等命中既有标记。
type MarkResult struct {
	AlreadyMarked bool        `json:"alreadyMarked"`
	Review        Review      `json:"review"`
	Sample        Sample      `json:"sample"`
	Improvement   Improvement `json:"improvement"`
}

// ReviewFilter 是复核记录查询条件。
type ReviewFilter struct {
	ResultID string
	RuleID   string
	Category string
}

// SampleFilter 是样例库查询条件。
type SampleFilter struct {
	RuleID   string
	ResultID string
}

// ImprovementFilter 是改进项查询条件。
type ImprovementFilter struct {
	RuleID string
	Status string
}

// ValidateCategory 校验误报分类。
func ValidateCategory(category string) bool {
	switch category {
	case CategoryRule, CategoryList, CategoryEvidence, CategoryOther:
		return true
	default:
		return false
	}
}

// normalizeCategory 规范化分类；为空时按是否请求名单解封推断。
func normalizeCategory(raw string, unblock bool) (string, error) {
	category := strings.ToUpper(strings.TrimSpace(raw))
	if category == "" {
		if unblock {
			return CategoryList, nil
		}
		return CategoryRule, nil
	}
	if !ValidateCategory(category) {
		return "", fmt.Errorf("%w: category 必须为 RULE、LIST、EVIDENCE 或 OTHER", ErrValidation)
	}
	return category, nil
}

// ValidateReason 校验原因字段。
func ValidateReason(reason string) error {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return fmt.Errorf("%w: reason 不能为空", ErrValidation)
	}
	if len([]rune(trimmed)) > MaxReasonLength {
		return fmt.Errorf("%w: reason 不能超过 %d 字符", ErrValidation, MaxReasonLength)
	}
	return nil
}

func validateRef(field, value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || len(trimmed) > MaxListRefLength || strings.ContainsAny(trimmed, "/ ") {
		return fmt.Errorf("%w: %s 长度必须在 1 到 %d 之间且不含空白或斜杠",
			ErrValidation, field, MaxListRefLength)
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%w: %s 包含非法控制字符", ErrValidation, field)
		}
	}
	return nil
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func normalizePaging(paging Paging) (Paging, error) {
	if paging.Page < 1 {
		return Paging{}, fmt.Errorf("%w: page 必须大于等于 1", ErrValidation)
	}
	if paging.PageSize < 1 || paging.PageSize > MaxPageSize {
		return Paging{}, fmt.Errorf("%w: pageSize 必须在 1 到 %d 之间", ErrValidation, MaxPageSize)
	}
	return paging, nil
}
