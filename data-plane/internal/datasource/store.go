package datasource

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store 是数据源、采集任务与执行记录的持久化接口。
type Store interface {
	ListDatasources(ctx context.Context, scope Scope, filter DatasourceFilter) ([]Datasource, int, error)
	GetDatasource(ctx context.Context, scope Scope, datasourceID string) (Datasource, bool, error)
	CreateDatasource(ctx context.Context, scope Scope, datasource Datasource) (Datasource, error)
	UpdateDatasource(ctx context.Context, scope Scope, datasource Datasource) error

	ListTasks(ctx context.Context, scope Scope, datasourceID string, page, pageSize int) ([]CollectionTask, int, error)
	GetTask(ctx context.Context, scope Scope, taskID string) (CollectionTask, bool, error)
	CreateTask(ctx context.Context, scope Scope, task CollectionTask) (CollectionTask, error)
	UpdateTask(ctx context.Context, scope Scope, task CollectionTask) error
	ListDueTasks(ctx context.Context, scope Scope, now time.Time, limit int) ([]CollectionTask, error)
	ClaimTaskSchedule(
		ctx context.Context, scope Scope, taskID string, expectedNext time.Time, next time.Time, now time.Time,
	) (bool, error)
	UpdateTaskRunOutcome(
		ctx context.Context, scope Scope, taskID string, lastRunAt time.Time, lastStatus string,
	) error

	CreateRun(ctx context.Context, scope Scope, run TaskRun) (TaskRun, error)
	GetRun(ctx context.Context, scope Scope, taskID, runID string) (TaskRun, bool, error)
	ListRuns(ctx context.Context, scope Scope, taskID, status string, page, pageSize int) ([]TaskRun, int, error)
}

// MemoryStore 是进程内存储，供单元测试与未配置 PostgreSQL 的本地运行使用。
type MemoryStore struct {
	mu          sync.RWMutex
	datasources map[string]Datasource
	tasks       map[string]CollectionTask
	runs        map[string]TaskRun
}

// NewMemoryStore 创建内存存储。
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		datasources: map[string]Datasource{},
		tasks:       map[string]CollectionTask{},
		runs:        map[string]TaskRun{},
	}
}

func keyOf(scope Scope, id string) string {
	return scope.TenantID + "|" + scope.RegionID + "|" + id
}

func taskRunKey(scope Scope, taskID, runID string) string {
	return scope.TenantID + "|" + scope.RegionID + "|" + taskID + "|" + runID
}

func (m *MemoryStore) ListDatasources(
	ctx context.Context, scope Scope, filter DatasourceFilter,
) ([]Datasource, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePaging(filter.Page, filter.PageSize)
	items := make([]Datasource, 0)
	m.mu.RLock()
	for _, item := range m.datasources {
		if item.TenantID != scope.TenantID || item.RegionID != scope.RegionID {
			continue
		}
		if filter.Protocol != "" && item.Protocol != filter.Protocol {
			continue
		}
		if filter.Mode != "" && item.Mode != filter.Mode {
			continue
		}
		if filter.Enabled != nil && item.Enabled != *filter.Enabled {
			continue
		}
		if filter.Name != "" && !containsFold(item.Name, filter.Name) {
			continue
		}
		items = append(items, item)
	}
	m.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].Name == items[j].Name {
			return items[i].DatasourceID < items[j].DatasourceID
		}
		return items[i].Name < items[j].Name
	})
	total := len(items)
	return pageSlice(items, page, pageSize), total, nil
}

func (m *MemoryStore) GetDatasource(
	ctx context.Context, scope Scope, datasourceID string,
) (Datasource, bool, error) {
	if err := ctx.Err(); err != nil {
		return Datasource{}, false, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	item, ok := m.datasources[keyOf(scope, datasourceID)]
	return item, ok, nil
}

func (m *MemoryStore) CreateDatasource(
	_ context.Context, scope Scope, datasource Datasource,
) (Datasource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := keyOf(scope, datasource.DatasourceID)
	if _, exists := m.datasources[key]; exists {
		return Datasource{}, ErrConflict
	}
	datasource.Config = copyConfig(datasource.Config)
	m.datasources[key] = datasource
	return datasource, nil
}

func (m *MemoryStore) UpdateDatasource(_ context.Context, scope Scope, datasource Datasource) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := keyOf(scope, datasource.DatasourceID)
	if _, exists := m.datasources[key]; !exists {
		return ErrNotFound
	}
	datasource.Config = copyConfig(datasource.Config)
	m.datasources[key] = datasource
	return nil
}

func (m *MemoryStore) ListTasks(
	ctx context.Context, scope Scope, datasourceID string, page, pageSize int,
) ([]CollectionTask, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePaging(page, pageSize)
	items := make([]CollectionTask, 0)
	m.mu.RLock()
	for _, item := range m.tasks {
		if item.TenantID != scope.TenantID || item.RegionID != scope.RegionID {
			continue
		}
		if datasourceID != "" && item.DatasourceID != datasourceID {
			continue
		}
		items = append(items, item)
	}
	m.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].TaskID < items[j].TaskID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return pageSlice(items, page, pageSize), len(items), nil
}

