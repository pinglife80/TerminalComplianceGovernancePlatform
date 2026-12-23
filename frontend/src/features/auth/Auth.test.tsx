import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { REGIONS, TENANTS } from "../../shared/portal/catalog";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}
const fallbackFetch = defaultFetch;

const TENANT_ID = TENANTS[0].id;
const REGION_ID = REGIONS[0].id;
const REGION_2_ID = REGIONS[1].id;

interface CapturedRequest {
  path: string;
  method: string;
  headers: Record<string, string>;
  credentials?: RequestCredentials;
  body?: unknown;
}

let captured: CapturedRequest[] = [];

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(fallbackFetch);
  vi.unstubAllEnvs();
  captured = [];
});

function json(body: unknown, status = 200, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

function apiError(status: number, code: string, message: string, reason: string, traceId = "trace-auth") {
  return json(
    {
      code,
      message,
      details: [{ field: "reason", reason }],
      traceId,
      retryable: status === 503,
    },
    status,
  );
}

function oidcSession(overrides: Record<string, unknown> = {}) {
  return {
    userId: "oidc-user-1",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    regions: [REGION_ID, REGION_2_ID],
    roles: ["OPERATOR"],
    csrfToken: "csrf-abc",
    mfaVerified: true,
    absoluteExpiresAt: new Date(Date.now() + 3_600_000).toISOString(),
    idleExpiresAt: new Date(Date.now() + 1_800_000).toISOString(),
    ...overrides,
  };
}

function pendingAction() {
  return {
    actionId: "action-oidc-pending",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceIdHash: "b".repeat(64),
    actionType: "BLOCK",
    target: "device",
    state: "CREATED",
    commandId: "cmd-oidc-001",
    ruleVersion: "v3",
    rollbackState: null,
    requireApproval: true,
    approvalState: "PENDING",
    requiredApprovals: 2,
    approvalExpiresAt: new Date(Date.now() + 600_000).toISOString(),
    approvals: [],
    createdAt: new Date().toISOString(),
    updatedAt: new Date().toISOString(),
  };
}

function installOidcMock(
  sessionOverrides: Record<string, unknown> = {},
  extra?: (url: URL, init?: RequestInit) => Promise<Response | undefined> | Response | undefined,
) {
  vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
    const url = new URL(String(input), "http://localhost");
    const method = (init?.method ?? "GET").toUpperCase();
    const headers = Object.fromEntries(new Headers(init?.headers).entries());
    captured.push({
      path: url.pathname,
      method,
      headers,
      credentials: init?.credentials,
      body: init?.body ? JSON.parse(String(init.body)) : undefined,
    });
    if (extra) {
      const response = await extra(url, init);
      if (response) {
        return response;
      }
    }
    if (url.pathname === "/api/v1/auth/session" && method === "GET") {
      const requestedRegion = headers["x-region-id"];
      return json(
        oidcSession({
          ...sessionOverrides,
          ...(requestedRegion ? { regionId: requestedRegion } : {}),
        }),
      );
    }
    if (url.pathname === "/api/v1/auth/refresh" && method === "POST") {
      return json(oidcSession({ ...sessionOverrides, csrfToken: "csrf-refreshed" }));
    }
    if (url.pathname === "/api/v1/auth/logout" && method === "POST") {
      return json({ logoutUrl: null, postLogoutRedirect: "/" });
    }
    return fallbackFetch(input, init);
  });
}

