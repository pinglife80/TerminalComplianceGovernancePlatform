// Package auditarchive 实现区域审计冷热分层归档、WORM 存储抽象、每日根哈希锚定
// 与归档校验。设计依据：系统设计 §5.9、§7.5、§8.6；FR-AUD-04；NFR-SEC-03；D5。
package auditarchive

import (
	"context"
	"errors"
	"time"
)

const (
	DefaultHotRetentionDays      = 180
	DefaultArchiveRetentionYears = 3
	defaultMaxBatch              = 5000
	defaultMaxPending            = 100
	ArchiveBucket                = "audit-archive"
	AnchorBucket                 = "audit-anchor"
	DeletionProofBucket          = "audit-deletion-proof"
	FormatCSVGZ                  = "CSV_GZ"
	DefaultWatermark             = "TCGP-CONFIDENTIAL|audit-archive|authorized-access-only"
)

var (
	// ErrObjectExists 表示 WORM 对象已存在且内容校验和不一致，禁止覆盖。
	ErrObjectExists = errors.New("auditarchive: object already exists with different checksum")
	// ErrInvalidConfig 表示归档配置非法。
	ErrInvalidConfig = errors.New("auditarchive: invalid configuration")
	// ErrChainInvalid 表示审计链校验失败，禁止锚定或归档不一致数据。
	ErrChainInvalid = errors.New("auditarchive: audit chain invalid")
	// ErrSequenceNotFound 表示热链中不存在指定序号。
	ErrSequenceNotFound = errors.New("auditarchive: sequence not found")
	// ErrDeletionApprovalRequired 表示到期删除缺少审批单号、用途或操作人。
	ErrDeletionApprovalRequired = errors.New("auditarchive: approvalId, purpose and actor are required for deletion")
	// ErrDeletionUnsupported 表示当前 WORM 存储不支持受控到期删除。
	ErrDeletionUnsupported = errors.New("auditarchive: object store does not support controlled deletion")
)

// Scope 是租户与区域数据域。
type Scope struct {
	TenantID string `json:"tenantId"`
	RegionID string `json:"regionId"`
}

// Config 是归档服务配置。WORMStore/Repository/Alerts/Reporter 由调用方注入。
type Config struct {
	TenantID              string
	RegionID              string
	HotRetentionDays      int
	ArchiveRetentionYears int
	MaxBatch              int
	MaxPending            int
	Watermark             string
	WORMStore             ObjectStore
	Repository            Repository
	Alerts                AlertSink
	Reporter              AnchorReporter
	Buffer                *FailureBuffer
	Clock                 func() time.Time
}

// Record 是审计链归档记录视图，字段与 audit_record 表一致。
type Record struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenantId"`
	RegionID     string    `json:"regionId"`
	ChainScope   string    `json:"chainScope"`
	Sequence     int64     `json:"seq"`
	Actor        string    `json:"actor"`
	Action       string    `json:"action"`
	Resource     string    `json:"resource"`
	BeforeState  string    `json:"beforeState,omitempty"`
	AfterState   string    `json:"afterState,omitempty"`
	Result       string    `json:"result"`
	TraceID      string    `json:"traceId,omitempty"`
	PreviousHash string    `json:"prevHash"`
	Hash         string    `json:"hash"`
	OccurredAt   time.Time `json:"occurredAt"`
}

// Manifest 是归档文件清单，除对象存储外同步回写数据库归档索引。
type Manifest struct {
	ArchiveID        string     `json:"archiveId"`
	TenantID         string     `json:"tenantId"`
	RegionID         string     `json:"regionId"`
	ChainScope       string     `json:"chainScope"`
	ArchiveDate      string     `json:"archiveDate"`
	FromSeq          int64      `json:"fromSeq"`
	ToSeq            int64      `json:"toSeq"`
	RecordCount      int        `json:"recordCount"`
	PrevHash         string     `json:"prevHash"`
	RootHash         string     `json:"rootHash"`
	ObjectKey        string     `json:"objectKey"`
	ObjectChecksum   string     `json:"objectChecksum"`
	ObjectSize       int64      `json:"objectSize"`
	Format           string     `json:"format"`
	HotRetentionDays int        `json:"hotRetentionDays"`
	RetentionYears   int        `json:"retentionYears"`
	DeleteAfter      time.Time  `json:"deleteAfter"`
	Watermark        string     `json:"watermark"`
	ArchivedAt       time.Time  `json:"archivedAt"`
	DeletedAt        *time.Time `json:"deletedAt,omitempty"`
	DeletionProofID  string     `json:"deletionProofId,omitempty"`
}

