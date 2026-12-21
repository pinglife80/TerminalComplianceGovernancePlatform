import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PageLoading } from "./shared/components/AsyncStates";
import { REGIONS, TENANTS } from "./shared/portal/catalog";
import { expectNoA11yViolations } from "./test/a11y";
import { renderPortal } from "./test/renderPortal";

describe("门户骨架", () => {
  it("渲染平台标题与六个页面的主导航", async () => {
    renderPortal(["/devices"]);

    expect(
      screen.getByRole("heading", { level: 1, name: "终端合规治理平台" }),
    ).toBeInTheDocument();
    for (const name of [
      "设备资产",
      "检测结果",
      "处置状态",
      "规则治理",
      "审计查询",
      "M1 运行验证",
    ]) {
      expect(screen.getAllByText(name).length).toBeGreaterThan(0);
    }
    expect(await screen.findByText("FIN-***-01")).toBeInTheDocument();
  });

  it("加载状态具备可读提示", () => {
    render(<PageLoading label="正在加载设备资产…" />);
    expect(screen.getByRole("status")).toHaveTextContent("正在加载设备资产…");
  });

  it("切换区域后标题、面包屑与数据范围同步更新", async () => {
    renderPortal(["/devices"]);
    await screen.findByText("FIN-***-01");

    fireEvent.change(screen.getByLabelText("区域"), {
      target: { value: REGIONS[1].id },
    });

    await waitFor(() =>
      expect(
        screen.getByText(/数据范围：华东制造集团 \/ 苏州园区/),
      ).toBeInTheDocument(),
    );
    expect(screen.getAllByText("苏州园区").length).toBeGreaterThan(1);
  });

  it("切换租户后区域重置且不残留上一租户数据范围", async () => {
    renderPortal(["/devices"]);
    await screen.findByText("FIN-***-01");

    fireEvent.change(screen.getByLabelText("租户"), {
      target: { value: TENANTS[1].id },
    });

    await waitFor(() =>
      expect(
        screen.getByText(/数据范围：华南金融集团 \/ 深圳数据中心/),
      ).toBeInTheDocument(),
    );
    expect(screen.queryByText(/数据范围：华东制造集团/)).not.toBeInTheDocument();
  });

  it("可通过主导航切换六个页面", async () => {
    renderPortal(["/devices"]);
    await screen.findByText("FIN-***-01");

    fireEvent.click(screen.getByRole("link", { name: "检测结果" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /检测结果/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "处置状态" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /处置状态/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "规则治理" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /规则治理/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "审计查询" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /审计查询/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "M1 运行验证" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /M1 运行验证/ }),
    ).toBeInTheDocument();
  });

  it.each([
    ["normal", "FIN-***-01"],
    ["empty", "当前数据范围暂无设备"],
    ["forbidden", "无权限访问设备资产"],
    ["partial", "部分区域数据加载失败"],
    ["timeout", "请求超时"],
  ])("设备页在 %s 状态下展示对应视图", async (state, expectedText) => {
    renderPortal([`/devices?state=${state}`]);
    expect(await screen.findByText(expectedText)).toBeInTheDocument();
  });

  it("L3 字段默认脱敏，查看明文前提示审计并可展示明文", async () => {
    renderPortal(["/devices"]);
    expect(await screen.findByText("FIN-***-01")).toBeInTheDocument();
    expect(screen.getByText("10.20.***.23")).toBeInTheDocument();

    fireEvent.click(screen.getAllByRole("button", { name: "查看主机名明文" })[0]);
    expect(await screen.findByText(/记录审计事件/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "确认查看" }));
    expect(await screen.findByText("FIN-WS-014-01")).toBeInTheDocument();
    expect(await screen.findByText("明文 · 审计已记录")).toBeInTheDocument();
  });

  it("缺少 device:sensitive:read 权限时禁用查看明文", async () => {
    renderPortal(["/devices"], "auditor");
    expect(await screen.findByText("FIN-***-01")).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "查看明文" })[0]).toBeDisabled();
  });

  it("只读观察员可查看设备但无法查看 L3 明文", async () => {
    renderPortal(["/devices"], "observer");
    expect(await screen.findByText("FIN-***-01")).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "查看明文" })[0]).toBeDisabled();
  });
});

describe("关键页面可访问性", () => {
  it.each([
    ["/devices", "设备资产", "设备摘要"],
    ["/compliance-results", "检测结果", "结果 ID"],
    ["/actions", "处置状态", "处置指令"],
    ["/rules", "规则治理", "规则 ID"],
    ["/runtime", "M1 运行验证", "控制面状态"],
  ])("%s 通过 axe 扫描", async (path, title, tableHeader) => {
    const { container } = renderPortal([path]);
    expect(
      await screen.findByRole("heading", { level: 2, name: new RegExp(title) }),
    ).toBeInTheDocument();
    expect((await screen.findAllByText(tableHeader)).length).toBeGreaterThan(0);
    await act(async () => {
      await new Promise((resolve) => {
        setTimeout(resolve, 50);
      });
    });
    await expectNoA11yViolations(container);
  });
});
