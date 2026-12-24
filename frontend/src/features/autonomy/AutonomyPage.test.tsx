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

const REGION_ID = REGIONS[0].id;
const TENANT_ID = REGIONS[0].tenantId;
const NOW = "2026-12-24T00:00:00Z";

describe("区域自治对账页", () => {
  it("运营角色只读查看对账状态与审计入口", async () => {
    renderPortal(["/autonomy"], "operator");

    expect(
      await screen.findByRole("heading", { level: 2, name: /区域自治对账/ }),
    ).toBeInTheDocument();
    expect(await screen.findByText("区域期望与实际版本一致")).toBeInTheDocument();
    expect(screen.getByText("对账状态总览")).toBeInTheDocument();
    expect(screen.getByText("当前角色只读")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "立即对账" })).toBeDisabled();
    expect(screen.getByRole("link", { name: "查看自治对账审计" })).toHaveAttribute(
      "href",
      "/audit?action=autonomy.reconcile",
    );
  });

  it("管理员触发对账并携带幂等键与审计提示", async () => {
    const captured: { headers: Record<string, string>; url: string }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname.endsWith("/autonomy/reconcile") && method === "POST") {
        captured.push({
          url: url.pathname,
          headers: (init?.headers ?? {}) as Record<string, string>,
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/autonomy"], "admin");
    await screen.findByText("区域期望与实际版本一致");
    expect(screen.queryByText("当前角色只读")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "立即对账" }));

    expect(await screen.findByText(/对账完成：状态 ONLINE/)).toBeInTheDocument();
    expect(await screen.findByText(/差异 0 条/)).toBeInTheDocument();
    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].url).toBe(`/api/v1/regions/${REGION_ID}/autonomy/reconcile`);
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].headers["X-Roles"]).toBe("ADMIN");
  });

  it("展示版本差异与待确认冲突并可人工确认", async () => {
    const captured: { url: string; headers: Record<string, string> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === `/api/v1/regions/${REGION_ID}/autonomy/status` && method === "GET") {
        return json({
          tenantId: TENANT_ID,
          regionId: REGION_ID,
          state: "OUT_OF_SYNC",
          cachedVersion: 6,
          bufferedEvents: 3,
          report: {
            tenantId: TENANT_ID,
            regionId: REGION_ID,
            state: "OUT_OF_SYNC",
            desiredVersion: 7,
            actualVersion: 6,
            cachedVersion: 6,
            inSync: false,
            consecutiveFailures: 3,
            offlineSince: "2026-12-23T22:00:00Z",
            offlineDuration: 180_000_000_000,
            reconciledAt: NOW,
            alertRaised: true,
            diffs: [
              {
                ruleId: "R-MISSING-1",
                kind: "MISSING",
                desiredVersion: 7,
                desiredChecksum: "c".repeat(64),
                requiresManualConfirm: false,
              },
              {
                ruleId: "R-CONFLICT-1",
                kind: "CONFLICT",
                desiredVersion: 7,
                desiredChecksum: "d".repeat(64),
                actualVersion: 8,
                actualChecksum: "e".repeat(64),
                requiresManualConfirm: true,
              },
            ],
          },
          pendingConflicts: [
            {
              diff: {
                ruleId: "R-CONFLICT-1",
                kind: "CONFLICT",
                desiredVersion: 7,
                actualVersion: 8,
                requiresManualConfirm: true,
              },
              status: "PENDING",
            },
          ],
        });
      }
      if (
        url.pathname === `/api/v1/regions/${REGION_ID}/autonomy/conflicts/R-CONFLICT-1:confirm` &&
        method === "POST"
      ) {
        captured.push({
          url: url.pathname,
          headers: (init?.headers ?? {}) as Record<string, string>,
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/autonomy"], "admin");

    expect(await screen.findByText("存在版本差异，需要处理")).toBeInTheDocument();
    expect(screen.getByRole("table", { name: "区域自治对账差异" })).toBeInTheDocument();
    expect(screen.getByText("R-MISSING-1")).toBeInTheDocument();
    expect(screen.getByText("已触发（RECONCILE_FAILED）")).toBeInTheDocument();
    expect(screen.getByText("3（阈值 3）")).toBeInTheDocument();
    expect(screen.getByText("3.0 分钟")).toBeInTheDocument();
    expect(screen.getByText(/3 条/)).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "区域自治待确认冲突" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "人工确认" }));
    fireEvent.click(await screen.findByRole("button", { name: "确认冲突" }));

    expect(await screen.findByText(/已由 .* 人工确认/)).toBeInTheDocument();
    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].url).toBe(
      `/api/v1/regions/${REGION_ID}/autonomy/conflicts/R-CONFLICT-1:confirm`,
    );
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
  });

  it("可导出差异 CSV 并展示差异行数", async () => {
    const captured: { url: string; headers: Record<string, string> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === `/api/v1/regions/${REGION_ID}/autonomy/diff`) {
        captured.push({
          url: url.pathname,
          headers: (init?.headers ?? {}) as Record<string, string>,
        });
        return new Response(
          "tenantId,regionId,state,desiredVersion,actualVersion,ruleId,kind,desiredRuleVersion,actualRuleVersion,requiresManualConfirm\n" +
            `${TENANT_ID},${REGION_ID},OUT_OF_SYNC,7,6,R-1,DIVERGED,7,6,false\n`,
          {
            status: 200,
            headers: { "Content-Type": "text/csv; charset=utf-8" },
          },
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/autonomy"], "auditor");
    await screen.findByText("区域期望与实际版本一致");
    const exportButton = screen.getByRole("button", { name: "导出差异 CSV" });
    expect(exportButton).toBeEnabled();
    fireEvent.click(exportButton);

    expect(
      await screen.findByText(/差异 CSV 已导出：1 条差异行，导出行为已写入审计/),
    ).toBeInTheDocument();
    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].url).toBe(`/api/v1/regions/${REGION_ID}/autonomy/diff`);
    expect(captured[0].headers.Accept).toBe("text/csv");
  });

  it.each([
    [403, "越域或无权限（403）"],
    [503, "自治对账服务暂不可用（503）"],
    [504, "自治对账请求超时（504）"],
    [404, "自治对账未启用（404）"],
  ])("对账操作返回 %s 时展示对应提示", async (status, expected) => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname.endsWith("/autonomy/reconcile")) {
        return json(
          {
            code: "DEP_503",
            message: "区域自治依赖不可用",
            details: [],
            traceId: "trace-autonomy-error",
            retryable: status === 503 || status === 504,
          },
          status,
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/autonomy"], "admin");
    await screen.findByText("区域期望与实际版本一致");
    fireEvent.click(screen.getByRole("button", { name: "立即对账" }));

    expect(await screen.findByText(expected)).toBeInTheDocument();
    if (status === 403) {
      expect(screen.getByRole("link", { name: "查看访问拒绝审计" })).toHaveAttribute(
        "href",
        "/audit?action=access",
      );
    }
  });

  it("状态接口返回 403 时展示无权限状态", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname.endsWith("/autonomy/status")) {
        return json(
          {
            code: "AUTHZ_403",
            message: "跨区域自治对账状态查询被拒绝",
            details: [],
            traceId: "trace-autonomy-403",
            retryable: false,
          },
          403,
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/autonomy"], "admin");
    expect(await screen.findByText("无权限访问区域自治对账")).toBeInTheDocument();
  });
});
