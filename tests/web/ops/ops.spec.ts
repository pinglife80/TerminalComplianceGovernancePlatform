import { expect, test } from "@playwright/test";
import { CSRF_TOKEN, openMockedPage, REGION_ID } from "../fixtures";

interface CapturedRequest {
  path: string;
  method: string;
  headers: Record<string, string>;
}

test("@states @security OIDC 审批交互携带 CSRF 且不发送伪造身份头", async ({ page }) => {
  const requests: CapturedRequest[] = [];
  await openMockedPage(page, "/actions", {
    authMode: "oidc",
    onRequest: (path, _role, headers, method) => {
      requests.push({ path, method, headers });
    },
  });

  await expect(page.getByRole("heading", { name: "处置状态", exact: true })).toBeVisible();
  await expect(page.locator("#tenant-switch")).toHaveCount(0);
  await expect(page.locator("#role-switch")).toHaveCount(0);
  await page.locator(".user-menu summary").click();
  await expect(page.getByText("角色：区域运营", { exact: true })).toBeVisible();
  await expect(page.getByText("MFA 已验证", { exact: true })).toBeVisible();
  await expect(page.locator(".menu-session-hint")).toContainText("当前身份由服务端 OIDC 会话派生");
  await page.keyboard.press("Escape");

  const regionValues = await page
    .locator("#region-switch option")
    .evaluateAll((options) => options.map((option) => (option as HTMLOptionElement).value));
  expect(regionValues).toEqual([REGION_ID, "33333333-3333-4333-8333-333333333333"]);

  await page.getByRole("button", { name: "详情与审批", exact: true }).click();
  await expect(page.getByText("双人复核（需 2 名不同审批人）", { exact: true })).toBeVisible();
  await expect(page.getByText("已通过 1/2", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "通过审批", exact: true }).click();
  await page.getByLabel("审批意见", { exact: true }).fill("E2E 复核通过");
  await page.getByRole("button", { name: "确认通过", exact: true }).click();
  await expect(page.getByText("审批操作已完成", { exact: true })).toBeVisible();
  await expect(page.getByText(/操作已写入控制面审计/)).toBeVisible();
  await expect(page.getByRole("link", { name: "查看对应审计记录", exact: true })).toBeVisible();

  const actionsGet = requests.find(
    (item) => item.path === "/api/v1/actions" && item.method === "GET",
  );
  expect(actionsGet?.headers["x-region-id"]).toBe(REGION_ID);
  expect(actionsGet?.headers["x-tenant-id"]).toBeUndefined();
  expect(actionsGet?.headers["x-roles"]).toBeUndefined();
  expect(actionsGet?.headers["x-user-id"]).toBeUndefined();

  const approvePost = requests.find(
    (item) => item.path.endsWith(":approve") && item.method === "POST",
  );
  expect(approvePost?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
  expect(approvePost?.headers["idempotency-key"]).toBeTruthy();
  expect(approvePost?.headers["x-region-id"]).toBe(REGION_ID);
  expect(approvePost?.headers["x-tenant-id"]).toBeUndefined();
  expect(approvePost?.headers["x-roles"]).toBeUndefined();
  expect(approvePost?.headers["x-user-id"]).toBeUndefined();
});

test("@states 审批冲突 409 展示明确原因并保留弹窗", async ({ page }) => {
  await openMockedPage(page, "/actions", {
    authMode: "oidc",
    mutationMode: "conflict",
  });

  await page.getByRole("button", { name: "详情与审批", exact: true }).click();
  await page.getByRole("button", { name: "通过审批", exact: true }).click();
  await page.getByLabel("审批意见", { exact: true }).fill("并发审批测试");
  await page.getByRole("button", { name: "确认通过", exact: true }).click();

  await expect(page.getByText("状态冲突（409）", { exact: true })).toBeVisible();
  await expect(page.getByText("traceId: trace-conflict-409", { exact: true })).toBeVisible();
  await expect(page.getByRole("dialog")).toBeVisible();
});

test("@states @security 告警中心通知失败展示与 ACK 生命周期操作", async ({ page }) => {
  const requests: CapturedRequest[] = [];
  await openMockedPage(page, "/alerts", {
    authMode: "oidc",
    onRequest: (path, _role, headers, method) => {
      requests.push({ path, method, headers });
    },
  });

  await expect(page.getByRole("heading", { name: "告警中心", exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "告警列表", exact: true })).toBeVisible();
  await expect(page.getByText("通知渠道投递失败", { exact: true })).toBeVisible();
  await expect(page.getByText("通知失败告警", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "详情与处理", exact: true }).click();
  await expect(page.getByText("通知投递失败告警", { exact: true })).toBeVisible();
  await expect(page.getByText("事件时间线（通知状态）", { exact: true })).toBeVisible();
  await expect(page.getByText(/webhook 连续失败 3 次/)).toBeVisible();

  await page.getByRole("button", { name: "确认（ACK）", exact: true }).click();
  await page.getByLabel("处理说明", { exact: true }).fill("E2E 确认通知渠道故障");
  await page.getByRole("button", { name: "执行确认（ACK）", exact: true }).click();

  await expect(page.getByText("生命周期操作已完成", { exact: true })).toBeVisible();
  await expect(page.getByText(/alert\.ack/)).toBeVisible();
  await expect(page.getByText(/E2E 确认通知渠道故障/)).toBeVisible();

  const ackPost = requests.find(
    (item) => item.path.endsWith(":ack") && item.method === "POST",
  );
  expect(ackPost?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
  expect(ackPost?.headers["idempotency-key"]).toBeTruthy();
  expect(ackPost?.headers["x-roles"]).toBeUndefined();
});

test("@states 告警非法迁移 409 处理", async ({ page }) => {
  await openMockedPage(page, "/alerts", {
    authMode: "oidc",
    mutationMode: "conflict",
  });

  await page.getByRole("button", { name: "详情与处理", exact: true }).click();
  await page.getByRole("button", { name: "升级（ESCALATE）", exact: true }).click();
  await page.getByLabel("处理说明", { exact: true }).fill("并发升级测试");
  await page.getByRole("button", { name: "执行升级（ESCALATE）", exact: true }).click();

  await expect(page.getByText("非法状态迁移（409）", { exact: true })).toBeVisible();
  await expect(page.getByText("traceId: trace-conflict-409", { exact: true })).toBeVisible();
});

test("@states @security OIDC VIEWER 角色只读且 L3 明文保持脱敏", async ({ page }) => {
  await openMockedPage(page, "/devices", {
    authMode: "oidc",
    oidcRoles: ["VIEWER"],
  });

  await expect(page.locator("#role-switch")).toHaveCount(0);
  await page.locator(".user-menu summary").click();
  await expect(page.getByText("角色：只读观察员", { exact: true })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByText("FIN-***-01", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "查看明文", exact: true }).first()).toBeDisabled();

  await page.getByRole("link", { name: "告警中心", exact: true }).click();
  await page.getByRole("button", { name: "详情与处理", exact: true }).click();
  await expect(
    page.getByText("当前角色缺少 alert:write，仅可查看告警详情与事件。", { exact: true }),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "确认（ACK）", exact: true })).toBeDisabled();
});

