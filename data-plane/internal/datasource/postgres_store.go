package datasource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore 使用区域 PostgreSQL 持久化数据源、采集任务与执行记录（V20 迁移，RLS 按租户/区域隔离）。
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore 创建 PostgreSQL 存储。
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

const datasourceColumns = `datasource_id, tenant_id::text, region_id::text, name, protocol, mode,
	endpoint, source_id, description, rate_per_second, burst, max_in_flight, config, enabled,
	created_by, updated_by, created_at, updated_at, revision`

const taskColumns = `task_id, tenant_id::text, region_id::text, datasource_id, name, enabled, cron,
	timezone, batch_params, next_run_at, last_run_at, last_status, created_by, updated_by,
	created_at, updated_at, revision`

const runColumns = `run_id, task_id, datasource_id, tenant_id::text, region_id::text, "trigger",
	status, attempt, retry_of, started_at, finished_at, duration_ms, events_ingested, summary,
	error_code, error_message, actor`

func setDatasourceScope(ctx context.Context, tx pgx.Tx, scope Scope) error {
	if !scope.Valid() {
		return fmt.Errorf("%w: 缺少合法租户或区域上下文", ErrValidation)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return fmt.Errorf("datasource: set tenant and region scope: %w", err)
	}
	return nil
}

