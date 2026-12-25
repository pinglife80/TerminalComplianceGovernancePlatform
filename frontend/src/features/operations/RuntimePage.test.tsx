import { act, fireEvent, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { renderPortal } from "../../test/renderPortal";

describe("M1 运行验证页", () => {
  it("运营角色可查看运行聚合并触发演示链路", async () => {
    renderPortal(["/runtime"], "operator");

    expect(await screen.findByText("控制面状态")).toBeInTheDocument();
    expect(await screen.findByText("数据面健康 /api/v1/health")).toBeInTheDocument();
    expect(screen.getByText("可达")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "运行演示链路" }));
    expect(await screen.findByText(/演示链路结果：PASS/)).toBeInTheDocument();
    expect(await screen.findByText("演示链路步骤")).toBeInTheDocument();

    const demoRequest = vi.mocked(globalThis.fetch).mock.calls.find(([input]) =>
      String(input).startsWith("/api/v1/demo/journey"),
    );
    expect(demoRequest).toBeDefined();
    const headers = demoRequest?.[1]?.headers as Record<string, string>;
    expect(headers["Idempotency-Key"]).toMatch(/^[0-9a-f]{32}$/);
    expect(headers["Idempotency-Key"].length).toBeLessThanOrEqual(128);
  });

  it("审计员只读查看并禁用演示链路触发", async () => {
    renderPortal(["/runtime"], "auditor");

    expect(await screen.findByText("当前角色不可触发演示链路")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "运行演示链路" })).toBeDisabled();
    expect(screen.getByText("当前角色不可操作急停开关")).toBeInTheDocument();
  });

  it("运营角色可启用并解除区域急停开关", async () => {
    renderPortal(["/runtime"], "operator");

    expect(await screen.findByText("当前区域未启用急停开关")).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("急停原因"), { target: { value: "演练急停" } });
    fireEvent.change(screen.getByLabelText("急停审批编号"), { target: { value: "CHG-2026-010" } });
    fireEvent.change(screen.getByLabelText("急停第二复核人"), {
      target: { value: "reviewer-b" },
    });
    fireEvent.click(screen.getByRole("button", { name: "启用急停" }));

    expect(
      await screen.findByText(/急停开关已启用：自动处置已停止（区域）/),
    ).toBeInTheDocument();
    expect(await screen.findByText("自动处置已停止")).toBeInTheDocument();
    expect(await screen.findByText("当前区域存在生效中的急停开关，数据面自动处置已停止"))
      .toBeInTheDocument();

    const postRequest = vi
      .mocked(globalThis.fetch)
      .mock.calls.find(
        ([input, init]) =>
          String(input) === "/api/v1/control/emergency-stop" && init?.method === "POST",
      );
    expect(postRequest).toBeDefined();
    const headers = postRequest?.[1]?.headers as Record<string, string>;
    expect(headers["Idempotency-Key"]).toMatch(/^[0-9a-f]{32}$/);
    const body = JSON.parse(String(postRequest?.[1]?.body)) as Record<string, unknown>;
    expect(body).toMatchObject({
      scope: "REGION",
      enabled: true,
      reason: "演练急停",
      approvalId: "CHG-2026-010",
      secondApprover: "reviewer-b",
    });

    fireEvent.click(screen.getByRole("button", { name: "解除急停" }));
    expect(
      await screen.findByText(/急停开关已解除：自动处置运行中/),
    ).toBeInTheDocument();
    expect(await screen.findByText("当前区域未启用急停开关")).toBeInTheDocument();
  });

  it("运营角色可启用并解除只读模式与单区域摘流", async () => {
    renderPortal(["/runtime"], "operator");

    expect(await screen.findByText("当前区域未启用急停开关")).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("急停原因"), { target: { value: "演练应急模式" } });
    fireEvent.change(screen.getByLabelText("急停审批编号"), { target: { value: "CHG-2026-011" } });
    fireEvent.change(screen.getByLabelText("急停第二复核人"), {
      target: { value: "reviewer-b" },
    });

    fireEvent.click(screen.getByRole("button", { name: "启用只读" }));
    expect(await screen.findByText(/只读模式已启用：当前生效状态 生效中/)).toBeInTheDocument();
    expect(await screen.findByText("只读模式生效")).toBeInTheDocument();

    const readOnlyRequest = vi
      .mocked(globalThis.fetch)
      .mock.calls.find(
        ([input, init]) =>
          String(input) === "/api/v1/control/read-only" && init?.method === "POST",
      );
    expect(readOnlyRequest).toBeDefined();
    const headers = readOnlyRequest?.[1]?.headers as Record<string, string>;
    expect(headers["Idempotency-Key"]).toMatch(/^[0-9a-f]{32}$/);
    const body = JSON.parse(String(readOnlyRequest?.[1]?.body)) as Record<string, unknown>;
    expect(body).toMatchObject({
      scope: "REGION",
      enabled: true,
      reason: "演练应急模式",
      approvalId: "CHG-2026-011",
      secondApprover: "reviewer-b",
    });

    fireEvent.click(screen.getByRole("button", { name: "解除只读" }));
    expect(await screen.findByText(/只读模式已解除：当前生效状态 未生效/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "启用摘流" }));
    expect(await screen.findByText(/单区域摘流已启用：当前生效状态 生效中/)).toBeInTheDocument();
    expect(await screen.findByText("区域摘流生效")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "解除摘流" }));
    expect(await screen.findByText(/单区域摘流已解除：当前生效状态 未生效/)).toBeInTheDocument();
  });

  it("非 DEMO 环境隐藏演示链路触发入口", async () => {
    const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
    if (!defaultFetch) {
      throw new Error("缺少默认 BFF 测试桩");
    }
    const regionId = "22222222-2222-4222-8222-222222222222";
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/bff/runtime") {
        return new Response(
          JSON.stringify({
            tenantId: "11111111-1111-4111-8111-111111111111",
            regionId,
            partial: false,
            dataPlaneReachable: true,
            demoEnabled: false,
            controlPlane: { status: "UP", metrics: { rulesTotal: 1, reconciliationDiff: 0 } },
            dataPlane: {
              health: { status: "UP", region: regionId },
              ingest: { received: 12, normalized: 10, deadLetters: 2 },
              detection: { evaluated: 10, results: 3 },
              enforcement: { commands: 2, succeeded: 2, failed: 0 },
              metrics: { service: "data-plane", region: regionId },
            },
            collectedAt: new Date().toISOString(),
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return defaultFetch(input, init);
    });

    try {
      renderPortal(["/runtime"], "operator");

      expect(await screen.findByText("控制面状态")).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "运行演示链路" })).not.toBeInTheDocument();
      await act(async () => {
        await new Promise((resolve) => {
          setTimeout(resolve, 0);
        });
      });
    } finally {
      vi.mocked(globalThis.fetch).mockImplementation(defaultFetch);
    }
  });
});
