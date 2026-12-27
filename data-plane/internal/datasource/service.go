package datasource

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

// AuditAppender 是区域审计链写入接口（regionaudit.Writer 的抽象，便于测试注入）。
type AuditAppender interface {
	Append(ctx context.Context, entry regionaudit.Entry) error
}

// Runner 执行数据源连通性测试与采集任务执行（生产默认 HTTP 拉取器，测试可注入替身）。
type Runner interface {
	Test(ctx context.Context, datasource Datasource) (reachable bool, statusCode int, latencyMs int64, message string)
	Execute(ctx context.Context, datasource Datasource, task CollectionTask) ExecutionResult
}

// Options 是 Service 可选配置。
type Options struct {
	Audit       AuditAppender
	Runner      Runner
	Now         func() time.Time
	IDGenerator func(prefix string) string
	HTTPTimeout time.Duration
	// Handler 是任务拉取记录进入标准化/检测主链的处理接口；为空时仅统计记录数。
	Handler ingest.Handler
}

// Service 实现数据源与采集任务管理。
type Service struct {
	store  Store
	audit  AuditAppender
	runner Runner
	now    func() time.Time
	idGen  func(prefix string) string
}

// NewService 创建服务；store 必填，其余未配置使用安全默认值。
func NewService(store Store, options Options) (*Service, error) {
	if store == nil {
		return nil, errors.New("datasource: store is required")
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.IDGenerator == nil {
		options.IDGenerator = randomID
	}
	if options.Runner == nil {
		timeout := options.HTTPTimeout
		if timeout <= 0 {
			timeout = 10 * time.Second
		}
		httpRunner := NewHTTPRunner(&http.Client{Timeout: timeout})
		httpRunner.handler = options.Handler
		options.Runner = httpRunner
	}
	return &Service{
		store:  store,
		audit:  options.Audit,
		runner: options.Runner,
		now:    options.Now,
		idGen:  options.IDGenerator,
	}, nil
}

func randomID(prefix string) string {
	var value [8]byte
	if _, err := rand.Read(value[:]); err != nil {
		return prefix + "-" + fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(value[:])
}

// DatasourceInput 输入校验与默认值填充。
func (s *Service) CreateDatasource(
	ctx context.Context, scope Scope, actor string, input DatasourceCreateInput,
) (Datasource, error) {
	if !scope.Valid() {
		return Datasource{}, fmt.Errorf("%w: 缺少合法租户或区域上下文", ErrValidation)
	}
	name, err := normalizeName(input.Name)
	if err != nil {
		return Datasource{}, err
	}
	protocol, err := normalizeProtocol(input.Protocol)
	if err != nil {
		return Datasource{}, err
	}
	mode, err := normalizeMode(input.Mode)
	if err != nil {
		return Datasource{}, err
	}
	endpoint, err := normalizeEndpoint(input.Endpoint)
	if err != nil {
		return Datasource{}, err
	}
	description, err := normalizeDescription(input.Description)
	if err != nil {
		return Datasource{}, err
	}
	datasourceID := s.idGen("ds")
	if !validID(datasourceID) {
		return Datasource{}, fmt.Errorf("%w: 无法生成合法 datasourceId", ErrValidation)
	}
	sourceID, err := normalizeSourceID(input.SourceID, datasourceID)
	if err != nil {
		return Datasource{}, err
	}
	rate, err := normalizeRate(input.RatePerSecond, defaultRatePerSecond)
	if err != nil {
		return Datasource{}, err
	}
	burst, err := normalizeBurst(input.Burst, defaultBurst)
	if err != nil {
		return Datasource{}, err
	}
	maxInFlight, err := normalizeMaxInFlight(input.MaxInFlight, defaultMaxInFlight)
	if err != nil {
		return Datasource{}, err
	}
	if err := validateConfig(input.Config); err != nil {
		return Datasource{}, err
	}
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	actor = normalizeActor(actor)
	now := s.now().UTC()
	datasource := Datasource{
		DatasourceID:  datasourceID,
		TenantID:      scope.TenantID,
		RegionID:      scope.RegionID,
		Name:          name,
		Protocol:      protocol,
		Mode:          mode,
		Endpoint:      endpoint,
		SourceID:      sourceID,
		Description:   description,
		RatePerSecond: rate,
		Burst:         burst,
		MaxInFlight:   maxInFlight,
		Config:        copyConfig(input.Config),
		Enabled:       enabled,
		CreatedBy:     actor,
		UpdatedBy:     actor,
		CreatedAt:     now,
		UpdatedAt:     now,
		Version:       1,
	}
	saved, err := s.store.CreateDatasource(ctx, scope, datasource)
	if err != nil {
		return Datasource{}, err
	}
	if err := s.auditEntry(ctx, scope, actor, "datasource.create",
		"datasource:"+datasourceID, nil, datasourceAudit(datasource), "SUCCESS"); err != nil {
		return Datasource{}, err
	}
	return saved, nil
}

// ListDatasources 分页查询数据源。
func (s *Service) ListDatasources(
	ctx context.Context, scope Scope, filter DatasourceFilter,
) (DatasourcePage, error) {
	if !scope.Valid() {
		return DatasourcePage{}, fmt.Errorf("%w: 缺少合法租户或区域上下文", ErrValidation)
	}
	if filter.Protocol != "" {
		protocol, err := normalizeProtocol(filter.Protocol)
		if err != nil {
			return DatasourcePage{}, err
		}
		filter.Protocol = protocol
	}
	if filter.Mode != "" {
		mode, err := normalizeMode(filter.Mode)
		if err != nil {
			return DatasourcePage{}, err
		}
		filter.Mode = mode
	}
	page, pageSize := normalizePaging(filter.Page, filter.PageSize)
	filter.Page, filter.PageSize = page, pageSize
	items, total, err := s.store.ListDatasources(ctx, scope, filter)
	if err != nil {
		return DatasourcePage{}, err
	}
	if items == nil {
		items = []Datasource{}
	}
	return DatasourcePage{Items: items, Page: page, PageSize: pageSize, Total: total}, nil
}

// GetDatasource 查询单个数据源。
func (s *Service) GetDatasource(ctx context.Context, scope Scope, datasourceID string) (Datasource, error) {
	if !scope.Valid() {
		return Datasource{}, fmt.Errorf("%w: 缺少合法租户或区域上下文", ErrValidation)
	}
	if !validID(strings.TrimSpace(datasourceID)) {
		return Datasource{}, fmt.Errorf("%w: datasourceId 非法", ErrValidation)
	}
	item, ok, err := s.store.GetDatasource(ctx, scope, strings.TrimSpace(datasourceID))
	if err != nil {
		return Datasource{}, err
	}
	if !ok {
		return Datasource{}, ErrNotFound
	}
	return item, nil
}

// UpdateDatasource 部分更新数据源配置并递增版本。
func (s *Service) UpdateDatasource(
	ctx context.Context, scope Scope, datasourceID, actor string, input DatasourceUpdateInput,
) (Datasource, error) {
	if !scope.Valid() {
		return Datasource{}, fmt.Errorf("%w: 缺少合法租户或区域上下文", ErrValidation)
	}
	hasUpdate := input.Name != nil || input.Protocol != nil || input.Mode != nil ||
		input.Endpoint != nil || input.SourceID != nil || input.Description != nil ||
		input.RatePerSecond != nil || input.Burst != nil || input.MaxInFlight != nil ||
		input.Config != nil || input.Enabled != nil
	if !hasUpdate {
		return Datasource{}, fmt.Errorf("%w: 至少提供一个可更新字段", ErrValidation)
	}
	existing, err := s.GetDatasource(ctx, scope, datasourceID)
	if err != nil {
		return Datasource{}, err
	}
	updated := existing
	if input.Name != nil {
		name, err := normalizeName(*input.Name)
		if err != nil {
			return Datasource{}, err
		}
		updated.Name = name
	}
	if input.Protocol != nil {
		protocol, err := normalizeProtocol(*input.Protocol)
		if err != nil {
			return Datasource{}, err
		}
		updated.Protocol = protocol
	}
	if input.Mode != nil {
		mode, err := normalizeMode(*input.Mode)
		if err != nil {
			return Datasource{}, err
		}
		updated.Mode = mode
	}
	if input.Endpoint != nil {
		endpoint, err := normalizeEndpoint(*input.Endpoint)
		if err != nil {
			return Datasource{}, err
		}
		updated.Endpoint = endpoint
	}
	if input.SourceID != nil {
		sourceID, err := normalizeSourceID(*input.SourceID, existing.DatasourceID)
		if err != nil {
			return Datasource{}, err
		}
		updated.SourceID = sourceID
	}
	if input.Description != nil {
		description, err := normalizeDescription(*input.Description)
		if err != nil {
			return Datasource{}, err
		}
		updated.Description = description
	}
	if input.RatePerSecond != nil {
		rate, err := normalizeRate(input.RatePerSecond, existing.RatePerSecond)
		if err != nil {
			return Datasource{}, err
		}
		updated.RatePerSecond = rate
	}
	if input.Burst != nil {
		burst, err := normalizeBurst(input.Burst, existing.Burst)
		if err != nil {
			return Datasource{}, err
		}
		updated.Burst = burst
	}
	if input.MaxInFlight != nil {
		maxInFlight, err := normalizeMaxInFlight(input.MaxInFlight, existing.MaxInFlight)
		if err != nil {
			return Datasource{}, err
		}
		updated.MaxInFlight = maxInFlight
	}
	if input.Config != nil {
		if err := validateConfig(input.Config); err != nil {
			return Datasource{}, err
		}
		updated.Config = copyConfig(input.Config)
	}
	if input.Enabled != nil {
		updated.Enabled = *input.Enabled
	}
	actor = normalizeActor(actor)
	updated.UpdatedBy = actor
	updated.UpdatedAt = s.now().UTC()
	updated.Version = existing.Version + 1
	if err := s.store.UpdateDatasource(ctx, scope, updated); err != nil {
		return Datasource{}, err
	}
	if err := s.auditEntry(ctx, scope, actor, "datasource.update", "datasource:"+updated.DatasourceID,
		datasourceAudit(existing), datasourceAudit(updated), "SUCCESS"); err != nil {
		return Datasource{}, err
	}
	return updated, nil
}

// TestDatasource 执行连通性测试并写审计。
func (s *Service) TestDatasource(
	ctx context.Context, scope Scope, datasourceID, actor string,
) (TestResult, error) {
	datasource, err := s.GetDatasource(ctx, scope, datasourceID)
	if err != nil {
		return TestResult{}, err
	}
	reachable, statusCode, latencyMs, message := s.runner.Test(ctx, datasource)
	result := TestResult{
		DatasourceID: datasource.DatasourceID,
		Protocol:     datasource.Protocol,
		Mode:         datasource.Mode,
		Reachable:    reachable,
		StatusCode:   statusCode,
		LatencyMs:    latencyMs,
		Message:      truncate(message, 512),
		TestedAt:     s.now().UTC(),
	}
	actor = normalizeActor(actor)
	auditResult := "SUCCESS"
	if !reachable {
		auditResult = "FAILURE"
	}
	after := map[string]any{
		"datasource_id": datasource.DatasourceID,
		"protocol":      datasource.Protocol,
		"mode":          datasource.Mode,
		"reachable":     reachable,
		"status_code":   statusCode,
		"latency_ms":    latencyMs,
	}
	if err := s.auditEntry(ctx, scope, actor, "datasource.test", "datasource:"+datasource.DatasourceID,
		nil, after, auditResult); err != nil {
		return TestResult{}, err
	}
	return result, nil
}

// CreateTask 在指定数据源下创建采集任务。
func (s *Service) CreateTask(
	ctx context.Context, scope Scope, datasourceID, actor string, input TaskCreateInput,
) (CollectionTask, error) {
	if !scope.Valid() {
		return CollectionTask{}, fmt.Errorf("%w: 缺少合法租户或区域上下文", ErrValidation)
	}
	datasource, err := s.GetDatasource(ctx, scope, datasourceID)
	if err != nil {
		return CollectionTask{}, err
	}
	if datasource.Mode == ModePush {
		return CollectionTask{}, fmt.Errorf("%w: PUSH 模式数据源不支持创建定时拉取任务", ErrValidation)
	}
	name, err := normalizeName(input.Name)
	if err != nil {
		return CollectionTask{}, err
	}
	location, timezone, err := LoadTimezone(input.Timezone)
	if err != nil {
		return CollectionTask{}, err
	}
	cronExpr := strings.TrimSpace(input.Cron)
	schedule, err := ParseCron(cronExpr)
	if err != nil {
		return CollectionTask{}, err
	}
	params, err := normalizeBatchParams(input.BatchParams)
	if err != nil {
		return CollectionTask{}, err
	}
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	now := s.now().UTC()
	nextRunAt, err := schedule.Next(now, location)
	if err != nil {
		return CollectionTask{}, err
	}
	taskID := s.idGen("task")
	if !validID(taskID) {
		return CollectionTask{}, fmt.Errorf("%w: 无法生成合法 taskId", ErrValidation)
	}
	actor = normalizeActor(actor)
	task := CollectionTask{
		TaskID:       taskID,
		DatasourceID: datasource.DatasourceID,
		TenantID:     scope.TenantID,
		RegionID:     scope.RegionID,
		Name:         name,
		Enabled:      enabled,
		Cron:         cronExpr,
		Timezone:     timezone,
		BatchParams:  params,
		CreatedBy:    actor,
		UpdatedBy:    actor,
		CreatedAt:    now,
		UpdatedAt:    now,
		Version:      1,
	}
	if enabled {
		next := nextRunAt
		task.NextRunAt = &next
	}
	saved, err := s.store.CreateTask(ctx, scope, task)
	if err != nil {
		return CollectionTask{}, err
	}
	if err := s.auditEntry(ctx, scope, actor, "task.create", "task:"+taskID,
		nil, taskAudit(saved), "SUCCESS"); err != nil {
		return CollectionTask{}, err
	}
	return saved, nil
}

// ListTasks 分页查询指定数据源的采集任务。
func (s *Service) ListTasks(
	ctx context.Context, scope Scope, datasourceID string, page, pageSize int,
) (TaskPage, error) {
	if !scope.Valid() {
		return TaskPage{}, fmt.Errorf("%w: 缺少合法租户或区域上下文", ErrValidation)
	}
	if _, err := s.GetDatasource(ctx, scope, datasourceID); err != nil {
		return TaskPage{}, err
	}
	page, pageSize = normalizePaging(page, pageSize)
	items, total, err := s.store.ListTasks(ctx, scope, strings.TrimSpace(datasourceID), page, pageSize)
	if err != nil {
		return TaskPage{}, err
	}
	if items == nil {
		items = []CollectionTask{}
	}
	return TaskPage{Items: items, Page: page, PageSize: pageSize, Total: total}, nil
}

// GetTask 查询单个采集任务。
func (s *Service) GetTask(ctx context.Context, scope Scope, taskID string) (CollectionTask, error) {
	if !scope.Valid() {
		return CollectionTask{}, fmt.Errorf("%w: 缺少合法租户或区域上下文", ErrValidation)
	}
	if !validID(strings.TrimSpace(taskID)) {
		return CollectionTask{}, fmt.Errorf("%w: taskId 非法", ErrValidation)
	}
	task, ok, err := s.store.GetTask(ctx, scope, strings.TrimSpace(taskID))
	if err != nil {
		return CollectionTask{}, err
	}
	if !ok {
		return CollectionTask{}, ErrNotFound
	}
	return task, nil
}

// UpdateTask 更新采集任务启停/调度/批量参数。
func (s *Service) UpdateTask(
	ctx context.Context, scope Scope, taskID, actor string, input TaskUpdateInput,
) (CollectionTask, error) {
	if input.Name == nil && input.Enabled == nil && input.Cron == nil &&
		input.Timezone == nil && input.BatchParams == nil {
		return CollectionTask{}, fmt.Errorf("%w: 至少提供一个可更新字段", ErrValidation)
	}
	existing, err := s.GetTask(ctx, scope, taskID)
	if err != nil {
		return CollectionTask{}, err
	}
	updated := existing
	scheduleChanged := false
	if input.Name != nil {
		name, err := normalizeName(*input.Name)
		if err != nil {
			return CollectionTask{}, err
		}
		updated.Name = name
	}
	if input.Cron != nil {
		cronExpr := strings.TrimSpace(*input.Cron)
		if _, err := ParseCron(cronExpr); err != nil {
			return CollectionTask{}, err
		}
		updated.Cron = cronExpr
		scheduleChanged = true
	}
	if input.Timezone != nil {
		_, timezone, err := LoadTimezone(*input.Timezone)
		if err != nil {
			return CollectionTask{}, err
		}
		if timezone != existing.Timezone {
			scheduleChanged = true
		}
		updated.Timezone = timezone
	}
	if input.BatchParams != nil {
		params, err := normalizeBatchParams(input.BatchParams)
		if err != nil {
			return CollectionTask{}, err
		}
		updated.BatchParams = params
	}
	wasEnabled := existing.Enabled
	if input.Enabled != nil {
		updated.Enabled = *input.Enabled
	}
	now := s.now().UTC()
	if updated.Enabled {
		if scheduleChanged || !wasEnabled || existing.NextRunAt == nil {
			location, _, err := LoadTimezone(updated.Timezone)
			if err != nil {
				return CollectionTask{}, err
			}
			schedule, err := ParseCron(updated.Cron)
			if err != nil {
				return CollectionTask{}, err
			}
			next, err := schedule.Next(now, location)
			if err != nil {
				return CollectionTask{}, err
			}
			updated.NextRunAt = &next
		}
	} else {
		updated.NextRunAt = nil
	}
	actor = normalizeActor(actor)
	updated.UpdatedBy = actor
	updated.UpdatedAt = now
	updated.Version = existing.Version + 1
	if err := s.store.UpdateTask(ctx, scope, updated); err != nil {
		return CollectionTask{}, err
	}
	if err := s.auditEntry(ctx, scope, actor, "task.update", "task:"+updated.TaskID,
		taskAudit(existing), taskAudit(updated), "SUCCESS"); err != nil {
		return CollectionTask{}, err
	}
	return updated, nil
}

// RunTask 立即执行任务并记录执行结果（HTTP 200 返回记录，执行失败体现在 run.status=FAILED）。
func (s *Service) RunTask(
	ctx context.Context, scope Scope, taskID, actor string,
) (TaskRun, error) {
	task, err := s.GetTask(ctx, scope, taskID)
	if err != nil {
		return TaskRun{}, err
	}
	datasource, err := s.GetDatasource(ctx, scope, task.DatasourceID)
	if err != nil {
		return TaskRun{}, err
	}
	if !datasource.Enabled {
		return TaskRun{}, fmt.Errorf("%w: 数据源已禁用，无法执行任务", ErrValidation)
	}
	if datasource.Mode == ModePush {
		return TaskRun{}, fmt.Errorf("%w: PUSH 模式数据源不支持主动执行任务", ErrValidation)
	}
	return s.executeRun(ctx, scope, task, datasource, normalizeActor(actor), TriggerManual, 1, "")
}

// RetryRun 重试失败执行记录，生成新的执行记录并保持重试链。
func (s *Service) RetryRun(
	ctx context.Context, scope Scope, taskID, runID, actor string,
) (TaskRun, error) {
	task, err := s.GetTask(ctx, scope, taskID)
	if err != nil {
		return TaskRun{}, err
	}
	if !validID(strings.TrimSpace(runID)) {
		return TaskRun{}, fmt.Errorf("%w: runId 非法", ErrValidation)
	}
	prior, ok, err := s.store.GetRun(ctx, scope, task.TaskID, strings.TrimSpace(runID))
	if err != nil {
		return TaskRun{}, err
	}
	if !ok {
		return TaskRun{}, ErrNotFound
	}
	if prior.Status != StatusFailed {
		return TaskRun{}, fmt.Errorf("%w: 仅失败执行记录允许重试", ErrConflict)
	}
	if prior.Attempt >= MaxRunAttempts {
		return TaskRun{}, fmt.Errorf("%w: 已达最大重试次数 %d", ErrConflict, MaxRunAttempts)
	}
	datasource, err := s.GetDatasource(ctx, scope, task.DatasourceID)
	if err != nil {
		return TaskRun{}, err
	}
	if !datasource.Enabled {
		return TaskRun{}, fmt.Errorf("%w: 数据源已禁用，无法重试任务", ErrValidation)
	}
	if datasource.Mode == ModePush {
		return TaskRun{}, fmt.Errorf("%w: PUSH 模式数据源不支持主动执行任务", ErrValidation)
	}
	return s.executeRun(ctx, scope, task, datasource, normalizeActor(actor), TriggerRetry,
		prior.Attempt+1, prior.RunID)
}

// ListRuns 分页查询任务执行记录。
func (s *Service) ListRuns(
	ctx context.Context, scope Scope, taskID, status string, page, pageSize int,
) (TaskRunPage, error) {
	if _, err := s.GetTask(ctx, scope, taskID); err != nil {
		return TaskRunPage{}, err
	}
	normalizedStatus := strings.ToUpper(strings.TrimSpace(status))
	if normalizedStatus != "" && normalizedStatus != StatusSucceeded && normalizedStatus != StatusFailed {
		return TaskRunPage{}, fmt.Errorf("%w: status 仅支持 SUCCEEDED/FAILED", ErrValidation)
	}
	page, pageSize = normalizePaging(page, pageSize)
	items, total, err := s.store.ListRuns(ctx, scope, strings.TrimSpace(taskID), normalizedStatus, page, pageSize)
	if err != nil {
		return TaskRunPage{}, err
	}
	if items == nil {
		items = []TaskRun{}
	}
	return TaskRunPage{Items: items, Page: page, PageSize: pageSize, Total: total}, nil
}

func (s *Service) executeRun(
	ctx context.Context, scope Scope, task CollectionTask, datasource Datasource,
	actor, trigger string, attempt int, retryOf string,
) (TaskRun, error) {
	startedAt := s.now().UTC()
	result := s.runner.Execute(ctx, datasource, task)
	finishedAt := s.now().UTC()
	if finishedAt.Before(startedAt) {
		finishedAt = startedAt
	}
	status := StatusSucceeded
	if strings.TrimSpace(result.ErrorCode) != "" {
		status = StatusFailed
	}
	runID := s.idGen("run")
	if !validID(runID) {
		return TaskRun{}, fmt.Errorf("%w: 无法生成合法 runId", ErrValidation)
	}
	summary := strings.TrimSpace(result.Summary)
	if summary == "" {
		if status == StatusSucceeded {
			summary = "任务执行成功"
		} else {
			summary = "任务执行失败"
		}
	}
	run := TaskRun{
		RunID:          runID,
		TaskID:         task.TaskID,
		DatasourceID:   datasource.DatasourceID,
		TenantID:       scope.TenantID,
		RegionID:       scope.RegionID,
		Trigger:        trigger,
		Status:         status,
		Attempt:        attempt,
		RetryOf:        retryOf,
		StartedAt:      startedAt,
		FinishedAt:     finishedAt,
		DurationMs:     finishedAt.Sub(startedAt).Milliseconds(),
		EventsIngested: result.EventsIngested,
		Summary:        truncate(summary, maxDescriptionLength),
		ErrorCode:      truncate(strings.TrimSpace(result.ErrorCode), 64),
		ErrorMessage:   truncate(strings.TrimSpace(result.ErrorMessage), maxDescriptionLength),
		Actor:          actor,
	}
	saved, err := s.store.CreateRun(ctx, scope, run)
	if err != nil {
		return TaskRun{}, err
	}
	if err := s.store.UpdateTaskRunOutcome(ctx, scope, task.TaskID, finishedAt, status); err != nil {
		return TaskRun{}, err
	}
	action := "task.run"
	if trigger == TriggerRetry {
		action = "task.run.retry"
	}
	auditResult := "SUCCESS"
	if status == StatusFailed {
		auditResult = "FAILURE"
	}
	after := map[string]any{
		"run_id":          saved.RunID,
		"task_id":         saved.TaskID,
		"datasource_id":   saved.DatasourceID,
		"trigger":         saved.Trigger,
		"status":          saved.Status,
		"attempt":         saved.Attempt,
		"events_ingested": saved.EventsIngested,
		"duration_ms":     saved.DurationMs,
		"error_code":      saved.ErrorCode,
	}
	if err := s.auditEntry(ctx, scope, actor, action, "task:"+saved.TaskID,
		nil, after, auditResult); err != nil {
		return TaskRun{}, err
	}
	return saved, nil
}

// RunDueTasks 扫描并按 Cron 执行到期任务；单实例内串行执行，多副本通过 ClaimTaskSchedule 抢占避免重复。
func (s *Service) RunDueTasks(ctx context.Context, scope Scope) (int, error) {
	if !scope.Valid() {
		return 0, fmt.Errorf("%w: 缺少合法租户或区域上下文", ErrValidation)
	}
	now := s.now().UTC()
	due, err := s.store.ListDueTasks(ctx, scope, now, 20)
	if err != nil {
		return 0, err
	}
	executed := 0
	for _, task := range due {
		if ctx.Err() != nil {
			return executed, ctx.Err()
		}
		location, _, err := LoadTimezone(task.Timezone)
		if err != nil {
			continue
		}
		schedule, err := ParseCron(task.Cron)
		if err != nil {
			continue
		}
		next, err := schedule.Next(now, location)
		if err != nil {
			continue
		}
		expected := *task.NextRunAt
		claimed, err := s.store.ClaimTaskSchedule(ctx, scope, task.TaskID, expected, next, now)
		if err != nil || !claimed {
			continue
		}
		datasource, err := s.GetDatasource(ctx, scope, task.DatasourceID)
		if err != nil || !datasource.Enabled {
			_ = s.store.UpdateTaskRunOutcome(ctx, scope, task.TaskID, now, StatusFailed)
			continue
		}
		if _, err := s.executeRun(ctx, scope, task, datasource, "scheduler",
			TriggerScheduled, 1, ""); err != nil {
			// 单次执行失败不应中断整个调度循环；执行失败已记录/可由后续周期重试。
			continue
		}
		executed++
	}
	return executed, nil
}

// RunScheduler 周期执行 RunDueTasks，直到 ctx 取消。
func (s *Service) RunScheduler(ctx context.Context, scope Scope, interval time.Duration) error {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			_, _ = s.RunDueTasks(ctx, scope)
		}
	}
}

