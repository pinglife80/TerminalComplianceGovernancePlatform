import { expect, test } from "@playwright/test";
import { mockPortalApi } from "../fixtures";

test("@states 懒加载模块失败时页面级错误边界降级且不白屏", async ({ page }) => {
  const mock = await mockPortalApi(page);
  await page.route("**/src/features/devices/DeviceListPage.tsx*", (route) => route.abort());
  await page.goto("/devices");

  await expect(page.getByRole("heading", { name: "页面加载失败", exact: true })).toBeVisible();
  await expect(page.getByText(/traceId: [0-9a-f]{32}/)).toBeVisible();
  await expect(page.getByRole("button", { name: "复制 traceId", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "重试", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "返回首页", exact: true })).toHaveAttribute(
    "href",
    "/devices",
  );
  const bodyText = await page.locator("body").innerText();
  expect(bodyText).not.toContain("DeviceListPage.tsx");
  expect(bodyText).not.toContain("dynamically imported module");
  mock.release();
});
