package lists

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore 使用区域 PostgreSQL 持久化名单、条目密文、区域封装 DEK 与导入回执。
//
// 设计依据：系统设计 §5.6、§7.2、§8.3；STD-DATA-001 §4/§5/§9；STD-BE-001 §7。
// 所有读写都在事务内设置 tcgp.tenant_id / tcgp.region_id：
//   - list / list_import_report 读取按租户隔离，写入要求归属区域与会话区域一致（V15 策略）；
//   - list_entry / list_version_key 按目标区域副本严格隔离，按副本所在区域设置会话区域。
//
// 条目明文不进入 Store，库中仅保存 value_cipher 与 value_hmac。
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore 创建 PostgreSQL 名单存储。
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

const (
	listSelectColumns = `list_id, tenant_id::text, region_id::text, name, match_type,
		ARRAY(SELECT t::text FROM unnest(target_regions) t), state, source,
		COALESCE(description, ''), effective_from, effective_until, expire_at,
		version, current_dek_version, created_by, updated_by, created_at, updated_at, deleted_at`

	entrySelectColumns = `e.entry_id, l.list_id, e.tenant_id::text, e.region_id::text,
		e.match_type, e.value_cipher, e.value_hmac, e.source, e.state, COALESCE(e.reason, ''),
		e.expire_at, e.effective_from, e.effective_until, e.list_version, e.dek_version,
		e.created_by, e.updated_by, e.created_at, e.updated_at, e.expired_at`

	versionKeySelectColumns = `vk.tenant_id::text, l.list_id, vk.list_version, vk.dek_version,
		vk.region_id::text, vk.key_id, vk.kms_version, vk.wrapped_dek, vk.created_at`

	importReportSelectColumns = `r.report_id, r.tenant_id::text, r.region_id::text, l.list_id,
		r.format, r.mode, r.total, r.created_count, r.updated_count, r.skipped_count,
		r.failed_count, r.errors, r.imported_by, r.imported_at, r.list_version`
)

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *PostgresStore) beginScope(ctx context.Context, tenantID, regionID string) (pgx.Tx, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("lists: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("lists: begin tx: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`SELECT set_config('tcgp.tenant_id', $1, true), set_config('tcgp.region_id', $2, true)`,
		tenantID, regionID); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("lists: set tenant and region scope: %w", err)
	}
	return tx, nil
}