func datasourceAudit(datasource Datasource) map[string]any {
	return map[string]any{
		"name":            datasource.Name,
		"protocol":        datasource.Protocol,
		"mode":            datasource.Mode,
		"endpoint":        datasource.Endpoint,
		"source_id":       datasource.SourceID,
		"rate_per_second": datasource.RatePerSecond,
		"burst":           datasource.Burst,
		"max_in_flight":   datasource.MaxInFlight,
		"enabled":         datasource.Enabled,
		"config_keys":     configKeys(datasource.Config),
		"version":         datasource.Version,
	}
}

func taskAudit(task CollectionTask) map[string]any {
	after := map[string]any{
		"task_id":          task.TaskID,
		"datasource_id":    task.DatasourceID,
		"name":             task.Name,
		"enabled":          task.Enabled,
		"cron":             task.Cron,
		"timezone":         task.Timezone,
		"batch_param_keys": paramKeys(task.BatchParams),
		"last_status":      task.LastStatus,
		"version":          task.Version,
	}
	if task.NextRunAt != nil {
		after["next_run_at"] = task.NextRunAt.UTC().Format(time.RFC3339)
	}
	return after
}

func (s *Service) auditEntry(
	ctx context.Context, scope Scope, actor, action, resource string,
	before, after map[string]any, result string,
) error {
	if s.audit == nil {
		return nil
	}
	var beforeRaw, afterRaw []byte
	var err error
	if before != nil {
		beforeRaw, err = json.Marshal(before)
		if err != nil {
			return fmt.Errorf("datasource: encode audit before: %w", err)
		}
	}
	if after != nil {
		afterRaw, err = json.Marshal(after)
		if err != nil {
			return fmt.Errorf("datasource: encode audit after: %w", err)
		}
	}
	return s.audit.Append(ctx, regionaudit.Entry{
		Scope:      regionaudit.Scope{TenantID: scope.TenantID, RegionID: scope.RegionID},
		Actor:      actor,
		Action:     action,
		Resource:   resource,
		Before:     beforeRaw,
		After:      afterRaw,
		Result:     result,
		OccurredAt: s.now().UTC(),
	})
}

