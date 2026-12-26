import { act, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { REGIONS } from "../../shared/portal/catalog";
import { expectNoA11yViolations } from "../../test/a11y";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(defaultFetch);
});

describe("审计查询页", () => {
  it("可查看审计事件与哈希链校验结果", async () => {
    renderPortal(["/audit"], "auditor");

    expect(await screen.findByText("哈希链校验")).toBeInTheDocument();
    expect(await screen.findByText("通过")).toBeInTheDocument();
    expect(screen.getByText(`region:${REGIONS[0].id}`)).toBeInTheDocument();
    expect(screen.getByText("1 - 24")).toBeInTheDocument();
    expect(screen.getAllByText("24").length).toBeGreaterThan(0);
    expect((await screen.findAllByText("rule.release.publish")).length).toBeGreaterThan(0);
    expect((await screen.findAllByText(/变更字段：priority、status/)).length).toBeGreaterThan(0);
    expect((await screen.findAllByText(/会话：sess-abc123def4567890/)).length).toBeGreaterThan(0);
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

  it("支持按 Trace ID 与设备摘要筛选并区分控制面链和区域链校验", async () => {
    const requested: string[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/audit") {
        requested.push(url.search);
      }
      if (url.pathname === "/api/v1/audit:verify") {
        return new Response(
          JSON.stringify({
            valid: true,
            chains: [
              {
                tenantId: REGIONS[0].tenantId,
                chainScope: `region:${REGIONS[0].id}`,
                source: "control-plane",
                length: 2,
                rootHash: "a".repeat(64),
                valid: true,
                problems: [],
              },
              {
                tenantId: REGIONS[0].tenantId,
                chainScope: `region:${REGIONS[0].id}`,
                source: "data-plane",
                length: 5,
                rootHash: "b".repeat(64),
                valid: true,
                problems: [],
              },
            ],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/audit"], "auditor");
    expect(await screen.findByText("控制面链")).toBeInTheDocument();
    expect(screen.getByText("区域审计链")).toBeInTheDocument();
    expect(screen.getByText("5 条")).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("按 Trace ID 筛选"), {
      target: { value: "trace-audit-001" },
    });
    fireEvent.change(screen.getByLabelText("按设备摘要筛选"), {
      target: { value: "a".repeat(64) },
    });

    expect(await screen.findByText("通过")).toBeInTheDocument();
    expect(
      requested.some(
        (search) => search.includes("traceId=trace-audit-001") && search.includes(`deviceIdHash=${"a".repeat(64)}`),
      ),
    ).toBe(true);
  });

  it("支持按决策结果与模糊关键字组合筛选并透传导出", async () => {
    const requested: string[] = [];
    let exportBody: Record<string, unknown> | null = null;
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/audit") {
        requested.push(url.search);
      }
      if (url.pathname === "/api/v1/audit:export") {
        exportBody = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
      }
      return defaultFetch(input, init);
    });
    renderPortal(["/audit"], "auditor");
    await screen.findByText("哈希链校验");

    fireEvent.change(screen.getByLabelText("按决策筛选"), {
      target: { value: "FAIL" },
    });
    fireEvent.change(screen.getByLabelText("按模糊关键字筛选"), {
      target: { value: "rule:R-K1" },
    });

    await vi.waitFor(() => {
      expect(
        requested.some(
          (search) => search.includes("decision=FAIL") && search.includes("keyword=rule%3AR-K1"),
        ),
      ).toBe(true);
    });

    fireEvent.change(screen.getByLabelText("导出审批编号"), {
      target: { value: "CHG-2026-099" },
    });
    fireEvent.change(screen.getByLabelText("导出用途"), {
      target: { value: "监管核查" },
    });
    fireEvent.click(screen.getByRole("button", { name: "导出审计" }));
    expect(await screen.findByText(/审计已导出：exportId exp-audit-001/)).toBeInTheDocument();
    expect(exportBody).toMatchObject({ decision: "FAIL", keyword: "rule:R-K1" });
  });

  it("审计员可查看归档与删除证明，并经审批导出审计记录", async () => {
    renderPortal(["/audit"], "auditor");

    expect(await screen.findByRole("table", { name: "审计归档清单" })).toBeInTheDocument();
    expect(await screen.findByText("arc-22222222-0001")).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "审计删除证明" })).toBeInTheDocument();
    expect(await screen.findByText("proof-22222222-0001")).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "区域根哈希锚点" })).toBeInTheDocument();
    expect(await screen.findByText("锚点连续")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "立即归档" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "执行到期删除" })).not.toBeInTheDocument();

    const exportButton = screen.getByRole("button", { name: "导出审计" });
    expect(exportButton).toBeDisabled();
    fireEvent.change(screen.getByLabelText("导出审批编号"), {
      target: { value: "CHG-2026-099" },
    });
    fireEvent.change(screen.getByLabelText("导出用途"), {
      target: { value: "监管核查" },
    });
    fireEvent.click(exportButton);

    expect(
      await screen.findByText(/审计已导出：exportId exp-audit-001/),
    ).toBeInTheDocument();
    expect(await screen.findByText("exp-audit-001")).toBeInTheDocument();
    expect(screen.getByRole("table", { name: "审计导出记录" })).toBeInTheDocument();
  });

  it("中心管理员可触发归档、执行到期删除并查看删除结果", async () => {
    renderPortal(["/audit"], "admin");

    const runButton = await screen.findByRole("button", { name: "立即归档" });
    fireEvent.click(runButton);
    expect(
      await screen.findByText(/归档任务已执行：新增归档 1 个/),
    ).toBeInTheDocument();

    const deleteButton = screen.getByRole("button", { name: "执行到期删除" });
    expect(deleteButton).toBeDisabled();
    fireEvent.change(screen.getByLabelText("删除审批编号"), {
      target: { value: "CHG-2026-032" },
    });
    fireEvent.change(screen.getByLabelText("删除用途"), {
      target: { value: "留存到期清理" },
    });
    fireEvent.click(deleteButton);

    expect(
      await screen.findByText(/到期删除已执行：删除归档 1 个/),
    ).toBeInTheDocument();
    expect(await screen.findByText("已执行删除")).toBeInTheDocument();
  });

  it("哈希链校验失败时保留审计事件列表", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/audit:verify") {
        return new Response(JSON.stringify({ message: "verification unavailable" }), {
          status: 503,
          headers: { "Content-Type": "application/json" },
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/audit"], "auditor");

    expect(await screen.findByText("部分审计模块加载失败")).toBeInTheDocument();
    expect(screen.getByText("链校验暂时不可用")).toBeInTheDocument();
    expect(screen.getByRole("table", { name: "审计事件列表" })).toBeInTheDocument();
    expect(screen.getAllByText("rule.release.publish").length).toBeGreaterThan(0);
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