func (m *MemoryStore) GetTask(
	ctx context.Context, scope Scope, taskID string,
) (CollectionTask, bool, error) {
	if err := ctx.Err(); err != nil {
		return CollectionTask{}, false, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	task, ok := m.tasks[keyOf(scope, taskID)]
	return task, ok, nil
}

func (m *MemoryStore) CreateTask(
	_ context.Context, scope Scope, task CollectionTask,
) (CollectionTask, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := keyOf(scope, task.TaskID)
	if _, exists := m.tasks[key]; exists {
		return CollectionTask{}, ErrConflict
	}
	task.BatchParams = copyBatchParams(task.BatchParams)
	m.tasks[key] = task
	return task, nil
}

func (m *MemoryStore) UpdateTask(_ context.Context, scope Scope, task CollectionTask) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := keyOf(scope, task.TaskID)
	if _, exists := m.tasks[key]; !exists {
		return ErrNotFound
	}
	task.BatchParams = copyBatchParams(task.BatchParams)
	m.tasks[key] = task
	return nil
}

func (m *MemoryStore) ListDueTasks(
	ctx context.Context, scope Scope, now time.Time, limit int,
) ([]CollectionTask, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	items := make([]CollectionTask, 0)
	m.mu.RLock()
	for _, item := range m.tasks {
		if item.TenantID != scope.TenantID || item.RegionID != scope.RegionID {
			continue
		}
		if !item.Enabled || item.NextRunAt == nil || item.NextRunAt.After(now) {
			continue
		}
		items = append(items, item)
	}
	m.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].NextRunAt.Equal(*items[j].NextRunAt) {
			return items[i].TaskID < items[j].TaskID
		}
		return items[i].NextRunAt.Before(*items[j].NextRunAt)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (m *MemoryStore) ClaimTaskSchedule(
	_ context.Context, scope Scope, taskID string, expectedNext time.Time, next time.Time, now time.Time,
) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := keyOf(scope, taskID)
	task, ok := m.tasks[key]
	if !ok || !task.Enabled || task.NextRunAt == nil || !task.NextRunAt.Equal(expectedNext) {
		return false, nil
	}
	nextCopy := next.UTC()
	task.NextRunAt = &nextCopy
	task.UpdatedAt = now.UTC()
	m.tasks[key] = task
	return true, nil
}

func (m *MemoryStore) UpdateTaskRunOutcome(
	_ context.Context, scope Scope, taskID string, lastRunAt time.Time, lastStatus string,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := keyOf(scope, taskID)
	task, ok := m.tasks[key]
	if !ok {
		return ErrNotFound
	}
	runAt := lastRunAt.UTC()
	task.LastRunAt = &runAt
	task.LastStatus = lastStatus
	task.UpdatedAt = lastRunAt.UTC()
	m.tasks[key] = task
	return nil
}

func (m *MemoryStore) CreateRun(_ context.Context, scope Scope, run TaskRun) (TaskRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := taskRunKey(scope, run.TaskID, run.RunID)
	if _, exists := m.runs[key]; exists {
		return TaskRun{}, ErrConflict
	}
	m.runs[key] = run
	return run, nil
}

func (m *MemoryStore) GetRun(
	ctx context.Context, scope Scope, taskID, runID string,
) (TaskRun, bool, error) {
	if err := ctx.Err(); err != nil {
		return TaskRun{}, false, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	run, ok := m.runs[taskRunKey(scope, taskID, runID)]
	return run, ok, nil
}

func (m *MemoryStore) ListRuns(
	ctx context.Context, scope Scope, taskID, status string, page, pageSize int,
) ([]TaskRun, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePaging(page, pageSize)
	items := make([]TaskRun, 0)
	m.mu.RLock()
	for _, run := range m.runs {
		if run.TenantID != scope.TenantID || run.RegionID != scope.RegionID || run.TaskID != taskID {
			continue
		}
		if status != "" && run.Status != status {
			continue
		}
		items = append(items, run)
	}
	m.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].StartedAt.Equal(items[j].StartedAt) {
			return items[i].RunID > items[j].RunID
		}
		return items[i].StartedAt.After(items[j].StartedAt)
	})
	return pageSlice(items, page, pageSize), len(items), nil
}

func normalizePaging(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	return page, pageSize
}

func pageSlice[T any](items []T, page, pageSize int) []T {
	start := (page - 1) * pageSize
	if start >= len(items) {
		return []T{}
	}
	end := start + pageSize
	if end > len(items) {
		end = len(items)
	}
	result := make([]T, end-start)
	copy(result, items[start:end])
	return result
}

func containsFold(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(strings.TrimSpace(needle)))
}
