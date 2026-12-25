import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { REGIONS, TENANTS } from "../../shared/portal/catalog";
import { renderPortal } from "../../test/renderPortal";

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

const REGION_ID = REGIONS[0].id;
const TENANT_ID = REGIONS[0].tenantId;

describe("系统设置页", () => {
  it("管理员初始化租户并更新当前区域治理配置且携带幂等键", async () => {
    const captured: {
      url: string;
      method: string;
      headers: Record<string, string>;
      body: Record<string, unknown>;
    }[] = [];
    const now = new Date().toISOString();
    let region = {
      tenantId: TENANT_ID,
      regionId: REGION_ID,
      name: "上海园区",
      timezone: "Asia/Shanghai",
      dataRetentionDays: 365,
      crossBorderPolicy: "DENY",
      status: "ACTIVE",
      createdBy: "system",
      updatedBy: "system",
      createdAt: now,
      updatedAt: now,
      version: 0,
    };
    let tenant = {
      tenantId: TENANT_ID,
      name: TENANTS[0].name,
      status: "ACTIVE",
      regions: [region],
      createdBy: "system",
      updatedBy: "system",
      createdAt: now,
      updatedAt: now,
      version: 0,
    };

    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname === "/api/v1/tenants" && method === "GET") {
        return json({ items: [tenant], page: 1, pageSize: 20, total: 1 });
      }
      if (url.pathname === "/api/v1/tenants" && method === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        region = {
          ...region,
          name: String(body.regionName ?? body.name),
          timezone: String(body.timezone ?? "UTC"),
          dataRetentionDays: Number(body.dataRetentionDays ?? 365),
          crossBorderPolicy: String(body.crossBorderPolicy ?? "DENY"),
          createdBy: "portal-demo",
          updatedBy: "portal-demo",
          version: 1,
        };
        tenant = {
          ...tenant,
          name: String(body.name),
          regions: [region],
          createdBy: "portal-demo",
          updatedBy: "portal-demo",
          version: 1,
        };
        return json(tenant, 201);
      }
      if (url.pathname === `/api/v1/regions/${REGION_ID}` && method === "PATCH") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        region = {
          ...region,
          name: String(body.name ?? region.name),
          timezone: String(body.timezone ?? region.timezone),
          dataRetentionDays: Number(body.dataRetentionDays ?? region.dataRetentionDays),
          crossBorderPolicy: String(body.crossBorderPolicy ?? region.crossBorderPolicy),
          status: String(body.status ?? region.status),
          updatedBy: "portal-demo",
          updatedAt: new Date().toISOString(),
          version: region.version + 1,
        };
        tenant = { ...tenant, regions: [region] };
        return json(region);
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/settings"], "admin");

    expect(await screen.findByRole("heading", { level: 2, name: /系统设置/ })).toBeInTheDocument();
    expect(await screen.findByText("区域治理配置")).toBeInTheDocument();
    expect(
      await screen.findByText("当前租户/区域尚未初始化，展示默认治理配置（version=0）。"),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "初始化租户" }));
    const tenantSubmit = await screen.findByRole("button", { name: "提交初始化" });
    const tenantDialog = tenantSubmit.closest(".ant-modal") as HTMLElement;
    fireEvent.change(within(tenantDialog).getByLabelText("租户名称"), {
      target: { value: "华东制造集团" },
    });
    fireEvent.change(within(tenantDialog).getByLabelText("区域名称"), {
      target: { value: "上海园区" },
    });
    fireEvent.change(within(tenantDialog).getByLabelText("时区（IANA）"), {
      target: { value: "Asia/Shanghai" },
    });
    fireEvent.change(within(tenantDialog).getByLabelText("数据留存天数"), {
      target: { value: "730" },
    });
    fireEvent.click(within(tenantDialog).getByRole("button", { name: "提交初始化" }));

    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].url).toBe("/api/v1/tenants");
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].headers["X-Roles"]).toBe("ADMIN");
    expect(captured[0].body).toMatchObject({
      name: "华东制造集团",
      regionName: "上海园区",
      timezone: "Asia/Shanghai",
      dataRetentionDays: 730,
      crossBorderPolicy: "DENY",
    });
    expect(await screen.findByText(/租户 华东制造集团 已初始化/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "编辑当前区域" })).toBeEnabled();

    fireEvent.click(screen.getByRole("button", { name: "编辑当前区域" }));
    const regionSubmit = await screen.findByRole("button", { name: "保存区域配置" });
    const regionDialog = regionSubmit.closest(".ant-modal") as HTMLElement;
    fireEvent.change(within(regionDialog).getByLabelText("时区（IANA）"), {
      target: { value: "Asia/Tokyo" },
    });
    fireEvent.change(within(regionDialog).getByLabelText("数据留存天数"), {
      target: { value: "1095" },
    });
    fireEvent.click(within(regionDialog).getByRole("button", { name: "保存区域配置" }));

    await waitFor(() => expect(captured).toHaveLength(2));
    expect(captured[1].url).toBe(`/api/v1/regions/${REGION_ID}`);
    expect(captured[1].method).toBe("PATCH");
    expect(captured[1].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[1].body).toMatchObject({
      name: "上海园区",
      timezone: "Asia/Tokyo",
      dataRetentionDays: 1095,
      crossBorderPolicy: "DENY",
      status: "ACTIVE",
    });
    expect(await screen.findByText(/区域 上海园区 已更新到 v2/)).toBeInTheDocument();
  });

  it("只读角色可查看治理配置但禁用初始化与编辑", async () => {
    renderPortal(["/settings"], "observer");

    expect(await screen.findByRole("heading", { level: 2, name: /系统设置/ })).toBeInTheDocument();
    expect(await screen.findByText("区域治理配置")).toBeInTheDocument();
    expect(screen.getByText("当前角色只读：仅可查看租户与区域治理配置。")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "初始化租户" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "编辑当前区域" })).toBeDisabled();
    expect(await screen.findByText("Asia/Shanghai")).toBeInTheDocument();
  });
});
