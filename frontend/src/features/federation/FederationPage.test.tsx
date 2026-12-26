import { fireEvent, screen, waitFor } from "@testing-library/react";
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

describe("区域态势与联邦聚合页", () => {
  it("展示聚合结果且不包含设备明细，请求携带过滤条件与幂等键", async () => {
    const captured: { url: string; headers: Record<string, string>; body: Record<string, unknown> }[] =
      [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname.endsWith("/query") && method === "POST") {
        const headers = (init?.headers ?? {}) as Record<string, string>;
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, headers, body });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/federation"], "operator");
    expect(
      await screen.findByRole("heading", { level: 2, name: /区域态势与联邦聚合/ }),
    ).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("检测结论"), { target: { value: "FAIL" } });
    fireEvent.change(screen.getByLabelText("规则 ID"), { target: { value: "R-DEMO-001" } });
    fireEvent.change(screen.getByLabelText("起始时间"), {
      target: { value: "2026-12-01T00:00:00Z" },
    });
    fireEvent.click(screen.getByRole("button", { name: "查询聚合结果" }));

    expect(await screen.findByText("仅返回聚合结果")).toBeInTheDocument();
    expect(screen.getByText("聚合总览")).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "联邦查询风险级别聚合" })).toBeInTheDocument();
    expect(screen.getByRole("table", { name: "联邦查询规则聚合" })).toBeInTheDocument();
    expect(screen.getByText("R-DEMO-001")).toBeInTheDocument();
    expect(screen.queryByText("FIN-***-01")).not.toBeInTheDocument();
    expect(screen.queryByText("192.0.2.23")).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "查看本次联邦查询审计" })).toHaveAttribute(
      "href",
      `/audit?action=federation.query&resource=${encodeURIComponent(`region:${REGIONS[0].id}`)}`,
    );

    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].url).toBe(`/api/v1/regions/${REGIONS[0].id}/query`);
    expect(captured[0].body).toEqual({
      verdict: "FAIL",
      ruleId: "R-DEMO-001",
      startTime: "2026-12-01T00:00:00Z",
    });
    expect(captured[0].headers["X-Tenant-Id"]).toBe(REGIONS[0].tenantId);
    expect(captured[0].headers["X-Region-Id"]).toBe(REGIONS[0].id);
    expect(captured[0].headers["X-Roles"]).toBe("OPERATOR");
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
  });

  it("设备级下钻仅请求并展示脱敏字段且写审计", async () => {
    const captured: { url: string; body: Record<string, unknown> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname.endsWith("/devices") && method === "POST") {
        captured.push({
          url: url.pathname,
          body: JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>,
        });
        return json({
          items: [
            {
              deviceIdHash: "a".repeat(64),
              hostnameMasked: "fi***01",
              ipMasked: "192.0.***.***",
              macMasked: "00:00:5e:**:**:**",
              deviceGroup: "office",
              status: "ACTIVE",
              riskLevel: "HIGH",
              latestVerdict: "FAIL",
            },
          ],
          page: 1,
          pageSize: 20,
          total: 1,
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/federation"], "operator");
    await screen.findByRole("heading", { level: 2, name: /区域态势与联邦聚合/ });

    fireEvent.click(screen.getByRole("button", { name: "下钻脱敏设备" }));

    expect(await screen.findByText("设备级脱敏下钻（中心不落明细）")).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "联邦设备级脱敏下钻结果" })).toBeInTheDocument();
    expect(screen.getAllByText("fi***01").length).toBeGreaterThan(0);
    expect(screen.getAllByText("192.0.***.***").length).toBeGreaterThan(0);
    expect(screen.getByRole("link", { name: "查看本次下钻审计" })).toHaveAttribute(
      "href",
      `/audit?action=federation.devices&resource=${encodeURIComponent(`region:${REGIONS[0].id}`)}`,
    );
    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].url).toBe(`/api/v1/regions/${REGIONS[0].id}/devices`);
    expect(captured[0].body).toMatchObject({
      pageSize: 20,
      fields: expect.arrayContaining(["deviceIdHash", "hostnameMasked", "ipMasked", "macMasked"]),
    });
    expect(JSON.stringify(captured[0].body)).not.toContain('"ip"');
    expect(JSON.stringify(captured[0].body)).not.toContain('"password"');
  });

  it("选择其他区域触发 403 越域拒绝并提示 DENY 审计", async () => {
    const capturedPaths: string[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname.endsWith("/query")) {
        capturedPaths.push(url.pathname);
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/federation"], "operator");
    await screen.findByRole("heading", { level: 2, name: /区域态势与联邦聚合/ });

    fireEvent.change(screen.getByLabelText("联邦查询目标区域"), {
      target: { value: REGIONS[1].id },
    });
    fireEvent.click(screen.getByRole("button", { name: "查询聚合结果" }));

    expect(await screen.findByText("越域或无权限（403）")).toBeInTheDocument();
    expect(screen.getByText(/控制面已写入 DENY 审计/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "查看访问拒绝审计" })).toHaveAttribute(
      "href",
      "/audit?action=access",
    );
    expect(capturedPaths).toEqual([`/api/v1/regions/${REGIONS[1].id}/query`]);
    expect(screen.queryByText("仅返回聚合结果")).not.toBeInTheDocument();
  });

  it.each([
    [504, "联邦查询超时（504）"],
    [503, "区域依赖不可用（503）"],
    [422, "查询参数校验失败（422）"],
  ])("查询返回 %s 时展示对应错误提示，不展示聚合结果", async (status, expected) => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname.endsWith("/query")) {
        return json(
          {
            code: status === 422 ? "VAL_422" : "DEP_503",
            message: "区域依赖不可用",
            details: [],
            traceId: "trace-federation-error",
            retryable: status === 503,
          },
          status,
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/federation"], "operator");
    await screen.findByRole("heading", { level: 2, name: /区域态势与联邦聚合/ });
    fireEvent.click(screen.getByRole("button", { name: "查询聚合结果" }));

    expect(await screen.findByText(expected)).toBeInTheDocument();
    expect(screen.queryByRole("table", { name: "联邦查询规则聚合" })).not.toBeInTheDocument();
  });
});
