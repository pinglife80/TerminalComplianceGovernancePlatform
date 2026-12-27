import { afterEach, describe, expect, it, vi } from "vitest";
import { listDevices } from "../api/bffClient";
import {
  buildTraceHeaders,
  configureRum,
  configureRumContext,
  currentTraceId,
  getRumEvents,
  initRum,
  normalizeRoute,
  recordApiEvent,
  recordWebVital,
  reportFrontendError,
  resetRum,
  sanitizeForRum,
  trackPageView,
} from "./rum";

afterEach(() => {
  resetRum();
  vi.restoreAllMocks();
});

describe("前端 RUM 与链路追踪（STD-FE-001 §11）", () => {
  it("生成符合 W3C 格式的 traceparent 与 X-Trace-Id", () => {
    const headers = buildTraceHeaders();
    expect(headers["X-Trace-Id"]).toMatch(/^[0-9a-f]{32}$/);
    expect(headers.traceparent).toMatch(
      new RegExp(`^00-${headers["X-Trace-Id"]}-[0-9a-f]{16}-01$`),
    );
    expect(currentTraceId()).toBe(headers["X-Trace-Id"]);
  });

  it("页面路径归一化去除查询参数与资源 ID", () => {
    expect(normalizeRoute("/devices/11111111-1111-4111-8111-111111111111?token=secret")).toBe(
      "/devices/:id",
    );
    expect(normalizeRoute("/alerts")).toBe("/alerts");
    expect(normalizeRoute("/")).toBe("/");
  });

  it("页面切换与 Web Vitals 记录到脱敏缓冲", () => {
    configureRumContext({ tenantId: "tenant-1", regionId: "region-1" });
    trackPageView("/devices?keyword=host-secret");
    recordWebVital("lcp", 1234.567);
    recordApiEvent({
      route: "/api/v1/devices",
      method: "get",
      status: 200,
      durationMs: 42.6,
    });
    const events = getRumEvents();
    expect(events[0]).toMatchObject({
      kind: "page_view",
      route: "/devices",
      tenantId: "tenant-1",
      regionId: "region-1",
    });
    expect(events[1]).toMatchObject({ kind: "web_vital", name: "lcp", value: 1234.567 });
    expect(events[2]).toMatchObject({
      kind: "api",
      name: "/api/v1/devices",
      method: "GET",
      status: 200,
      durationMs: 43,
    });
  });

  it("错误信息与 RUM 字段脱敏，不包含 L3、URL 或长哈希", () => {
    expect(
      sanitizeForRum(
        "请求失败 https://gateway.internal/api?token=abc 10.0.0.23 aa:bb:cc:dd:ee:ff user@example.com " +
          "a".repeat(64),
      ),
    ).toBe("请求失败 [url] [ip] [mac] [email] [hash]");
    configureRumContext({ tenantId: "t1", regionId: "r1" });
    trackPageView("/devices");
    const traceId = reportFrontendError(
      new Error("连接 192.168.1.9 失败 https://internal/stack\n    at secret.ts:1"),
      "unit",
    );
    const errorEvent = getRumEvents().find((event) => event.kind === "error");
    expect(errorEvent).toMatchObject({
      kind: "error",
      name: "unit:Error",
      message: "连接 [ip] 失败 [url]",
      traceId,
      tenantId: "t1",
      regionId: "r1",
      route: "/devices",
    });
    expect(JSON.stringify(errorEvent)).not.toContain("secret.ts");
    expect(JSON.stringify(errorEvent)).not.toContain("192.168");
  });

  it("BFF 请求自动附加 trace 头并记录 API RUM 指标", async () => {
    configureRumContext({ tenantId: "tenant-9", regionId: "region-9" });
    configureRum({ release: "test-release" });
    const fetchMock = vi.mocked(globalThis.fetch);
    const defaultFetch = fetchMock.getMockImplementation();
    if (!defaultFetch) {
      throw new Error("缺少默认 fetch 测试桩");
    }
    fetchMock.mockImplementation(async (input, init) => {
      return defaultFetch(input, init);
    });

    await listDevices({
      tenantId: "tenant-9",
      regionId: "region-9",
      role: "operator",
      page: 1,
      pageSize: 20,
    });

    const [url, init] = fetchMock.mock.calls[fetchMock.mock.calls.length - 1];
    expect(String(url)).toContain("/api/v1/devices");
    const headers = (init?.headers ?? {}) as Record<string, string>;
    expect(headers["X-Trace-Id"]).toMatch(/^[0-9a-f]{32}$/);
    expect(headers.traceparent).toContain(headers["X-Trace-Id"]);
    expect(headers["X-Tenant-Id"]).toBeTruthy();

    const apiEvent = getRumEvents().find((event) => event.kind === "api");
    expect(apiEvent).toMatchObject({
      name: "/api/v1/devices",
      method: "GET",
      status: 200,
      tenantId: "tenant-9",
      regionId: "region-9",
      release: "test-release",
    });
    expect(apiEvent?.durationMs).toBeGreaterThanOrEqual(0);
  });

  it("全局异常监听记录带 traceId 的脱敏错误事件", () => {
    initRum({ release: "r1" });
    trackPageView("/overview");
    configureRumContext({ tenantId: "t2", regionId: "r2" });
    window.dispatchEvent(
      new ErrorEvent("error", {
        message: "failure 10.2.3.4",
        error: new Error("failure 10.2.3.4"),
      }),
    );
    const errorEvent = getRumEvents().find((event) => event.kind === "error");
    expect(errorEvent?.name).toBe("window.error:Error");
    expect(errorEvent?.message).toBe("failure [ip]");
    expect(errorEvent?.traceId).toBeTruthy();
  });
});
