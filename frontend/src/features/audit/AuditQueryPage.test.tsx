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