func (s *PostgresStore) scopedTx(ctx context.Context, scope Scope, mode pgx.TxAccessMode) (pgx.Tx, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("datasource: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: mode})
	if err != nil {
		return nil, err
	}
	if err := setDatasourceScope(ctx, tx, scope); err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return tx, nil
}

func (s *PostgresStore) ListDatasources(
	ctx context.Context, scope Scope, filter DatasourceFilter,
) ([]Datasource, int, error) {
	page, pageSize := normalizePaging(filter.Page, filter.PageSize)
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	conditions := []string{"tenant_id = $1", "region_id = $2"}
	args := []any{scope.TenantID, scope.RegionID}
	if filter.Protocol != "" {
		args = append(args, filter.Protocol)
		conditions = append(conditions, fmt.Sprintf("protocol = $%d", len(args)))
	}
	if filter.Mode != "" {
		args = append(args, filter.Mode)
		conditions = append(conditions, fmt.Sprintf("mode = $%d", len(args)))
	}
	if filter.Enabled != nil {
		args = append(args, *filter.Enabled)
		conditions = append(conditions, fmt.Sprintf("enabled = $%d", len(args)))
	}
	if strings.TrimSpace(filter.Name) != "" {
		args = append(args, strings.TrimSpace(filter.Name))
		conditions = append(conditions, fmt.Sprintf("name ILIKE '%%' || $%d || '%%'", len(args)))
	}
	where := strings.Join(conditions, " AND ")
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM datasource WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("datasource: count datasources: %w", err)
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	query := fmt.Sprintf(`SELECT %s FROM datasource WHERE %s
		ORDER BY name ASC, datasource_id ASC LIMIT $%d OFFSET $%d`,
		datasourceColumns, where, len(args)+1, len(args)+2)
	rows, err := tx.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("datasource: list datasources: %w", err)
	}
	defer rows.Close()
	items := []Datasource{}
	for rows.Next() {
		item, err := scanDatasource(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *PostgresStore) GetDatasource(
	ctx context.Context, scope Scope, datasourceID string,
) (Datasource, bool, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return Datasource{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx, "SELECT "+datasourceColumns+
		" FROM datasource WHERE tenant_id = $1 AND region_id = $2 AND datasource_id = $3",
		scope.TenantID, scope.RegionID, datasourceID)
	item, err := scanDatasource(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Datasource{}, false, nil
	}
	if err != nil {
		return Datasource{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Datasource{}, false, err
	}
	return item, true, nil
}

func (s *PostgresStore) CreateDatasource(
	ctx context.Context, scope Scope, datasource Datasource,
) (Datasource, error) {
	config, err := json.Marshal(copyConfig(datasource.Config))
	if err != nil {
		return Datasource{}, err
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return Datasource{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `
		INSERT INTO datasource (
			datasource_id, tenant_id, region_id, name, protocol, mode, endpoint, source_id,
			description, rate_per_second, burst, max_in_flight, config, enabled, created_by,
			updated_by, created_at, updated_at, revision)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, $14, $15, $16, $17, $18, $19)`,
		datasource.DatasourceID, scope.TenantID, scope.RegionID, datasource.Name,
		datasource.Protocol, datasource.Mode, datasource.Endpoint, datasource.SourceID,
		datasource.Description, datasource.RatePerSecond, datasource.Burst,
		datasource.MaxInFlight, string(config), datasource.Enabled, datasource.CreatedBy,
		datasource.UpdatedBy, datasource.CreatedAt.UTC(), datasource.UpdatedAt.UTC(),
		datasource.Version)
	if err != nil {
		if isUniqueViolation(err) {
			return Datasource{}, ErrConflict
		}
		return Datasource{}, fmt.Errorf("datasource: create datasource: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Datasource{}, err
	}
	datasource.TenantID = scope.TenantID
	datasource.RegionID = scope.RegionID
	datasource.Config = copyConfig(datasource.Config)
	return datasource, nil
}

func (s *PostgresStore) UpdateDatasource(ctx context.Context, scope Scope, datasource Datasource) error {
	config, err := json.Marshal(copyConfig(datasource.Config))
	if err != nil {
		return err
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE datasource SET
			name = $4, protocol = $5, mode = $6, endpoint = $7, source_id = $8,
			description = $9, rate_per_second = $10, burst = $11, max_in_flight = $12,
			config = $13::jsonb, enabled = $14, updated_by = $15, updated_at = $16, revision = $17
		WHERE tenant_id = $1 AND region_id = $2 AND datasource_id = $3`,
		scope.TenantID, scope.RegionID, datasource.DatasourceID, datasource.Name,
		datasource.Protocol, datasource.Mode, datasource.Endpoint, datasource.SourceID,
		datasource.Description, datasource.RatePerSecond, datasource.Burst,
		datasource.MaxInFlight, string(config), datasource.Enabled, datasource.UpdatedBy,
		datasource.UpdatedAt.UTC(), datasource.Version)
	if err != nil {
		return fmt.Errorf("datasource: update datasource: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) ListTasks(
	ctx context.Context, scope Scope, datasourceID string, page, pageSize int,
) ([]CollectionTask, int, error) {
	page, pageSize = normalizePaging(page, pageSize)
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	where := "tenant_id = $1 AND region_id = $2"
	args := []any{scope.TenantID, scope.RegionID}
	if datasourceID != "" {
		args = append(args, datasourceID)
		where += fmt.Sprintf(" AND datasource_id = $%d", len(args))
	}
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM collection_task WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("datasource: count tasks: %w", err)
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	query := fmt.Sprintf(`SELECT %s FROM collection_task WHERE %s
		ORDER BY created_at DESC, task_id ASC LIMIT $%d OFFSET $%d`,
		taskColumns, where, len(args)+1, len(args)+2)
	rows, err := tx.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("datasource: list tasks: %w", err)
	}
	defer rows.Close()
	items := []CollectionTask{}
	for rows.Next() {
		item, err := scanTask(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *PostgresStore) GetTask(
	ctx context.Context, scope Scope, taskID string,
) (CollectionTask, bool, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return CollectionTask{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx, "SELECT "+taskColumns+
		" FROM collection_task WHERE tenant_id = $1 AND region_id = $2 AND task_id = $3",
		scope.TenantID, scope.RegionID, taskID)
	task, err := scanTask(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return CollectionTask{}, false, nil
	}
	if err != nil {
		return CollectionTask{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CollectionTask{}, false, err
	}
	return task, true, nil
}

func (s *PostgresStore) CreateTask(
	ctx context.Context, scope Scope, task CollectionTask,
) (CollectionTask, error) {
	params, err := json.Marshal(copyBatchParams(task.BatchParams))
	if err != nil {
		return CollectionTask{}, err
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return CollectionTask{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `
		INSERT INTO collection_task (
			task_id, tenant_id, region_id, datasource_id, name, enabled, cron, timezone,
			batch_params, next_run_at, last_run_at, last_status, created_by, updated_by,
			created_at, updated_at, revision)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11, $12, $13, $14, $15, $16, $17)`,
		task.TaskID, scope.TenantID, scope.RegionID, task.DatasourceID, task.Name,
		task.Enabled, task.Cron, task.Timezone, string(params), task.NextRunAt,
		task.LastRunAt, task.LastStatus, task.CreatedBy, task.UpdatedBy,
		task.CreatedAt.UTC(), task.UpdatedAt.UTC(), task.Version)
	if err != nil {
		if isUniqueViolation(err) {
			return CollectionTask{}, ErrConflict
		}
		if isForeignKeyViolation(err) {
			return CollectionTask{}, ErrNotFound
		}
		return CollectionTask{}, fmt.Errorf("datasource: create task: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return CollectionTask{}, err
	}
	task.TenantID = scope.TenantID
	task.RegionID = scope.RegionID
	task.BatchParams = copyBatchParams(task.BatchParams)
	return task, nil
}

func (s *PostgresStore) UpdateTask(ctx context.Context, scope Scope, task CollectionTask) error {
	params, err := json.Marshal(copyBatchParams(task.BatchParams))
	if err != nil {
		return err
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE collection_task SET
			name = $4, enabled = $5, cron = $6, timezone = $7, batch_params = $8::jsonb,
			next_run_at = $9, last_run_at = $10, last_status = $11, updated_by = $12,
			updated_at = $13, revision = $14
		WHERE tenant_id = $1 AND region_id = $2 AND task_id = $3`,
		scope.TenantID, scope.RegionID, task.TaskID, task.Name, task.Enabled, task.Cron,
		task.Timezone, string(params), task.NextRunAt, task.LastRunAt, task.LastStatus,
		task.UpdatedBy, task.UpdatedAt.UTC(), task.Version)
	if err != nil {
		return fmt.Errorf("datasource: update task: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) ListDueTasks(
	ctx context.Context, scope Scope, now time.Time, limit int,
) ([]CollectionTask, error) {
	if limit <= 0 {
		limit = 50
	}
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, "SELECT "+taskColumns+`
		FROM collection_task
		WHERE tenant_id = $1 AND region_id = $2 AND enabled
			AND next_run_at IS NOT NULL AND next_run_at <= $3
		ORDER BY next_run_at ASC, task_id ASC LIMIT $4`,
		scope.TenantID, scope.RegionID, now.UTC(), limit)
	if err != nil {
		return nil, fmt.Errorf("datasource: list due tasks: %w", err)
	}
	defer rows.Close()
	items := []CollectionTask{}
	for rows.Next() {
		item, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *PostgresStore) ClaimTaskSchedule(
	ctx context.Context, scope Scope, taskID string, expectedNext time.Time, next time.Time, now time.Time,
) (bool, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE collection_task SET next_run_at = $5, updated_at = $6
		WHERE tenant_id = $1 AND region_id = $2 AND task_id = $3 AND enabled AND next_run_at = $4`,
		scope.TenantID, scope.RegionID, taskID, expectedNext.UTC(), next.UTC(), now.UTC())
	if err != nil {
		return false, fmt.Errorf("datasource: claim task schedule: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *PostgresStore) UpdateTaskRunOutcome(
	ctx context.Context, scope Scope, taskID string, lastRunAt time.Time, lastStatus string,
) error {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE collection_task SET last_run_at = $4, last_status = $5, updated_at = $4
		WHERE tenant_id = $1 AND region_id = $2 AND task_id = $3`,
		scope.TenantID, scope.RegionID, taskID, lastRunAt.UTC(), lastStatus)
	if err != nil {
		return fmt.Errorf("datasource: update task outcome: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) CreateRun(ctx context.Context, scope Scope, run TaskRun) (TaskRun, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return TaskRun{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `
		INSERT INTO collection_task_run (
			run_id, task_id, datasource_id, tenant_id, region_id, "trigger", status, attempt,
			retry_of, started_at, finished_at, duration_ms, events_ingested, summary,
			error_code, error_message, actor)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`,
		run.RunID, run.TaskID, run.DatasourceID, scope.TenantID, scope.RegionID,
		run.Trigger, run.Status, run.Attempt, run.RetryOf, run.StartedAt.UTC(),
		run.FinishedAt.UTC(), run.DurationMs, run.EventsIngested, run.Summary,
		run.ErrorCode, run.ErrorMessage, run.Actor)
	if err != nil {
		if isUniqueViolation(err) {
			return TaskRun{}, ErrConflict
		}
		if isForeignKeyViolation(err) {
			return TaskRun{}, ErrNotFound
		}
		return TaskRun{}, fmt.Errorf("datasource: create task run: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return TaskRun{}, err
	}
	run.TenantID = scope.TenantID
	run.RegionID = scope.RegionID
	return run, nil
}

func (s *PostgresStore) GetRun(
	ctx context.Context, scope Scope, taskID, runID string,
) (TaskRun, bool, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return TaskRun{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx, "SELECT "+runColumns+`
		FROM collection_task_run
		WHERE tenant_id = $1 AND region_id = $2 AND task_id = $3 AND run_id = $4`,
		scope.TenantID, scope.RegionID, taskID, runID)
	run, err := scanRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return TaskRun{}, false, nil
	}
	if err != nil {
		return TaskRun{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return TaskRun{}, false, err
	}
	return run, true, nil
}

func (s *PostgresStore) ListRuns(
	ctx context.Context, scope Scope, taskID, status string, page, pageSize int,
) ([]TaskRun, int, error) {
	page, pageSize = normalizePaging(page, pageSize)
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	where := "tenant_id = $1 AND region_id = $2 AND task_id = $3"
	args := []any{scope.TenantID, scope.RegionID, taskID}
	if status != "" {
		args = append(args, status)
		where += fmt.Sprintf(" AND status = $%d", len(args))
	}
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM collection_task_run WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("datasource: count task runs: %w", err)
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	query := fmt.Sprintf(`SELECT %s FROM collection_task_run WHERE %s
		ORDER BY started_at DESC, run_id DESC LIMIT $%d OFFSET $%d`,
		runColumns, where, len(args)+1, len(args)+2)
	rows, err := tx.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("datasource: list task runs: %w", err)
	}
	defer rows.Close()
	items := []TaskRun{}
	for rows.Next() {
		item, err := scanRun(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDatasource(rows rowScanner) (Datasource, error) {
	var item Datasource
	var configRaw []byte
	if err := rows.Scan(
		&item.DatasourceID, &item.TenantID, &item.RegionID, &item.Name, &item.Protocol,
		&item.Mode, &item.Endpoint, &item.SourceID, &item.Description, &item.RatePerSecond,
		&item.Burst, &item.MaxInFlight, &configRaw, &item.Enabled, &item.CreatedBy,
		&item.UpdatedBy, &item.CreatedAt, &item.UpdatedAt, &item.Version,
	); err != nil {
		return Datasource{}, fmt.Errorf("datasource: scan datasource: %w", err)
	}
	if len(configRaw) > 0 {
		if err := json.Unmarshal(configRaw, &item.Config); err != nil {
			return Datasource{}, fmt.Errorf("datasource: decode config: %w", err)
		}
	}
	if item.Config == nil {
		item.Config = map[string]any{}
	}
	item.CreatedAt = item.CreatedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	return item, nil
}

func scanTask(rows rowScanner) (CollectionTask, error) {
	var item CollectionTask
	var paramsRaw []byte
	if err := rows.Scan(
		&item.TaskID, &item.TenantID, &item.RegionID, &item.DatasourceID, &item.Name,
		&item.Enabled, &item.Cron, &item.Timezone, &paramsRaw, &item.NextRunAt,
		&item.LastRunAt, &item.LastStatus, &item.CreatedBy, &item.UpdatedBy,
		&item.CreatedAt, &item.UpdatedAt, &item.Version,
	); err != nil {
		return CollectionTask{}, fmt.Errorf("datasource: scan task: %w", err)
	}
	if len(paramsRaw) > 0 {
		if err := json.Unmarshal(paramsRaw, &item.BatchParams); err != nil {
			return CollectionTask{}, fmt.Errorf("datasource: decode batch params: %w", err)
		}
	}
	if item.BatchParams == nil {
		item.BatchParams = map[string]string{}
	}
	if item.NextRunAt != nil {
		utc := item.NextRunAt.UTC()
		item.NextRunAt = &utc
	}
	if item.LastRunAt != nil {
		utc := item.LastRunAt.UTC()
		item.LastRunAt = &utc
	}
	item.CreatedAt = item.CreatedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	return item, nil
}

func scanRun(rows rowScanner) (TaskRun, error) {
	var run TaskRun
	if err := rows.Scan(
		&run.RunID, &run.TaskID, &run.DatasourceID, &run.TenantID, &run.RegionID,
		&run.Trigger, &run.Status, &run.Attempt, &run.RetryOf, &run.StartedAt,
		&run.FinishedAt, &run.DurationMs, &run.EventsIngested, &run.Summary,
		&run.ErrorCode, &run.ErrorMessage, &run.Actor,
	); err != nil {
		return TaskRun{}, fmt.Errorf("datasource: scan task run: %w", err)
	}
	run.StartedAt = run.StartedAt.UTC()
	run.FinishedAt = run.FinishedAt.UTC()
	return run, nil
}

func isUniqueViolation(err error) bool {
	return strings.Contains(err.Error(), "SQLSTATE 23505") || strings.Contains(err.Error(), "duplicate key")
}

func isForeignKeyViolation(err error) bool {
	return strings.Contains(err.Error(), "SQLSTATE 23503") || strings.Contains(err.Error(), "foreign key")
}