func normalizeActor(actor string) string {
	trimmed := strings.TrimSpace(actor)
	if trimmed == "" {
		return "system"
	}
	if len(trimmed) > 128 {
		return trimmed[:128]
	}
	return trimmed
}

func truncate(value string, limit int) string {
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit]
}

// HTTPRunner 是默认执行器：对 PULL/HYBRID 数据源执行受控 HTTP 拉取与连通性测试。
type HTTPRunner struct {
	client       *http.Client
	maxBodyBytes int64
	handler      ingest.Handler
}

// NewHTTPRunner 创建 HTTP 拉取执行器。
func NewHTTPRunner(client *http.Client) *HTTPRunner {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &HTTPRunner{client: client, maxBodyBytes: 4 << 20}
}

func (r *HTTPRunner) Test(
	ctx context.Context, datasource Datasource,
) (bool, int, int64, string) {
	if datasource.Mode == ModePush {
		return true, 0, 0, "PUSH 模式数据源由采集端主动上报，配置校验通过"
	}
	target, err := buildPullURL(datasource.Endpoint, nil)
	if err != nil {
		return false, 0, 0, err.Error()
	}
	start := time.Now()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return false, 0, 0, "endpoint 非法"
	}
	response, err := r.client.Do(request)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return false, 0, latency, "连接上游失败（网络错误或超时）"
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1024))
	if response.StatusCode < 200 || response.StatusCode >= 400 {
		return false, response.StatusCode, latency, fmt.Sprintf("上游返回 HTTP %d", response.StatusCode)
	}
	return true, response.StatusCode, latency, "连通性测试通过"
}

