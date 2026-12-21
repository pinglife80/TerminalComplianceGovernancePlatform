import { expect, test } from "@playwright/test";
import { journeyIds } from "./journey-data";

test.beforeEach(async ({ page }, testInfo) => {
  const ids = journeyIds();
  await testInfo.attach("smoke-journey-ids.json", {
    contentType: "application/json",
    body: JSON.stringify(ids, null, 2),
  });
  await page.goto("/devices");
  await page.locator("#tenant-switch").selectOption(ids.TENANT_ID);
  await page.locator("#region-switch").selectOption(ids.REGION_ID);
  await expect(page.locator("#tenant-switch")).toHaveValue(ids.TENANT_ID);
  await expect(page.locator("#region-switch")).toHaveValue(ids.REGION_ID);
});

test("@journey 真实设备关联与 L3 明示确认审计", async ({ page }) => {
  const ids = journeyIds();
  const search = page.getByRole("searchbox", { name: "搜索设备", exact: true });
  await expect(search).toBeVisible();
  await search.fill(ids.DEVICE_ID_HASH);
  await search.press("Enter");
  await expect(page.locator(`[title="${ids.DEVICE_ID_HASH}"]`)).toBeVisible();

  await page.getByRole("button", { name: "查看明文：主机名", exact: true }).first().click();
  await expect(page.getByText(/该字段属于 L3 敏感数据/).last()).toBeVisible();
  await page.getByRole("button", { name: "确认查看", exact: true }).click();
  await expect(page.getByText("已查看主机名明文，审计事件已记录", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("明文 · 审计已记录", { exact: true })).toBeVisible();
});

test("@journey 真实检测结果关联 RESULT_ID / DEVICE_ID_HASH / RULE_ID", async ({ page }) => {
  const ids = journeyIds();
  await page.goto("/compliance-results");

  await expect(page.getByText(ids.RESULT_ID, { exact: true })).toBeVisible();
  await expect(page.locator(`[title="${ids.DEVICE_ID_HASH}"]`)).toBeVisible();
  await expect(page.getByText(ids.RULE_ID, { exact: true }).first()).toBeVisible();
});

test("@journey 真实处置状态关联 ACTION_ID / COMMAND_ID", async ({ page }) => {
  const ids = journeyIds();
  await page.goto("/actions");

  await expect(page.getByText(ids.ACTION_ID ?? ids.COMMAND_ID, { exact: true })).toBeVisible();
  await expect(page.locator(`[title="${ids.COMMAND_ID}"]`).first()).toBeVisible();
});

test("@journey 真实规则发布记录关联 RULE_ID", async ({ page }) => {
  const ids = journeyIds();
  await page.goto("/rules");

  await expect(page.getByRole("table", { name: "规则发布记录", exact: true })).toBeVisible();
  await expect(page.getByText(ids.RULE_ID, { exact: true }).first()).toBeVisible();
});

test("@journey 真实审计链与 COMMAND_ID 资源可查询", async ({ page }) => {
  const ids = journeyIds();
  await page.goto("/audit");
  await expect(page.getByText("通过", { exact: true })).toBeVisible();

  const resource = ids.AUDIT_RESOURCE ?? ids.COMMAND_ID;
  await page.getByLabel("按资源筛选", { exact: true }).fill(resource);
  await expect(page.locator(`[title="${resource}"]`).first()).toBeVisible();
});

test("@journey 真实运行页聚合控制面与数据面", async ({ page }) => {
  await page.goto("/runtime");

  await expect(page.getByText("控制面与连通性", { exact: true })).toBeVisible();
  await expect(page.getByText("数据面健康 /api/v1/health", { exact: true })).toBeVisible();
  await expect(page.getByText("接入与标准化 /api/v1/ingest/stats", { exact: true })).toBeVisible();
  await expect(page.getByText("检测引擎 /api/v1/detection/stats", { exact: true })).toBeVisible();
  await expect(page.getByText("处置执行 /api/v1/enforcement/stats", { exact: true })).toBeVisible();
});
