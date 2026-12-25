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

describe("名单管理页", () => {
  it("展示名单与脱敏条目，不返回或展示 L3 明文", async () => {
    renderPortal(["/lists"], "operator");

    expect(await screen.findByRole("heading", { level: 2, name: /名单管理/ })).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "名单列表" })).toBeInTheDocument();
    expect(screen.getAllByText("未授权 USB 设备名单").length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "条目与导入" }));
    expect(
      await screen.findByRole("table", { name: "名单条目（脱敏与 HMAC 索引）" }),
    ).toBeInTheDocument();
    expect(screen.getByText("已脱敏占位")).toBeInTheDocument();
    expect(screen.getByText(/^HMAC /)).toBeInTheDocument();
    expect(screen.queryByText("203.0.113.9")).not.toBeInTheDocument();
  });

  it("运营角色可新建名单并携带目标区域与幂等键", async () => {
    const captured: { headers: Record<string, string>; body: Record<string, unknown> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/lists" && method === "POST") {
        const headers = (init?.headers ?? {}) as Record<string, string>;
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ headers, body });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/lists"], "operator");
    await screen.findByRole("table", { name: "名单列表" });

    fireEvent.click(screen.getByRole("button", { name: "新建名单" }));
    await screen.findByRole("dialog");
    fireEvent.change(screen.getByLabelText("名单名称"), {
      target: { value: "未授权 USB 流量名单" },
    });
    fireEvent.click(screen.getByRole("button", { name: "创建名单" }));

    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].body).toMatchObject({
      name: "未授权 USB 流量名单",
      matchType: "EXACT",
      targetRegions: [REGIONS[0].id],
    });
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].headers["X-Roles"]).toBe("OPERATOR");
    expect(await screen.findByText(/已创建，目标区域 1 个/)).toBeInTheDocument();
  });

  it("批量导入展示逐行错误回执且不回显明文", async () => {
    const captured: { body: Record<string, unknown> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/lists/lst-demo-001/entries:import") {
        captured.push({ body: JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown> });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/lists"], "operator");
    await screen.findByRole("table", { name: "名单列表" });
    fireEvent.click(screen.getByRole("button", { name: "条目与导入" }));
    await screen.findByRole("table", { name: "名单条目（脱敏与 HMAC 索引）" });

    fireEvent.click(screen.getByRole("button", { name: "批量导入" }));
    fireEvent.click(screen.getByRole("button", { name: "开始导入" }));

    expect(await screen.findByText(/导入回执 imp-demo-001/)).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "导入错误回执" })).toBeInTheDocument();
    expect(screen.getByText("匹配值格式非法（不返回明文）")).toBeInTheDocument();
    expect(screen.getAllByText(/失败 1/).length).toBeGreaterThan(0);
    expect(captured).toHaveLength(1);
    expect(captured[0].body).toMatchObject({ format: "CSV", mode: "CREATE" });
  });

  it("导入返回 422 时在弹窗内展示校验失败提示", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/lists/lst-demo-001/entries:import") {
        return json(
          {
            code: "VAL_422",
            message: "导入内容列非法",
            details: [{ field: "content", reason: "缺少 value 列" }],
            traceId: "trace-val-422",
            retryable: false,
          },
          422,
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/lists"], "operator");
    await screen.findByRole("table", { name: "名单列表" });
    fireEvent.click(screen.getByRole("button", { name: "条目与导入" }));
    await screen.findByRole("table", { name: "名单条目（脱敏与 HMAC 索引）" });

    fireEvent.click(screen.getByRole("button", { name: "批量导入" }));
    fireEvent.click(screen.getByRole("button", { name: "开始导入" }));

    expect(await screen.findByText(/参数或内容校验失败（422）/)).toBeInTheDocument();
    expect(screen.queryByText(/导入回执/)).not.toBeInTheDocument();
  });

  it("解封校验必填项并记录幂等与原因（不写明文）", async () => {
    const captured: { headers: Record<string, string>; body: Record<string, unknown> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/lists/lst-demo-001/entries:unblock") {
        const headers = (init?.headers ?? {}) as Record<string, string>;
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ headers, body });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/lists"], "operator");
    await screen.findByRole("table", { name: "名单列表" });
    fireEvent.click(screen.getByRole("button", { name: "条目与导入" }));
    await screen.findByRole("table", { name: "名单条目（脱敏与 HMAC 索引）" });

    fireEvent.click(screen.getByRole("button", { name: "按条目/值解封" }));
    fireEvent.click(screen.getByRole("button", { name: "确认解封" }));
    expect(
      await screen.findByText("entryId 与 value 至少填写一个；优先按 entryId 解封。"),
    ).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("解封条目 ID"), {
      target: { value: "ent-demo-001" },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认解封" }));
    expect(await screen.findByText(/请填写解封原因/)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("解封原因"), {
      target: { value: "误报复核确认解封" },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认解封" }));

    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].body).toEqual({
      entryId: "ent-demo-001",
      reason: "误报复核确认解封",
    });
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(await screen.findByText(/解封完成/)).toBeInTheDocument();
    expect(await screen.findByText(/影响区域副本 1 个/)).toBeInTheDocument();
  });

  it("运营角色可批量撤销条目并携带幂等键与原因", async () => {
    const captured: { headers: Record<string, string>; body: Record<string, unknown> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/lists/lst-demo-001/entries:revoke") {
        const headers = (init?.headers ?? {}) as Record<string, string>;
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ headers, body });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/lists"], "operator");
    await screen.findByRole("table", { name: "名单列表" });
    fireEvent.click(screen.getByRole("button", { name: "条目与导入" }));
    await screen.findByRole("table", { name: "名单条目（脱敏与 HMAC 索引）" });

    fireEvent.click(screen.getByRole("button", { name: "批量撤销" }));
    fireEvent.click(screen.getByRole("button", { name: "确认撤销" }));
    expect(
      await screen.findByText("请选择撤销全部 ACTIVE 条目，或填写至少一个条目 ID。"),
    ).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("批量撤销条目 ID"), {
      target: { value: "ent-demo-001\nent-demo-002" },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认撤销" }));
    expect(await screen.findByText(/请填写撤销原因/)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("批量撤销原因"), {
      target: { value: "应急事件批量撤销" },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认撤销" }));

    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].body).toEqual({
      entryIds: ["ent-demo-001", "ent-demo-002"],
      reason: "应急事件批量撤销",
    });
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].headers["X-Roles"]).toBe("OPERATOR");
    expect(await screen.findByText(/批量撤销完成：模式 IDS/)).toBeInTheDocument();
  });

  it("DEK 轮换与到期回收二次确认后展示结果", async () => {
    renderPortal(["/lists"], "operator");
    await screen.findByRole("table", { name: "名单列表" });
    fireEvent.click(screen.getByRole("button", { name: "条目与导入" }));
    await screen.findByRole("table", { name: "名单条目（脱敏与 HMAC 索引）" });

    fireEvent.click(screen.getByRole("button", { name: "轮换 DEK" }));
    fireEvent.click(await screen.findByRole("button", { name: "确认轮换" }));
    expect(await screen.findByText(/DEK 已轮换到 v2/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "到期回收" }));
    fireEvent.click(await screen.findByRole("button", { name: "确认回收" }));
    expect(await screen.findByText(/过期条目 2 条，过期名单 1 个/)).toBeInTheDocument();
  });

  it("只读角色可查看名单但禁用全部写操作", async () => {
    renderPortal(["/lists"], "auditor");
    await screen.findByRole("table", { name: "名单列表" });

    expect(screen.getByText("当前角色只读")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "新建名单" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "到期回收" })).toBeDisabled();

    fireEvent.click(screen.getByRole("button", { name: "条目与导入" }));
    await screen.findByRole("table", { name: "名单条目（脱敏与 HMAC 索引）" });
    expect(screen.getByRole("button", { name: "批量导入" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "按条目/值解封" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "批量撤销" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "轮换 DEK" })).toBeDisabled();
    const unblockButtons = screen.getAllByRole("button", { name: /^解\s*封$/ });
    expect(unblockButtons.length).toBeGreaterThan(0);
    for (const button of unblockButtons) {
      expect(button).toBeDisabled();
    }
  });

  it("导出脱敏 CSV 携带角色头并展示审计提示", async () => {
    const captured: { headers: Record<string, string>; url: string }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/lists/lst-demo-001/export") {
        captured.push({ headers: (init?.headers ?? {}) as Record<string, string>, url: url.pathname });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/lists"], "operator");
    await screen.findByRole("table", { name: "名单列表" });
    fireEvent.click(screen.getByRole("button", { name: "条目与导入" }));
    await screen.findByRole("table", { name: "名单条目（脱敏与 HMAC 索引）" });

    fireEvent.click(screen.getByRole("button", { name: "导出 CSV（脱敏）" }));

    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].url).toBe("/api/v1/lists/lst-demo-001/export");
    expect(captured[0].headers["X-Roles"]).toBe("OPERATOR");
    expect(await screen.findByText(/已导出脱敏 CSV/)).toBeInTheDocument();
  });

  it("名单接口返回 403 时展示无权限状态", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/lists") {
        return json(
          {
            code: "AUTHZ_403",
            message: "无权限访问名单",
            details: [],
            traceId: "trace-authz-403",
            retryable: false,
          },
          403,
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/lists"], "operator");
    expect(await screen.findByText("无权限访问名单管理")).toBeInTheDocument();
  });
});
