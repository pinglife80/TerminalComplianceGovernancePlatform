import { fireEvent, screen, waitFor, within } from "@testing-library/react";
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

function captureRequests() {
  const captured: {
    path: string;
    search: string;
    method: string;
    headers: Record<string, string>;
    body?: Record<string, unknown>;
  }[] = [];
  vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
    const url = new URL(String(input), "http://localhost");
    const method = (init?.method ?? "GET").toUpperCase();
    captured.push({
      path: url.pathname,
      search: url.search,
      method,
      headers: (init?.headers ?? {}) as Record<string, string>,
      body: init?.body ? (JSON.parse(String(init.body)) as Record<string, unknown>) : undefined,
    });
    return fetchImpl(input, init);
  });
  return captured;
}

describe("运营报表与订阅页", () => {
  it("查询报表展示聚合指标与规则维度分页，不包含设备明细", async () => {
    const captured = captureRequests();
    renderPortal(["/reports"], "observer");
    expect(
      await screen.findByRole("heading", { level: 2, name: /运营报表与订阅/ }),
    ).toBeInTheDocument();
    expect(await screen.findByText("每日合规日报")).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("报表时区"), { target: { value: "UTC" } });
    fireEvent.click(screen.getAllByRole("button", { name: /查询报表/ })[0]);

    expect(await screen.findByText("汇总指标")).toBeInTheDocument();
    expect(screen.getAllByText("75.0%").length).toBeGreaterThan(0);
    expect(screen.getAllByText("80.0%").length).toBeGreaterThan(0);
    const rulesTable = screen.getByRole("table", { name: "合规报表规则维度" });
    expect(within(rulesTable).getByText("R-REPORT-01")).toBeInTheDocument();
    expect(within(rulesTable).queryByText("R-REPORT-21")).not.toBeInTheDocument();
    expect(screen.queryByText("FIN-***-01")).not.toBeInTheDocument();
    expect(screen.queryByText("192.0.2.23")).not.toBeInTheDocument();
    expect(document.body.textContent).not.toContain("deviceIdHash");

    const reportRequest = captured.find((item) => item.path === "/api/v1/reports/compliance");
    expect(reportRequest?.method).toBe("GET");
    expect(reportRequest?.search).toContain("timezone=UTC");
    expect(reportRequest?.search).toContain("page=1");
    expect(reportRequest?.search).toContain("pageSize=20");

    const nextButtons = screen.getAllByRole("button", { name: "下一页" });
    const enabledNext = nextButtons.find((button) => !button.hasAttribute("disabled"));
    expect(enabledNext).toBeTruthy();
    fireEvent.click(enabledNext as HTMLButtonElement);
    expect(await within(rulesTable).findByText("R-REPORT-21")).toBeInTheDocument();
    await waitFor(() =>
      expect(
        captured.some(
          (item) => item.path === "/api/v1/reports/compliance" && item.search.includes("page=2"),
        ),
      ).toBe(true),
    );
  });

  it("区域员创建订阅并手动投递，请求携带幂等键与角色头", async () => {
    const captured = captureRequests();
    renderPortal(["/reports"], "operator");
    await screen.findByRole("heading", { level: 2, name: /运营报表与订阅/ });
    expect(await screen.findByText("每日合规日报")).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("订阅名称"), { target: { value: "夜间合规日报" } });
    fireEvent.change(screen.getByLabelText("调度周期"), { target: { value: "HOURLY" } });
    fireEvent.change(screen.getByLabelText("投递通道"), { target: { value: "WEBHOOK" } });
    fireEvent.change(screen.getByLabelText("Webhook 地址"), {
      target: { value: "http://127.0.0.1:9/hook" },
    });
    fireEvent.click(screen.getByRole("button", { name: /创建订阅/ }));

    expect(await screen.findByText(/已创建订阅/)).toBeInTheDocument();
    const createRequest = captured.find(
      (item) => item.path === "/api/v1/reports/subscriptions" && item.method === "POST",
    );
    expect(createRequest?.headers["Idempotency-Key"]).toBeTruthy();
    expect(createRequest?.headers["X-Roles"]).toBe("OPERATOR");
    expect(createRequest?.body).toMatchObject({
      name: "夜间合规日报",
      schedule: "HOURLY",
      channel: "WEBHOOK",
      target: "http://127.0.0.1:9/hook",
    });

    fireEvent.click(screen.getAllByRole("button", { name: "立即投递" })[0]);
    expect(await screen.findByText(/投递成功/)).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "报表订阅投递运行记录" })).toBeInTheDocument();
    expect(screen.getByText("SUCCEEDED")).toBeInTheDocument();

    const runRequest = captured.find(
      (item) => item.method === "POST" && item.path.endsWith(":run"),
    );
    expect(runRequest?.headers["Idempotency-Key"]).toBeTruthy();
  });

  it("支持 EMAIL 与 IM 订阅通道并按通道展示目标字段", async () => {
    const captured = captureRequests();
    renderPortal(["/reports"], "operator");
    await screen.findByRole("heading", { level: 2, name: /运营报表与订阅/ });
    await screen.findByText("每日合规日报");

    fireEvent.change(screen.getByLabelText("订阅名称"), { target: { value: "邮件合规日报" } });
    fireEvent.change(screen.getByLabelText("投递通道"), { target: { value: "EMAIL" } });
    fireEvent.change(screen.getByLabelText("邮箱收件人"), {
      target: { value: "ops@example.test" },
    });
    fireEvent.click(screen.getByRole("button", { name: /创建订阅/ }));
    expect(await screen.findByText(/已创建订阅/)).toBeInTheDocument();
    const emailRequest = captured.find(
      (item) => item.path === "/api/v1/reports/subscriptions" && item.method === "POST",
    );
    expect(emailRequest?.body).toMatchObject({
      name: "邮件合规日报",
      channel: "EMAIL",
      target: "ops@example.test",
    });

    fireEvent.change(screen.getByLabelText("投递通道"), { target: { value: "IM" } });
    fireEvent.change(screen.getByLabelText("IM 地址"), {
      target: { value: "http://127.0.0.1:9/im-hook" },
    });
    expect(screen.getByLabelText("IM 地址")).toHaveValue("http://127.0.0.1:9/im-hook");
  });

  it("审计员可导出报表但不能创建订阅或手动投递", async () => {
    const captured = captureRequests();
    renderPortal(["/reports"], "auditor");
    await screen.findByRole("heading", { level: 2, name: /运营报表与订阅/ });
    expect(await screen.findByText("当前角色只读")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /创建订阅/ })).toBeDisabled();
    expect(screen.getAllByRole("button", { name: "立即投递" })[0]).toBeDisabled();

    fireEvent.change(screen.getByLabelText("导出审批编号"), {
      target: { value: "CHG-2026-010" },
    });
    fireEvent.change(screen.getByLabelText("导出用途"), {
      target: { value: "监管核查导出" },
    });
    fireEvent.click(screen.getByRole("button", { name: /导出报表/ }));

    expect(await screen.findByText("报表导出成功")).toBeInTheDocument();
    expect(screen.getByText(/TCGP-REPORT/)).toBeInTheDocument();
    expect(screen.getByText(/hmac-sha256 签名/)).toBeInTheDocument();
    const exportRequest = captured.find(
      (item) => item.path === "/api/v1/reports/export" && item.method === "POST",
    );
    expect(exportRequest?.headers["Idempotency-Key"]).toBeTruthy();
    expect(exportRequest?.headers["X-Roles"]).toBe("AUDITOR");
    expect(exportRequest?.body).toMatchObject({
      approvalId: "CHG-2026-010",
      purpose: "监管核查导出",
    });
  });

  it("只读观察员不能导出报表", async () => {
    renderPortal(["/reports"], "observer");
    await screen.findByRole("heading", { level: 2, name: /运营报表与订阅/ });
    expect(await screen.findByText("当前角色无报表导出权限")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /导出报表/ })).toBeDisabled();
  });

  it("非管理员区域对比仅展示当前区域，管理员可见同租户区域聚合", async () => {
    renderPortal(["/reports"], "operator");
    await screen.findByRole("heading", { level: 2, name: /运营报表与订阅/ });
    fireEvent.click(screen.getByRole("button", { name: "刷新区域对比" }));
    expect(await screen.findByText(/当前会话区域/)).toBeInTheDocument();
    const table = await screen.findByRole("table", { name: "区域对比聚合" });
    expect(within(table).getByText("上海园区（当前）")).toBeInTheDocument();
    expect(within(table).queryByText("苏州园区")).not.toBeInTheDocument();
  });

  it("管理员区域对比展示同租户其他区域聚合快照", async () => {
    renderPortal(["/reports"], "admin");
    await screen.findByRole("heading", { level: 2, name: /运营报表与订阅/ });
    fireEvent.click(screen.getByRole("button", { name: "刷新区域对比" }));
    expect(await screen.findByText(/同租户全区域聚合/)).toBeInTheDocument();
    const table = await screen.findByRole("table", { name: "区域对比聚合" });
    expect(within(table).getByText("上海园区（当前）")).toBeInTheDocument();
    expect(within(table).getByText("苏州园区")).toBeInTheDocument();
  });
});
