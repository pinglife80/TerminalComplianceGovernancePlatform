package lists

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/l3"
)

const (
	maxPageSize      = 200
	defaultPageSize  = 20
	maxTargetRegions = 64
	matchDetailLimit = 200
	defaultActor     = "system"
)

// Options 是 Service 的可选配置；零值回落到安全默认值。
type Options struct {
	RegionKeyID       func(regionID string) string
	TenantMasterKeyID func(tenantID string) string
	BloomThreshold    int
	BloomConfig       BloomConfig
	MaxBatchEntries   int
	MaxImportRows     int
	MaxExportRows     int
	RegexCacheSize    int
	CacheSize         int
	CacheSync         CacheSync
	Now               func() time.Time
	IDGenerator       func(prefix string) string
	Audit             AuditLogger
}

// Service 实现名单定义、匹配、大名单加速、批量导入、到期回收与跨域信封加密。
type Service struct {
	store           Store
	envelope        *Envelope
	audit           AuditLogger
	now             func() time.Time
	idGen           func(prefix string) string
	bloomThreshold  int
	bloomConfig     BloomConfig
	maxBatchEntries int
	maxImportRows   int
	maxExportRows   int
	regexes         *regexCache
	mu              sync.Mutex
	cache           *indexCache
	cacheSync       CacheSync
}

type indexedEntry struct {
	entry  Entry
	value  string
	regex  *regexp.Regexp
	prefix netip.Prefix
}

type listIndex struct {
	listID       string
	regionID     string
	listVersion  int64
	entries      []indexedEntry
	exact        map[string][]int
	bloom        *BloomFilter
	bloomBuilt   bool
	bloomVersion int64
}

