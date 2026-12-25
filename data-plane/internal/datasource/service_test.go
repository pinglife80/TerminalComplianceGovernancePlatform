package datasource

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/regionaudit"
)

type memoryAuditAppender struct {
	mu      sync.Mutex
	entries []regionaudit.Entry
}

func (m *memoryAuditAppender) Append(_ context.Context, entry regionaudit.Entry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = append(m.entries, entry)
	return nil
}

func (m *memoryAuditAppender) actions() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.entries))
	for _, entry := range m.entries {
		out = append(out, entry.Action)
	}
	return out
}

type blockedRunner struct {
	errCode string
	fail    atomic.Bool
}

func (b *blockedRunner) Test(context.Context, Datasource) (bool, int, int64, string) {
	return true, 200, 1, "ok"
}

func (b *blockedRunner) Execute(context.Context, Datasource, CollectionTask) ExecutionResult {
	if b.fail.Load() {
		return ExecutionResult{
			Summary:      "执行失败",
			ErrorCode:    b.errCode,
			ErrorMessage: "模拟执行失败",
		}
	}
	return ExecutionResult{EventsIngested: 3, Summary: "解析 3 条记录"}
}

func testHeader(scope Scope) map[string]string {
	return map[string]string{
		"X-Tenant-Id": scope.TenantID,
		"X-Region-Id": scope.RegionID,
		"X-User-Id":   "operator-1",
		"X-Roles":     "OPERATOR",
	}
}

