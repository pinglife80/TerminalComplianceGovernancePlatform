import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PageLoading } from "./shared/components/AsyncStates";
import { REGIONS, TENANTS } from "./shared/portal/catalog";
import { expectNoA11yViolations } from "./test/a11y";
import { renderPortal } from "./test/renderPortal";

describe("门户骨架", () => {
  it("渲染平台标题与十五个页面的主导航", async () => {
    renderPortal(["/devices"]);

    expect(
      await screen.findByRole("heading", { level: 1, name: "终端合规治理平台" }),
    ).toBeInTheDocument();
    expect(screen.getByText("本地开发身份（非生产）")).toBeInTheDocument();
    for (const name of [
      "态势总览",
      "设备资产",
      "检测结果",
      "处置状态",
      "告警中心",
      "规则治理",
      "策略管理",
      "名单管理",
      "区域态势",
      "自治对账",
      "审计查询",
      "报表订阅",
      "模型治理",
      "用户权限",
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

  it("可通过主导航切换十五个页面", async () => {
    renderPortal(["/devices"]);
    await screen.findByText("FIN-***-01");

    fireEvent.click(screen.getByRole("link", { name: "态势总览" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /态势总览/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "检测结果" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /检测结果/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "处置状态" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /处置状态/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "告警中心" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /告警中心/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "规则治理" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /规则治理/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "策略管理" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /策略管理/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "名单管理" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /名单管理/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "区域态势" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /区域态势与联邦聚合/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "自治对账" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /区域自治对账/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "审计查询" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /审计查询/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "报表订阅" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /运营报表与订阅/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "模型治理" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /模型治理/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "用户权限" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /用户与权限管理/ }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "M1 运行验证" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: /M1 运行验证/ }),
    ).toBeInTheDocument();
  }, 15_000);


  it("L3 字段默认脱敏，查看明文前提示审计并可展示明文", async () => {
    renderPortal(["/devices"]);
    expect(await screen.findByText("FIN-***-01")).toBeInTheDocument();
    expect(screen.getByText("192.0.***.23")).toBeInTheDocument();

    fireEvent.click(screen.getAllByRole("button", { name: "查看明文：主机名" })[0]);
    expect(await screen.findByText(/写入审计事件/)).toBeInTheDocument();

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
    ["/overview", "态势总览", "合规率", undefined],
    ["/models", "模型治理", "模型名称", "admin"],
    ["/devices", "设备资产", "设备摘要", undefined],
    ["/compliance-results", "检测结果", "结果 ID", undefined],
    ["/actions", "处置状态", "处置指令", undefined],
    ["/alerts", "告警中心", "告警 ID", undefined],
    ["/rules", "规则治理", "规则 ID", undefined],
    ["/lists", "名单管理", "名单名称 / ID", undefined],
    ["/federation", "区域态势与联邦聚合", "查询条件", undefined],
    ["/autonomy", "区域自治对账", "对账状态总览", undefined],
    ["/access", "用户与权限管理", "角色权限矩阵", "admin"],
    ["/runtime", "M1 运行验证", "控制面状态", undefined],
  ])("%s 通过 axe 扫描", async (path, title, tableHeader, role) => {
    const { container } = renderPortal([path], role === "admin" ? "admin" : undefined);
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
