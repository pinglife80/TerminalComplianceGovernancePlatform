// Package lists 实现区域侧名单高级能力（M3-04）。
//
// 设计依据：系统设计 §5.6（策略与名单服务）、§7.2（核心表）、§8.3（传输与存储）、
// STD-DATA-001 §4/§5/§9（L3 双列密文 + HMAC、名单 L3 信封加密、审计哈希链）、
// STD-BE-001 §7/§9/§11（多租户、输入校验、并发与测试）。
//
// 约束：
//   - 名单匹配只在区域内执行；条目明文不落库、不写日志，仅驻留区域进程内存。
//   - 条目使用 value_cipher（AES-256-GCM）与 value_hmac（确定性 HMAC 索引）双列存储。
//   - 名单版本使用独立 DEK，按目标区域 KEK 封装；非目标区域无法解封。
package lists

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// DefaultBloomThreshold 是构建布隆过滤器的默认条目阈值（系统设计 §5.6：10 万）。
	DefaultBloomThreshold = 100000
	// DefaultBloomBitsPerItem 是默认每条约 10 bit 的布隆过滤器容量配置。
	DefaultBloomBitsPerItem = 10
	// DefaultBloomHashes 是默认布隆哈希函数个数。
	DefaultBloomHashes = 7
	// DefaultMaxBatchEntries 是单次批量条目请求的默认上限。
	DefaultMaxBatchEntries = 10000
	// DefaultMaxImportRows 是单次导入的默认行数上限。
	DefaultMaxImportRows = 200000
	// MaxValueLength 是单条名单值/模式的最大字符数。
	MaxValueLength = 1024
	// MaxNameLength 是名单名称最大长度。
	MaxNameLength = 128
	// MaxSourceLength 是来源字段最大长度。
	MaxSourceLength = 64
	// MaxReasonLength 是原因字段最大长度。
	MaxReasonLength = 500
	// MaxDescriptionLength 是描述字段最大长度。
	MaxDescriptionLength = 500
)

var (
	// ErrNotFound 表示名单、条目或导入报告不存在（含跨租户不可见）。
	ErrNotFound = errors.New("lists: not found")
	// ErrConflict 表示名单名称或条目唯一键冲突。
	ErrConflict = errors.New("lists: conflict")
	// ErrValidation 表示请求、行数据或模式校验失败。
	ErrValidation = errors.New("lists: validation failed")
	// ErrOutOfScope 表示当前租户/区域不在名单作用域内。
	ErrOutOfScope = errors.New("lists: region out of scope")
	// ErrDecrypt 表示密文、密钥域或区域绑定校验失败。
	ErrDecrypt = errors.New("lists: decrypt failed")
)

// MatchType 是名单匹配类型（FR-POL-03）。
type MatchType string

const (
	MatchExact    MatchType = "EXACT"
	MatchWildcard MatchType = "WILDCARD"
	MatchRegex    MatchType = "REGEX"
	MatchCIDR     MatchType = "CIDR"
)

// Valid 判断匹配类型是否受支持。
func (m MatchType) Valid() bool {
	switch m {
	case MatchExact, MatchWildcard, MatchRegex, MatchCIDR:
		return true
	default:
		return false
	}
}

// ParseMatchType 将输入规范化为匹配类型；PATTERN 作为 WILDCARD 的兼容别名。
func ParseMatchType(raw string) (MatchType, bool) {
	normalized := strings.ToUpper(strings.TrimSpace(raw))
	if normalized == "PATTERN" {
		normalized = string(MatchWildcard)
	}
	mt := MatchType(normalized)
	return mt, mt.Valid()
}

// ListState 是名单状态。
type ListState string

const (
	ListActive   ListState = "ACTIVE"
	ListExpired  ListState = "EXPIRED"
	ListDisabled ListState = "DISABLED"
)

// Valid 判断名单状态是否合法。
func (s ListState) Valid() bool {
	return s == ListActive || s == ListExpired || s == ListDisabled
}

// EntryState 是名单条目状态。
type EntryState string

const (
	EntryActive   EntryState = "ACTIVE"
	EntryExpired  EntryState = "EXPIRED"
	EntryDisabled EntryState = "DISABLED"
)

// Valid 判断条目状态是否合法。
func (s EntryState) Valid() bool {
	return s == EntryActive || s == EntryExpired || s == EntryDisabled
}

// 来源常量用于自动拉黑/临时放行/导入等场景的可审计标记。
const (
	SourceManual     = "MANUAL"
	SourceAPI        = "API"
	SourceImport     = "IMPORT"
	SourceAutoBlock  = "AUTO_BLOCK"
	SourceTempAllow  = "TEMP_ALLOW"
	SourceThreat     = "THREAT"
	SourceAnomaly    = "ANOMALY"
	SourceCompliance = "COMPLIANCE"
)