// CreateList 创建名单；同一租户下名单 ID 或名称重复返回 ErrConflict。
func (s *PostgresStore) CreateList(ctx context.Context, list List) error {
	targets, err := encodeTargetRegions(list.TargetRegions)
	if err != nil {
		return err
	}
	tx, err := s.beginScope(ctx, list.TenantID, list.RegionID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO list (
		list_id, tenant_id, region_id, name, match_type,
		target_regions, state, source, description,
		effective_from, effective_until, expire_at,
		version, current_dek_version, created_at, updated_at,
		created_by, updated_by, deleted_at
	) VALUES (
		$1, $2, $3, $4, $5,
		ARRAY(SELECT jsonb_array_elements_text($6::jsonb)::uuid), $7, $8, $9,
		$10, $11, $12, $13, $14, $15, $16, $17, $18, $19
	)`,
		list.ID, list.TenantID, list.RegionID, list.Name, string(list.MatchType),
		[]byte(targets), string(list.State), list.Source, list.Description,
		nullTimePtr(list.EffectiveFrom), nullTimePtr(list.EffectiveUntil), nullTimePtr(list.ExpireAt),
		list.Version, list.CurrentDEKVersion, list.CreatedAt, list.UpdatedAt,
		list.CreatedBy, list.UpdatedBy, nullTimePtr(list.DeletedAt)); err != nil {
		return mapListConflict(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("lists: commit create list: %w", err)
	}
	return nil
}

// GetList 按租户与名单 ID 读取未删除名单；跨租户不可见。
func (s *PostgresStore) GetList(ctx context.Context, tenantID, listID string) (List, error) {
	tx, err := s.beginScope(ctx, tenantID, "")
	if err != nil {
		return List{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx,
		`SELECT `+listSelectColumns+` FROM list
		 WHERE tenant_id = $1 AND list_id = $2 AND deleted_at IS NULL`, tenantID, listID)
	list, err := scanListRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return List{}, ErrNotFound
	}
	if err != nil {
		return List{}, fmt.Errorf("lists: get list: %w", err)
	}
	return list, nil
}

// GetListByName 按租户与名称读取未删除名单。
func (s *PostgresStore) GetListByName(ctx context.Context, tenantID, name string) (List, error) {
	tx, err := s.beginScope(ctx, tenantID, "")
	if err != nil {
		return List{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx,
		`SELECT `+listSelectColumns+` FROM list
		 WHERE tenant_id = $1 AND name = $2 AND deleted_at IS NULL
		 ORDER BY created_at ASC, list_id ASC LIMIT 1`, tenantID, name)
	list, err := scanListRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return List{}, ErrNotFound
	}
	if err != nil {
		return List{}, fmt.Errorf("lists: get list by name: %w", err)
	}
	return list, nil
}

// UpdateList 更新名单定义；保持租户与 ID 不变，名称冲突返回 ErrConflict。
func (s *PostgresStore) UpdateList(ctx context.Context, list List) error {
	targets, err := encodeTargetRegions(list.TargetRegions)
	if err != nil {
		return err
	}
	tx, err := s.beginScope(ctx, list.TenantID, list.RegionID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE list SET
		name = $1, match_type = $2,
		target_regions = ARRAY(SELECT jsonb_array_elements_text($3::jsonb)::uuid),
		state = $4, source = $5, description = $6,
		effective_from = $7, effective_until = $8, expire_at = $9,
		version = $10, current_dek_version = $11, updated_at = $12,
		updated_by = $13, deleted_at = $14
		WHERE tenant_id = $15 AND list_id = $16 AND region_id = $17`,
		list.Name, string(list.MatchType), []byte(targets), string(list.State), list.Source,
		list.Description, nullTimePtr(list.EffectiveFrom), nullTimePtr(list.EffectiveUntil),
		nullTimePtr(list.ExpireAt), list.Version, list.CurrentDEKVersion, list.UpdatedAt,
		list.UpdatedBy, nullTimePtr(list.DeletedAt), list.TenantID, list.ID, list.RegionID)
	if err != nil {
		return mapListConflict(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("lists: commit update list: %w", err)
	}
	return nil
}

// ListLists 按租户与归属区域分页列出名单。
func (s *PostgresStore) ListLists(ctx context.Context, scope Scope, filter ListFilter, paging Paging) (Page[List], error) {
	tx, err := s.beginScope(ctx, scope.TenantID, scope.RegionID)
	if err != nil {
		return Page[List]{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	where := `tenant_id = $1 AND region_id = $2 AND deleted_at IS NULL`
	args := []any{scope.TenantID, scope.RegionID}
	if filter.State != "" {
		args = append(args, string(filter.State))
		where += fmt.Sprintf(" AND state = $%d", len(args))
	}
	if filter.Name != "" {
		args = append(args, "%"+escapeLike(filter.Name)+"%")
		where += fmt.Sprintf(` AND name ILIKE $%d ESCAPE E'\\'`, len(args))
	}
	var total int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM list WHERE `+where, args...).Scan(&total); err != nil {
		return Page[List]{}, fmt.Errorf("lists: count lists: %w", err)
	}
	page, pageSize := normalizeStorePaging(paging)
	queryArgs := append(append([]any(nil), args...),
		pageSize, (page-1)*pageSize)
	query := `SELECT ` + listSelectColumns + ` FROM list WHERE ` + where +
		fmt.Sprintf(` ORDER BY created_at DESC, list_id ASC LIMIT $%d OFFSET $%d`,
			len(args)+1, len(args)+2)
	rows, err := tx.Query(ctx, query, queryArgs...)
	if err != nil {
		return Page[List]{}, fmt.Errorf("lists: query lists: %w", err)
	}
	defer rows.Close()
	items := make([]List, 0)
	for rows.Next() {
		item, err := scanListRow(rows)
		if err != nil {
			return Page[List]{}, fmt.Errorf("lists: scan list: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[List]{}, fmt.Errorf("lists: iterate lists: %w", err)
	}
	return Page[List]{Items: items, Page: page, PageSize: pageSize, Total: total}, nil
}

// ListListsForRegion 返回所有以该区域为目标作用域的名单，供区域匹配/回收使用。
func (s *PostgresStore) ListListsForRegion(ctx context.Context, tenantID, regionID string) ([]List, error) {
	tx, err := s.beginScope(ctx, tenantID, regionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT `+listSelectColumns+` FROM list
		WHERE tenant_id = $1 AND deleted_at IS NULL AND $2::uuid = ANY(target_regions)
		ORDER BY list_id ASC`, tenantID, regionID)
	if err != nil {
		return nil, fmt.Errorf("lists: query region lists: %w", err)
	}
	defer rows.Close()
	items := make([]List, 0)
	for rows.Next() {
		item, err := scanListRow(rows)
		if err != nil {
			return nil, fmt.Errorf("lists: scan region list: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lists: iterate region lists: %w", err)
	}
	return items, nil
}

// GetEntryByHMAC 通过区域 HMAC 索引读取条目。
func (s *PostgresStore) GetEntryByHMAC(
	ctx context.Context, tenantID, listID, regionID string,
	matchType MatchType, hmacValue []byte,
) (Entry, bool, error) {
	tx, err := s.beginScope(ctx, tenantID, regionID)
	if err != nil {
		return Entry{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx, `SELECT `+entrySelectColumns+` FROM list_entry e
		JOIN list l ON l.id = e.list_id
		WHERE e.tenant_id = $1 AND e.region_id = $2 AND l.tenant_id = $1
		  AND l.list_id = $3 AND e.match_type = $4 AND e.value_hmac = $5`,
		tenantID, regionID, listID, string(matchType), hmacValue)
	entry, err := scanEntryRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, fmt.Errorf("lists: get entry by hmac: %w", err)
	}
	return entry, true, nil
}

// GetEntryByID 按区域与条目 ID 读取条目。
func (s *PostgresStore) GetEntryByID(ctx context.Context, tenantID, listID, regionID, entryID string) (Entry, error) {
	tx, err := s.beginScope(ctx, tenantID, regionID)
	if err != nil {
		return Entry{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx, `SELECT `+entrySelectColumns+` FROM list_entry e
		JOIN list l ON l.id = e.list_id
		WHERE e.tenant_id = $1 AND e.region_id = $2 AND l.tenant_id = $1
		  AND l.list_id = $3 AND e.entry_id = $4`,
		tenantID, regionID, listID, entryID)
	entry, err := scanEntryRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("lists: get entry by id: %w", err)
	}
	return entry, nil
}

// PutEntry 插入条目；同 ID 或同唯一键冲突返回 ErrConflict。
func (s *PostgresStore) PutEntry(ctx context.Context, entry Entry) error {
	tx, err := s.beginScope(ctx, entry.TenantID, entry.RegionID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	listUUID, err := lookupListUUID(ctx, tx, entry.TenantID, entry.ListID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO list_entry (
		entry_id, list_id, tenant_id, region_id, match_type,
		value_cipher, value_hmac, source, state, reason,
		expire_at, effective_from, effective_until,
		list_version, dek_version, expired_at,
		created_at, updated_at, created_by, updated_by
	) VALUES (
		$1, $2, $3, $4, $5,
		$6, $7, $8, $9, $10,
		$11, $12, $13,
		$14, $15, $16,
		$17, $18, $19, $20
	)`,
		entry.ID, listUUID, entry.TenantID, entry.RegionID, string(entry.MatchType),
		entry.ValueCipher, entry.ValueHMAC, entry.Source, string(entry.State), entry.Reason,
		nullTimePtr(entry.ExpireAt), nullTimePtr(entry.EffectiveFrom), nullTimePtr(entry.EffectiveUntil),
		entry.ListVersion, entry.DEKVersion, nullTimePtr(entry.ExpiredAt),
		entry.CreatedAt, entry.UpdatedAt, entry.CreatedBy, entry.UpdatedBy); err != nil {
		return mapEntryConflict(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("lists: commit put entry: %w", err)
	}
	return nil
}

// UpdateEntry 更新条目并维护唯一键约束。
func (s *PostgresStore) UpdateEntry(ctx context.Context, entry Entry) error {
	tx, err := s.beginScope(ctx, entry.TenantID, entry.RegionID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE list_entry e SET
		match_type = $1, value_cipher = $2, value_hmac = $3, source = $4,
		state = $5, reason = $6, expire_at = $7, effective_from = $8,
		effective_until = $9, list_version = $10, dek_version = $11,
		expired_at = $12, updated_at = $13, updated_by = $14
		WHERE e.tenant_id = $15 AND e.region_id = $16 AND e.entry_id = $17
		  AND e.list_id = (SELECT l.id FROM list l WHERE l.tenant_id = $15 AND l.list_id = $18)`,
		string(entry.MatchType), entry.ValueCipher, entry.ValueHMAC, entry.Source,
		string(entry.State), entry.Reason, nullTimePtr(entry.ExpireAt),
		nullTimePtr(entry.EffectiveFrom), nullTimePtr(entry.EffectiveUntil),
		entry.ListVersion, entry.DEKVersion, nullTimePtr(entry.ExpiredAt),
		entry.UpdatedAt, entry.UpdatedBy,
		entry.TenantID, entry.RegionID, entry.ID, entry.ListID)
	if err != nil {
		return mapEntryConflict(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("lists: commit update entry: %w", err)
	}
	return nil
}

// ListEntries 按条件列出条目；支持可选分页。
func (s *PostgresStore) ListEntries(ctx context.Context, query EntryQuery) (Page[Entry], error) {
	tx, err := s.beginScope(ctx, query.TenantID, query.RegionID)
	if err != nil {
		return Page[Entry]{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	from := `FROM list_entry e JOIN list l ON l.id = e.list_id
		WHERE e.tenant_id = $1 AND e.region_id = $2 AND l.tenant_id = $1 AND l.list_id = $3`
	args := []any{query.TenantID, query.RegionID, query.ListID}
	if query.State != "" {
		args = append(args, string(query.State))
		from += fmt.Sprintf(" AND e.state = $%d", len(args))
	}
	if query.MatchType != "" {
		args = append(args, string(query.MatchType))
		from += fmt.Sprintf(" AND e.match_type = $%d", len(args))
	}
	var total int
	if err := tx.QueryRow(ctx, `SELECT count(*) `+from, args...).Scan(&total); err != nil {
		return Page[Entry]{}, fmt.Errorf("lists: count entries: %w", err)
	}
	statement := `SELECT ` + entrySelectColumns + ` ` + from +
		` ORDER BY e.created_at DESC, e.entry_id ASC`
	queryArgs := append([]any(nil), args...)
	if query.Page > 0 && query.PageSize > 0 {
		statement += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
		queryArgs = append(queryArgs, query.PageSize, (query.Page-1)*query.PageSize)
	}
	rows, err := tx.Query(ctx, statement, queryArgs...)
	if err != nil {
		return Page[Entry]{}, fmt.Errorf("lists: query entries: %w", err)
	}
	defer rows.Close()
	items := make([]Entry, 0)
	for rows.Next() {
		item, err := scanEntryRow(rows)
		if err != nil {
			return Page[Entry]{}, fmt.Errorf("lists: scan entry: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[Entry]{}, fmt.Errorf("lists: iterate entries: %w", err)
	}
	page, pageSize := query.Page, query.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = total
		if pageSize < 1 {
			pageSize = 1
		}
	}
	return Page[Entry]{Items: items, Page: page, PageSize: pageSize, Total: total}, nil
}

// RevokeEntries 在单事务内将区域内 ACTIVE 条目批量置为 DISABLED（§11.4 名单批量撤销）。
func (s *PostgresStore) RevokeEntries(ctx context.Context, query RevokeQuery) (int, error) {
	tx, err := s.beginScope(ctx, query.TenantID, query.RegionID)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	statement := `UPDATE list_entry e SET state = 'DISABLED', reason = $4, updated_at = $5, updated_by = $6
		WHERE e.tenant_id = $1 AND e.region_id = $2 AND e.state = 'ACTIVE'
		  AND e.list_id = (SELECT l.id FROM list l WHERE l.tenant_id = $1 AND l.list_id = $3)`
	args := []any{query.TenantID, query.RegionID, query.ListID, query.Reason, query.Now, query.Actor}
	if !query.All {
		statement += ` AND e.entry_id = ANY($7::text[])`
		args = append(args, query.EntryIDs)
	}
	tag, err := tx.Exec(ctx, statement, args...)
	if err != nil {
		return 0, fmt.Errorf("lists: revoke entries: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("lists: commit revoke entries: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// ExpireEntries 将区域内已到期或超出生效窗口的 ACTIVE 条目置为 EXPIRED 并返回变更条目。
func (s *PostgresStore) ExpireEntries(
	ctx context.Context, tenantID, listID, regionID string, now time.Time,
) ([]Entry, error) {
	tx, err := s.beginScope(ctx, tenantID, regionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	now = now.UTC()
	rows, err := tx.Query(ctx, `UPDATE list_entry e SET
		state = 'EXPIRED', expired_at = $4, updated_at = $4
		FROM list l
		WHERE e.list_id = l.id AND e.tenant_id = $1 AND e.region_id = $2
		  AND l.tenant_id = $1 AND l.list_id = $3 AND e.state = 'ACTIVE'
		  AND ((e.expire_at IS NOT NULL AND e.expire_at <= $4)
		       OR (e.effective_until IS NOT NULL AND e.effective_until <= $4))
		RETURNING `+entrySelectColumns,
		tenantID, regionID, listID, now)
	if err != nil {
		return nil, fmt.Errorf("lists: expire entries: %w", err)
	}
	defer rows.Close()
	expired := make([]Entry, 0)
	for rows.Next() {
		item, err := scanEntryRow(rows)
		if err != nil {
			return nil, fmt.Errorf("lists: scan expired entry: %w", err)
		}
		expired = append(expired, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lists: iterate expired entries: %w", err)
	}
	sort.Slice(expired, func(i, j int) bool { return expired[i].ID < expired[j].ID })
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("lists: commit expire entries: %w", err)
	}
	return expired, nil
}

// PutVersionKey 保存名单 DEK 的目标区域封装记录。
func (s *PostgresStore) PutVersionKey(ctx context.Context, key VersionKey) error {
	tx, err := s.beginScope(ctx, key.TenantID, key.RegionID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	listUUID, err := lookupListUUID(ctx, tx, key.TenantID, key.ListID)
	if err != nil {
		return err
	}
	createdAt := key.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	if _, err := tx.Exec(ctx, `INSERT INTO list_version_key (
		tenant_id, list_id, list_version, dek_version, region_id,
		key_id, kms_version, wrapped_dek, created_at, updated_at
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`,
		key.TenantID, listUUID, key.ListVersion, key.DEKVersion, key.RegionID,
		key.KeyID, key.KMSVersion, key.WrappedDEK, createdAt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fmt.Errorf("%w: 名单密钥版本已存在", ErrConflict)
		}
		return fmt.Errorf("lists: put version key: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("lists: commit version key: %w", err)
	}
	return nil
}

// GetVersionKey 读取指定名单 DEK 版本的目标区域封装记录。
func (s *PostgresStore) GetVersionKey(
	ctx context.Context, tenantID, listID string, dekVersion int, regionID string,
) (VersionKey, error) {
	tx, err := s.beginScope(ctx, tenantID, regionID)
	if err != nil {
		return VersionKey{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx, `SELECT `+versionKeySelectColumns+`
		FROM list_version_key vk JOIN list l ON l.id = vk.list_id
		WHERE vk.tenant_id = $1 AND vk.region_id = $2 AND l.tenant_id = $1
		  AND l.list_id = $3 AND vk.dek_version = $4`,
		tenantID, regionID, listID, dekVersion)
	key, err := scanVersionKeyRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return VersionKey{}, ErrNotFound
	}
	if err != nil {
		return VersionKey{}, fmt.Errorf("lists: get version key: %w", err)
	}
	return key, nil
}

// SaveImportReport 保存导入结果回执；同一报告 ID 重复保存时覆盖。
func (s *PostgresStore) SaveImportReport(ctx context.Context, report ImportReport) error {
	tx, err := s.beginScope(ctx, report.TenantID, report.RegionID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	listUUID, err := lookupListUUID(ctx, tx, report.TenantID, report.ListID)
	if err != nil {
		return err
	}
	rowErrors := report.Errors
	if rowErrors == nil {
		rowErrors = []RowError{}
	}
	encodedErrors, err := json.Marshal(rowErrors)
	if err != nil {
		return fmt.Errorf("lists: encode import errors: %w", err)
	}
	importedAt := report.ImportedAt
	if importedAt.IsZero() {
		importedAt = time.Now().UTC()
	}
	if _, err := tx.Exec(ctx, `INSERT INTO list_import_report (
		report_id, tenant_id, region_id, list_id, format, mode,
		total, created_count, updated_count, skipped_count, failed_count,
		errors, imported_by, imported_at, list_version, created_at, updated_at
	) VALUES (
		$1, $2, $3, $4, $5, $6,
		$7, $8, $9, $10, $11,
		$12::jsonb, $13, $14, $15, $14, $14
	)
	ON CONFLICT (tenant_id, list_id, report_id) DO UPDATE SET
		region_id = EXCLUDED.region_id,
		format = EXCLUDED.format,
		mode = EXCLUDED.mode,
		total = EXCLUDED.total,
		created_count = EXCLUDED.created_count,
		updated_count = EXCLUDED.updated_count,
		skipped_count = EXCLUDED.skipped_count,
		failed_count = EXCLUDED.failed_count,
		errors = EXCLUDED.errors,
		imported_by = EXCLUDED.imported_by,
		imported_at = EXCLUDED.imported_at,
		list_version = EXCLUDED.list_version,
		updated_at = EXCLUDED.updated_at`,
		report.ReportID, report.TenantID, report.RegionID, listUUID,
		string(report.Format), string(report.Mode),
		report.Total, report.Created, report.Updated, report.Skipped, report.Failed,
		encodedErrors, report.ImportedBy, importedAt, report.ListVersion); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fmt.Errorf("%w: 导入回执已存在", ErrConflict)
		}
		return fmt.Errorf("lists: save import report: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("lists: commit import report: %w", err)
	}
	return nil
}

// GetImportReport 按租户/名单/报告 ID 读取导入回执。
func (s *PostgresStore) GetImportReport(ctx context.Context, tenantID, listID, reportID string) (ImportReport, error) {
	tx, err := s.beginScope(ctx, tenantID, "")
	if err != nil {
		return ImportReport{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx, `SELECT `+importReportSelectColumns+`
		FROM list_import_report r JOIN list l ON l.id = r.list_id
		WHERE r.tenant_id = $1 AND l.tenant_id = $1 AND l.list_id = $2 AND r.report_id = $3`,
		tenantID, listID, reportID)
	report, err := scanImportReportRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return ImportReport{}, ErrNotFound
	}
	if err != nil {
		return ImportReport{}, fmt.Errorf("lists: get import report: %w", err)
	}
	return report, nil
}

func lookupListUUID(ctx context.Context, tx pgx.Tx, tenantID, listID string) (string, error) {
	var listUUID string
	err := tx.QueryRow(ctx, `SELECT id::text FROM list WHERE tenant_id = $1 AND list_id = $2`,
		tenantID, listID).Scan(&listUUID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("lists: resolve list id: %w", err)
	}
	return listUUID, nil
}

func encodeTargetRegions(targets []string) (string, error) {
	if len(targets) == 0 {
		return "", fmt.Errorf("%w: 名单缺少目标区域", ErrValidation)
	}
	encoded, err := json.Marshal(targets)
	if err != nil {
		return "", fmt.Errorf("lists: encode target regions: %w", err)
	}
	return string(encoded), nil
}

func escapeLike(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}

func normalizeStorePaging(paging Paging) (int, int) {
	page := paging.Page
	if page < 1 {
		page = 1
	}
	pageSize := paging.PageSize
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	return page, pageSize
}

func nullTimePtr(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.UTC()
}

func mapListConflict(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "uk_list_list":
			return fmt.Errorf("%w: 名单 ID 已存在", ErrConflict)
		case "uk_list_tenant_name":
			return fmt.Errorf("%w: 名单名称已存在", ErrConflict)
		default:
			return fmt.Errorf("%w: 名单冲突", ErrConflict)
		}
	}
	return fmt.Errorf("lists: write list: %w", err)
}

func mapEntryConflict(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "uk_list_entry_entry":
			return fmt.Errorf("%w: 条目 ID 已存在", ErrConflict)
		case "uk_list_entry_value":
			return fmt.Errorf("%w: 条目唯一键冲突", ErrConflict)
		default:
			return fmt.Errorf("%w: 条目冲突", ErrConflict)
		}
	}
	return fmt.Errorf("lists: write entry: %w", err)
}

func scanListRow(row rowScanner) (List, error) {
	var list List
	var matchType, state string
	err := row.Scan(&list.ID, &list.TenantID, &list.RegionID, &list.Name, &matchType,
		&list.TargetRegions, &state, &list.Source, &list.Description,
		&list.EffectiveFrom, &list.EffectiveUntil, &list.ExpireAt, &list.Version,
		&list.CurrentDEKVersion, &list.CreatedBy, &list.UpdatedBy, &list.CreatedAt,
		&list.UpdatedAt, &list.DeletedAt)
	if err != nil {
		return List{}, err
	}
	list.MatchType = MatchType(matchType)
	list.State = ListState(state)
	list.TargetRegions = append([]string(nil), list.TargetRegions...)
	return list, nil
}

func scanEntryRow(row rowScanner) (Entry, error) {
	var entry Entry
	var matchType, state string
	err := row.Scan(&entry.ID, &entry.ListID, &entry.TenantID, &entry.RegionID, &matchType,
		&entry.ValueCipher, &entry.ValueHMAC, &entry.Source, &state, &entry.Reason,
		&entry.ExpireAt, &entry.EffectiveFrom, &entry.EffectiveUntil, &entry.ListVersion,
		&entry.DEKVersion, &entry.CreatedBy, &entry.UpdatedBy, &entry.CreatedAt,
		&entry.UpdatedAt, &entry.ExpiredAt)
	if err != nil {
		return Entry{}, err
	}
	entry.MatchType = MatchType(matchType)
	entry.State = EntryState(state)
	entry.ValueCipher = append([]byte(nil), entry.ValueCipher...)
	entry.ValueHMAC = append([]byte(nil), entry.ValueHMAC...)
	return entry, nil
}

func scanVersionKeyRow(row rowScanner) (VersionKey, error) {
	var key VersionKey
	err := row.Scan(&key.TenantID, &key.ListID, &key.ListVersion, &key.DEKVersion,
		&key.RegionID, &key.KeyID, &key.KMSVersion, &key.WrappedDEK, &key.CreatedAt)
	if err != nil {
		return VersionKey{}, err
	}
	key.WrappedDEK = append([]byte(nil), key.WrappedDEK...)
	return key, nil
}

func scanImportReportRow(row rowScanner) (ImportReport, error) {
	var report ImportReport
	var format, mode string
	var rawErrors []byte
	err := row.Scan(&report.ReportID, &report.TenantID, &report.RegionID, &report.ListID,
		&format, &mode, &report.Total, &report.Created, &report.Updated, &report.Skipped,
		&report.Failed, &rawErrors, &report.ImportedBy, &report.ImportedAt, &report.ListVersion)
	if err != nil {
		return ImportReport{}, err
	}
	report.Format = ImportFormat(format)
	report.Mode = ImportMode(mode)
	report.Errors = []RowError{}
	if len(rawErrors) > 0 {
		if err := json.Unmarshal(rawErrors, &report.Errors); err != nil {
			return ImportReport{}, fmt.Errorf("decode import errors: %w", err)
		}
		if report.Errors == nil {
			report.Errors = []RowError{}
		}
	}
	return report, nil
}
