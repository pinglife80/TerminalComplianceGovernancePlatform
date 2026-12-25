import { fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}

const ALERT_ID = "alert-notif-001";

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(defaultFetch);
});

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("告警中心页", () => {
  it("展示告警列表、通知失败告警与事件时间线，并完成 ACK 生命周期操作", async () => {
    const captured: { url: string; headers: Record<string, string>; body: unknown }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === `/api/v1/alerts/${ALERT_ID}:ack` && method === "POST") {
        const headers = (init?.headers ?? {}) as Record<string, string>;
        const body = JSON.parse(String(init?.body ?? "{}")) as { note?: string };
        captured.push({ url: url.pathname, headers, body });
        const base = (await (await defaultFetch("/api/v1/alerts", init)).json()) as {
          items: Array<Record<string, unknown>>;
        };
        const alert = { ...base.items[0] };
        return json({
          ...alert,
          state: "ACKNOWLEDGED",
          version: 2,
          acknowledgedBy: "portal-demo",
          acknowledgedAt: new Date().toISOString(),
          events: [
            ...((alert.events as unknown[]) ?? []),
            {
              eventId: "evt-ack-test",
              type: "ACKNOWLEDGED",
              fromState: "NEW",
              toState: "ACKNOWLEDGED",
              actor: "portal-demo",
              note: body.note ?? "",
              occurredAt: new Date().toISOString(),
              traceId: "trace-ack-test",
            },
          ],
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/alerts"], "operator");
    expect(await screen.findByRole("heading", { level: 2, name: /告警中心/ })).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "告警列表" })).toBeInTheDocument();
    expect(screen.getByText("通知渠道投递失败")).toBeInTheDocument();
    expect(screen.getAllByText("通知失败告警").length).toBeGreaterThan(0);

    fireEvent.click(screen.getAllByRole("button", { name: "详情与处理" })[0]);
    expect(await screen.findByText("通知投递失败告警")).toBeInTheDocument();
    expect(screen.getByText("事件时间线（通知状态）")).toBeInTheDocument();
    expect(screen.getByText("webhook 连续失败 3 次")).toBeInTheDocument();
    expect(screen.getAllByText("通知失败").length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "确认（ACK）" }));
    fireEvent.click(screen.getByRole("button", { name: "执行确认（ACK）" }));
    expect(await screen.findByText(/请填写处理说明/)).toBeInTheDocument();
    expect(captured).toHaveLength(0);

    fireEvent.change(screen.getByLabelText("处理说明"), {
      target: { value: "已确认通知渠道故障并安排排查" },
    });
    fireEvent.click(screen.getByRole("button", { name: "执行确认（ACK）" }));

    expect(await screen.findByText("生命周期操作已完成")).toBeInTheDocument();
    expect(screen.getByText(/alert\.ack/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "查看对应审计记录" })).toHaveAttribute(
      "href",
      `/audit?resource=${encodeURIComponent(`alert:${ALERT_ID}`)}&action=alert.ack`,
    );
    expect(captured).toHaveLength(1);
    expect(captured[0].url).toBe(`/api/v1/alerts/${ALERT_ID}:ack`);
    expect(captured[0].body).toEqual({ note: "已确认通知渠道故障并安排排查" });
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].headers["X-Roles"]).toBe("OPERATOR");
  });

  it("按来源筛选通知失败告警", async () => {
    renderPortal(["/alerts"], "auditor");
    expect(await screen.findByText("通知渠道投递失败")).toBeInTheDocument();
    expect(screen.getByText("处置执行失败")).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("按告警来源筛选"), {
      target: { value: "DELIVERY" },
    });

    expect(await screen.findByText("通知渠道投递失败")).toBeInTheDocument();
    expect(screen.queryByText("处置执行失败")).not.toBeInTheDocument();
  });

  it("非法状态迁移返回 409 时展示明确提示并保留详情弹窗", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === `/api/v1/alerts/${ALERT_ID}:escalate`) {
        return json(
          {
            code: "CONFLICT_409",
            message: "状态冲突或非法迁移",
            details: [{ field: "state", reason: "告警已被其他操作人处理" }],
            traceId: "trace-conflict-409",
            retryable: false,
          },
          409,
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/alerts"], "operator");
    fireEvent.click((await screen.findAllByRole("button", { name: "详情与处理" }))[0]);
    fireEvent.click(await screen.findByRole("button", { name: "升级（ESCALATE）" }));
    fireEvent.change(screen.getByLabelText("处理说明"), {
      target: { value: "升级到安全负责人" },
    });
    fireEvent.click(screen.getByRole("button", { name: "执行升级（ESCALATE）" }));

    expect(await screen.findByText("非法状态迁移（409）")).toBeInTheDocument();
    expect(screen.getByText("traceId: trace-conflict-409")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "执行升级（ESCALATE）" })).toBeInTheDocument();
  });

  it("只读角色可查看告警与事件但禁用生命周期操作", async () => {
    renderPortal(["/alerts"], "auditor");
    fireEvent.click((await screen.findAllByRole("button", { name: "详情与处理" }))[0]);

    expect(
      await screen.findByText("当前角色缺少 alert:write，仅可查看告警详情与事件。"),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "确认（ACK）" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "升级（ESCALATE）" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "解决（RESOLVE）" })).toBeDisabled();
  });

  it("运营角色可创建并删除告警静默维护窗口", async () => {
    renderPortal(["/alerts"], "operator");
    expect(await screen.findByText("告警静默/维护窗口")).toBeInTheDocument();
    expect(await screen.findByText("暂无维护窗口。")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "新增维护窗口" }));
    fireEvent.change(await screen.findByLabelText("维护窗口名称"), {
      target: { value: "CHG-2026-030 静默演练" },
    });
    fireEvent.change(screen.getByLabelText("维护窗口开始时间"), {
      target: { value: "2026-12-24T09:00:00Z" },
    });
    fireEvent.change(screen.getByLabelText("维护窗口结束时间"), {
      target: { value: "2026-12-24T11:00:00Z" },
    });
    fireEvent.change(screen.getByLabelText("维护窗口级别过滤"), {
      target: { value: "HIGH" },
    });
    fireEvent.click(screen.getByRole("button", { name: "创建维护窗口" }));

    expect(await screen.findByText("CHG-2026-030 静默演练")).toBeInTheDocument();
    expect(screen.getByText(/级别：HIGH/)).toBeInTheDocument();
    const deleteButton = screen.getByRole("button", {
      name: "删除维护窗口 CHG-2026-030 静默演练",
    });
    fireEvent.click(deleteButton);
    expect(await screen.findByText("暂无维护窗口。")).toBeInTheDocument();
  });

  it("运营角色可创建并删除告警抑制规则", async () => {
    renderPortal(["/alerts"], "operator");
    expect(await screen.findByText("告警抑制规则")).toBeInTheDocument();
    expect(await screen.findByText("暂无抑制规则。")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "新增抑制规则" }));
    fireEvent.change(await screen.findByLabelText("抑制规则名称"), {
      target: { value: "办公区阻断抑制" },
    });
    fireEvent.change(screen.getByLabelText("抑制规则规则 ID"), {
      target: { value: "R-USB-001" },
    });
    fireEvent.change(screen.getByLabelText("抑制规则动作类型"), {
      target: { value: "block" },
    });
    fireEvent.click(screen.getByRole("button", { name: "创建抑制规则" }));

    expect(await screen.findByText("办公区阻断抑制")).toBeInTheDocument();
    expect(screen.getByText(/规则：R-USB-001/)).toBeInTheDocument();
    const deleteButton = screen.getByRole("button", {
      name: "删除抑制规则 办公区阻断抑制",
    });
    fireEvent.click(deleteButton);
    expect(await screen.findByText("暂无抑制规则。")).toBeInTheDocument();
  });

  it("告警页面通过 axe 可访问性扫描", async () => {
    const { container } = renderPortal(["/alerts"]);
    expect(
      await screen.findByRole("heading", { level: 2, name: /告警中心/ }),
    ).toBeInTheDocument();
    expect(await screen.findByText("通知渠道投递失败")).toBeInTheDocument();
    const { expectNoA11yViolations } = await import("../../test/a11y");
    await expectNoA11yViolations(container);
  });
});
