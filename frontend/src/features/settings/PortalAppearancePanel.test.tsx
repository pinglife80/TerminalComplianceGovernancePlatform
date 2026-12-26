import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}
const fallbackFetch = defaultFetch;

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(fallbackFetch);
});

interface CapturedPortalRequest {
  path: string;
  method: string;
  headers: Record<string, string>;
  body: Record<string, unknown>;
}

function capturePortalRequests() {
  const captured: CapturedPortalRequest[] = [];
  vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
    const url = new URL(String(input), "http://localhost");
    const method = (init?.method ?? "GET").toUpperCase();
    if (url.pathname.startsWith("/api/v1/portal/config")) {
      captured.push({
        path: url.pathname,
        method,
        headers: (init?.headers ?? {}) as Record<string, string>,
        body: init?.body ? (JSON.parse(String(init.body)) as Record<string, unknown>) : {},
      });
    }
    return fallbackFetch(input, init);
  });
  return captured;
}

describe("门户品牌/主题/文案配置面板（FR-POR-02/03、STD-DATA-001）", () => {
  it("管理员保存、切换默认语言并重置门户配置，写请求携带幂等键与管理员角色", async () => {
    const captured = capturePortalRequests();
    renderPortal(["/settings"], "admin");

    expect(await screen.findByText("门户品牌、主题与文案")).toBeInTheDocument();
    const panel = screen.getByText("门户品牌、主题与文案").closest(".ant-card") as HTMLElement;

    fireEvent.change(within(panel).getByLabelText("品牌名称"), {
      target: { value: "ACME 合规云" },
    });
    fireEvent.change(within(panel).getByLabelText("主题色"), {
      target: { value: "#0f766e" },
    });
    fireEvent.change(within(panel).getByLabelText("zh-CN · 应用标题"), {
      target: { value: "ACME 门户" },
    });
    fireEvent.change(within(panel).getByLabelText("zh-CN · 顶部提示条"), {
      target: { value: "计划维护窗口" },
    });
    fireEvent.click(within(panel).getByRole("button", { name: "保存门户配置" }));

    await waitFor(() => {
      expect(
        captured.filter((item) => item.method === "POST" && item.path === "/api/v1/portal/config"),
      ).toHaveLength(1);
    });
    const firstSave = captured.find(
      (item) => item.method === "POST" && item.path === "/api/v1/portal/config",
    );
    expect(firstSave?.headers["Idempotency-Key"]).toBeTruthy();
    expect(firstSave?.headers["X-Roles"]).toBe("ADMIN");
    expect(firstSave?.body).toMatchObject({
      brandName: "ACME 合规云",
      themePrimaryColor: "#0f766e",
      defaultLocale: "zh-CN",
      copy: {
        "zh-CN": {
          "app.title": "ACME 门户",
          "notice.banner": "计划维护窗口",
        },
      },
    });
    expect(
      await screen.findByRole("heading", { level: 1, name: "ACME 门户" }),
    ).toBeInTheDocument();
    expect(screen.getByText("计划维护窗口")).toBeInTheDocument();

    fireEvent.change(within(panel).getByLabelText("默认语言"), {
      target: { value: "en-US" },
    });
    fireEvent.click(within(panel).getByRole("button", { name: "保存门户配置" }));

    await waitFor(() => {
      expect(
        captured.filter((item) => item.method === "POST" && item.path === "/api/v1/portal/config"),
      ).toHaveLength(2);
    });
    const secondSave = captured
      .filter((item) => item.method === "POST" && item.path === "/api/v1/portal/config")
      .at(1);
    expect(secondSave?.body.defaultLocale).toBe("en-US");
    expect(await screen.findByRole("link", { name: "Devices" })).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 1, name: "ACME 合规云" }),
    ).toBeInTheDocument();

    const resetButton = await screen.findByRole("button", { name: "Reset to defaults" });
    fireEvent.click(resetButton);

    await waitFor(() => {
      expect(
        captured.filter((item) => item.method === "POST" && item.path === "/api/v1/portal/config:reset"),
      ).toHaveLength(1);
    });
    const reset = captured.find((item) => item.path === "/api/v1/portal/config:reset");
    expect(reset?.headers["Idempotency-Key"]).toBeTruthy();
    expect(
      await screen.findByRole("heading", { level: 1, name: "终端合规治理平台" }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: "设备资产" })).toBeInTheDocument();
  });

  it("管理员可保存草稿、预览差异、发布草稿并回滚历史版本，且配置通知模板与术语表", async () => {
    const captured = capturePortalRequests();
    renderPortal(["/settings"], "admin");

    expect(await screen.findByText("门户品牌、主题与文案")).toBeInTheDocument();
    const panel = screen.getByText("门户品牌、主题与文案").closest(".ant-card") as HTMLElement;

    fireEvent.change(within(panel).getByLabelText("品牌名称"), {
      target: { value: "草稿门户" },
    });
    fireEvent.change(within(panel).getByLabelText("通知模板覆盖（留空使用内置模板） · alert.subject"), {
      target: { value: "[告警] 终端合规" },
    });
    fireEvent.change(within(panel).getByLabelText("术语表覆盖（留空使用内置术语） · region"), {
      target: { value: "区域" },
    });

    fireEvent.click(within(panel).getByRole("button", { name: "预览修改" }));
    await waitFor(() => {
      expect(
        captured.filter((item) => item.method === "POST" && item.path === "/api/v1/portal/config:preview"),
      ).toHaveLength(1);
    });
    const previewRequest = captured.find(
      (item) => item.path === "/api/v1/portal/config:preview",
    );
    expect(previewRequest?.body).toMatchObject({
      notificationTemplates: { "alert.subject": "[告警] 终端合规" },
      glossary: { region: "区域" },
    });
    expect(await screen.findByText(/预览变更字段： brandName/)).toBeInTheDocument();

    fireEvent.click(within(panel).getByRole("button", { name: "保存草稿" }));
    await waitFor(() => {
      expect(
        captured.filter((item) => item.method === "POST" && item.path === "/api/v1/portal/config:draft"),
      ).toHaveLength(1);
    });
    expect((await screen.findAllByText(/草稿已保存/)).length).toBeGreaterThan(0);

    const publishButton = await within(panel).findByRole("button", { name: "发布 v1" });
    fireEvent.click(publishButton);
    await waitFor(() => {
      expect(
        captured.filter((item) => item.path === "/api/v1/portal/config/versions/1:publish"),
      ).toHaveLength(1);
    });
    expect(await screen.findByRole("heading", { level: 1, name: "草稿门户" })).toBeInTheDocument();

    fireEvent.change(within(panel).getByLabelText("品牌名称"), {
      target: { value: "第二版门户" },
    });
    fireEvent.click(within(panel).getByRole("button", { name: "保存草稿" }));
    await waitFor(() => {
      expect(
        captured.filter((item) => item.method === "POST" && item.path === "/api/v1/portal/config:draft"),
      ).toHaveLength(2);
    });
    const publishV2 = await within(panel).findByRole("button", { name: "发布 v2" });
    fireEvent.click(publishV2);
    await waitFor(() => {
      expect(
        captured.filter((item) => item.path === "/api/v1/portal/config/versions/2:publish"),
      ).toHaveLength(1);
    });

    const rollbackButton = await within(panel).findByRole("button", { name: "回滚 v1" });
    fireEvent.click(rollbackButton);
    await waitFor(() => {
      expect(
        captured.filter((item) => item.path === "/api/v1/portal/config:rollback"),
      ).toHaveLength(1);
    });
    const rollbackRequest = captured.find((item) => item.path === "/api/v1/portal/config:rollback");
    expect(rollbackRequest?.body).toMatchObject({ targetVersion: 1 });
    expect(await screen.findByRole("heading", { level: 1, name: "草稿门户" })).toBeInTheDocument();
    expect((await screen.findAllByText(/已回滚/)).length).toBeGreaterThan(0);
  });

  it("只读角色可查看门户配置但禁用保存与重置", async () => {
    renderPortal(["/settings"], "observer");

    expect(await screen.findByText("门户品牌、主题与文案")).toBeInTheDocument();
    expect(
      screen.getByText("当前角色只读：仅可查看门户配置。"),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("品牌名称")).toBeDisabled();
    expect(screen.getByRole("button", { name: "保存门户配置" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "恢复默认配置" })).toBeDisabled();
  });

  it("保存校验失败（422）时提示明确原因且保持原配置", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/portal/config" && method === "POST") {
        return new Response(
          JSON.stringify({
            code: "VAL_422",
            message: "themePrimaryColor 必须为 #RRGGBB 颜色值",
            details: [{ field: "themePrimaryColor", reason: "非法颜色" }],
            traceId: "trace-val",
            retryable: false,
          }),
          { status: 422, headers: { "Content-Type": "application/json" } },
        );
      }
      return fallbackFetch(input, init);
    });
    renderPortal(["/settings"], "admin");

    expect(await screen.findByText("门户品牌、主题与文案")).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("品牌名称"), { target: { value: "错误配置" } });
    fireEvent.click(screen.getByRole("button", { name: "保存门户配置" }));

    expect(await screen.findByText(/参数校验失败（422）/)).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 1, name: "终端合规治理平台" }),
    ).toBeInTheDocument();
  });
});
