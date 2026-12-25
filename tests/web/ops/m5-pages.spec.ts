import { expect, test, type Page } from "@playwright/test";
import { CSRF_TOKEN, openMockedPage, REGION_ID } from "../fixtures";

interface CapturedRequest {
  path: string;
  url: string;
  method: string;
  headers: Record<string, string>;
}

function captureRequests(page: Page): CapturedRequest[] {
  const requests: CapturedRequest[] = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (url.pathname.startsWith("/api/v1/")) {
      requests.push({
        path: url.pathname,
        url: url.toString(),
        method: request.method(),
        headers: request.headers(),
      });
    }
  });
  return requests;
}

test("@states @security 态势总览展示四项 KPI、分布、趋势与实时告警流且不泄露 L3 明文", async ({
  page,
}) => {
  const requests = captureRequests(page);
  await openMockedPage(page, "/overview", {
    authMode: "oidc",
    oidcRoles: ["ADMIN"],
  });

  await expect(page.getByRole("heading", { name: "态势总览", exact: true })).toBeVisible();
  await expect(page.getByText("合规率", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("在线终端", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("未闭环告警", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("处置成功率", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("75.0%", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("80.0%", { exact: true }).first()).toBeVisible();

  const regionTable = page.getByRole("table", { name: "区域地理分布", exact: true });
  await expect(regionTable).toBeVisible();
  await expect(regionTable.getByText("上海园区", { exact: true })).toBeVisible();
  await expect(regionTable.getByText("苏州园区", { exact: true })).toBeVisible();

  const deviceTypeTable = page.getByRole("table", { name: "设备类型分布", exact: true });
  await expect(deviceTypeTable).toBeVisible();
  await expect(deviceTypeTable.getByText("工作站", { exact: true })).toBeVisible();

  await expect(page.getByRole("table", { name: "合规率趋势", exact: true })).toBeVisible();
  const alertTable = page.getByRole("table", { name: "实时告警流", exact: true });
  await expect(alertTable).toBeVisible();
  await expect(alertTable.getByText("通知渠道投递失败", { exact: true })).toBeVisible();

  await expect(page.getByText("FIN-***-01", { exact: true })).toHaveCount(0);
  await expect(page.getByText("192.0.2.23", { exact: true })).toHaveCount(0);

  const complianceRequests = requests.filter(
    (item) => item.path === "/api/v1/reports/compliance" && item.method === "GET",
  );
  expect(complianceRequests.length).toBeGreaterThan(0);
  const trendRequest = complianceRequests.find((item) => item.url.includes("from="));
  expect(trendRequest).toBeTruthy();
  expect(trendRequest?.headers["x-region-id"]).toBe(REGION_ID);
  expect(trendRequest?.headers["x-tenant-id"]).toBeUndefined();
  expect(trendRequest?.headers["x-roles"]).toBeUndefined();
  expect(requests.some((item) => item.path === "/api/v1/reports/regions")).toBe(true);
  expect(
    requests.some(
      (item) => item.path === "/api/v1/devices" && item.url.includes("status=ONLINE"),
    ),
  ).toBe(true);
  expect(requests.some((item) => item.path === "/api/v1/alerts")).toBe(true);
});

test("@states @security 模型治理管理员发布/路由请求携带 CSRF 与幂等键", async ({ page }) => {
  const requests = captureRequests(page);
  await openMockedPage(page, "/models", {
    authMode: "oidc",
    oidcRoles: ["ADMIN"],
  });

  await expect(page.getByRole("heading", { name: "模型治理", exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "模型治理列表", exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "模型版本列表", exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "模型漂移记录", exact: true })).toBeVisible();

  await page.getByLabel("发布版本", { exact: true }).fill("3");
  await page.getByLabel("灰度设备组", { exact: true }).fill("group-a,group-b");
  await page.getByLabel("灰度比例", { exact: true }).fill("25");
  await page.getByRole("button", { name: /发布模型/ }).click();
  await expect(page.getByText(/模型发布已完成/)).toBeVisible();

  const publishRequest = requests.find(
    (item) => item.path.endsWith(":publish") && item.method === "POST",
  );
  expect(publishRequest?.headers["idempotency-key"]).toBeTruthy();
  expect(publishRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
  expect(publishRequest?.headers["x-region-id"]).toBe(REGION_ID);
  expect(publishRequest?.headers["x-roles"]).toBeUndefined();
  expect(publishRequest?.headers["x-tenant-id"]).toBeUndefined();

  await page.getByLabel("路由设备组", { exact: true }).fill("group-a");
  await page.getByRole("button", { name: /解析路由/ }).click();
  await expect(page.getByText("CANARY", { exact: true })).toBeVisible();
  expect(
    requests.some((item) => item.path.endsWith(":routing") && item.method === "GET"),
  ).toBe(true);
});

test("@states @security OIDC VIEWER 模型治理只读且写操作禁用", async ({ page }) => {
  await openMockedPage(page, "/models", {
    authMode: "oidc",
    oidcRoles: ["VIEWER"],
  });

  await expect(page.getByRole("heading", { name: "模型治理", exact: true })).toBeVisible();
  await expect(page.getByText("当前角色只读", { exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "模型治理列表", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "注册模型版本", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: /发布模型/ })).toBeDisabled();
  await expect(page.getByRole("button", { name: "回滚模型", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "记录漂移", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "解析路由", exact: true })).toBeEnabled();
});
