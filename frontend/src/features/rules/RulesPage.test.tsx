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

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("规则治理页", () => {
  it("管理员可查看发布记录、期望状态与差异并可校验 DSL", async () => {
    renderPortal(["/rules"], "admin");

    expect(await screen.findByText("发布记录（含待审批）")).toBeInTheDocument();
    expect((await screen.findAllByText("R-DEMO-001")).length).toBeGreaterThan(0);
    expect(screen.getByText("提交人")).toBeInTheDocument();
    expect(screen.getByText("rule-publisher")).toBeInTheDocument();
    expect(screen.getByText("区域期望状态与实际对账")).toBeInTheDocument();
    expect(screen.getByText("期望状态（仅已审批可下发版本）")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "校验 DSL" }));
    expect(await screen.findByText("DSL 校验通过")).toBeInTheDocument();
  });

  it("管理员可基于样本事件评估规则影响面", async () => {
    const captured: { headers: Record<string, string>; body: Record<string, unknown> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/rules:impact" && method === "POST") {
        captured.push({
          headers: (init?.headers ?? {}) as Record<string, string>,
          body: JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>,
        });
        return json({
          ruleId: "R-DEMO-001",
          ruleVersion: 1,
          engineVersion: "1.0.0",
          sampleSize: 3,
          sampledDevices: 3,
          matchedSamples: 1,
          matchedDevices: 1,
          hitRate: 0.3333,
          estimatedDeviceCount: 100,
          totalDevices: 300,
          evaluatedAt: "2026-12-24T13:00:00Z",
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/rules"], "admin");
    await screen.findByText("发布记录（含待审批）");

    fireEvent.change(screen.getByLabelText("影响面设备总数（可选）"), {
      target: { value: "300" },
    });
    fireEvent.click(screen.getByRole("button", { name: "影响面评估" }));

    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].headers["X-Roles"]).toBe("ADMIN");
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].body).toMatchObject({ totalDevices: 300 });
    expect((captured[0].body.rule as { id: string }).id).toBe("R-DEMO-001");
    expect(captured[0].body.samples).toHaveLength(3);
    expect(
      await screen.findByText("影响面评估结果：预计命中设备数 100"),
    ).toBeInTheDocument();
    expect(screen.getByText(/目标设备总数 300/)).toBeInTheDocument();
  });

  it("管理员可抽取规则脱敏样本（#377）", async () => {
    const captured: { headers: Record<string, string>; body: Record<string, unknown> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/rule-samples:extract" && method === "POST") {
        const headers = (init?.headers ?? {}) as Record<string, string>;
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ headers, body });
        return json({
          items: [
            {
              resultId: "res-001",
              eventId: "evt-001",
              ruleId: String(body.ruleId),
              ruleVersion: "1",
              verdict: "FAIL",
              riskLevel: "HIGH",
              matchedEvidence: ["device.type=storage"],
              deviceIdHash: "abcdef1234567890abcdef1234567890",
              evaluatedAt: "2026-12-27T09:00:00Z",
            },
          ],
          ruleId: String(body.ruleId),
          limit: Number(body.limit ?? 100),
          returned: 1,
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/rules"], "admin");
    await screen.findByText("发布记录（含待审批）");

    fireEvent.click(screen.getByRole("button", { name: "抽取样本" }));
    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].headers["X-Roles"]).toBe("ADMIN");
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].body).toMatchObject({ ruleId: "R-USB-001", limit: 100 });
    expect(captured[0].body.verdict).toBeUndefined();
    expect(await screen.findByRole("table", { name: "规则样本抽取结果" })).toBeInTheDocument();
    expect(screen.getByText("res-001")).toBeInTheDocument();
    expect(screen.getByText("device.type=storage")).toBeInTheDocument();
    expect(
      screen.queryByText("abcdef1234567890abcdef1234567890"),
    ).not.toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("样本条数上限"), { target: { value: "0" } });
    fireEvent.click(screen.getByRole("button", { name: "抽取样本" }));
    expect(
      await screen.findByText("样本条数上限必须为 1 到 1000 的整数"),
    ).toBeInTheDocument();
    expect(captured).toHaveLength(1);
  });

  it("审批发布可填写可选意见并携带幂等键（#389）", async () => {
    const captured: { headers: Record<string, string>; body: Record<string, unknown> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/rules:releases" && method === "GET") {
        const fallback = (await (
          await defaultFetch("/api/v1/rules:releases", { headers: init?.headers })
        ).json()) as Array<Record<string, unknown>>;
        return json(fallback.map((item) => ({ ...item, status: "VALIDATED" })));
      }
      if (url.pathname === "/api/v1/rules:approve" && method === "POST") {
        captured.push({
          headers: (init?.headers ?? {}) as Record<string, string>,
          body: JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>,
        });
        const fallback = (await (
          await defaultFetch("/api/v1/rules:releases", { headers: init?.headers })
        ).json()) as Array<Record<string, unknown>>;
        return json({ ...fallback[0], status: "DISTRIBUTING" });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/rules"], "admin");
    await screen.findByText("发布记录（含待审批）");

    fireEvent.click(await screen.findByRole("button", { name: /^审\s*批$/ }));
    expect(await screen.findByText("审批规则发布")).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("审批意见（可选）"), {
      target: { value: " 已复核影响面 " },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认审批" }));

    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].body).toEqual({
      releaseId: "33333333-3333-4333-8333-333333333333",
      comment: "已复核影响面",
    });
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].headers["X-Roles"]).toBe("ADMIN");
    expect(await screen.findByText(/已审批，状态 DISTRIBUTING/)).toBeInTheDocument();
  });

  it("可查看独立审批记录（#389）", async () => {
    renderPortal(["/rules"], "admin");
    await screen.findByText("发布记录（含待审批）");

    fireEvent.click(await screen.findByRole("button", { name: "审批记录" }));
    expect(await screen.findByRole("table", { name: "规则发布审批记录" })).toBeInTheDocument();
    expect(screen.getByText("CHG-2026-001")).toBeInTheDocument();
    expect(screen.getByText("已复核影响面与回滚方案")).toBeInTheDocument();
    expect(screen.getByText("APPROVED")).toBeInTheDocument();
  });

  it("只读角色禁用发布与审批操作", async () => {
    renderPortal(["/rules"], "auditor");

    expect(await screen.findByText("当前角色只读")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "校验 DSL" })).toBeDisabled();
    expect(await screen.findByRole("button", { name: "影响面评估" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "发布规则" })).toBeDisabled();
  });

  it("只读观察员禁用样本抽取（#377）", async () => {
    renderPortal(["/rules"], "observer");
    await screen.findByText("发布记录（含待审批）");
    expect(
      screen.getByText("当前角色只读：仅可查看规则与样本抽取结果，不可执行抽取。"),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "抽取样本" })).toBeDisabled();
  });

  it("灰度下发提交比例与生效窗口并携带幂等键", async () => {
    const captured: { headers: Record<string, string>; body: Record<string, unknown> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/rules:release" && method === "POST") {
        const headers = (init?.headers ?? {}) as Record<string, string>;
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ headers, body });
        const fallback = (await (
          await defaultFetch("/api/v1/rules:releases", { headers: init?.headers })
        ).json()) as Array<Record<string, unknown>>;
        return json({
          ...fallback[0],
          status: "DISTRIBUTING",
          rolloutMode: body.rolloutMode,
          canaryPercent: body.canaryPercent,
          effectiveFrom: body.effectiveFrom,
          effectiveUntil: body.effectiveUntil,
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/rules"], "admin");
    await screen.findByText("发布记录（含待审批）");

    fireEvent.change(screen.getByLabelText("下发模式"), { target: { value: "CANARY" } });
    fireEvent.change(screen.getByLabelText("灰度比例（%）"), { target: { value: "25" } });
    fireEvent.change(screen.getByLabelText("生效开始时间（RFC3339）"), {
      target: { value: "2026-12-24T00:00:00Z" },
    });
    fireEvent.change(screen.getByLabelText("生效结束时间（RFC3339）"), {
      target: { value: "2026-12-25T00:00:00Z" },
    });
    fireEvent.click(screen.getByRole("button", { name: "发布规则" }));
    fireEvent.change(await screen.findByLabelText("操作原因"), {
      target: { value: "E2E 发布原因" },
    });
    fireEvent.click(await screen.findByRole("button", { name: /确认发布/ }));

    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].body).toMatchObject({
      rolloutMode: "CANARY",
      canaryPercent: 25,
      effectiveFrom: "2026-12-24T00:00:00Z",
      effectiveUntil: "2026-12-25T00:00:00Z",
    });
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].headers["X-Roles"]).toBe("ADMIN");
    expect(await screen.findByText(/已提交发布/)).toBeInTheDocument();
  });

  it("灰度比例非法与定时下发缺少开始时间时前端阻止提交", async () => {
    const captured: string[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/rules:release") {
        captured.push(url.pathname);
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/rules"], "admin");
    await screen.findByText("发布记录（含待审批）");

    fireEvent.change(screen.getByLabelText("下发模式"), { target: { value: "CANARY" } });
    fireEvent.change(screen.getByLabelText("灰度比例（%）"), { target: { value: "0" } });
    fireEvent.click(screen.getByRole("button", { name: "发布规则" }));
    expect(
      await screen.findByText("灰度或增量下发必须填写 1-100 的整数灰度比例"),
    ).toBeInTheDocument();
    expect(captured).toHaveLength(0);

    fireEvent.change(screen.getByLabelText("下发模式"), { target: { value: "SCHEDULED" } });
    fireEvent.click(screen.getByRole("button", { name: "发布规则" }));
    expect(
      await screen.findByText("定时下发必须填写生效开始时间（RFC3339）"),
    ).toBeInTheDocument();
    expect(captured).toHaveLength(0);
  });

  it("存在 PAUSED 发布时展示自动暂停提示与暂停审计入口", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/rules:releases" && (init?.method ?? "GET") === "GET") {
        const fallback = (await (
          await defaultFetch("/api/v1/rules:releases", { headers: init?.headers })
        ).json()) as Array<Record<string, unknown>>;
        return json([
          {
            ...fallback[0],
            status: "PAUSED",
            rolloutMode: "INCREMENTAL",
            canaryPercent: 30,
          },
        ]);
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/rules"], "admin");
    expect(await screen.findByText("存在自动暂停的发布（PAUSED）")).toBeInTheDocument();
    expect(screen.getByText(/自动暂停；暂停后晚到的成功 ACK 不会自动恢复/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "查看暂停审计" })).toHaveAttribute(
      "href",
      "/audit?action=rule.release.paused",
    );
    expect(screen.getAllByText("INCREMENTAL 30%").length).toBeGreaterThan(0);
  });

  it("版本差异失败时保留发布记录与期望状态", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/rules:diff") {
        return new Response(JSON.stringify({ message: "diff unavailable" }), {
          status: 503,
          headers: { "Content-Type": "application/json" },
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/rules"], "admin");

    expect(await screen.findByText("部分规则模块加载失败")).toBeInTheDocument();
    expect(screen.getByText("区域期望状态与实际对账加载失败")).toBeInTheDocument();
    expect(screen.getByRole("table", { name: "规则发布记录" })).toBeInTheDocument();
    expect(screen.getByRole("table", { name: "规则期望状态" })).toBeInTheDocument();
    expect(screen.getAllByText("R-DEMO-001").length).toBeGreaterThan(1);
  });
});
