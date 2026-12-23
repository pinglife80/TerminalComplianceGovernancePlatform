import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { REGIONS, TENANTS } from "../../shared/portal/catalog";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}

const REGION_ID = REGIONS[0].id;
const TENANT_ID = TENANTS[0].id;
const PENDING_ID = `${REGION_ID}-act-002`;

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(defaultFetch);
});

function json(body: unknown, status = 200, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

function singleOperatorAction() {
  return {
    actionId: `${REGION_ID}-act-single`,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceIdHash: "c".repeat(64),
    actionType: "BLOCK",
    target: "device",
    state: "CREATED",
    commandId: "cmd-single-001",
    ruleVersion: "v3",
    rollbackState: null,
    requireApproval: true,
    approvalState: "PENDING",
    requiredApprovals: 1,
    approvalExpiresAt: new Date(Date.now() + 20 * 60_000).toISOString(),
    approvals: [],
    createdAt: new Date().toISOString(),
    updatedAt: new Date().toISOString(),
  };
}

function actionPage(items: unknown[]) {
  return {
    items,
    page: 1,
    pageSize: 20,
    total: items.length,
    partial: false,
    failedRegions: [],
  };
}

describe("处置状态页审批交互", () => {
  it("待审批列表/详情展示双人复核、生效窗口、审批记录并完成审批", async () => {
    const captured: { url: string; headers: Record<string, string>; body: unknown }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname.endsWith(":approve") && (init?.method ?? "GET") === "POST") {
        captured.push({
          url: url.pathname,
          headers,
          body: JSON.parse(String(init?.body ?? "{}")),
        });
        return json({
          actionId: PENDING_ID,
          tenantId: TENANT_ID,
          regionId: REGION_ID,
          deviceIdHash: "b".repeat(64),
          actionType: "BLOCK",
          target: "device",
          state: "APPROVED",
          commandId: "cmd-approve-001",
          ruleVersion: "v3",
          rollbackState: null,
          requireApproval: true,
          approvalState: "APPROVED",
          requiredApprovals: 2,
          approvedBy: "reviewer-a,portal-demo",
          approvalNote: "复核通过",
          effectiveFrom: new Date().toISOString(),
          effectiveUntil: new Date(Date.now() + 3_600_000).toISOString(),
          approvals: [
            {
              approver: "reviewer-a",
              decision: "APPROVED",
              note: "等待第二人复核",
              singleOperator: false,
              decidedAt: new Date().toISOString(),
            },
            {
              approver: "portal-demo",
              decision: "APPROVED",
              note: "复核通过",
              singleOperator: false,
              decidedAt: new Date().toISOString(),
            },
          ],
          createdAt: new Date().toISOString(),
          updatedAt: new Date().toISOString(),
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/actions"], "operator");
    expect(await screen.findByRole("heading", { level: 2, name: /处置状态/ })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("checkbox", { name: /仅看待审批/ }));
    expect(await screen.findByText(PENDING_ID)).toBeInTheDocument();
    expect(screen.queryByText(`${REGION_ID}-act-001`)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "详情与审批" }));
    expect(await screen.findByText("双人复核（需 2 名不同审批人）")).toBeInTheDocument();
    expect(screen.getByText("已通过 1/2")).toBeInTheDocument();
    expect(screen.getByText(/等待第二人复核/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "通过审批" }));
    fireEvent.click(screen.getByRole("button", { name: "确认通过" }));
    expect(await screen.findByText(/请填写审批意见/)).toBeInTheDocument();
    expect(captured).toHaveLength(0);

    fireEvent.change(screen.getByLabelText("审批意见"), {
      target: { value: "复核通过" },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认通过" }));

    expect(await screen.findByText("审批操作已完成")).toBeInTheDocument();
    expect(
      screen.getByText(/操作已写入控制面审计（action\.approve/),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "查看对应审计记录" })).toHaveAttribute(
      "href",
      `/audit?resource=${encodeURIComponent(`action:${PENDING_ID}`)}&action=action.approve`,
    );
    expect(screen.getByText(/已通过 2\/2/)).toBeInTheDocument();

    expect(captured).toHaveLength(1);
    expect(captured[0].url).toBe(`/api/v1/actions/${PENDING_ID}:approve`);
    expect(captured[0].body).toEqual({ approved: true, note: "复核通过" });
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].headers["X-Roles"]).toBe("OPERATOR");
  });

  it("单人替代双人复核时变更单号必填并写入审批记录", async () => {
    const captured: { body: Record<string, unknown> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/actions" && (init?.method ?? "GET") === "GET") {
        return json(actionPage([singleOperatorAction()]));
      }
      if (url.pathname.endsWith(":approve") && (init?.method ?? "GET") === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ body });
        return json({
          ...singleOperatorAction(),
          state: "APPROVED",
          approvalState: "APPROVED",
          approvedBy: "portal-demo",
          approvalNote: body.note,
          approvals: [
            {
              approver: "portal-demo",
              decision: "APPROVED",
              note: body.note,
              changeTicket: body.changeTicket,
              singleOperator: true,
              decidedAt: new Date().toISOString(),
            },
          ],
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/actions"], "admin");
    expect(await screen.findByText(`${REGION_ID}-act-single`)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "详情与审批" }));
    expect(
      await screen.findByText("单人替代双人复核（变更单号必填）"),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "通过审批" }));
    fireEvent.change(screen.getByLabelText("审批意见"), {
      target: { value: "紧急变更，单人替代" },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认通过" }));
    expect(
      await screen.findByText(/单人替代双人复核必须填写变更单号/),
    ).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("变更单号"), {
      target: { value: "CHG-2026-001" },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认通过" }));

    expect(await screen.findByText("审批操作已完成")).toBeInTheDocument();
    expect(captured).toHaveLength(1);
    expect(captured[0].body).toMatchObject({
      approved: true,
      note: "紧急变更，单人替代",
      changeTicket: "CHG-2026-001",
    });
    expect(await screen.findByText("变更单：CHG-2026-001")).toBeInTheDocument();
    expect(screen.getAllByText("单人替代").length).toBeGreaterThan(0);
  });

  it("超时后使用相同幂等键重试并展示幂等重放结果", async () => {
    const keys: Array<string | undefined> = [];
    let calls = 0;
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname.endsWith(":approve") && (init?.method ?? "GET") === "POST") {
        calls += 1;
        const headers = (init?.headers ?? {}) as Record<string, string>;
        keys.push(headers["Idempotency-Key"]);
        if (calls === 1) {
          return json({ code: "DEP_503", message: "区域数据面暂时不可用", details: [], traceId: "trace-503", retryable: true }, 503);
        }
        return json(
          {
            ...singleOperatorAction(),
            requiredApprovals: 2,
            state: "APPROVED",
            approvalState: "APPROVED",
            approvals: [
              {
                approver: "portal-demo",
                decision: "APPROVED",
                note: "重试后通过",
                singleOperator: false,
                decidedAt: new Date().toISOString(),
              },
            ],
          },
          200,
          { "Idempotency-Replayed": "true" },
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/actions"], "operator");
    fireEvent.click(await screen.findByRole("button", { name: "详情与审批" }));
    fireEvent.click(await screen.findByRole("button", { name: "通过审批" }));
    fireEvent.change(screen.getByLabelText("审批意见"), {
      target: { value: "重试后通过" },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认通过" }));

    expect(await screen.findByText("依赖暂时不可用（503）")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "确认通过" }));

    await waitFor(() => expect(calls).toBe(2));
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
    expect(await screen.findByText("审批已处理（幂等重放）")).toBeInTheDocument();
  });

  it.each([
    [409, "状态冲突（409）"],
    [403, "无权限（403）"],
    [422, "参数校验失败（422）"],
  ])("审批失败返回 %s 时展示明确错误并保留弹窗", async (status, expectedTitle) => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname.endsWith(":approve") && (init?.method ?? "GET") === "POST") {
        return json(
          {
            code: status === 409 ? "CONFLICT_409" : status === 403 ? "AUTHZ_403" : "VAL_422",
            message:
              status === 409
                ? "状态冲突或非法迁移"
                : status === 403
                  ? "无权限或越域"
                  : "请求参数或正文校验失败",
            details: [{ field: "action", reason: `mock-${status}` }],
            traceId: `trace-${status}`,
            retryable: false,
          },
          status,
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/actions"], "operator");
    fireEvent.click(await screen.findByRole("button", { name: "详情与审批" }));
    fireEvent.click(await screen.findByRole("button", { name: "通过审批" }));
    fireEvent.change(screen.getByLabelText("审批意见"), {
      target: { value: "测试错误处理" },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认通过" }));

    expect(await screen.findByText(expectedTitle)).toBeInTheDocument();
    expect(screen.getByText(`traceId: trace-${status}`)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "确认通过" })).toBeInTheDocument();
  });

  it("无需审批的动作不展示双人复核/单人替代审批进度", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/actions" && (init?.method ?? "GET") === "GET") {
        return json(
          actionPage([
            {
              ...singleOperatorAction(),
              actionId: `${REGION_ID}-act-not-required`,
              state: "EFFECTIVE",
              requireApproval: false,
              approvalState: "NOT_REQUIRED",
              requiredApprovals: 1,
            },
          ]),
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/actions"], "operator");
    expect(await screen.findByText("无需审批")).toBeInTheDocument();
    expect(screen.queryByText(/已通过 \d+\/\d+（单人替代）/)).not.toBeInTheDocument();
    expect(screen.queryByText(/已通过 0\/1/)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "查看详情" }));
    expect(await screen.findByText("审批模式")).toBeInTheDocument();
    expect(screen.queryByText(/已通过 0\/1/)).not.toBeInTheDocument();
  });

  it("只读角色可查看审批详情但禁用通过/拒绝", async () => {
    renderPortal(["/actions"], "observer");
    expect(await screen.findByText(`${REGION_ID}-act-001`)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "详情与审批" }));
    expect(
      await screen.findByText("当前角色缺少 enforcement:execute，仅可查看审批详情。"),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "通过审批" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "拒绝审批" })).toBeDisabled();
  });
});
