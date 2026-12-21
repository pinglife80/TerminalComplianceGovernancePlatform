import { fireEvent, screen } from "@testing-library/react";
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

});