// Scope 是请求的租户与区域数据域；所有存储访问都必须携带。
type Scope struct {
	TenantID string
	RegionID string
}

// Valid 判断作用域是否完整。
func (s Scope) Valid() bool {
	return strings.TrimSpace(s.TenantID) != "" && strings.TrimSpace(s.RegionID) != ""
}

// List 是名单定义。List 自身归属 RegionID 管理，TargetRegions 决定哪些区域可生效。
// 不包含任何条目明文；条目通过 value_cipher/value_hmac 存储。
type List struct {
	ID                string
	TenantID          string
	RegionID          string
	Name              string
	MatchType         MatchType
	TargetRegions     []string
	State             ListState
	Source            string
	Description       string
	EffectiveFrom     *time.Time
	EffectiveUntil    *time.Time
	ExpireAt          *time.Time
	Version           int64
	CurrentDEKVersion int
	CreatedBy         string
	UpdatedBy         string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	DeletedAt         *time.Time
}

// TargetsRegion 判断区域是否在名单生效作用域内。
func (l List) TargetsRegion(regionID string) bool {
	for _, target := range l.TargetRegions {
		if target == regionID {
			return true
		}
	}
	return false
}

// ActiveAt 判断名单在指定时间是否生效：状态 ACTIVE、未删除、处于生效窗口且未到期。
func (l List) ActiveAt(now time.Time) bool {
	if l.State != ListActive || l.DeletedAt != nil {
		return false
	}
	return windowActive(now, l.EffectiveFrom, l.EffectiveUntil, l.ExpireAt)
}

// Entry 是名单条目存储模型。ValueCipher 为区域 DEK 加密的 AES-256-GCM 密文，
// ValueHMAC 为区域盐派生的确定性 HMAC-SHA256 索引；明文不允许进入该结构。
type Entry struct {
	ID             string
	ListID         string
	TenantID       string
	RegionID       string
	MatchType      MatchType
	ValueCipher    []byte
	ValueHMAC      []byte
	Source         string
	State          EntryState
	Reason         string
	ExpireAt       *time.Time
	EffectiveFrom  *time.Time
	EffectiveUntil *time.Time
	ListVersion    int64
	DEKVersion     int
	CreatedBy      string
	UpdatedBy      string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	ExpiredAt      *time.Time
}

// ActiveAt 判断条目在指定时间是否生效：状态 ACTIVE 且在生效窗口/到期时间内。
func (e Entry) ActiveAt(now time.Time) bool {
	if e.State != EntryActive {
		return false
	}
	return windowActive(now, e.EffectiveFrom, e.EffectiveUntil, e.ExpireAt)
}

// VersionKey 是名单 DEK 在某个目标区域的 KEK 封装记录。
type VersionKey struct {
	TenantID    string
	ListID      string
	ListVersion int64
	DEKVersion  int
	RegionID    string
	KeyID       string
	KMSVersion  string
	WrappedDEK  []byte
	CreatedAt   time.Time
}

// ImportFormat 是批量导入格式。
type ImportFormat string

const (
	FormatCSV  ImportFormat = "CSV"
	FormatTSV  ImportFormat = "TSV"
	FormatJSON ImportFormat = "JSON"
	FormatXLSX ImportFormat = "XLSX"
)

// ParseImportFormat 解析导入格式并给出明确的不支持提示。
func ParseImportFormat(raw string) (ImportFormat, error) {
	normalized := strings.ToUpper(strings.TrimSpace(raw))
	switch normalized {
	case string(FormatCSV):
		return FormatCSV, nil
	case string(FormatTSV):
		return FormatTSV, nil
	case string(FormatJSON):
		return FormatJSON, nil
	case string(FormatXLSX):
		return FormatXLSX, nil
	case "XLS":
		return "", fmt.Errorf("%w: 不支持旧版二进制 Excel(.xls)，请使用 .xlsx、CSV 或 JSON", ErrValidation)
	default:
		return "", fmt.Errorf("%w: format 必须为 CSV、TSV、JSON 或 XLSX", ErrValidation)
	}
}

// ImportMode 是批量/导入写入模式（CREATE/UPDATE/SKIP）。
type ImportMode string

const (
	ModeCreate ImportMode = "CREATE"
	ModeUpdate ImportMode = "UPDATE"
	ModeSkip   ImportMode = "SKIP"
)

// Valid 判断写入模式是否合法。
func (m ImportMode) Valid() bool {
	return m == ModeCreate || m == ModeUpdate || m == ModeSkip
}

