import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { REGIONS } from "../../shared/portal/catalog";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(defaultFetch);
});

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const REGION_ID = REGIONS[0].id;
const TENANT_ID = REGIONS[0].tenantId;
const DATASOURCE_ID = "ds-initial-001";
const TASK_ID = "task-initial-001";

function makeDatasource(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    datasourceId: DATASOURCE_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    name: "边界 HTTP 拉取",
    protocol: "HTTP_PULL",
    mode: "PULL",
    endpoint: "https://ingest.example.test/events",
    sourceId: "src-http-1",
    description: "演示数据源",
    ratePerSecond: 100,
    burst: 200,
    maxInFlight: 16,
    config: { format: "json" },
    enabled: true,
    createdBy: "operator-1",
    updatedBy: "operator-1",
    createdAt: now,
    updatedAt: now,
    version: 1,
    ...overrides,
  };
}

function makeTask(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    taskId: TASK_ID,
    datasourceId: DATASOURCE_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    name: "每五分钟拉取",
    enabled: true,
    cron: "*/5 * * * *",
    timezone: "Asia/Shanghai",
    batchParams: { limit: "100" },
    nextRunAt: new Date(Date.now() + 300_000).toISOString(),
    lastRunAt: null,
    lastStatus: "",
    createdBy: "operator-1",
    updatedBy: "operator-1",
    createdAt: now,
    updatedAt: now,
    version: 1,
    ...overrides,
  };
}

function makeRun(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    runId: "run-failed-001",
    taskId: TASK_ID,
    datasourceId: DATASOURCE_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    trigger: "MANUAL",
    status: "FAILED",
    attempt: 1,
    startedAt: now,
    finishedAt: now,
    durationMs: 15,
    eventsIngested: 0,
    summary: "拉取失败（上游非 2xx）",
    errorCode: "INGEST_PULL_HTTP_ERROR",
    errorMessage: "上游返回 HTTP 500",
    actor: "operator-1",
    ...overrides,
  };
}