// NewService 创建名单服务；store 与 KMS 必填。
func NewService(store Store, kms l3.KMS, options Options) (*Service, error) {
	if store == nil {
		return nil, errors.New("lists: store is required")
	}
	envelope, err := NewEnvelope(kms, options.RegionKeyID, options.TenantMasterKeyID)
	if err != nil {
		return nil, err
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.IDGenerator == nil {
		options.IDGenerator = randomID
	}
	if options.BloomThreshold <= 0 {
		options.BloomThreshold = DefaultBloomThreshold
	}
	if options.MaxBatchEntries <= 0 {
		options.MaxBatchEntries = DefaultMaxBatchEntries
	}
	if options.MaxImportRows <= 0 {
		options.MaxImportRows = DefaultMaxImportRows
	}
	if options.MaxExportRows <= 0 {
		options.MaxExportRows = maxExportRows
	}
	if options.Audit == nil {
		options.Audit = NewMemoryAuditLog(options.Now, options.IDGenerator)
	}
	return &Service{
		store:           store,
		envelope:        envelope,
		audit:           options.Audit,
		now:             options.Now,
		idGen:           options.IDGenerator,
		bloomThreshold:  options.BloomThreshold,
		bloomConfig:     options.BloomConfig,
		maxBatchEntries: options.MaxBatchEntries,
		maxImportRows:   options.MaxImportRows,
		maxExportRows:   options.MaxExportRows,
		regexes:         newRegexCache(options.RegexCacheSize),
		cache:           newIndexCache(options.CacheSize),
		cacheSync:       options.CacheSync,
	}, nil
}

// CreateListInput 是创建名单的输入。
type CreateListInput struct {
	Name           string
	MatchType      MatchType
	TargetRegions  []string
	Source         string
	Description    string
	EffectiveFrom  *time.Time
	EffectiveUntil *time.Time
	ExpireAt       *time.Time
}

// UpdateListInput 是名单元数据更新输入（G2-18；matchType 与 targetRegions 创建后不可变，
// 避免变更匹配语义或密钥域；停用/启停通过 DELETE /:disable 路由）。
type UpdateListInput struct {
	Name           string
	Description    string
	Source         string
	EffectiveFrom  *time.Time
	EffectiveUntil *time.Time
	ExpireAt       *time.Time
}

// BatchRequest 是批量条目写入请求。
type BatchRequest struct {
	ListID  string
	Mode    ImportMode
	Entries []EntryInput
}

// ImportRequest 是文件内容导入请求。
type ImportRequest struct {
	ListID  string
	Format  ImportFormat
	Mode    ImportMode
	Content string
}

// UnblockRequest 是动态解封请求；EntryID 与 Value 至少提供一个。
type UnblockRequest struct {
	ListID  string
	EntryID string
	Value   string
	Reason  string
}

// UnblockResult 是动态解封结果。
type UnblockResult struct {
	ListID  string
	EntryID string
	Updated int
	State   EntryState
	Reason  string
	Version int64
}

// RevokeMode 是名单条目批量撤销模式。
const (
	RevokeModeAll = "ALL"
	RevokeModeIDs = "IDS"
)

// RevokeRequest 是名单条目批量撤销请求（§11.4 应急）：all=true 撤销全部 ACTIVE 条目，
// 否则按 entryIds 批量撤销；两种方式互斥，reason 必填并写入审计。
type RevokeRequest struct {
	ListID   string
	EntryIDs []string
	All      bool
	Reason   string
}

// RevokeResult 是名单条目批量撤销结果。
type RevokeResult struct {
	ListID    string
	Mode      string
	Requested int
	Revoked   int
	Version   int64
	Reason    string
	RevokedAt time.Time
}

// RotateResult 是 DEK 轮换结果。
type RotateResult struct {
	ListID      string
	DEKVersion  int
	ListVersion int64
	Regions     []string
	RotatedAt   time.Time
}

// MatchRequest 是名单匹配请求；ListIDs 为空表示评估区域内全部生效名单。
type MatchRequest struct {
	Value   string
	ListIDs []string
}

// CreateList 创建名单并为目标区域封装初始 DEK。
func (s *Service) CreateList(ctx context.Context, scope Scope, actor string, input CreateListInput) (List, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !scope.Valid() {
		return List{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	actor = normalizeActor(actor)
	name := strings.TrimSpace(input.Name)
	if err := ValidateName(name); err != nil {
		return List{}, err
	}
	if !input.MatchType.Valid() {
		return List{}, fmt.Errorf("%w: matchType 必须为 EXACT、WILDCARD、REGEX 或 CIDR", ErrValidation)
	}
	source := strings.TrimSpace(input.Source)
	if source == "" {
		source = SourceManual
	}
	if err := ValidateSource(source); err != nil {
		return List{}, err
	}
	description := strings.TrimSpace(input.Description)
	if len([]rune(description)) > MaxDescriptionLength {
		return List{}, fmt.Errorf("%w: description 不能超过 %d 字符", ErrValidation, MaxDescriptionLength)
	}
	if err := ValidateWindow(input.EffectiveFrom, input.EffectiveUntil, input.ExpireAt); err != nil {
		return List{}, err
	}
	targets, err := normalizeTargetRegions(scope.RegionID, input.TargetRegions)
	if err != nil {
		return List{}, err
	}
	now := s.now().UTC()
	listID := s.idGen("lst")
	version := int64(1)
	dekVersion := 1
	dek, err := s.envelope.NewDEK()
	if err != nil {
		return List{}, err
	}
	defer clear(dek)
	keys, err := s.envelope.WrapDEKForRegions(ctx, scope.TenantID, listID, version, dekVersion, targets, dek, now)
	if err != nil {
		return List{}, err
	}
	list := List{
		ID:                listID,
		TenantID:          scope.TenantID,
		RegionID:          scope.RegionID,
		Name:              name,
		MatchType:         input.MatchType,
		TargetRegions:     targets,
		State:             ListActive,
		Source:            source,
		Description:       description,
		EffectiveFrom:     copyTime(input.EffectiveFrom),
		EffectiveUntil:    copyTime(input.EffectiveUntil),
		ExpireAt:          copyTime(input.ExpireAt),
		Version:           version,
		CurrentDEKVersion: dekVersion,
		CreatedBy:         actor,
		UpdatedBy:         actor,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := s.store.CreateList(ctx, list); err != nil {
		return List{}, err
	}
	for _, key := range keys {
		if err := s.store.PutVersionKey(ctx, key); err != nil {
			return List{}, err
		}
	}
	if err := s.appendAudit(ctx, auditParams{
		TenantID: scope.TenantID, RegionID: list.RegionID, Actor: actor,
		Action: AuditListCreated, Resource: list.ID,
		Detail: map[string]any{
			"name": list.Name, "matchType": string(list.MatchType),
			"targetRegions": append([]string(nil), targets...),
			"version":       list.Version, "source": list.Source,
		},
	}); err != nil {
		return List{}, err
	}
	return cloneList(list), nil
}

// UpdateList 更新名单名称/描述/来源与生效窗口（G2-18）；版本递增并使区域索引缓存失效。
func (s *Service) UpdateList(ctx context.Context, scope Scope, actor, listID string, input UpdateListInput) (List, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !scope.Valid() {
		return List{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	actor = normalizeActor(actor)
	list, err := s.loadListForWrite(ctx, scope, listID)
	if err != nil {
		return List{}, err
	}
	if list.State == ListDisabled {
		return List{}, fmt.Errorf("%w: 已停用名单不可更新", ErrConflict)
	}
	name := strings.TrimSpace(input.Name)
	if err := ValidateName(name); err != nil {
		return List{}, err
	}
	description := strings.TrimSpace(input.Description)
	if len([]rune(description)) > MaxDescriptionLength {
		return List{}, fmt.Errorf("%w: description 不能超过 %d 字符", ErrValidation, MaxDescriptionLength)
	}
	source := strings.TrimSpace(input.Source)
	if source == "" {
		source = list.Source
	}
	if err := ValidateSource(source); err != nil {
		return List{}, err
	}
	if err := ValidateWindow(input.EffectiveFrom, input.EffectiveUntil, input.ExpireAt); err != nil {
		return List{}, err
	}
	beforeVersion := list.Version
	now := s.now().UTC()
	list.Name = name
	list.Description = description
	list.Source = source
	list.EffectiveFrom = copyTime(input.EffectiveFrom)
	list.EffectiveUntil = copyTime(input.EffectiveUntil)
	list.ExpireAt = copyTime(input.ExpireAt)
	list.Version++
	list.UpdatedBy = actor
	list.UpdatedAt = now
	if err := s.store.UpdateList(ctx, list); err != nil {
		return List{}, err
	}
	s.invalidateList(list)
	if err := s.appendAudit(ctx, auditParams{
		TenantID: list.TenantID, RegionID: list.RegionID, Actor: actor,
		Action: AuditListUpdated, Resource: list.ID,
		Detail: map[string]any{"version": list.Version, "previousVersion": beforeVersion, "name": list.Name},
	}); err != nil {
		return List{}, err
	}
	return cloneList(list), nil
}

// GetList 读取名单定义；仅归属区域或目标区域可见。
func (s *Service) GetList(ctx context.Context, scope Scope, listID string) (List, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !scope.Valid() {
		return List{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	list, err := s.store.GetList(ctx, scope.TenantID, strings.TrimSpace(listID))
	if err != nil {
		return List{}, err
	}
	if scope.RegionID != list.RegionID && !list.TargetsRegion(scope.RegionID) {
		return List{}, ErrOutOfScope
	}
	return cloneList(list), nil
}

// ListLists 分页列出归属当前区域的名单。
func (s *Service) ListLists(ctx context.Context, scope Scope, filter ListFilter, paging Paging) (Page[List], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !scope.Valid() {
		return Page[List]{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	if filter.State != "" && !filter.State.Valid() {
		return Page[List]{}, fmt.Errorf("%w: state 取值非法", ErrValidation)
	}
	normalized, err := normalizePaging(paging)
	if err != nil {
		return Page[List]{}, err
	}
	page, err := s.store.ListLists(ctx, scope, filter, normalized)
	if err != nil {
		return Page[List]{}, err
	}
	for i := range page.Items {
		page.Items[i] = cloneList(page.Items[i])
	}
	return page, nil
}

// ListEntries 分页列出当前区域内的名单条目（只返回密文/HMAC 元数据）。
func (s *Service) ListEntries(ctx context.Context, scope Scope, listID string, state EntryState, paging Paging) (Page[Entry], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !scope.Valid() {
		return Page[Entry]{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	if state != "" && !state.Valid() {
		return Page[Entry]{}, fmt.Errorf("%w: state 取值非法", ErrValidation)
	}
	normalized, err := normalizePaging(paging)
	if err != nil {
		return Page[Entry]{}, err
	}
	list, err := s.loadListForRead(ctx, scope, listID)
	if err != nil {
		return Page[Entry]{}, err
	}
	return s.store.ListEntries(ctx, EntryQuery{
		TenantID: scope.TenantID, ListID: list.ID, RegionID: scope.RegionID,
		State: state, Page: normalized.Page, PageSize: normalized.PageSize,
	})
}

// DisableList 禁用名单并使缓存失效。
func (s *Service) DisableList(ctx context.Context, scope Scope, actor, listID string) (List, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor = normalizeActor(actor)
	list, err := s.loadListForWrite(ctx, scope, listID)
	if err != nil {
		return List{}, err
	}
	if list.State == ListDisabled {
		return cloneList(list), nil
	}
	now := s.now().UTC()
	list.State = ListDisabled
	list.Version++
	list.UpdatedAt = now
	list.UpdatedBy = actor
	if err := s.store.UpdateList(ctx, list); err != nil {
		return List{}, err
	}
	s.invalidateList(list)
	if err := s.appendAudit(ctx, auditParams{
		TenantID: list.TenantID, RegionID: list.RegionID, Actor: actor,
		Action: AuditListDisabled, Resource: list.ID,
		Detail: map[string]any{"version": list.Version},
	}); err != nil {
		return List{}, err
	}
	return cloneList(list), nil
}

// AddEntries 批量写入条目，支持 CREATE/UPDATE/SKIP 并返回逐行错误回执。
func (s *Service) AddEntries(ctx context.Context, scope Scope, actor string, req BatchRequest) (BatchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor = normalizeActor(actor)
	if !scope.Valid() {
		return BatchResult{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	mode, err := normalizeMode(req.Mode)
	if err != nil {
		return BatchResult{}, err
	}
	list, err := s.loadListForWrite(ctx, scope, req.ListID)
	if err != nil {
		return BatchResult{}, err
	}
	if list.State == ListDisabled {
		return BatchResult{}, fmt.Errorf("%w: 名单已禁用", ErrConflict)
	}
	if len(req.Entries) == 0 {
		return BatchResult{}, fmt.Errorf("%w: entries 不能为空", ErrValidation)
	}
	if len(req.Entries) > s.maxBatchEntries {
		return BatchResult{}, fmt.Errorf("%w: 单次批量条数不能超过 %d", ErrValidation, s.maxBatchEntries)
	}
	rows := make([]parsedRow, 0, len(req.Entries))
	for i, input := range req.Entries {
		rows = append(rows, parsedRow{Row: i + 1, Input: input})
	}
	outcome, err := s.applyRows(ctx, scope, actor, &list, rows, mode, SourceManual)
	if err != nil {
		return BatchResult{}, err
	}
	now := s.now().UTC()
	result := BatchResult{
		ListID: list.ID, Mode: mode, Version: outcome.version, Total: outcome.total,
		Created: outcome.created, Updated: outcome.updated, Skipped: outcome.skipped,
		Failed: outcome.failed, Errors: outcome.errors, ProcessedAt: now,
	}
	if outcome.changed || outcome.failed > 0 {
		if err := s.appendAudit(ctx, auditParams{
			TenantID: list.TenantID, RegionID: list.RegionID, Actor: actor,
			Action: AuditEntriesBatch, Resource: list.ID,
			Detail: map[string]any{
				"mode": string(mode), "total": outcome.total, "created": outcome.created,
				"updated": outcome.updated, "skipped": outcome.skipped,
				"failed": outcome.failed, "version": outcome.version,
			},
		}); err != nil {
			return BatchResult{}, err
		}
	}
	return result, nil
}

// AutoBlockEntry 由自动拉黑链路调用（FR-POL-05）：按值幂等新增或重新激活条目并设置到期时间，
// 写 list.entries.auto_block 审计（仅计数/来源，不记录条目明文）。
func (s *Service) AutoBlockEntry(
	ctx context.Context, scope Scope, actor, listID string, input EntryInput,
) (BatchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor = normalizeActor(actor)
	if !scope.Valid() {
		return BatchResult{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	list, err := s.loadListForWrite(ctx, scope, listID)
	if err != nil {
		return BatchResult{}, err
	}
	if list.State == ListDisabled {
		return BatchResult{}, fmt.Errorf("%w: 名单已禁用", ErrConflict)
	}
	effectiveSource := strings.TrimSpace(input.Source)
	if effectiveSource == "" {
		effectiveSource = SourceAutoBlock
		input.Source = effectiveSource
	}
	outcome, err := s.applyRows(ctx, scope, actor, &list,
		[]parsedRow{{Row: 1, Input: input}}, ImportMode("UPSERT"), SourceAutoBlock)
	if err != nil {
		return BatchResult{}, err
	}
	now := s.now().UTC()
	result := BatchResult{
		ListID: list.ID, Mode: ImportMode("UPSERT"), Version: outcome.version,
		Total: outcome.total, Created: outcome.created, Updated: outcome.updated,
		Skipped: outcome.skipped, Failed: outcome.failed, Errors: outcome.errors,
		ProcessedAt: now,
	}
	if outcome.changed || outcome.failed > 0 {
		if err := s.appendAudit(ctx, auditParams{
			TenantID: list.TenantID, RegionID: list.RegionID, Actor: actor,
			Action: AuditEntriesAutoBlock, Resource: list.ID,
			Detail: map[string]any{
				"source": effectiveSource, "total": outcome.total,
				"created": outcome.created, "updated": outcome.updated,
				"failed": outcome.failed, "version": outcome.version,
			},
		}); err != nil {
			return BatchResult{}, err
		}
	}
	return result, nil
}

// Import 解析 CSV/TSV/JSON 内容并批量写入，返回可审计的逐行错误回执。
func (s *Service) Import(ctx context.Context, scope Scope, actor string, req ImportRequest) (ImportReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor = normalizeActor(actor)
	if !scope.Valid() {
		return ImportReport{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	format, err := ParseImportFormat(string(req.Format))
	if err != nil {
		return ImportReport{}, err
	}
	mode, err := normalizeMode(req.Mode)
	if err != nil {
		return ImportReport{}, err
	}
	list, err := s.loadListForWrite(ctx, scope, req.ListID)
	if err != nil {
		return ImportReport{}, err
	}
	if list.State == ListDisabled {
		return ImportReport{}, fmt.Errorf("%w: 名单已禁用", ErrConflict)
	}
	rows, err := parseImportContent(format, req.Content, s.maxImportRows)
	if err != nil {
		return ImportReport{}, err
	}
	if len(rows) == 0 {
		return ImportReport{}, fmt.Errorf("%w: 导入内容为空", ErrValidation)
	}
	outcome, err := s.applyRows(ctx, scope, actor, &list, rows, mode, SourceImport)
	if err != nil {
		return ImportReport{}, err
	}
	now := s.now().UTC()
	report := ImportReport{
		ReportID: s.idGen("imp"), TenantID: scope.TenantID, RegionID: scope.RegionID,
		ListID: list.ID, Format: format, Mode: mode, Total: outcome.total,
		Created: outcome.created, Updated: outcome.updated, Skipped: outcome.skipped,
		Failed: outcome.failed, Errors: outcome.errors, ImportedBy: actor,
		ImportedAt: now, ListVersion: outcome.version,
	}
	if err := s.store.SaveImportReport(ctx, report); err != nil {
		return ImportReport{}, err
	}
	if err := s.appendAudit(ctx, auditParams{
		TenantID: list.TenantID, RegionID: list.RegionID, Actor: actor,
		Action: AuditEntriesImported, Resource: list.ID,
		Detail: map[string]any{
			"reportId": report.ReportID, "format": string(format), "mode": string(mode),
			"total": outcome.total, "created": outcome.created, "updated": outcome.updated,
			"skipped": outcome.skipped, "failed": outcome.failed, "version": outcome.version,
		},
	}); err != nil {
		return ImportReport{}, err
	}
	return report, nil
}

// GetImportReport 读取导入回执。
func (s *Service) GetImportReport(ctx context.Context, scope Scope, listID, reportID string) (ImportReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !scope.Valid() {
		return ImportReport{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	list, err := s.loadListForRead(ctx, scope, listID)
	if err != nil {
		return ImportReport{}, err
	}
	return s.store.GetImportReport(ctx, scope.TenantID, list.ID, reportID)
}

// UnblockEntry 动态解封条目：按 entryId 或明文 value 定位，置为 DISABLED 并记录原因/审计。
func (s *Service) UnblockEntry(ctx context.Context, scope Scope, actor string, req UnblockRequest) (UnblockResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor = normalizeActor(actor)
	if !scope.Valid() {
		return UnblockResult{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	list, err := s.loadListForWrite(ctx, scope, req.ListID)
	if err != nil {
		return UnblockResult{}, err
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return UnblockResult{}, fmt.Errorf("%w: reason 不能为空", ErrValidation)
	}
	if err := ValidateReason(reason); err != nil {
		return UnblockResult{}, err
	}
	entryID := strings.TrimSpace(req.EntryID)
	value := strings.TrimSpace(req.Value)
	if entryID == "" && value == "" {
		return UnblockResult{}, fmt.Errorf("%w: entryId 与 value 至少提供一个", ErrValidation)
	}

	now := s.now().UTC()
	updated := 0
	var matchedEntryID string
	if entryID != "" {
		matchedEntryID = entryID
		for _, region := range list.TargetRegions {
			entry, err := s.store.GetEntryByID(ctx, list.TenantID, list.ID, region, entryID)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return UnblockResult{}, err
			}
			if entry.State == EntryDisabled {
				continue
			}
			if err := s.disableEntry(ctx, &entry, actor, reason, now); err != nil {
				return UnblockResult{}, err
			}
			updated++
		}
		if updated == 0 {
			return UnblockResult{}, ErrNotFound
		}
	} else {
		matchTypes := []MatchType{MatchExact, MatchWildcard, MatchRegex, MatchCIDR}
		seen := make(map[string]bool)
		for _, matchType := range matchTypes {
			canonical, err := ValidateMatchValue(matchType, value)
			if err != nil {
				continue
			}
			for _, region := range list.TargetRegions {
				hmacValue, err := s.envelope.HMACValue(ctx, list.TenantID, region, canonical)
				if err != nil {
					return UnblockResult{}, err
				}
				entry, exists, err := s.store.GetEntryByHMAC(ctx, list.TenantID, list.ID, region, matchType, hmacValue)
				if err != nil {
					return UnblockResult{}, err
				}
				seenKey := region + "\x00" + entry.ID
				if !exists || entry.State == EntryDisabled || seen[seenKey] {
					continue
				}
				seen[seenKey] = true
				matchedEntryID = entry.ID
				if err := s.disableEntry(ctx, &entry, actor, reason, now); err != nil {
					return UnblockResult{}, err
				}
				updated++
			}
		}
		if updated == 0 {
			return UnblockResult{}, ErrNotFound
		}
	}
	list.Version++
	list.UpdatedAt = now
	list.UpdatedBy = actor
	if err := s.store.UpdateList(ctx, list); err != nil {
		return UnblockResult{}, err
	}
	s.invalidateList(list)
	if err := s.appendAudit(ctx, auditParams{
		TenantID: list.TenantID, RegionID: list.RegionID, Actor: actor,
		Action: AuditEntryRevoked, Resource: list.ID, Reason: reason,
		Detail: map[string]any{
			"entryId": matchedEntryID, "updated": updated, "version": list.Version,
		},
	}); err != nil {
		return UnblockResult{}, err
	}
	return UnblockResult{
		ListID: list.ID, EntryID: matchedEntryID, Updated: updated,
		State: EntryDisabled, Reason: reason, Version: list.Version,
	}, nil
}

func (s *Service) disableEntry(ctx context.Context, entry *Entry, actor, reason string, now time.Time) error {
	entry.State = EntryDisabled
	entry.Reason = reason
	entry.UpdatedBy = actor
	entry.UpdatedAt = now
	return s.store.UpdateEntry(ctx, *entry)
}

// RevokeEntries 批量撤销名单条目（§11.4 应急能力）：支持撤销全部 ACTIVE 条目或按 entryIds 批量撤销，
// 在目标区域副本一次性置为 DISABLED、推进名单版本使缓存失效并写入区域审计；不回显 L3 明文。
func (s *Service) RevokeEntries(ctx context.Context, scope Scope, actor string, req RevokeRequest) (RevokeResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor = normalizeActor(actor)
	if !scope.Valid() {
		return RevokeResult{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	list, err := s.loadListForWrite(ctx, scope, req.ListID)
	if err != nil {
		return RevokeResult{}, err
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return RevokeResult{}, fmt.Errorf("%w: reason 不能为空", ErrValidation)
	}
	if err := ValidateReason(reason); err != nil {
		return RevokeResult{}, err
	}
	entryIDs := make([]string, 0, len(req.EntryIDs))
	seen := make(map[string]struct{}, len(req.EntryIDs))
	for _, raw := range req.EntryIDs {
		entryID := strings.TrimSpace(raw)
		if entryID == "" {
			continue
		}
		if len([]rune(entryID)) > 128 {
			return RevokeResult{}, fmt.Errorf("%w: entryId 长度不能超过 128", ErrValidation)
		}
		if _, duplicate := seen[entryID]; duplicate {
			continue
		}
		seen[entryID] = struct{}{}
		entryIDs = append(entryIDs, entryID)
	}
	if req.All && len(entryIDs) > 0 {
		return RevokeResult{}, fmt.Errorf("%w: all 与 entryIds 不能同时指定", ErrValidation)
	}
	if !req.All && len(entryIDs) == 0 {
		return RevokeResult{}, fmt.Errorf("%w: all=true 或 entryIds 至少提供一个", ErrValidation)
	}
	if len(entryIDs) > s.maxBatchEntries {
		return RevokeResult{}, fmt.Errorf("%w: 单次批量撤销条数不能超过 %d", ErrValidation, s.maxBatchEntries)
	}
	now := s.now().UTC()
	revoked := 0
	for _, region := range list.TargetRegions {
		count, err := s.store.RevokeEntries(ctx, RevokeQuery{
			TenantID: list.TenantID, ListID: list.ID, RegionID: region,
			EntryIDs: entryIDs, All: req.All, Actor: actor, Reason: reason, Now: now,
		})
		if err != nil {
			return RevokeResult{}, err
		}
		revoked += count
	}
	mode, requested := RevokeModeIDs, len(entryIDs)
	if req.All {
		mode, requested = RevokeModeAll, 0
	}
	if revoked > 0 {
		list.Version++
		list.UpdatedAt = now
		list.UpdatedBy = actor
		if err := s.store.UpdateList(ctx, list); err != nil {
			return RevokeResult{}, err
		}
		s.invalidateList(list)
	}
	if err := s.appendAudit(ctx, auditParams{
		TenantID: list.TenantID, RegionID: list.RegionID, Actor: actor,
		Action: AuditEntriesRevoked, Resource: list.ID, Reason: reason,
		Detail: map[string]any{
			"mode": mode, "requested": requested, "revoked": revoked, "version": list.Version,
		},
	}); err != nil {
		return RevokeResult{}, err
	}
	return RevokeResult{
		ListID: list.ID, Mode: mode, Requested: requested, Revoked: revoked,
		Version: list.Version, Reason: reason, RevokedAt: now,
	}, nil
}

// RotateDEK 为名单生成新 DEK 版本并按目标区域重新封装；历史条目仍可按旧版本读取。
func (s *Service) RotateDEK(ctx context.Context, scope Scope, actor, listID string) (RotateResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor = normalizeActor(actor)
	list, err := s.loadListForWrite(ctx, scope, listID)
	if err != nil {
		return RotateResult{}, err
	}
	now := s.now().UTC()
	newDEKVersion := list.CurrentDEKVersion + 1
	if newDEKVersion <= 0 {
		newDEKVersion = 1
	}
	newListVersion := list.Version + 1
	dek, err := s.envelope.NewDEK()
	if err != nil {
		return RotateResult{}, err
	}
	defer clear(dek)
	keys, err := s.envelope.WrapDEKForRegions(
		ctx, list.TenantID, list.ID, newListVersion, newDEKVersion, list.TargetRegions, dek, now)
	if err != nil {
		return RotateResult{}, err
	}
	for _, key := range keys {
		if err := s.store.PutVersionKey(ctx, key); err != nil {
			return RotateResult{}, err
		}
	}
	list.CurrentDEKVersion = newDEKVersion
	list.Version = newListVersion
	list.UpdatedAt = now
	list.UpdatedBy = actor
	if err := s.store.UpdateList(ctx, list); err != nil {
		return RotateResult{}, err
	}
	s.invalidateList(list)
	if err := s.appendAudit(ctx, auditParams{
		TenantID: list.TenantID, RegionID: list.RegionID, Actor: actor,
		Action: AuditDEKRotated, Resource: list.ID,
		Detail: map[string]any{
			"dekVersion": newDEKVersion, "version": list.Version,
			"regions": append([]string(nil), list.TargetRegions...),
		},
	}); err != nil {
		return RotateResult{}, err
	}
	return RotateResult{
		ListID: list.ID, DEKVersion: newDEKVersion, ListVersion: list.Version,
		Regions: append([]string(nil), list.TargetRegions...), RotatedAt: now,
	}, nil
}

// ReclaimExpired 扫描当前区域内的到期条目与名单窗口，标记为 EXPIRED 并写审计。
func (s *Service) ReclaimExpired(ctx context.Context, scope Scope, actor string) (ReclaimResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor = normalizeActor(actor)
	if !scope.Valid() {
		return ReclaimResult{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	now := s.now().UTC()
	lists, err := s.store.ListListsForRegion(ctx, scope.TenantID, scope.RegionID)
	if err != nil {
		return ReclaimResult{}, err
	}
	result := ReclaimResult{ExecutedAt: now, ListIDs: []string{}}
	for i := range lists {
		list := &lists[i]
		expiredEntries, err := s.store.ExpireEntries(ctx, list.TenantID, list.ID, scope.RegionID, now)
		if err != nil {
			return ReclaimResult{}, err
		}
		expiredEntriesCount := len(expiredEntries)
		listExpired := list.State == ListActive && listWindowEnded(*list, now)
		if listExpired {
			// 名单窗口到期时，其下仍为 ACTIVE 的条目一并回收，避免残留可被误判为有效。
			activePage, err := s.store.ListEntries(ctx, EntryQuery{
				TenantID: list.TenantID, ListID: list.ID, RegionID: scope.RegionID, State: EntryActive,
			})
			if err != nil {
				return ReclaimResult{}, err
			}
			expiredAt := now
			for i := range activePage.Items {
				entry := activePage.Items[i]
				entry.State = EntryExpired
				entry.ExpiredAt = copyTime(&expiredAt)
				entry.UpdatedAt = now
				if err := s.store.UpdateEntry(ctx, entry); err != nil {
					return ReclaimResult{}, err
				}
				expiredEntriesCount++
			}
		}
		if expiredEntriesCount == 0 && !listExpired {
			continue
		}
		if listExpired {
			list.State = ListExpired
			result.ExpiredLists++
		}
		list.Version++
		list.UpdatedAt = now
		list.UpdatedBy = actor
		if err := s.store.UpdateList(ctx, *list); err != nil {
			return ReclaimResult{}, err
		}
		s.invalidateList(*list)
		result.ExpiredEntries += expiredEntriesCount
		result.ListIDs = append(result.ListIDs, list.ID)
	}
	if result.ExpiredEntries > 0 || result.ExpiredLists > 0 {
		if err := s.appendAudit(ctx, auditParams{
			TenantID: scope.TenantID, RegionID: scope.RegionID, Actor: actor,
			Action: AuditExpiredReclaimed, Resource: "lists",
			Detail: map[string]any{
				"expiredEntries": result.ExpiredEntries,
				"expiredLists":   result.ExpiredLists,
				"listIds":        append([]string(nil), result.ListIDs...),
			},
		}); err != nil {
			return ReclaimResult{}, err
		}
	}
	return result, nil
}

func listWindowEnded(list List, now time.Time) bool {
	if list.ExpireAt != nil && !now.Before(*list.ExpireAt) {
		return true
	}
	if list.EffectiveUntil != nil && !now.Before(*list.EffectiveUntil) {
		return true
	}
	return false
}

// Match 在指定区域内执行名单匹配；只在区域内用 DEK 解封并匹配，不跨域读取明文。
func (s *Service) Match(ctx context.Context, scope Scope, req MatchRequest) (MatchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !scope.Valid() {
		return MatchResult{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	value := strings.TrimSpace(req.Value)
	if value == "" {
		return MatchResult{}, fmt.Errorf("%w: value 不能为空", ErrValidation)
	}
	if len(value) > MaxValueLength {
		return MatchResult{}, fmt.Errorf("%w: value 不能超过 %d 字符", ErrValidation, MaxValueLength)
	}
	now := s.now().UTC()
	lists, err := s.matchCandidates(ctx, scope, req.ListIDs)
	if err != nil {
		return MatchResult{}, err
	}
	result := MatchResult{Value: value, Matches: []Match{}}
	listsWithBloom := 0
	negatedLists := 0
	anyFalsePositive := false
	for _, list := range lists {
		if !list.ActiveAt(now) || !list.TargetsRegion(scope.RegionID) {
			continue
		}
		index, err := s.resolveIndex(ctx, list, scope.RegionID)
		if err != nil {
			return MatchResult{}, err
		}
		result.ListsEvaluated++
		result.IndexedEntries += len(index.entries)
		if index.bloomBuilt {
			result.BloomBuilt = true
			result.BloomVersion = index.bloomVersion
			listsWithBloom++
		}
		matched, negated, falsePositive := s.matchIndex(index, list, value, now)
		if negated {
			negatedLists++
		}
		if falsePositive {
			anyFalsePositive = true
		}
		result.Matches = append(result.Matches, matched...)
	}
	sort.SliceStable(result.Matches, func(i, j int) bool {
		if result.Matches[i].ListID != result.Matches[j].ListID {
			return result.Matches[i].ListID < result.Matches[j].ListID
		}
		if result.Matches[i].EntryID != result.Matches[j].EntryID {
			return result.Matches[i].EntryID < result.Matches[j].EntryID
		}
		return result.Matches[i].MatchType < result.Matches[j].MatchType
	})
	if len(result.Matches) > matchDetailLimit {
		result.Matches = result.Matches[:matchDetailLimit]
	}
	result.Matched = len(result.Matches) > 0
	result.BloomNegated = listsWithBloom > 0 && negatedLists == listsWithBloom
	result.BloomFalsePositive = anyFalsePositive
	return result, nil
}

func (s *Service) matchCandidates(ctx context.Context, scope Scope, listIDs []string) ([]List, error) {
	if len(listIDs) == 0 {
		return s.store.ListListsForRegion(ctx, scope.TenantID, scope.RegionID)
	}
	seen := make(map[string]bool, len(listIDs))
	lists := make([]List, 0, len(listIDs))
	for _, rawID := range listIDs {
		listID := strings.TrimSpace(rawID)
		if listID == "" {
			return nil, fmt.Errorf("%w: listId 不能为空", ErrValidation)
		}
		if seen[listID] {
			continue
		}
		seen[listID] = true
		list, err := s.store.GetList(ctx, scope.TenantID, listID)
		if err != nil {
			return nil, err
		}
		if !list.TargetsRegion(scope.RegionID) {
			return nil, ErrOutOfScope
		}
		lists = append(lists, list)
	}
	return lists, nil
}

func (s *Service) resolveIndex(ctx context.Context, list List, regionID string) (*listIndex, error) {
	key := indexCacheKey(list.TenantID, regionID, list.ID)
	if index, ok := s.cache.Get(key, list.Version); ok {
		return index, nil
	}
	index, err := s.buildIndex(ctx, list, regionID)
	if err != nil {
		return nil, err
	}
	s.cache.Put(key, list.Version, index)
	return index, nil
}

func (s *Service) buildIndex(ctx context.Context, list List, regionID string) (*listIndex, error) {
	page, err := s.store.ListEntries(ctx, EntryQuery{
		TenantID: list.TenantID, ListID: list.ID, RegionID: regionID, State: EntryActive,
	})
	if err != nil {
		return nil, err
	}
	index := &listIndex{
		listID: list.ID, regionID: regionID, listVersion: list.Version,
		entries: make([]indexedEntry, 0, len(page.Items)),
		exact:   make(map[string][]int),
	}
	for _, entry := range page.Items {
		if entry.RegionID != regionID {
			continue
		}
		key, err := s.store.GetVersionKey(ctx, list.TenantID, list.ID, entry.DEKVersion, regionID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, fmt.Errorf("lists: missing version key for entry %s", entry.ID)
			}
			return nil, err
		}
		plaintext, err := s.envelope.DecryptValue(
			ctx, list.TenantID, list.ID, regionID, entry.DEKVersion, key, entry.ValueCipher)
		if err != nil {
			return nil, fmt.Errorf("lists: decrypt entry %s: %w", entry.ID, err)
		}
		item := indexedEntry{entry: entry, value: plaintext}
		switch entry.MatchType {
		case MatchExact:
			// 仅建立精确映射。
		case MatchWildcard:
		case MatchRegex:
			compiled, err := s.regexes.compile(plaintext)
			if err != nil {
				continue
			}
			item.regex = compiled
		case MatchCIDR:
			prefix, err := parseCIDR(plaintext)
			if err != nil {
				continue
			}
			item.prefix = prefix
		default:
			continue
		}
		position := len(index.entries)
		index.entries = append(index.entries, item)
		if entry.MatchType == MatchExact {
			index.exact[plaintext] = append(index.exact[plaintext], position)
		}
	}
	if len(index.entries) > s.bloomThreshold {
		bloom := NewBloomFilter(len(index.exact), s.bloomConfig, list.Version)
		for value := range index.exact {
			bloom.Add([]byte(value))
		}
		index.bloom = bloom
		index.bloomBuilt = true
		index.bloomVersion = list.Version
	}
	return index, nil
}

func (s *Service) matchIndex(index *listIndex, list List, value string, now time.Time) ([]Match, bool, bool) {
	matches := make([]Match, 0)
	negated := false
	exactAllowed := true
	if index.bloomBuilt && index.bloom != nil {
		if !index.bloom.MayContain([]byte(value)) {
			negated = true
			exactAllowed = false
		}
	}
	matchedExact := false
	if exactAllowed {
		for _, position := range index.exact[value] {
			if position < 0 || position >= len(index.entries) {
				continue
			}
			entry := index.entries[position].entry
			if !entry.ActiveAt(now) {
				continue
			}
			matchedExact = true
			matches = append(matches, buildMatch(list, entry))
		}
	}
	falsePositive := index.bloomBuilt && !negated && !matchedExact
	for i := range index.entries {
		entry := index.entries[i]
		if entry.entry.MatchType == MatchExact || !entry.entry.ActiveAt(now) {
			continue
		}
		switch entry.entry.MatchType {
		case MatchWildcard:
			if globMatch(entry.value, value) {
				matches = append(matches, buildMatch(list, entry.entry))
			}
		case MatchRegex:
			if regexMatch(entry.regex, value) {
				matches = append(matches, buildMatch(list, entry.entry))
			}
		case MatchCIDR:
			if cidrMatch(entry.prefix, value) {
				matches = append(matches, buildMatch(list, entry.entry))
			}
		}
	}
	return matches, negated, falsePositive
}

func buildMatch(list List, entry Entry) Match {
	return Match{
		ListID: list.ID, ListName: list.Name, ListVersion: list.Version,
		EntryID: entry.ID, MatchType: entry.MatchType, Source: entry.Source,
		Reason: entry.Reason,
	}
}

func (s *Service) loadListForWrite(ctx context.Context, scope Scope, listID string) (List, error) {
	if !scope.Valid() {
		return List{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	list, err := s.store.GetList(ctx, scope.TenantID, strings.TrimSpace(listID))
	if err != nil {
		return List{}, err
	}
	if scope.RegionID != list.RegionID {
		return List{}, ErrOutOfScope
	}
	return list, nil
}

func (s *Service) loadListForRead(ctx context.Context, scope Scope, listID string) (List, error) {
	if !scope.Valid() {
		return List{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	list, err := s.store.GetList(ctx, scope.TenantID, strings.TrimSpace(listID))
	if err != nil {
		return List{}, err
	}
	if scope.RegionID != list.RegionID && !list.TargetsRegion(scope.RegionID) {
		return List{}, ErrOutOfScope
	}
	return list, nil
}

func (s *Service) invalidateList(list List) {
	regions := make([]string, 0, len(list.TargetRegions)+1)
	seen := make(map[string]bool, len(list.TargetRegions)+1)
	for _, region := range append(append([]string(nil), list.TargetRegions...), list.RegionID) {
		if region == "" || seen[region] {
			continue
		}
		seen[region] = true
		regions = append(regions, region)
		s.cache.Delete(indexCacheKey(list.TenantID, region, list.ID))
	}
	if s.cacheSync == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	for _, region := range regions {
		if err := s.cacheSync.Notify(ctx, list.TenantID, region, list.ID, list.Version); err != nil {
			log.Printf("lists cache invalidation notify failed listId=%s version=%d error=%v",
				list.ID, list.Version, err)
		}
	}
}

// InvalidateCachedIndex 处理来自 Redis 等失效事件的跨副本缓存失效；
// 仅删除不高于事件版本的本地索引，避免旧事件误删新版本缓存。
func (s *Service) InvalidateCachedIndex(tenantID, regionID, listID string, version int64) {
	s.cache.DeleteIfVersionAtMost(indexCacheKey(tenantID, regionID, listID), version)
}

func indexCacheKey(tenantID, regionID, listID string) string {
	return tenantID + "\x00" + regionID + "\x00" + listID
}

func normalizeTargetRegions(ownerRegion string, raw []string) ([]string, error) {
	if len(raw) == 0 {
		return []string{ownerRegion}, nil
	}
	if len(raw) > maxTargetRegions {
		return nil, fmt.Errorf("%w: 目标区域不能超过 %d 个", ErrValidation, maxTargetRegions)
	}
	seen := make(map[string]bool, len(raw))
	targets := make([]string, 0, len(raw))
	for _, value := range raw {
		region := strings.TrimSpace(value)
		if region == "" {
			return nil, fmt.Errorf("%w: 目标区域不能为空", ErrValidation)
		}
		if len(region) > 128 {
			return nil, fmt.Errorf("%w: 目标区域标识过长", ErrValidation)
		}
		if seen[region] {
			return nil, fmt.Errorf("%w: 目标区域重复", ErrValidation)
		}
		seen[region] = true
		targets = append(targets, region)
	}
	return targets, nil
}

func normalizeMode(mode ImportMode) (ImportMode, error) {
	if strings.TrimSpace(string(mode)) == "" {
		return ModeCreate, nil
	}
	normalized := ImportMode(strings.ToUpper(strings.TrimSpace(string(mode))))
	if !normalized.Valid() {
		return "", fmt.Errorf("%w: mode 必须为 CREATE、UPDATE 或 SKIP", ErrValidation)
	}
	return normalized, nil
}

func normalizePaging(paging Paging) (Paging, error) {
	if paging.Page == 0 {
		paging.Page = 1
	}
	if paging.PageSize == 0 {
		paging.PageSize = defaultPageSize
	}
	if paging.Page < 1 || paging.PageSize < 1 || paging.PageSize > maxPageSize {
		return Paging{}, fmt.Errorf("%w: page 必须 >=1 且 pageSize 必须在 1 到 %d 之间", ErrValidation, maxPageSize)
	}
	return paging, nil
}

func normalizeActor(actor string) string {
	trimmed := strings.TrimSpace(actor)
	if trimmed == "" {
		return defaultActor
	}
	return trimmed
}

type auditParams struct {
	TenantID string
	RegionID string
	Actor    string
	Action   string
	Resource string
	Reason   string
	Detail   map[string]any
}

func (s *Service) appendAudit(ctx context.Context, params auditParams) error {
	_, err := s.audit.Append(ctx, AuditEvent{
		TenantID: params.TenantID, RegionID: params.RegionID, Actor: params.Actor,
		Action: params.Action, Resource: params.Resource, Reason: params.Reason,
		Detail: params.Detail, Result: "SUCCESS",
	})
	return err
}

// Audit 暴露审计日志接口，供调用方查询/校验名单审计哈希链。
func (s *Service) Audit() AuditLogger {
	return s.audit
}
