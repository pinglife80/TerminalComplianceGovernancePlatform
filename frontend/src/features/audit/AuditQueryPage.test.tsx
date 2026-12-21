import { act, fireEvent, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { REGIONS } from "../../shared/portal/catalog";
import { expectNoA11yViolations } from "../../test/a11y";
import { renderPortal } from "../../test/renderPortal";

describe("审计查询页", () => {
  it("可查看审计事件与哈希链校验结果", async () => {
    renderPortal(["/audit"], "auditor");

    expect(await screen.findByText("哈希链校验")).toBeInTheDocument();
    expect(await screen.findByText("通过")).toBeInTheDocument();
    expect(screen.getByText(`region:${REGIONS[0].id}`)).toBeInTheDocument();
    expect(screen.getByText("1 - 24")).toBeInTheDocument();
    expect(screen.getAllByText("24").length).toBeGreaterThan(0);
    expect((await screen.findAllByText("rule.release.publish")).length).toBeGreaterThan(0);
  });

  it("按用户与动作组合过滤并收敛结果", async () => {
    renderPortal(["/audit"], "auditor");
    await screen.findByText("哈希链校验");

    fireEvent.change(screen.getByLabelText("按用户筛选"), {
      target: { value: "alice" },
    });
    fireEvent.change(screen.getByLabelText("按动作筛选"), {
      target: { value: "audit.query" },
    });
    fireEvent.change(screen.getByLabelText("按资源筛选"), {
      target: { value: "audit:chain" },
    });

    expect(await screen.findByText("第 1-4 条 / 共 4 条")).toBeInTheDocument();
    expect(
      within(screen.getByRole("table", { name: "审计事件列表" })).getAllByRole("row"),
    ).toHaveLength(5);
    expect(screen.getAllByText("alice").length).toBe(4);
  });

  it("支持按发生时间倒序分页", async () => {
    renderPortal(["/audit"], "auditor");
    await screen.findByText("第 1-10 条 / 共 24 条");

    fireEvent.click(screen.getByRole("button", { name: "下一页" }));

    expect(await screen.findByText("第 11-20 条 / 共 24 条")).toBeInTheDocument();
    expect(screen.getByText("2 / 3")).toBeInTheDocument();
  });

  it("区域运营角色同样可查询审计并看到链校验", async () => {
    renderPortal(["/audit"], "operator");
    expect(await screen.findByText("哈希链校验")).toBeInTheDocument();
    expect(await screen.findByText("通过")).toBeInTheDocument();
  });

  it.each([
    ["normal", "哈希链校验"],
    ["empty", "当前数据范围暂无审计事件"],
    ["forbidden", "无权限访问审计查询"],
    ["partial", "审计链校验未通过"],
    ["timeout", "请求超时"],
  ])("在 %s 状态下展示对应视图", async (state, expectedText) => {
    renderPortal([`/audit?state=${state}`], "auditor");
    expect(await screen.findByText(expectedText)).toBeInTheDocument();
  });
});

describe("审计查询页可访问性", () => {
  it("/audit 通过 axe 扫描", async () => {
    const { container } = renderPortal(["/audit"], "auditor");
    expect(
      await screen.findByRole("heading", { level: 2, name: /审计查询/ }),
    ).toBeInTheDocument();
    expect((await screen.findAllByText("rule.release.publish")).length).toBeGreaterThan(0);
    await act(async () => {
      await new Promise((resolve) => {
        setTimeout(resolve, 50);
      });
    });
    await expectNoA11yViolations(container);
  });
});