func serveDatasource(
	handler http.Handler, method, path, body string, headers map[string]string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestHandlerDatasourceTaskLifecycleAndAudit(t *testing.T) {
	scope := Scope{
		TenantID: "11111111-1111-4111-8111-111111111111",
		RegionID: "22222222-2222-4222-8222-222222222222",
	}
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	audit := &memoryAuditAppender{}
	runner := &blockedRunner{errCode: "INGEST_PULL_HTTP_ERROR"}
	service, err := NewService(NewMemoryStore(), Options{
		Audit:  audit,
		Runner: runner,
		Now:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	handler := NewHandler(service)
	headers := testHeader(scope)

	noScope := serveDatasource(handler, http.MethodGet, "/api/v1/datasources", "", map[string]string{
		"X-Tenant-Id": "", "X-Region-Id": "",
	})
	if noScope.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing scope status=%d", noScope.Code)
	}
	viewer := testHeader(scope)
	viewer["X-Roles"] = "VIEWER"
	denied := serveDatasource(handler, http.MethodPost, "/api/v1/datasources",
		`{"name":"syslog","protocol":"SYSLOG","mode":"PUSH"}`, viewer)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("viewer create status=%d", denied.Code)
	}
	secretConfig := serveDatasource(handler, http.MethodPost, "/api/v1/datasources",
		`{"name":"syslog","protocol":"SYSLOG","mode":"PUSH","config":{"api_token":"plain"}}`, headers)
	if secretConfig.Code != http.StatusUnprocessableEntity {
		t.Fatalf("secret config status=%d body=%s", secretConfig.Code, secretConfig.Body.String())
	}
	unknown := serveDatasource(handler, http.MethodPost, "/api/v1/datasources",
		`{"name":"syslog","protocol":"SYSLOG","mode":"PUSH","extra":1}`, headers)
	if unknown.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown field status=%d", unknown.Code)
	}

	created := serveDatasource(handler, http.MethodPost, "/api/v1/datasources",
		`{"name":"边界 HTTP 拉取","protocol":"HTTP_PULL","mode":"PULL",`+
			`"endpoint":"https://ingest.example.test/events","sourceId":"src-http-1",`+
			`"description":"外部拉取源","ratePerSecond":100,"burst":200,"maxInFlight":16,`+
			`"config":{"format":"json","batchPath":"/events"}}`, headers)
	if created.Code != http.StatusCreated {
		t.Fatalf("create datasource status=%d body=%s", created.Code, created.Body.String())
	}
	var datasource Datasource
	if err := json.Unmarshal(created.Body.Bytes(), &datasource); err != nil {
		t.Fatalf("decode datasource: %v", err)
	}
	if !strings.HasPrefix(datasource.DatasourceID, "ds-") || datasource.Version != 1 {
		t.Fatalf("unexpected datasource: %+v", datasource)
	}
	if datasource.SourceID != "src-http-1" || datasource.RatePerSecond != 100 ||
		datasource.Burst != 200 || datasource.MaxInFlight != 16 || !datasource.Enabled {
		t.Fatalf("datasource fields mismatch: %+v", datasource)
	}

	listed := serveDatasource(handler, http.MethodGet,
		"/api/v1/datasources?protocol=http_pull&enabled=true&name=http", "", headers)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), datasource.DatasourceID) {
		t.Fatalf("list datasources status=%d body=%s", listed.Code, listed.Body.String())
	}
	badFilter := serveDatasource(handler, http.MethodGet, "/api/v1/datasources?protocol=BAD", "", headers)
	if badFilter.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad protocol filter status=%d", badFilter.Code)
	}

	updated := serveDatasource(handler, http.MethodPatch,
		"/api/v1/datasources/"+datasource.DatasourceID,
		`{"ratePerSecond":50,"description":"更新描述","config":{"format":"ndjson"}}`, headers)
	if updated.Code != http.StatusOK {
		t.Fatalf("update datasource status=%d body=%s", updated.Code, updated.Body.String())
	}
	var updatedDatasource Datasource
	if err := json.Unmarshal(updated.Body.Bytes(), &updatedDatasource); err != nil {
		t.Fatalf("decode updated datasource: %v", err)
	}
	if updatedDatasource.Version != 2 || updatedDatasource.RatePerSecond != 50 ||
		updatedDatasource.Description != "更新描述" {
		t.Fatalf("updated datasource mismatch: %+v", updatedDatasource)
	}
	emptyPatch := serveDatasource(handler, http.MethodPatch,
		"/api/v1/datasources/"+datasource.DatasourceID, `{}`, headers)
	if emptyPatch.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty patch status=%d", emptyPatch.Code)
	}

	taskCreated := serveDatasource(handler, http.MethodPost,
		"/api/v1/datasources/"+datasource.DatasourceID+"/tasks",
		`{"name":"每五分钟拉取","cron":"*/5 * * * *","timezone":"Asia/Shanghai",`+
			`"batchParams":{"since":"5m","limit":"100"}}`, headers)
	if taskCreated.Code != http.StatusCreated {
		t.Fatalf("create task status=%d body=%s", taskCreated.Code, taskCreated.Body.String())
	}
	var task CollectionTask
	if err := json.Unmarshal(taskCreated.Body.Bytes(), &task); err != nil {
		t.Fatalf("decode task: %v", err)
	}
	if !strings.HasPrefix(task.TaskID, "task-") || task.NextRunAt == nil || !task.Enabled {
		t.Fatalf("unexpected task: %+v", task)
	}
	badCron := serveDatasource(handler, http.MethodPost,
		"/api/v1/datasources/"+datasource.DatasourceID+"/tasks",
		`{"name":"bad","cron":"61 * * * *"}`, headers)
	if badCron.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad cron status=%d", badCron.Code)
	}
	badTimezone := serveDatasource(handler, http.MethodPost,
		"/api/v1/datasources/"+datasource.DatasourceID+"/tasks",
		`{"name":"bad","cron":"* * * * *","timezone":"Mars/Olympus"}`, headers)
	if badTimezone.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad timezone status=%d", badTimezone.Code)
	}

	pushCreated := serveDatasource(handler, http.MethodPost, "/api/v1/datasources",
		`{"name":"只推 Syslog","protocol":"SYSLOG","mode":"PUSH"}`, headers)
	if pushCreated.Code != http.StatusCreated {
		t.Fatalf("create push datasource status=%d", pushCreated.Code)
	}
	var pushSource Datasource
	_ = json.Unmarshal(pushCreated.Body.Bytes(), &pushSource)
	pushTask := serveDatasource(handler, http.MethodPost,
		"/api/v1/datasources/"+pushSource.DatasourceID+"/tasks",
		`{"name":"push task","cron":"* * * * *"}`, headers)
	if pushTask.Code != http.StatusUnprocessableEntity {
		t.Fatalf("push task status=%d", pushTask.Code)
	}

	disabledTask := serveDatasource(handler, http.MethodPatch, "/api/v1/tasks/"+task.TaskID,
		`{"enabled":false}`, headers)
	if disabledTask.Code != http.StatusOK || strings.Contains(disabledTask.Body.String(), "nextRunAt\":\"") {
		t.Fatalf("disable task status=%d body=%s", disabledTask.Code, disabledTask.Body.String())
	}
	enabledTask := serveDatasource(handler, http.MethodPatch, "/api/v1/tasks/"+task.TaskID,
		`{"enabled":true,"cron":"*/10 * * * *","batchParams":{"limit":"200"}}`, headers)
	if enabledTask.Code != http.StatusOK || !strings.Contains(enabledTask.Body.String(), "nextRunAt") {
		t.Fatalf("enable task status=%d body=%s", enabledTask.Code, enabledTask.Body.String())
	}
	taskList := serveDatasource(handler, http.MethodGet,
		"/api/v1/datasources/"+datasource.DatasourceID+"/tasks", "", headers)
	if taskList.Code != http.StatusOK || !strings.Contains(taskList.Body.String(), task.TaskID) {
		t.Fatalf("list tasks status=%d body=%s", taskList.Code, taskList.Body.String())
	}

	// 首次执行失败（模拟 runner 失败），再重试成功，并验证最终成功记录不可再次重试。
	runner.fail.Store(true)
	runFailed := serveDatasource(handler, http.MethodPost, "/api/v1/tasks/"+task.TaskID+":run", "", headers)
	if runFailed.Code != http.StatusOK {
		t.Fatalf("run task status=%d body=%s", runFailed.Code, runFailed.Body.String())
	}
	var failedRun TaskRun
	if err := json.Unmarshal(runFailed.Body.Bytes(), &failedRun); err != nil {
		t.Fatalf("decode failed run: %v", err)
	}
	if failedRun.Status != StatusFailed || failedRun.Attempt != 1 || failedRun.ErrorCode == "" {
		t.Fatalf("unexpected failed run: %+v", failedRun)
	}
	runner.fail.Store(false)
	retried := serveDatasource(handler, http.MethodPost,
		"/api/v1/tasks/"+task.TaskID+"/runs/"+failedRun.RunID+":retry", "", headers)
	if retried.Code != http.StatusOK {
		t.Fatalf("retry run status=%d body=%s", retried.Code, retried.Body.String())
	}
	var retriedRun TaskRun
	if err := json.Unmarshal(retried.Body.Bytes(), &retriedRun); err != nil {
		t.Fatalf("decode retried run: %v", err)
	}
	if retriedRun.Status != StatusSucceeded || retriedRun.Attempt != 2 ||
		retriedRun.RetryOf != failedRun.RunID || retriedRun.EventsIngested != 3 {
		t.Fatalf("unexpected retried run: %+v", retriedRun)
	}
	retrySucceeded := serveDatasource(handler, http.MethodPost,
		"/api/v1/tasks/"+task.TaskID+"/runs/"+retriedRun.RunID+":retry", "", headers)
	if retrySucceeded.Code != http.StatusConflict {
		t.Fatalf("retry succeeded run status=%d", retrySucceeded.Code)
	}
	runs := serveDatasource(handler, http.MethodGet,
		"/api/v1/tasks/"+task.TaskID+"/runs?status=SUCCEEDED", "", headers)
	if runs.Code != http.StatusOK || !strings.Contains(runs.Body.String(), retriedRun.RunID) ||
		strings.Contains(runs.Body.String(), `"status":"FAILED"`) ||
		!strings.Contains(runs.Body.String(), `"total":1`) {
		t.Fatalf("list runs status=%d body=%s", runs.Code, runs.Body.String())
	}
	missingRun := serveDatasource(handler, http.MethodPost,
		"/api/v1/tasks/"+task.TaskID+"/runs/run-missing:retry", "", headers)
	if missingRun.Code != http.StatusNotFound {
		t.Fatalf("missing run status=%d", missingRun.Code)
	}
	badStatus := serveDatasource(handler, http.MethodGet,
		"/api/v1/tasks/"+task.TaskID+"/runs?status=RUNNING", "", headers)
	if badStatus.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad status filter=%d", badStatus.Code)
	}

	actions := strings.Join(audit.actions(), ",")
	for _, expected := range []string{
		"datasource.create", "datasource.update", "task.create", "task.update",
		"task.run", "task.run.retry",
	} {
		if !strings.Contains(actions, expected) {
			t.Fatalf("audit missing %s: %s", expected, actions)
		}
	}
	for _, entry := range audit.entries {
		blob := string(entry.After) + string(entry.Before)
		if strings.Contains(blob, "plain") {
			t.Fatalf("audit leaked config secret value: %s", blob)
		}
	}
}

