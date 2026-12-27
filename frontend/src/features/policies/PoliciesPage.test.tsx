import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(defaultFetch);
});

describe("策略管理页", () => {
  it("只读角色展示策略列表、冲突语义与区域绑定并禁用写操作", async () => {
    renderPortal(["/policies"], "auditor");

    expect(await screen.findByRole("heading", { level: 2, name: /策略管理/ })).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "策略列表" })).toBeInTheDocument();
    expect(screen.getAllByText("办公区 USB 隔离策略").length).toBeGreaterThan(0);
    expect(screen.getByText("当前角色只读")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "新建策略" })).toBeDisabled();

    fireEvent.click(screen.getByRole("button", { name: "查看/编辑" }));
    expect(await screen.findByText(/策略详情：办公区 USB 隔离策略/)).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "策略区域与设备组绑定" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "编辑策略" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "禁用策略" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "添加绑定" })).toBeDisabled();
  });

  it("管理员创建策略、添加绑定并禁用策略", async () => {
    const captured: {
      url: string;
      method: string;
      body: Record<string, unknown>;
      headers: Record<string, string>;
    }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (
        (url.pathname === "/api/v1/policies" && method === "POST") ||
        url.pathname.endsWith("/bindings") ||
        method === "PUT"
      ) {
        captured.push({
          url: url.pathname,
          method,
          body: JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>,
          headers: (init?.headers ?? {}) as Record<string, string>,
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/policies"], "admin");
    await screen.findByRole("table", { name: "策略列表" });

    fireEvent.click(screen.getByRole("button", { name: "新建策略" }));
    await screen.findByLabelText("策略名称");
    fireEvent.change(screen.getByLabelText("策略名称"), {
      target: { value: "财务部阻断策略" },
    });
    fireEvent.change(screen.getByLabelText("优先级"), { target: { value: "20" } });
    fireEvent.change(screen.getByLabelText("动作类型"), { target: { value: "BLOCK" } });
    fireEvent.change(screen.getByLabelText("动作目标"), { target: { value: "device" } });
    fireEvent.change(screen.getByLabelText("匹配规则 ID"), {
      target: { value: "R-DEMO-001, R-USB-001" },
    });
    fireEvent.click(screen.getByRole("checkbox", { name: "高风险（HIGH）" }));
    fireEvent.click(screen.getByRole("button", { name: "创建策略" }));

    await waitFor(() => expect(captured.filter((item) => item.method === "POST")).toHaveLength(1));
    const createCall = captured.find((item) => item.method === "POST" && item.url === "/api/v1/policies");
    expect(createCall?.body).toMatchObject({
      name: "财务部阻断策略",
      priority: 20,
      actionType: "BLOCK",
      actionTarget: "device",
      matchRuleIds: ["R-DEMO-001", "R-USB-001"],
      matchRiskLevels: ["HIGH"],
      status: "ACTIVE",
    });
    expect(createCall?.headers["X-Roles"]).toBe("ADMIN");
    expect(createCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(await screen.findByText(/已创建，版本 v1/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "添加绑定" }));
    await screen.findByLabelText("设备组");
    fireEvent.change(screen.getByLabelText("设备组"), { target: { value: "office" } });
    fireEvent.change(screen.getByLabelText("生效开始时间"), {
      target: { value: "2026-12-24T00:00:00Z" },
    });
    fireEvent.click(screen.getByRole("button", { name: "保存绑定" }));
    await waitFor(() =>
      expect(captured.filter((item) => item.url.endsWith("/bindings"))).toHaveLength(1),
    );
    const bindingCall = captured.find((item) => item.url.endsWith("/bindings"));
    expect(bindingCall?.body).toMatchObject({
      deviceGroup: "office",
      effectiveFrom: "2026-12-24T00:00:00Z",
    });
    expect(await screen.findByText(/已绑定设备组 office/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "禁用策略" }));
    await waitFor(() =>
      expect(captured.filter((item) => item.method === "PUT")).toHaveLength(1),
    );
    const updateCall = captured.find((item) => item.method === "PUT");
    expect(updateCall?.body.status).toBe("DISABLED");
    expect(await screen.findByText(/已禁用（v/)).toBeInTheDocument();
  });

  it("管理员可查看策略版本、回滚、对账并配置灰度发布模式", async () => {
    const captured: {
      url: string;
      method: string;
      body: Record<string, unknown>;
    }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (method === "PUT" || url.pathname.endsWith("/rollback")) {
        captured.push({
          url: url.pathname,
          method,
          body: JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>,
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/policies"], "admin");
    await screen.findByRole("table", { name: "策略列表" });
    expect(await screen.findByRole("table", { name: "策略区域对账列表" })).toBeInTheDocument();
    expect(screen.getByText("一致")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "查看/编辑" }));
    expect(await screen.findByRole("table", { name: "策略版本历史" })).toBeInTheDocument();
    const rollbackButtons = screen.getAllByRole("button", { name: "回滚到此版本" });
    expect(rollbackButtons).toHaveLength(2);
    expect(rollbackButtons[0]).toBeDisabled();
    fireEvent.click(rollbackButtons[1]);
    fireEvent.change(await screen.findByLabelText("操作原因"), {
      target: { value: "E2E 策略回滚" },
    });
    fireEvent.click(await screen.findByRole("button", { name: /确认回滚/ }));

    await waitFor(() => expect(captured.filter((item) => item.method === "POST")).toHaveLength(1));
    const rollbackCall = captured.find((item) => item.method === "POST");
    expect(rollbackCall?.url).toBe("/api/v1/policies/pol-demo-001/rollback");
    expect(rollbackCall?.body).toMatchObject({ version: 1 });
    expect(await screen.findByText(/已回滚到 v1/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "编辑策略" }));
    await screen.findByLabelText("发布模式");
    fireEvent.change(screen.getByLabelText("发布模式"), { target: { value: "CANARY" } });
    fireEvent.change(screen.getByLabelText("灰度比例"), { target: { value: "30" } });
    fireEvent.click(screen.getByRole("button", { name: "保存策略" }));

    await waitFor(() => expect(captured.filter((item) => item.method === "PUT")).toHaveLength(1));
    const updateCall = captured.find((item) => item.method === "PUT");
    expect(updateCall?.body).toMatchObject({ rolloutMode: "CANARY", canaryPercent: 30 });
  });
});