test("@states OIDC 刷新会话与退出登录", async ({ page }) => {
  const requests: CapturedRequest[] = [];
  await openMockedPage(page, "/devices", {
    authMode: "oidc",
    onRequest: (path, _role, headers, method) => {
      requests.push({ path, method, headers });
    },
  });

  await expect(page.getByText("FIN-***-01", { exact: true })).toBeVisible();
  await page.locator(".user-menu summary").click();
  await page.getByRole("button", { name: "刷新会话", exact: true }).click();
  await expect
    .poll(() =>
      requests.some(
        (item) =>
          item.path === "/api/v1/auth/refresh" &&
          item.method === "POST" &&
          item.headers["x-csrf-token"] === CSRF_TOKEN,
      ),
    )
    .toBe(true);

  await page.getByRole("button", { name: "退出登录", exact: true }).click();
  await expect(page.getByText("未登录或会话已过期", { exact: true })).toBeVisible();
  await expect(page.locator("#tenant-switch")).toHaveCount(0);
  await expect(page.locator("#role-switch")).toHaveCount(0);
});

const OIDC_BASE_URL = process.env.WEB_OIDC_BASE_URL ?? "http://127.0.0.1:5174";

const LOGIN_STATES = [
  { name: "401 未登录", authMode: "unauthorized" as const, title: "未登录或会话已过期" },
  { name: "503 OIDC 未启用", authMode: "disabled" as const, title: "OIDC 认证未启用（503）" },
  { name: "503 依赖不可用", authMode: "unavailable" as const, title: "认证依赖暂时不可用（503）" },
  { name: "500 错误", authMode: "error" as const, title: "无法确认登录会话" },
  { name: "504 超时", authMode: "timeout" as const, title: "无法确认登录会话" },
];

for (const item of LOGIN_STATES) {
  test(`@states 登录页 ${item.name} 状态不暴露测试身份选择器`, async ({ page }) => {
    await openMockedPage(page, `${OIDC_BASE_URL}/devices`, { authMode: item.authMode });
    await expect(page.getByText(item.title, { exact: true })).toBeVisible();
    await expect(page.locator("#tenant-switch")).toHaveCount(0);
    await expect(page.locator("#role-switch")).toHaveCount(0);
    if (item.authMode === "unauthorized") {
      await expect(page.getByRole("button", { name: "使用 OIDC 登录", exact: true })).toBeVisible();
    }
    if (item.authMode === "disabled") {
      await expect(page.getByText(/不会启用本地测试身份选择器/)).toBeVisible();
    }
    if (item.authMode === "timeout") {
      await expect(page.getByText("BFF 请求超时", { exact: true })).toBeVisible();
    }
  });
}
