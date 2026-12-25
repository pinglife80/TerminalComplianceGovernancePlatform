import { fireEvent, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { renderPortal } from "../test/renderPortal";

describe("业务明细中英双语（#306、NFR-I18N-01、FR-POR-02）", () => {
  it("切换英文后设备/告警/策略/名单/规则/态势/模型/联邦页面业务文案使用英文词典", async () => {
    renderPortal(["/devices"], "admin");
    await screen.findByText("FIN-***-01");

    fireEvent.change(screen.getByLabelText("语言"), { target: { value: "en-US" } });

    expect(await screen.findByRole("link", { name: "Devices" })).toBeInTheDocument();
    const deviceTable = await screen.findByRole("table", { name: "Device asset list" });
    expect(within(deviceTable).getByText("Device summary")).toBeInTheDocument();
    expect(within(deviceTable).getByText("Status")).toBeInTheDocument();
    expect(screen.getAllByText("View plaintext").length).toBeGreaterThan(0);
    expect(window.localStorage.getItem("tcgp.portal.locale")).toBe("en-US");

    fireEvent.click(screen.getByRole("link", { name: "Alerts" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Alert Center" }),
    ).toBeInTheDocument();
    const alertTable = await screen.findByRole("table", { name: "Alert list" });
    expect(within(alertTable).getByText("Alert ID")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Policies" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Policy Management" }),
    ).toBeInTheDocument();
    const policyTable = await screen.findByRole("table", { name: "Policy list" });
    expect(within(policyTable).getByText("Policy name")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "New policy" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Lists" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Lists" }),
    ).toBeInTheDocument();
    const listTable = await screen.findByRole("table", { name: "Lists" });
    expect(within(listTable).getByText("List Name/ID")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Rules" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Rule Governance" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("table", { name: "Rule release records" }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Overview" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Situation Overview" }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "Regional distribution" })).toBeInTheDocument();
    expect(
      await screen.findByRole("table", { name: "Device type distribution" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("table", { name: "Compliance rate trend" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("table", { name: "Real-time alert stream" }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Models" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Model Governance" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("table", { name: "Model governance list" }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "Model version list" })).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "Model drift records" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Publish model" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Rollback model" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Federation" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Region Overview & Federation" }),
    ).toBeInTheDocument();
    expect(await screen.findByText("Query conditions")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Query aggregate results/ })).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("Language"), { target: { value: "zh-CN" } });
    expect(await screen.findByRole("link", { name: "设备资产" })).toBeInTheDocument();
    expect(
      await screen.findByRole("heading", { level: 2, name: /区域态势与联邦聚合/ }),
    ).toBeInTheDocument();
    expect(await screen.findByText("查询条件")).toBeInTheDocument();
  }, 20_000);

  it("切换英文后其余业务页面明细表格与操作文案使用英文词典", async () => {
    renderPortal(["/actions"], "admin");
    await screen.findByRole("heading", { level: 2, name: /处置状态/ });
    fireEvent.change(screen.getByLabelText("语言"), { target: { value: "en-US" } });

    expect(
      await screen.findByRole("heading", { level: 2, name: "Enforcement Status" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("table", { name: "Enforcement status list" }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Results" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Compliance Results" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("table", { name: "Compliance result list" }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Audit" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Audit Query" }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "Audit event list" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Reports" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Reports & Subscriptions" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("table", { name: "Report subscription list" }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Configurations" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Configuration Versions" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("table", { name: "Configuration version list" }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Data Sources" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Data Sources & Tasks" }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "Data source list" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Access" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Users & Permissions" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("table", { name: "Role permission matrix" }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Autonomy" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Region Autonomy Reconciliation" }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Reconcile now" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Settings" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Settings" }),
    ).toBeInTheDocument();
    expect(await screen.findByText("Region governance configuration")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Runtime Verification" }));
    expect(
      await screen.findByRole("heading", { level: 2, name: "Runtime Verification" }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Run demo journey" })).toBeInTheDocument();
  }, 20_000);
});