func TestHTTPRunnerUsesBatchParamsAndRetriesAtMostThreeTimes(t *testing.T) {
	scope := Scope{
		TenantID: "11111111-1111-4111-8111-111111111111",
		RegionID: "22222222-2222-4222-8222-222222222222",
	}
	var receivedQuery atomic.Value
	status := atomic.Int32{}
	status.Store(http.StatusInternalServerError)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedQuery.Store(r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(int(status.Load()))
		_, _ = io.WriteString(w, `{"events":[{"id":1},{"id":2}]}`)
	}))
	defer server.Close()

	audit := &memoryAuditAppender{}
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	service, err := NewService(NewMemoryStore(), Options{
		Audit: audit,
		Now:   func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	datasource, err := service.CreateDatasource(context.Background(), scope, "operator-1", DatasourceCreateInput{
		Name:     "HTTP 拉取",
		Protocol: ProtocolHTTPPull,
		Mode:     ModePull,
		Endpoint: server.URL + "/events",
	})
	if err != nil {
		t.Fatalf("create datasource: %v", err)
	}
	tested := serveDatasource(NewHandler(service), http.MethodPost,
		"/api/v1/datasources/"+datasource.DatasourceID+"/test", "", testHeader(scope))
	if tested.Code != http.StatusOK {
		t.Fatalf("test status=%d body=%s", tested.Code, tested.Body.String())
	}
	testResult := TestResult{}
	if err := json.Unmarshal(tested.Body.Bytes(), &testResult); err != nil {
		t.Fatalf("decode test result: %v", err)
	}
	if testResult.Reachable {
		t.Fatalf("500 should be unreachable: %+v", testResult)
	}

	task, err := service.CreateTask(context.Background(), scope, datasource.DatasourceID, "operator-1",
		TaskCreateInput{Name: "拉取任务", Cron: "* * * * *", BatchParams: map[string]string{
			"since": "5m", "limit": "100",
		}})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	first, err := service.RunTask(context.Background(), scope, task.TaskID, "operator-1")
	if err != nil {
		t.Fatalf("run task: %v", err)
	}
	if first.Status != StatusFailed || first.ErrorCode != "INGEST_PULL_HTTP_ERROR" {
		t.Fatalf("unexpected first run: %+v", first)
	}
	if !strings.Contains(receivedQuery.Load().(string), "since=5m") ||
		!strings.Contains(receivedQuery.Load().(string), "limit=100") {
		t.Fatalf("batch params not applied: %s", receivedQuery.Load())
	}

	status.Store(http.StatusOK)
	second, err := service.RetryRun(context.Background(), scope, task.TaskID, first.RunID, "operator-1")
	if err != nil {
		t.Fatalf("retry 1: %v", err)
	}
	if second.Status != StatusSucceeded || second.Attempt != 2 || second.EventsIngested != 2 {
		t.Fatalf("unexpected retry 1: %+v", second)
	}

	// 再构造两次失败/重试验证达到最大尝试次数 3 后拒绝继续重试。
	status.Store(http.StatusInternalServerError)
	third, err := service.RunTask(context.Background(), scope, task.TaskID, "operator-1")
	if err != nil {
		t.Fatalf("run third: %v", err)
	}
	retried, err := service.RetryRun(context.Background(), scope, task.TaskID, third.RunID, "operator-1")
	if err != nil {
		t.Fatalf("retry max: %v", err)
	}
	if retried.Attempt != 2 {
		t.Fatalf("attempt=%d", retried.Attempt)
	}
	finalAttempt, err := service.RetryRun(context.Background(), scope, task.TaskID, retried.RunID, "operator-1")
	if err != nil {
		t.Fatalf("final retry attempt: %v", err)
	}
	if finalAttempt.Attempt != 3 {
		t.Fatalf("final attempt=%d", finalAttempt.Attempt)
	}
	_, err = service.RetryRun(context.Background(), scope, task.TaskID, finalAttempt.RunID, "operator-1")
	if err == nil || !errors.Is(err, ErrConflict) {
		t.Fatalf("expected max attempts conflict, got %v", err)
	}
}

func TestRunDueTasksSchedulerClaimsAndAdvancesNextRun(t *testing.T) {
	scope := Scope{
		TenantID: "11111111-1111-4111-8111-111111111111",
		RegionID: "22222222-2222-4222-8222-222222222222",
	}
	now := time.Date(2026, 12, 24, 10, 0, 30, 0, time.UTC)
	runner := &blockedRunner{}
	service, err := NewService(NewMemoryStore(), Options{
		Runner: runner,
		Now:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	datasource, err := service.CreateDatasource(context.Background(), scope, "operator-1", DatasourceCreateInput{
		Name: "拉取", Protocol: ProtocolHTTPPull, Mode: ModePull,
		Endpoint: "https://ingest.example.test/events",
	})
	if err != nil {
		t.Fatalf("create datasource: %v", err)
	}
	task, err := service.CreateTask(context.Background(), scope, datasource.DatasourceID, "operator-1",
		TaskCreateInput{Name: "每分钟", Cron: "* * * * *"})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if task.NextRunAt == nil || !task.NextRunAt.Equal(time.Date(2026, 12, 24, 10, 1, 0, 0, time.UTC)) {
		t.Fatalf("unexpected nextRunAt: %v", task.NextRunAt)
	}
	// 未到期不执行。
	if count, err := service.RunDueTasks(context.Background(), scope); err != nil || count != 0 {
		t.Fatalf("should not run before due: count=%d err=%v", count, err)
	}
	now = time.Date(2026, 12, 24, 10, 1, 5, 0, time.UTC)
	count, err := service.RunDueTasks(context.Background(), scope)
	if err != nil || count != 1 {
		t.Fatalf("due run count=%d err=%v", count, err)
	}
	runs, err := service.ListRuns(context.Background(), scope, task.TaskID, "", 1, 20)
	if err != nil || runs.Total != 1 || runs.Items[0].Trigger != TriggerScheduled {
		t.Fatalf("unexpected scheduled runs: %+v err=%v", runs, err)
	}
	updated, err := service.GetTask(context.Background(), scope, task.TaskID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if updated.NextRunAt == nil || !updated.NextRunAt.Equal(time.Date(2026, 12, 24, 10, 2, 0, 0, time.UTC)) {
		t.Fatalf("nextRunAt not advanced: %v", updated.NextRunAt)
	}
	if updated.LastStatus != StatusSucceeded {
		t.Fatalf("lastStatus=%s", updated.LastStatus)
	}
	// 同一时间点再次扫描不应重复执行。
	if count, err := service.RunDueTasks(context.Background(), scope); err != nil || count != 0 {
		t.Fatalf("duplicate due run count=%d err=%v", count, err)
	}
}
