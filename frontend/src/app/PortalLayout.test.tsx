import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderPortal } from "../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(defaultFetch);
});

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("门户外观、国际化与实时状态（FR-POR-02/03、NFR-I18N-01）", () => {
  it("默认配置下保持中文界面并显示 SSE 连接状态", async () => {
    renderPortal(["/devices"]);

    expect(
      await screen.findByRole("heading", { level: 1, name: "终端合规治理平台" }),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("语言")).toHaveValue("zh-CN");
    expect(screen.getByLabelText("时区")).toHaveValue("Asia/Shanghai");
    expect(await screen.findByText("实时已连接")).toBeInTheDocument();
    expect(await screen.findByText("FIN-***-01")).toBeInTheDocument();
  });

  it("按租户配置渲染品牌、文案覆盖、主题，并支持语言与时区切换", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/portal/config" && method === "GET") {
        const regionId = (init?.headers as Record<string, string>)?.["X-Region-Id"];
        return json({
          tenantId: "11111111-1111-4111-8111-111111111111",
          regionId:
            regionId ?? "22222222-2222-4222-8222-222222222222",
          brandName: "ACME 合规云",
          logoText: "ACME",
          themePrimaryColor: "#0f766e",
          themeHeaderBg: "#102a43",
          themeSiderBg: "#0b1b3a",
          defaultLocale: "zh-CN",
          timezone: "Asia/Shanghai",
          copy: {
            "zh-CN": {
              "app.title": "ACME 门户",
              "notice.banner": "计划维护窗口：周六 02:00-03:00",
            },
          },
          version: 3,
          updatedBy: "admin",
          updatedAt: "2026-12-25T00:00:00Z",
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"]);

    expect(
      await screen.findByRole("heading", { level: 1, name: "ACME 门户" }),
    ).toBeInTheDocument();
    expect(screen.getByText("计划维护窗口：周六 02:00-03:00")).toBeInTheDocument();
    expect(await screen.findByText("FIN-***-01")).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("语言"), { target: { value: "en-US" } });

    expect(await screen.findByRole("link", { name: "Devices" })).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 2, name: "Devices" }),
    ).toBeInTheDocument();
    // 英文文案未覆盖时回退租户品牌名称
    expect(
      screen.getByRole("heading", { level: 1, name: "ACME 合规云" }),
    ).toBeInTheDocument();
    expect(window.localStorage.getItem("tcgp.portal.locale")).toBe("en-US");

    fireEvent.change(screen.getByLabelText("Timezone"), { target: { value: "UTC" } });

    await waitFor(() =>
      expect(screen.getAllByText(/（UTC）/).length).toBeGreaterThan(0),
    );
    expect(window.localStorage.getItem("tcgp.portal.timezone")).toBe("UTC");

    fireEvent.change(screen.getByLabelText("Language"), { target: { value: "zh-CN" } });
    expect(await screen.findByRole("link", { name: "设备资产" })).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 1, name: "ACME 门户" }),
    ).toBeInTheDocument();
  });
});