func (r *HTTPRunner) Execute(
	ctx context.Context, datasource Datasource, task CollectionTask,
) ExecutionResult {
	if datasource.Mode == ModePush {
		return ExecutionResult{
			Summary:      "PUSH 模式数据源不支持主动拉取执行",
			ErrorCode:    "INGEST_PUSH_NOT_SUPPORTED",
			ErrorMessage: "PUSH 模式数据源由采集端主动上报，不能主动拉取",
		}
	}
	target, err := buildPullURL(datasource.Endpoint, task.BatchParams)
	if err != nil {
		return ExecutionResult{
			Summary: "拉取地址非法", ErrorCode: "INGEST_PULL_INVALID_ENDPOINT", ErrorMessage: err.Error(),
		}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return ExecutionResult{
			Summary: "拉取请求构造失败", ErrorCode: "INGEST_PULL_INVALID_ENDPOINT",
			ErrorMessage: "endpoint 非法",
		}
	}
	request.Header.Set("Accept", "application/json, text/plain;q=0.9, */*;q=0.8")
	response, err := r.client.Do(request)
	if err != nil {
		return ExecutionResult{
			Summary: "拉取失败（网络错误或超时）", ErrorCode: "INGEST_PULL_CONNECTION_ERROR",
			ErrorMessage: "连接上游失败（网络错误或超时）",
		}
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return ExecutionResult{
			Summary:      "拉取失败（上游非 2xx）",
			ErrorCode:    "INGEST_PULL_HTTP_ERROR",
			ErrorMessage: fmt.Sprintf("上游返回 HTTP %d", response.StatusCode),
		}
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, r.maxBodyBytes+1))
	if err != nil {
		return ExecutionResult{
			Summary: "拉取失败（读取响应体错误）", ErrorCode: "INGEST_PULL_READ_ERROR",
			ErrorMessage: "读取上游响应失败",
		}
	}
	if int64(len(body)) > r.maxBodyBytes {
		return ExecutionResult{
			Summary: "拉取失败（响应体超过上限）", ErrorCode: "INGEST_PULL_TOO_LARGE",
			ErrorMessage: fmt.Sprintf("响应体超过 %d 字节上限", r.maxBodyBytes),
		}
	}
	payloads := extractRecordPayloads(body, response.Header.Get("Content-Type"))
	count := len(payloads)
	if count == 0 && bytes.TrimSpace(body) != nil {
		count = countRecords(body, response.Header.Get("Content-Type"))
	}
	ingested := count
	if r.handler != nil && len(payloads) > 0 {
		ingested = 0
		for _, payload := range payloads {
			rawEvent := ingest.RawEvent{
				EventID:    ingest.StableEventID(datasource.SourceID, payload),
				SourceID:   datasource.SourceID,
				SourceType: ingest.SourceTypeHTTPPull,
				Protocol:   "http_pull",
				ReceivedAt: time.Now().UTC(),
				Payload:    payload,
			}
			outcome, handleErr := r.handler.Handle(ctx, rawEvent)
			if handleErr != nil {
				return ExecutionResult{
					EventsIngested: ingested,
					Summary:        fmt.Sprintf("拉取后处理失败，已处理 %d/%d 条记录", ingested, count),
					ErrorCode:      "INGEST_PIPELINE_ERROR",
					ErrorMessage:   truncate(handleErr.Error(), maxDescriptionLength),
				}
			}
			if outcome == ingest.OutcomeEmitted || outcome == ingest.OutcomeDeadLettered {
				ingested++
			}
		}
	}
	summary := fmt.Sprintf("拉取成功，解析 %d 条记录", count)
	if r.handler != nil {
		summary += fmt.Sprintf("，进入处理管线 %d 条", ingested)
	}
	if len(task.BatchParams) > 0 {
		summary += fmt.Sprintf("（批量参数 %d 项）", len(task.BatchParams))
	}
	return ExecutionResult{EventsIngested: ingested, Summary: summary}
}