describe("数据源与采集任务页", () => {
  it("运营角色创建数据源、测试连通性并携带幂等键", async () => {
    const captured: { url: string; method: string; headers: Record<string, string>; body: Record<string, unknown> }[] = [];
    const datasources = [makeDatasource()];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname === "/api/v1/datasources" && method === "GET") {
        return json({ items: datasources, page: 1, pageSize: 50, total: datasources.length });
      }
      if (url.pathname === "/api/v1/datasources" && method === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        const created = makeDatasource({
          datasourceId: "ds-created-001",
          name: String(body.name),
          protocol: String(body.protocol),
          mode: String(body.mode),
          endpoint: String(body.endpoint ?? ""),
          sourceId: String(body.sourceId ?? "ds-created-001"),
          description: String(body.description ?? ""),
          ratePerSecond: Number(body.ratePerSecond),
          burst: Number(body.burst),
          maxInFlight: Number(body.maxInFlight),
          config: body.config ?? {},
          version: 1,
        });
        datasources.unshift(created);
        return json(created, 201);
      }
      const testMatch = url.pathname.match(/^\/api\/v1\/datasources\/([^/]+)\/test$/);
      if (testMatch && method === "POST") {
        const datasourceId = decodeURIComponent(testMatch[1]);
        captured.push({ url: url.pathname, method, headers, body: {} });
        return json({
          datasourceId,
          protocol: "HTTP_PULL",
          mode: "PULL",
          reachable: true,
          statusCode: 200,
          latencyMs: 12,
          message: "连通性测试通过",
          testedAt: new Date().toISOString(),
        });
      }
      const tasksMatch = url.pathname.match(/^\/api\/v1\/datasources\/([^/]+)\/tasks$/);
      if (tasksMatch && method === "GET") {
        return json({ items: [], page: 1, pageSize: 50, total: 0 });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/datasources"], "operator");

    expect(
      await screen.findByRole("heading", { level: 2, name: /数据源与采集任务/ }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "数据源列表" })).toBeInTheDocument();
    expect(screen.getByText("边界 HTTP 拉取")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "测试连通性" }));
    expect(await screen.findByText(/连通性测试：通过/)).toBeInTheDocument();
    expect(captured.find((item) => item.url.endsWith("/test"))).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "新建数据源" }));
    const createButton = await screen.findByRole("button", { name: "创建数据源" });
    const dialog = createButton.closest(".ant-modal") as HTMLElement;
    fireEvent.change(within(dialog).getByLabelText("数据源名称"), {
      target: { value: "边界推送数据源" },
    });
    fireEvent.change(within(dialog).getByLabelText("端点"), {
      target: { value: "https://ingest.example.test/push" },
    });
    fireEvent.change(within(dialog).getByLabelText("sourceId"), {
      target: { value: "src-push-1" },
    });
    fireEvent.change(within(dialog).getByLabelText("限流（req/s）"), {
      target: { value: "200" },
    });
    fireEvent.change(within(dialog).getByLabelText("突发容量"), {
      target: { value: "400" },
    });
    fireEvent.change(within(dialog).getByLabelText("最大并发"), {
      target: { value: "32" },
    });
    fireEvent.change(within(dialog).getByLabelText("协议配置（JSON 对象）"), {
      target: { value: '{"format":"ndjson"}' },
    });
    fireEvent.click(createButton);

    await waitFor(() => expect(captured.some((item) => item.method === "POST" && item.url === "/api/v1/datasources")).toBe(true));
    const createCall = captured.find(
      (item) => item.method === "POST" && item.url === "/api/v1/datasources",
    );
    expect(createCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(createCall?.headers["X-Roles"]).toBe("OPERATOR");
    expect(createCall?.body).toMatchObject({
      name: "边界推送数据源",
      protocol: "SYSLOG",
      mode: "PUSH",
      endpoint: "https://ingest.example.test/push",
      sourceId: "src-push-1",
      ratePerSecond: 200,
      burst: 400,
      maxInFlight: 32,
      config: { format: "ndjson" },
    });
    expect(await screen.findByText(/数据源 边界推送数据源/)).toBeInTheDocument();
  });

  it("运营角色创建与执行任务、查看记录并重试失败记录", async () => {
    const captured: { url: string; method: string; headers: Record<string, string>; body: Record<string, unknown> }[] = [];
    const datasource = makeDatasource();
    let tasks = [makeTask()];
    const runs: Record<string, Array<Record<string, unknown>>> = {
      [TASK_ID]: [makeRun()],
    };
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname === "/api/v1/datasources" && method === "GET") {
        return json({ items: [datasource], page: 1, pageSize: 50, total: 1 });
      }
      if (url.pathname === `/api/v1/datasources/${DATASOURCE_ID}/tasks` && method === "GET") {
        return json({ items: tasks, page: 1, pageSize: 50, total: tasks.length });
      }
      if (url.pathname === `/api/v1/datasources/${DATASOURCE_ID}/tasks` && method === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        const created = makeTask({
          taskId: "task-created-001",
          name: String(body.name),
          cron: String(body.cron),
          timezone: String(body.timezone),
          batchParams: body.batchParams ?? {},
        });
        tasks = [created, ...tasks];
        runs[created.taskId] = [];
        return json(created, 201);
      }
      const runMatch = url.pathname.match(/^\/api\/v1\/tasks\/([^/]+):run$/);
      if (runMatch && method === "POST") {
        const taskId = decodeURIComponent(runMatch[1]);
        captured.push({ url: url.pathname, method, headers, body: {} });
        const created = makeRun({
          runId: `run-${taskId}-ok`,
          taskId,
          status: "SUCCEEDED",
          attempt: 1,
          eventsIngested: 5,
          summary: "拉取成功，解析 5 条记录",
          errorCode: undefined,
          errorMessage: undefined,
        });
        runs[taskId] = [created, ...(runs[taskId] ?? [])];
        return json(created);
      }
      const runsMatch = url.pathname.match(/^\/api\/v1\/tasks\/([^/]+)\/runs$/);
      if (runsMatch && method === "GET") {
        const taskId = decodeURIComponent(runsMatch[1]);
        const items = runs[taskId] ?? [];
        return json({ items, page: 1, pageSize: 50, total: items.length });
      }
      const retryMatch = url.pathname.match(/^\/api\/v1\/tasks\/([^/]+)\/runs\/([^/]+):retry$/);
      if (retryMatch && method === "POST") {
        const taskId = decodeURIComponent(retryMatch[1]);
        const runId = decodeURIComponent(retryMatch[2]);
        captured.push({ url: url.pathname, method, headers, body: {} });
        const retried = makeRun({
          runId: "run-retried-001",
          taskId,
          status: "SUCCEEDED",
          attempt: 2,
          retryOf: runId,
          eventsIngested: 3,
          summary: "重试拉取成功，解析 3 条记录",
          errorCode: undefined,
          errorMessage: undefined,
        });
        runs[taskId] = [retried, ...(runs[taskId] ?? [])];
        return json(retried);
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/datasources"], "operator");

    expect(await screen.findByRole("table", { name: "采集任务列表" })).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "执行记录列表" })).toBeInTheDocument();
    expect(screen.getByText("run-failed-001")).toBeInTheDocument();

    // 重试失败记录
    fireEvent.click(screen.getByRole("button", { name: /重\s*试/ }));
    await waitFor(() =>
      expect(captured.some((item) => item.url.endsWith("run-failed-001:retry"))).toBe(true),
    );
    expect(await screen.findByText(/重试执行 成功/)).toBeInTheDocument();
    expect(screen.getByText("run-retried-001")).toBeInTheDocument();

    // 新建采集任务
    fireEvent.click(screen.getByRole("button", { name: "新建采集任务" }));
    const createTaskButton = await screen.findByRole("button", { name: "创建采集任务" });
    const taskDialog = createTaskButton.closest(".ant-modal") as HTMLElement;
    fireEvent.change(within(taskDialog).getByLabelText("任务名称"), {
      target: { value: "每日批量拉取" },
    });
    fireEvent.change(within(taskDialog).getByLabelText("Cron（分 时 日 月 周）"), {
      target: { value: "0 2 * * *" },
    });
    fireEvent.change(within(taskDialog).getByLabelText("时区（IANA）"), {
      target: { value: "Asia/Shanghai" },
    });
    fireEvent.change(within(taskDialog).getByLabelText("批量参数（JSON 字符串映射）"), {
      target: { value: '{"since":"24h"}' },
    });
    fireEvent.click(createTaskButton);
    await waitFor(() => expect(captured.some((item) => item.url.endsWith("/tasks") && item.method === "POST")).toBe(true));
    const taskCall = captured.find(
      (item) => item.url.endsWith("/tasks") && item.method === "POST",
    );
    expect(taskCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(taskCall?.body).toMatchObject({
      name: "每日批量拉取",
      cron: "0 2 * * *",
      timezone: "Asia/Shanghai",
      batchParams: { since: "24h" },
    });

    // 立即执行新建任务（首行）
    const tasksTable = screen.getByRole("table", { name: "采集任务列表" });
    const runButtons = within(tasksTable).getAllByRole("button", { name: "立即执行" });
    fireEvent.click(runButtons[0]);
    await waitFor(() =>
      expect(captured.some((item) => item.url.includes("task-created-001:run"))).toBe(true),
    );
    expect(await screen.findByText(/任务执行成功：解析 5 条记录/)).toBeInTheDocument();
  });

  it("运营角色可加载死信队列并重放死信（#377）", async () => {
    const captured: { url: string; headers: Record<string, string> }[] = [];
    const deadLetterQueries: URLSearchParams[] = [];
    const deadLetters = [
      {
        eventId: "evt-dlq-001",
        sourceId: "src-http-1",
        sourceType: "HTTP_PULL",
        protocol: "HTTP_PULL",
        reason: "schema validation failed",
        truncated: false,
        failedAt: "2026-12-27T08:00:00Z",
        replayState: "PENDING",
        replayAttempts: 0,
      },
    ];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname === "/api/v1/ingest/dead-letters" && method === "GET") {
        deadLetterQueries.push(url.searchParams);
        return json({ items: deadLetters, count: 45 });
      }
      const replayMatch = url.pathname.match(
        /^\/api\/v1\/ingest\/dead-letters\/([^/]+):replay$/,
      );
      if (replayMatch && method === "POST") {
        const eventId = decodeURIComponent(replayMatch[1]);
        captured.push({ url: url.pathname, headers });
        return json({
          eventId,
          outcome: "emitted",
          replayed: true,
          alreadyReplayed: false,
          attempts: 1,
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/datasources"], "operator");
    await screen.findByRole("table", { name: "数据源列表" });

    fireEvent.click(screen.getByRole("button", { name: "加载死信队列" }));
    expect(await screen.findByRole("table", { name: "死信列表" })).toBeInTheDocument();
    expect(screen.getByText("evt-dlq-001")).toBeInTheDocument();
    expect(deadLetterQueries[0].get("limit")).toBe("20");
    expect(deadLetterQueries[0].get("offset")).toBe("0");

    fireEvent.change(screen.getByLabelText("死信来源 ID"), {
      target: { value: "src-http-1" },
    });
    fireEvent.click(screen.getByRole("button", { name: "查询" }));
    await waitFor(() =>
      expect(deadLetterQueries.some((query) => query.get("sourceId") === "src-http-1")).toBe(true),
    );

    await screen.findByRole("table", { name: "死信列表" });
    const dlqCard = screen.getByText("死信队列（DLQ）").closest(".ant-card") as HTMLElement;
    fireEvent.click(within(dlqCard).getByRole("button", { name: "下一页" }));
    await waitFor(() =>
      expect(deadLetterQueries.some((query) => query.get("offset") === "20")).toBe(true),
    );

    const pagedTable = await screen.findByRole("table", { name: "死信列表" });
    fireEvent.click(within(pagedTable).getByRole("button", { name: /^重\s*放$/ }));
    fireEvent.click(await screen.findByRole("button", { name: "确认重放" }));
    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].url).toBe("/api/v1/ingest/dead-letters/evt-dlq-001:replay");
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].headers["X-Roles"]).toBe("OPERATOR");
    expect(await screen.findByText(/死信重放成功：evt-dlq-001/)).toBeInTheDocument();
  });

  it("只读角色可查看死信列表但禁用重放（#377）", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/ingest/dead-letters") {
        return json({
          items: [
            {
              eventId: "evt-dlq-002",
              sourceId: "src-http-1",
              sourceType: "HTTP_PULL",
              protocol: "HTTP_PULL",
              reason: "schema validation failed",
              truncated: false,
              failedAt: "2026-12-27T08:00:00Z",
              replayState: "FAILED",
              replayAttempts: 2,
            },
          ],
          count: 1,
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/datasources"], "observer");
    await screen.findByRole("table", { name: "数据源列表" });
    fireEvent.click(screen.getByRole("button", { name: "加载死信队列" }));
    const table = await screen.findByRole("table", { name: "死信列表" });
    expect(within(table).getByRole("button", { name: /^重\s*放$/ })).toBeDisabled();
  });

  it("死信队列加载失败时展示错误提示（#377）", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/ingest/dead-letters") {
        return json({ message: "数据面不可用" }, 503);
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/datasources"], "operator");
    await screen.findByRole("table", { name: "数据源列表" });
    fireEvent.click(screen.getByRole("button", { name: "加载死信队列" }));
    expect(await screen.findByText(/死信队列加载失败/)).toBeInTheDocument();
  });

  it("只读角色可查看但禁用数据源与任务写操作", async () => {
    renderPortal(["/datasources"], "observer");

    expect(
      await screen.findByRole("heading", { level: 2, name: /数据源与采集任务/ }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "数据源列表" })).toBeInTheDocument();
    expect(screen.getByText("当前角色只读：仅可查看数据源与采集任务。")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "新建数据源" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "测试连通性" })).toBeDisabled();
    expect(screen.getByRole("button", { name: /停\s*用/ })).toBeDisabled();
    expect(await screen.findByRole("table", { name: "采集任务列表" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "新建采集任务" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "立即执行" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "加载死信队列" })).toBeEnabled();
  });
});