// ParseImportMode 解析写入模式。
func ParseImportMode(raw string) (ImportMode, error) {
	normalized := ImportMode(strings.ToUpper(strings.TrimSpace(raw)))
	if !normalized.Valid() {
		return "", fmt.Errorf("%w: mode 必须为 CREATE、UPDATE 或 SKIP", ErrValidation)
	}
	return normalized, nil
}

// EntryInput 是批量写入的条目输入，Value 为待加密明文（仅存于请求/内存）。
type EntryInput struct {
	MatchType      MatchType
	Value          string
	Source         string
	Reason         string
	ExpireAt       *time.Time
	EffectiveFrom  *time.Time
	EffectiveUntil *time.Time
}

// RowError 是导入/批量的逐行错误回执，只包含行号与原因，不回显 L3 明文。
type RowError struct {
	Row    int    `json:"row"`
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

// ImportReport 是一次导入的可审计结果记录。
type ImportReport struct {
	ReportID    string
	TenantID    string
	RegionID    string
	ListID      string
	Format      ImportFormat
	Mode        ImportMode
	Total       int
	Created     int
	Updated     int
	Skipped     int
	Failed      int
	Errors      []RowError
	ImportedBy  string
	ImportedAt  time.Time
	ListVersion int64
}

// BatchResult 是一次批量写入的逐行结果。
type BatchResult struct {
	ListID      string
	Mode        ImportMode
	Version     int64
	Total       int
	Created     int
	Updated     int
	Skipped     int
	Failed      int
	Errors      []RowError
	ProcessedAt time.Time
}

// ReclaimResult 是到期回收结果。
type ReclaimResult struct {
	ExpiredEntries int
	ExpiredLists   int
	ListIDs        []string
	ExecutedAt     time.Time
}

// Match 是单条命中明细，不包含条目明文。
type Match struct {
	ListID      string
	ListName    string
	ListVersion int64
	EntryID     string
	MatchType   MatchType
	Source      string
	Reason      string
}

// MatchResult 是名单匹配结果与布隆过滤器加速状态。
type MatchResult struct {
	Value              string
	Matched            bool
	Matches            []Match
	ListsEvaluated     int
	IndexedEntries     int
	BloomBuilt         bool
	BloomVersion       int64
	BloomNegated       bool
	BloomFalsePositive bool
}

// ListFilter 是名单列表查询条件。
type ListFilter struct {
	State ListState
	Name  string
}

// Paging 是统一页码分页参数，Page 从 1 开始。
type Paging struct {
	Page     int
	PageSize int
}

// Page 是统一下一分页响应。
type Page[T any] struct {
	Items    []T
	Page     int
	PageSize int
	Total    int
}

func windowActive(now time.Time, from, until, expire *time.Time) bool {
	if from != nil && now.Before(*from) {
		return false
	}
	if until != nil && !now.Before(*until) {
		return false
	}
	if expire != nil && !now.Before(*expire) {
		return false
	}
	return true
}

// ValidateName 校验名单名称。
func ValidateName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return fmt.Errorf("%w: name 不能为空", ErrValidation)
	}
	if len([]rune(trimmed)) > MaxNameLength {
		return fmt.Errorf("%w: name 不能超过 %d 字符", ErrValidation, MaxNameLength)
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%w: name 包含非法控制字符", ErrValidation)
		}
	}
	return nil
}

// ValidateSource 校验来源字段；允许 ASCII 字母数字与 -_. 以便接入自动拉黑来源。
func ValidateSource(source string) error {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" {
		return fmt.Errorf("%w: source 不能为空", ErrValidation)
	}
	if len(trimmed) > MaxSourceLength {
		return fmt.Errorf("%w: source 不能超过 %d 字符", ErrValidation, MaxSourceLength)
	}
	for _, r := range trimmed {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
		default:
			return fmt.Errorf("%w: source 只允许字母、数字、下划线、连字符与点", ErrValidation)
		}
	}
	return nil
}

// ValidateWindow 校验生效窗口/到期时间。
func ValidateWindow(from, until, expire *time.Time) error {
	if from != nil && until != nil && !from.Before(*until) {
		return fmt.Errorf("%w: effectiveFrom 必须早于 effectiveUntil", ErrValidation)
	}
	if expire != nil && from != nil && expire.Before(*from) {
		return fmt.Errorf("%w: expireAt 不能早于 effectiveFrom", ErrValidation)
	}
	return nil
}

// ValidateReason 校验原因字段。
func ValidateReason(reason string) error {
	if len([]rune(strings.TrimSpace(reason))) > MaxReasonLength {
		return fmt.Errorf("%w: reason 不能超过 %d 字符", ErrValidation, MaxReasonLength)
	}
	return nil
}
