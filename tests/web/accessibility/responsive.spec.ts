import { expect, test } from "@playwright/test";
import { openMockedPage, PAGE_FIXTURES } from "../fixtures";

function parseDurationSeconds(raw: string): number {
  return Math.max(
    ...raw.split(",").map((item) => {
      const value = item.trim();
      if (value.endsWith("ms")) return Number.parseFloat(value) / 1000;
      if (value.endsWith("s")) return Number.parseFloat(value);
      return 0;
    }),
  );
}

for (const fixture of PAGE_FIXTURES) {
  test(`@states @a11y 200% 缩放代理（640x360）${fixture.title} 无横向溢出`, async ({ page }) => {
    await page.setViewportSize({ width: 640, height: 360 });
    await openMockedPage(page, fixture.path);
    await expect(page.getByRole("heading", { name: fixture.title, exact: true })).toBeVisible();
    const metrics = await page.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    }));
    expect(metrics.scrollWidth).toBeLessThanOrEqual(metrics.clientWidth + 1);
  });
}

test("@states @a11y 640x360 下折叠侧栏为抽屉导航并可键盘访问", async ({ page }) => {
  await page.setViewportSize({ width: 640, height: 360 });
  await openMockedPage(page, "/devices");
  await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();
  await expect(page.locator(".portal-sider")).toBeHidden();
  const navButton = page.getByRole("button", { name: "打开导航", exact: true });
  await expect(navButton).toBeVisible();
  await navButton.click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.getByRole("dialog").getByRole("link", { name: "告警中心", exact: true }).click();
  await expect(page.getByRole("heading", { name: "告警中心", exact: true })).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(0);
});

test("@states @a11y 键盘跳转、焦点可见、reduced-motion 与表格数字对齐", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await openMockedPage(page, "/devices");
  await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();

  await page.keyboard.press("Tab");
  await expect(page.locator(".skip-link")).toBeFocused();
  const skipStyle = await page.locator(".skip-link").evaluate((element) => {
    const style = getComputedStyle(element);
    return { outlineStyle: style.outlineStyle, outlineWidth: style.outlineWidth };
  });
  expect(skipStyle.outlineStyle).not.toBe("none");
  expect(Number.parseFloat(skipStyle.outlineWidth)).toBeGreaterThan(0);

  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/#main-content/);

  const transitionDuration = await page
    .locator("button")
    .first()
    .evaluate((element) => getComputedStyle(element).transitionDuration);
  expect(parseDurationSeconds(transitionDuration)).toBeLessThanOrEqual(0.001);

  const tableStyle = await page
    .getByRole("table", { name: "设备资产列表", exact: true })
    .evaluate((element) => {
      const style = getComputedStyle(element);
      return {
        fontVariantNumeric: style.fontVariantNumeric,
      };
    });
  expect(tableStyle.fontVariantNumeric).toContain("tabular-nums");

  const scrollMargin = await page
    .locator("#main-content")
    .evaluate((element) => getComputedStyle(element).scrollMarginTop);
  expect(Number.parseFloat(scrollMargin)).toBeGreaterThan(0);
});
