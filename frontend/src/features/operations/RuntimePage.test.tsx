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
