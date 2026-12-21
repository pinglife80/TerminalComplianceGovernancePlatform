import { fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(defaultFetch);
});

describe("规则治理页", () => {
  it("管理员可查看发布记录、期望状态与差异并可校验 DSL", async () => {
    renderPortal(["/rules"], "admin");

    expect(await screen.findByText("发布记录（含待审批）")).toBeInTheDocument();
    expect((await screen.findAllByText("R-DEMO-001")).length).toBeGreaterThan(0);
    expect(screen.getByText("区域期望状态与实际对账")).toBeInTheDocument();
    expect(screen.getByText("期望状态（仅已审批可下发版本）")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "校验 DSL" }));
    expect(await screen.findByText("DSL 校验通过")).toBeInTheDocument();
  });

  it("只读角色禁用发布与审批操作", async () => {
    renderPortal(["/rules"], "auditor");

    expect(await screen.findByText("当前角色只读")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "校验 DSL" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "发布规则" })).toBeDisabled();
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
