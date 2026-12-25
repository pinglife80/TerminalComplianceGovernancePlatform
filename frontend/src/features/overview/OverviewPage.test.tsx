import { screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}
const fetchImpl = defaultFetch;

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(fetchImpl);
});

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("态势总览页", () => {
  it("聚合四项 KPI、区域/设备类型分布、合规趋势与实时告警流", async () => {
    const captured: { path: string; search: string; method: string }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname.startsWith("/api/v1/")) {
        captured.push({ path: url.pathname, search: url.search, method });
      }
      return fetchImpl(input, init);
    });

    renderPortal(["/overview"], "admin");

    expect(
      await screen.findByRole("heading", { level: 2, name: /态势总览/ }),
    ).toBeInTheDocument();
    expect((await screen.findAllByText("75.0%")).length).toBeGreaterThan(0);
    expect(await screen.findByText("3 台")).toBeInTheDocument();
    expect(screen.getAllByText("1 条").length).toBeGreaterThan(0);
    expect(screen.getAllByText("80.0%").length).toBeGreaterThan(0);

    const regionTable = await screen.findByRole("table", { name: "区域地理分布" });
    expect(within(regionTable).getByText("上海园区")).toBeInTheDocument();
    expect(within(regionTable).getByText("苏州园区")).toBeInTheDocument();

    const deviceTypeTable = screen.getByRole("table", { name: "设备类型分布" });
    expect(within(deviceTypeTable).getByText("工作站")).toBeInTheDocument();
    expect(within(deviceTypeTable).getByText("服务器")).toBeInTheDocument();
    expect(within(deviceTypeTable).getByText("IoT 终端")).toBeInTheDocument();

    const trendTable = await screen.findByRole("table", { name: "合规率趋势" });
    await waitFor(() =>
      expect(within(trendTable).getAllByRole("row").length).toBeGreaterThan(7),
    );

    const alertTable = screen.getByRole("table", { name: "实时告警流" });
    expect(within(alertTable).getByText("通知渠道投递失败")).toBeInTheDocument();

    expect(screen.queryByText("FIN-***-01")).not.toBeInTheDocument();
    expect(screen.queryByText("192.0.***.23")).not.toBeInTheDocument();
    expect(document.body.textContent).not.toContain("deviceIdHash");

    expect(
      captured.some(
        (item) => item.path === "/api/v1/reports/compliance" && item.search.includes("timezone="),
      ),
    ).toBe(true);
    expect(captured.some((item) => item.path === "/api/v1/reports/regions")).toBe(true);
    expect(
      captured.some(
        (item) => item.path === "/api/v1/devices" && item.search.includes("status=ONLINE"),
      ),
    ).toBe(true);
    expect(captured.some((item) => item.path === "/api/v1/alerts")).toBe(true);
  });

  it("区域快照失败时展示部分失败提示并保留其它态势模块", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/reports/regions") {
        return json(
          {
            code: "DEP_503",
            message: "区域对比不可用",
            details: [],
            traceId: "trace-overview-partial",
            retryable: true,
          },
          503,
        );
      }
      return fetchImpl(input, init);
    });

    renderPortal(["/overview"], "admin");

    expect(await screen.findByText("部分态势模块加载失败")).toBeInTheDocument();
    expect(screen.getAllByText("75.0%").length).toBeGreaterThan(0);
    expect(await screen.findByRole("table", { name: "设备类型分布" })).toBeInTheDocument();
  });
});