func buildPullURL(endpoint string, batchParams map[string]string) (string, error) {
	trimmed := strings.TrimSpace(endpoint)
	if trimmed == "" {
		return "", errors.New("PULL/HYBRID 模式数据源缺少 endpoint")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", errors.New("endpoint 必须为合法 http/https 地址")
	}
	if parsed.User != nil {
		return "", errors.New("endpoint 不允许内嵌账号或凭据")
	}
	if len(batchParams) > 0 {
		query := parsed.Query()
		for key, value := range batchParams {
			query.Set(key, value)
		}
		parsed.RawQuery = query.Encode()
	}
	return parsed.String(), nil
}

func extractRecordPayloads(body []byte, contentType string) [][]byte {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil
	}
	lowerType := strings.ToLower(contentType)
	if strings.Contains(lowerType, "json") || trimmed[0] == '[' || trimmed[0] == '{' {
		var parsed any
		if err := json.Unmarshal(trimmed, &parsed); err == nil {
			switch typed := parsed.(type) {
			case []any:
				out := make([][]byte, 0, len(typed))
				for _, item := range typed {
					payload, marshalErr := json.Marshal(item)
					if marshalErr == nil {
						out = append(out, payload)
					}
				}
				return out
			case map[string]any:
				for _, key := range []string{"events", "items", "records", "data"} {
					if list, ok := typed[key].([]any); ok {
						out := make([][]byte, 0, len(list))
						for _, item := range list {
							payload, marshalErr := json.Marshal(item)
							if marshalErr == nil {
								out = append(out, payload)
							}
						}
						return out
					}
				}
				return [][]byte{trimmed}
			}
		}
	}
	lines := make([][]byte, 0)
	for _, line := range strings.Split(string(trimmed), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, []byte(line))
	}
	return lines
}

func countRecords(body []byte, contentType string) int {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return 0
	}
	lowerType := strings.ToLower(contentType)
	if strings.Contains(lowerType, "json") || trimmed[0] == '[' || trimmed[0] == '{' {
		var parsed any
		if err := json.Unmarshal(trimmed, &parsed); err == nil {
			switch typed := parsed.(type) {
			case []any:
				return len(typed)
			case map[string]any:
				for _, key := range []string{"events", "items", "records", "data"} {
					if list, ok := typed[key].([]any); ok {
						return len(list)
					}
				}
				return 1
			}
		}
	}
	count := 0
	for _, line := range strings.Split(string(trimmed), "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}
