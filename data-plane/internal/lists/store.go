package lists

import (
	"context"
	"time"
)

// EntryQuery 是条目查询条件；Page/PageSize 均为 0 时返回全部匹配条目（供区域内存索引构建）。
type EntryQuery struct {
	TenantID  string
	ListID    string
	RegionID  string
	State     EntryState
	MatchType MatchType
	Page      int
	PageSize  int
}

// RevokeQuery 是批量撤销条目条件（§11.4 应急：名单批量撤销）。
type RevokeQuery struct {
	TenantID string
	ListID   string
	RegionID string
	EntryIDs []string
	All      bool
	Actor    string
	Reason   string
	Now      time.Time
}

// Store 是名单持久化抽象。所有方法必须强制携带租户（区域方法还携带 region_id），
// 由实现层与数据库 RLS 共同保证跨租户/跨区域不可见（STD-BE-001 §7、STD-DATA-001 §4）。
// 条目只以密文与 HMAC 索引形式落库，Store 不接触明文。
type Store interface {
	CreateList(ctx context.Context, list List) error
	GetList(ctx context.Context, tenantID, listID string) (List, error)
	GetListByName(ctx context.Context, tenantID, name string) (List, error)
	UpdateList(ctx context.Context, list List) error
	ListLists(ctx context.Context, scope Scope, filter ListFilter, paging Paging) (Page[List], error)
	ListListsForRegion(ctx context.Context, tenantID, regionID string) ([]List, error)

	GetEntryByHMAC(ctx context.Context, tenantID, listID, regionID string, matchType MatchType, hmacValue []byte) (Entry, bool, error)
	GetEntryByID(ctx context.Context, tenantID, listID, regionID, entryID string) (Entry, error)
	PutEntry(ctx context.Context, entry Entry) error
	UpdateEntry(ctx context.Context, entry Entry) error
	ListEntries(ctx context.Context, query EntryQuery) (Page[Entry], error)
	ExpireEntries(ctx context.Context, tenantID, listID, regionID string, now time.Time) ([]Entry, error)
	// RevokeEntries 将区域内 ACTIVE 条目置为 DISABLED 并写入原因；All 为 true 时撤销全部 ACTIVE 条目，
	// 否则仅撤销 EntryIDs 命中的条目；返回实际状态迁移的条目副本数。
	RevokeEntries(ctx context.Context, query RevokeQuery) (int, error)

	PutVersionKey(ctx context.Context, key VersionKey) error
	GetVersionKey(ctx context.Context, tenantID, listID string, dekVersion int, regionID string) (VersionKey, error)

	SaveImportReport(ctx context.Context, report ImportReport) error
	GetImportReport(ctx context.Context, tenantID, listID, reportID string) (ImportReport, error)
}
