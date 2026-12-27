import { expect, test } from "@playwright/test";
import { openMockedPage } from "../fixtures";

test.describe("@visual 门户视觉回归基线", () => {
  test("@visual 设备表格页（主题 + 表格）", async ({ page }) => {
    await openMockedPage(page, "/devices");
    await expect(page.getByRole("heading", { level: 2, name: "设备资产", exact: true })).toBeVisible();
    await expect(page.getByRole("table", { name: "设备资产列表", exact: true })).toBeVisible();
    await expect(page).toHaveScreenshot("devices-table.png", { fullPage: true });
  });

  test("@visual 系统设置表单页（主题 + 表单）", async ({ page }) => {
    await openMockedPage(page, "/settings");
    await expect(page.getByRole("heading", { level: 2, name: "系统设置", exact: true })).toBeVisible();
    await expect(page.getByText("门户品牌、主题与文案", { exact: true })).toBeVisible();
    await expect(page).toHaveScreenshot("settings-form.png", { fullPage: true });
  });

  test("@visual 态势总览页（主题 + 卡片/图表区域）", async ({ page }) => {
    await openMockedPage(page, "/overview");
    await expect(page.getByRole("heading", { level: 2, name: "态势总览", exact: true })).toBeVisible();
    await expect(page.getByText("合规率", { exact: true }).first()).toBeVisible();
    await expect(page).toHaveScreenshot("overview-cards.png", { fullPage: true });
  });
});