// DeletedArchive 是删除证明中的单个归档对象条目。
type DeletedArchive struct {
	ArchiveID      string    `json:"archiveId"`
	FromSeq        int64     `json:"fromSeq"`
	ToSeq          int64     `json:"toSeq"`
	ObjectKey      string    `json:"objectKey"`
	ObjectChecksum string    `json:"objectChecksum"`
	DeleteAfter    time.Time `json:"deleteAfter"`
	DeletedAt      time.Time `json:"deletedAt"`
}

// HotPurge 是到期热数据删除范围与链检查点；删除仅覆盖已归档的连续过期前缀。
type HotPurge struct {
	FromSeq        int64  `json:"fromSeq"`
	ToSeq          int64  `json:"toSeq"`
	DeletedCount   int    `json:"deletedCount"`
	CheckpointSeq  int64  `json:"checkpointSeq"`
	CheckpointHash string `json:"checkpointHash,omitempty"`
}

// AnchorSnapshot 记录删除后仍需可校验的历史锚点根哈希（随删除证明不可变保存）。
type AnchorSnapshot struct {
	AnchorDate  string `json:"anchorDate"`
	ChainLength int64  `json:"chainLength"`
	RootHash    string `json:"rootHash"`
}

// DeletionProof 是到期删除证明（设计依据系统设计 §5.9/§7.5/§8.6：审批、审计、哈希清单）。
type DeletionProof struct {
	ProofID         string           `json:"proofId"`
	TenantID        string           `json:"tenantId"`
	RegionID        string           `json:"regionId"`
	ChainScope      string           `json:"chainScope"`
	ApprovalID      string           `json:"approvalId"`
	Purpose         string           `json:"purpose"`
	Actor           string           `json:"actor"`
	ExecutedAt      time.Time        `json:"executedAt"`
	DeletedArchives []DeletedArchive `json:"deletedArchives"`
	HotPurge        HotPurge         `json:"hotPurge"`
	AnchorSnapshots []AnchorSnapshot `json:"anchorSnapshots"`
}

// DeletionProofRecord 是删除证明索引与 WORM 对象元数据视图。
type DeletionProofRecord struct {
	DeletionProof
	ObjectKey      string `json:"objectKey"`
	ObjectChecksum string `json:"objectChecksum"`
}

// DeleteRequest 是到期删除请求；审批单号、用途与操作人必须齐全。
type DeleteRequest struct {
	ApprovalID string `json:"approvalId"`
	Purpose    string `json:"purpose"`
	Actor      string `json:"actor"`
}

// DeleteResult 是一次到期删除执行结果。
type DeleteResult struct {
	Executed        bool             `json:"executed"`
	Proof           *DeletionProof   `json:"proof,omitempty"`
	ProofObjectKey  string           `json:"proofObjectKey,omitempty"`
	ProofChecksum   string           `json:"proofChecksum,omitempty"`
	DeletedArchives []DeletedArchive `json:"deletedArchives"`
	HotPurge        HotPurge         `json:"hotPurge"`
	ExecutedAt      time.Time        `json:"executedAt"`
}

// DeletionProofVerification 是删除证明对象与索引一致性校验结果。
type DeletionProofVerification struct {
	ProofID       string   `json:"proofId"`
	ObjectKey     string   `json:"objectKey"`
	ChecksumValid bool     `json:"checksumValid"`
	ContentValid  bool     `json:"contentValid"`
	Valid         bool     `json:"valid"`
	Problems      []string `json:"problems"`
}

// Anchor 是每日根哈希锚点；对象写入 WORM 桶并上报控制面校验连续性。
type Anchor struct {
	TenantID           string     `json:"tenantId"`
	RegionID           string     `json:"regionId"`
	ChainScope         string     `json:"chainScope"`
	AnchorDate         string     `json:"anchorDate"`
	ChainLength        int64      `json:"chainLength"`
	RootHash           string     `json:"rootHash"`
	ObjectKey          string     `json:"objectKey"`
	ObjectChecksum     string     `json:"objectChecksum"`
	PreviousAnchorDate string     `json:"previousAnchorDate,omitempty"`
	PreviousRootHash   string     `json:"previousRootHash,omitempty"`
	AnchoredAt         time.Time  `json:"anchoredAt"`
	ReportedToCenter   bool       `json:"reportedToCenter"`
	ReportedAt         *time.Time `json:"reportedAt,omitempty"`
}

// ChainVerification 与 /api/v1/audit-records:verify 返回结构保持一致。
type ChainVerification struct {
	Valid      bool     `json:"valid"`
	ChainScope string   `json:"chainScope"`
	Length     int64    `json:"length"`
	RootHash   string   `json:"rootHash"`
	Problems   []string `json:"problems"`
}