describe("OIDC 会话与门户认证", () => {
  it("生产 OIDC 会话派生身份与区域，不提供伪造身份选择器，写请求携带 CSRF", async () => {
    installOidcMock(
      { roles: ["OPERATOR"] },
      async (url, init) => {
        if (url.pathname === "/api/v1/actions" && (init?.method ?? "GET") === "GET") {
          return json({
            items: [pendingAction()],
            page: 1,
            pageSize: 20,
            total: 1,
            partial: false,
            failedRegions: [],
          });
        }
        if (url.pathname === "/api/v1/actions/action-oidc-pending:approve") {
          const body = JSON.parse(String(init?.body ?? "{}")) as { note?: string };
          return json({
            ...pendingAction(),
            state: "APPROVED",
            approvalState: "APPROVED",
            approvedBy: "oidc-user-1",
            approvalNote: body.note,
            approvals: [
              {
                approver: "oidc-user-1",
                decision: "APPROVED",
                note: body.note,
                singleOperator: false,
                decidedAt: new Date().toISOString(),
              },
            ],
          });
        }
        return undefined;
      },
    );

    renderPortal(["/actions"]);
    expect(await screen.findByRole("heading", { level: 2, name: /处置状态/ })).toBeInTheDocument();
    expect(await screen.findByText("action-oidc-pending")).toBeInTheDocument();

    expect(document.querySelector("#tenant-switch")).not.toBeInTheDocument();
    expect(document.querySelector("#role-switch")).not.toBeInTheDocument();
    expect(screen.queryByText("本地开发身份（非生产）")).not.toBeInTheDocument();
    expect(
      screen.getByText(/当前身份由服务端 OIDC 会话派生：用户 oidc-user-1/),
    ).toBeInTheDocument();
    expect(screen.getByText("角色：区域运营")).toBeInTheDocument();
    expect(screen.getByText("MFA 已验证")).toBeInTheDocument();

    const regionSelect = document.querySelector("#region-switch") as HTMLSelectElement;
    expect(Array.from(regionSelect.options).map((option) => option.value)).toEqual([
      REGION_ID,
      REGION_2_ID,
    ]);

    const actionsGet = captured.find(
      (item) => item.path === "/api/v1/actions" && item.method === "GET",
    );
    expect(actionsGet?.headers["x-region-id"]).toBe(REGION_ID);
    expect(actionsGet?.headers["x-tenant-id"]).toBeUndefined();
    expect(actionsGet?.headers["x-roles"]).toBeUndefined();
    expect(actionsGet?.headers["x-user-id"]).toBeUndefined();
    expect(actionsGet?.credentials).toBe("include");

    fireEvent.click(screen.getByRole("button", { name: "详情与审批" }));
    fireEvent.click(await screen.findByRole("button", { name: "通过审批" }));
    fireEvent.change(screen.getByLabelText("审批意见"), {
      target: { value: "OIDC 会话审批" },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认通过" }));

    expect(await screen.findByText("审批操作已完成")).toBeInTheDocument();
    const approvePost = captured.find((item) => item.path.endsWith(":approve"));
    expect(approvePost?.headers["x-csrf-token"]).toBe("csrf-abc");
    expect(approvePost?.headers["idempotency-key"]).toBeTruthy();
    expect(approvePost?.headers["x-region-id"]).toBe(REGION_ID);
    expect(approvePost?.headers["x-tenant-id"]).toBeUndefined();
    expect(approvePost?.headers["x-roles"]).toBeUndefined();
    expect(approvePost?.headers["x-user-id"]).toBeUndefined();
    expect(approvePost?.body).toEqual({ approved: true, note: "OIDC 会话审批" });
  });

  it("服务端 VIEWER 会话仅授予只读权限且 L3 明文保持脱敏", async () => {
    installOidcMock({ roles: ["VIEWER"] });

    renderPortal(["/devices"]);
    expect(await screen.findByText("FIN-***-01")).toBeInTheDocument();
    expect(screen.getByText("192.0.***.23")).toBeInTheDocument();
    expect(screen.getByText("角色：只读观察员")).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "查看明文" })[0]).toBeDisabled();

    const devicesGet = captured.find((item) => item.path === "/api/v1/devices");
    expect(devicesGet?.headers["x-roles"]).toBeUndefined();
    expect(devicesGet?.headers["x-user-id"]).toBeUndefined();
    expect(devicesGet?.headers["x-tenant-id"]).toBeUndefined();
  });

  it("切换区域仅限会话授权区域并向服务端会话确认", async () => {
    installOidcMock();

    renderPortal(["/devices"]);
    expect(await screen.findByText(/数据范围：华东制造集团 \/ 上海园区/)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("区域"), {
      target: { value: REGION_2_ID },
    });

    expect(
      await screen.findByText(/数据范围：华东制造集团 \/ 苏州园区/),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(
        captured.some(
          (item) =>
            item.path === "/api/v1/auth/session" && item.headers["x-region-id"] === REGION_2_ID,
        ),
      ).toBe(true);
    });
  });

  it("刷新会话与退出登录携带 CSRF，退出后回到登录页", async () => {
    installOidcMock();

    renderPortal(["/devices"]);
    expect(await screen.findByText("FIN-***-01")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "刷新会话" }));
    await waitFor(() => {
      const refresh = captured.find(
        (item) => item.path === "/api/v1/auth/refresh" && item.method === "POST",
      );
      expect(refresh?.headers["x-csrf-token"]).toBe("csrf-abc");
      expect(refresh?.headers["idempotency-key"]).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "退出登录" }));
    expect(await screen.findByText("未登录或会话已过期")).toBeInTheDocument();
    const logout = captured.find(
      (item) => item.path === "/api/v1/auth/logout" && item.method === "POST",
    );
    expect(logout?.headers["x-csrf-token"]).toBe("csrf-refreshed");
    expect(logout?.headers["idempotency-key"]).toBeTruthy();
    expect(document.querySelector("#tenant-switch")).not.toBeInTheDocument();
  });

  it("刷新会话返回 401 时回到未登录提示", async () => {
    installOidcMock({}, async (url, init) => {
      if (url.pathname === "/api/v1/auth/refresh" && (init?.method ?? "GET") === "POST") {
        return apiError(401, "AUTH_401", "会话刷新被拒绝", "refresh_invalid");
      }
      return undefined;
    });

    renderPortal(["/devices"]);
    expect(await screen.findByText("FIN-***-01")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "刷新会话" }));
    expect(await screen.findByText("未登录或会话已过期")).toBeInTheDocument();
    expect(screen.getByText(/会话刷新被拒绝/)).toBeInTheDocument();
  });
});

