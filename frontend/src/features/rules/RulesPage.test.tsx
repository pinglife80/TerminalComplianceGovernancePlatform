import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { renderPortal } from "../../test/renderPortal";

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

  it.each([
    ["normal", "发布记录（含待审批）"],
    ["empty", "当前数据范围暂无规则发布"],
    ["forbidden", "无权限访问规则治理"],
    ["partial", "部分区域数据加载失败"],
    ["timeout", "请求超时"],
  ])("在 %s 状态下展示对应视图", async (state, expectedText) => {
    renderPortal([`/rules?state=${state}`], "admin");
    expect(await screen.findByText(expectedText)).toBeInTheDocument();
  });
});