// ArchiveVerification 是单个归档对象的校验结果。
type ArchiveVerification struct {
	ArchiveID       string   `json:"archiveId"`
	ObjectKey       string   `json:"objectKey"`
	Deleted         bool     `json:"deleted"`
	DeletionProofID string   `json:"deletionProofId,omitempty"`
	ChecksumValid   bool     `json:"checksumValid"`
	ChainValid      bool     `json:"chainValid"`
	Valid           bool     `json:"valid"`
	Problems        []string `json:"problems"`
}

// AnchorVerification 是锚点对象、连续性与热链匹配校验结果。
type AnchorVerification struct {
	AnchorDate    string   `json:"anchorDate"`
	ChainLength   int64    `json:"chainLength"`
	RootHash      string   `json:"rootHash"`
	ChecksumValid bool     `json:"checksumValid"`
	ChainMatch    bool     `json:"chainMatch"`
	Valid         bool     `json:"valid"`
	Problems      []string `json:"problems"`
}

// VerifyReport 汇总热链、归档对象与锚点校验结果。
type VerifyReport struct {
	Valid          bool                        `json:"valid"`
	Chain          ChainVerification           `json:"chain"`
	Archives       []ArchiveVerification       `json:"archives"`
	Anchors        []AnchorVerification        `json:"anchors"`
	DeletionProofs []DeletionProofVerification `json:"deletionProofs"`
	Problems       []string                    `json:"problems"`
	CheckedAt      time.Time                   `json:"checkedAt"`
}

// RunResult 是一次归档/锚定任务的执行摘要。
type RunResult struct {
	Archived   []Manifest `json:"archived"`
	Anchor     *Anchor    `json:"anchor,omitempty"`
	Pending    int        `json:"pending"`
	Dropped    int        `json:"dropped"`
	ExecutedAt time.Time  `json:"executedAt"`
}

// Alert 是归档失败或缓冲满时发出的告警。
type Alert struct {
	Code     string    `json:"code"`
	Severity string    `json:"severity"`
	Message  string    `json:"message"`
	TenantID string    `json:"tenantId"`
	RegionID string    `json:"regionId"`
	At       time.Time `json:"at"`
}

// AlertSink 接收归档告警；生产由统一告警服务实现。
type AlertSink interface {
	Raise(ctx context.Context, alert Alert) error
}

// AnchorReporter 将每日根哈希锚点上报控制面。
type AnchorReporter interface {
	ReportAnchor(ctx context.Context, anchor Anchor) error
}

// PendingTask 是有界失败缓冲中的待重试任务。
type PendingTask struct {
	Operation   string    `json:"operation"`
	AnchorDate  string    `json:"anchorDate,omitempty"`
	RequestedAt time.Time `json:"requestedAt"`
	Attempts    int       `json:"attempts"`
	LastError   string    `json:"lastError,omitempty"`
}

// Repository 抽象归档索引、审计热链读取与锚点索引。
type Repository interface {
	ListArchiveCandidates(ctx context.Context, scope Scope, before time.Time, afterSeq int64, limit int) ([]Record, error)
	LastArchivedSequence(ctx context.Context, scope Scope) (int64, error)
	FindArchive(ctx context.Context, scope Scope, fromSeq, toSeq int64) (*Manifest, error)
	InsertArchive(ctx context.Context, manifest Manifest) error
	ListArchives(ctx context.Context, scope Scope) ([]Manifest, error)
	VerifyChain(ctx context.Context, scope Scope) (ChainVerification, error)
	HashAtSequence(ctx context.Context, scope Scope, seq int64) (string, error)
	SaveAnchor(ctx context.Context, anchor Anchor) error
	ListAnchors(ctx context.Context, scope Scope) ([]Anchor, error)
	MarkAnchorReported(ctx context.Context, scope Scope, anchorDate string, reportedAt time.Time) error
	ListExpiredArchives(ctx context.Context, scope Scope, now time.Time) ([]Manifest, error)
	PlanHotPurge(ctx context.Context, scope Scope, cutoff time.Time, maxArchivedSeq int64) (HotPurge, error)
	ApplyDeletion(
		ctx context.Context,
		scope Scope,
		proof DeletionProof,
		proofObjectKey string,
		proofChecksum string,
		archives []Manifest,
		plan HotPurge,
	) error
	ListDeletionProofs(ctx context.Context, scope Scope) ([]DeletionProofRecord, error)
	LatestPurgeCheckpoint(ctx context.Context, scope Scope) (int64, string, error)
}