describe("登录页五态与 OIDC 未启用/依赖失败提示", () => {
  it("401 未登录时展示登录入口，登录入口 503 时展示未启用提示", async () => {
    vi.stubEnv("VITE_AUTH_MODE", "oidc");
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      captured.push({
        path: url.pathname,
        method,
        headers: Object.fromEntries(new Headers(init?.headers).entries()),
      });
      if (url.pathname === "/api/v1/auth/session") {
        return apiError(401, "AUTH_401", "未通过认证", "session_expired");
      }
      if (url.pathname === "/api/v1/auth/login") {
        return apiError(503, "DEP_503", "OIDC 认证未启用", "oidc_disabled");
      }
      return fallbackFetch(input, init);
    });

    renderPortal(["/devices"]);
    expect(await screen.findByText("未登录或会话已过期")).toBeInTheDocument();
    expect(
      screen.getByText(/未通过认证（session_expired）/),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "使用 OIDC 登录" }));
    expect(await screen.findByText("OIDC 认证未启用（503）")).toBeInTheDocument();
    expect(screen.getAllByText(/OIDC 认证未启用/).length).toBeGreaterThan(0);
    expect(document.querySelector("#role-switch")).not.toBeInTheDocument();
  });

  it("会话检查返回 OIDC 未启用 503 时展示禁用态，不误启用测试身份选择器", async () => {
    vi.stubEnv("VITE_AUTH_MODE", "oidc");
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/auth/session") {
        return apiError(503, "DEP_503", "OIDC 认证未启用", "oidc_disabled");
      }
      return fallbackFetch(input, init);
    });

    renderPortal(["/devices"]);
    expect(await screen.findByText("OIDC 认证未启用（503）")).toBeInTheDocument();
    expect(screen.getByText(/不会启用本地测试身份选择器/)).toBeInTheDocument();
    expect(document.querySelector("#tenant-switch")).not.toBeInTheDocument();
    expect(document.querySelector("#role-switch")).not.toBeInTheDocument();
  });

  it("会话检查依赖不可用 503 时展示可重试提示", async () => {
    vi.stubEnv("VITE_AUTH_MODE", "oidc");
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/auth/session") {
        return apiError(503, "DEP_503", "IdP 暂时不可用", "idp_unavailable");
      }
      return fallbackFetch(input, init);
    });

    renderPortal(["/devices"]);
    expect(await screen.findByText("认证依赖暂时不可用（503）")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "重试检查" })).toBeInTheDocument();
  });

  it("会话检查 500 或超时进入错误态并展示 traceId/超时信息", async () => {
    vi.stubEnv("VITE_AUTH_MODE", "oidc");
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/auth/session") {
        return apiError(500, "INTERNAL_500", "服务内部错误", "internal_error", "trace-500-auth");
      }
      return fallbackFetch(input, init);
    });

    renderPortal(["/devices"]);
    expect(await screen.findByText("无法确认登录会话")).toBeInTheDocument();
    expect(screen.getByText("traceId: trace-500-auth")).toBeInTheDocument();
  });

  it("会话检查超时进入错误态并提示请求超时", async () => {
    vi.stubEnv("VITE_AUTH_MODE", "oidc");
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/auth/session") {
        return json({ message: "timeout" }, 504);
      }
      return fallbackFetch(input, init);
    });

    renderPortal(["/devices"]);
    expect(await screen.findByText("无法确认登录会话")).toBeInTheDocument();
    expect(screen.getByText("BFF 请求超时")).toBeInTheDocument();
  });
});
