import { expect, test } from "@playwright/test";
import { openMockedPage } from "../fixtures";

interface CapturedRequest {
  path: string;
  method: string;
  headers: Record<string, string>;
  body: string;
}

test("@states @security 门户语言与时区切换并展示实时连接状态", async ({ page }) => {
  await openMockedPage(page, "/devices");

  await expect(page.getByRole("heading", { level: 2, name: "设备资产", exact: true })).toBeVisible();
  await page.locator(".user-menu summary").click();
  await expect(page.locator("#locale-switch")).toHaveValue("zh-CN");
  await expect(page.locator("#timezone-switch")).toHaveValue("Asia/Shanghai");
  await expect(page.getByText("实时连接中", { exact: true })).toBeVisible();

  await page.locator("#locale-switch").selectOption("en-US");
  await expect(page.getByRole("link", { name: "Devices", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: "Devices", exact: true })).toBeVisible();
  await expect(page.locator("#locale-switch")).toHaveAttribute("aria-label", "Language");
  await expect(page.getByRole("table", { name: "Device asset list", exact: true })).toBeVisible();
  await expect(page.getByText("Device summary", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: /View plaintext/ }).first()).toBeVisible();

  await page.locator("#timezone-switch").selectOption("UTC");
  await expect(page.locator("#timezone-switch")).toHaveValue("UTC");
  await expect(page.getByText(/（UTC）/).first()).toBeVisible();

  await page.getByRole("link", { name: "Alerts", exact: true }).click();
  await expect(page.getByRole("heading", { level: 2, name: "Alert Center", exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "Alert list", exact: true })).toBeVisible();

  await page.locator(".user-menu summary").click();
  await page.locator("#locale-switch").selectOption("zh-CN");
  await expect(page.getByRole("heading", { level: 2, name: "告警中心", exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "告警列表", exact: true })).toBeVisible();
  await expect(page.locator("#timezone-switch")).toHaveValue("UTC");
});

test("@states @security 门户配置只读角色禁止保存，管理员保存与重置写入审计", async ({ page }) => {
  const requests: CapturedRequest[] = [];
  await openMockedPage(page, "/settings", {
    onRequest: (path, _role, headers, method) => {
      if (path.startsWith("/api/v1/portal/config")) {
        requests.push({ path, method, headers, body: "" });
      }
    },
  });

  await expect(page.getByText("门户品牌、主题与文案", { exact: true })).toBeVisible();
  await expect(page.getByText("当前角色只读：仅可查看门户配置。", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "保存门户配置", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "恢复默认配置", exact: true })).toBeDisabled();

  await page.locator("#role-switch").selectOption("admin");
  await expect(page.getByText("当前角色只读：仅可查看门户配置。", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "保存门户配置", exact: true })).toBeEnabled();

  await page.getByLabel("品牌名称", { exact: true }).fill("ACME 合规云");
  await page.getByLabel("主题色", { exact: true }).fill("#0f766e");
  await page.getByLabel("zh-CN · 应用标题", { exact: true }).fill("ACME 门户");
  await page.getByLabel("zh-CN · 顶部提示条", { exact: true }).fill("维护窗口通知");
  await page.getByRole("button", { name: "保存门户配置", exact: true }).click();

  await expect(
    page.getByText("门户配置已保存并写入 portal.config.update 审计。", { exact: true }),
  ).toBeVisible();
  await expect(page.getByRole("heading", { level: 1, name: "ACME 门户", exact: true })).toBeVisible();
  await expect(page.getByText("维护窗口通知", { exact: true })).toBeVisible();

  const saveRequest = requests.find(
    (item) => item.path === "/api/v1/portal/config" && item.method === "POST",
  );
  expect(saveRequest?.headers["idempotency-key"]).toBeTruthy();
  expect(saveRequest?.headers["x-roles"]).toBe("ADMIN");

  await page.getByRole("button", { name: "恢复默认配置", exact: true }).click();
  await expect(
    page.getByText("门户配置已恢复默认并写入 portal.config.reset 审计。", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { level: 1, name: "终端合规治理平台", exact: true }),
  ).toBeVisible();
  expect(
    requests.some(
      (item) => item.path === "/api/v1/portal/config:reset" && item.method === "POST",
    ),
  ).toBe(true);
});
