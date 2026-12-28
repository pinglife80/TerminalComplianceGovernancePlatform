import { expect, test } from "@playwright/test";
import { openMockedPage } from "../fixtures";

test.describe("门户 UX 回归（STD-FE-001、NFR-I18N-01、FR-POR-03）", () => {
  test("@states @a11y 390px 移动端顶栏不溢出、区域可用且菜单不越界并可关闭", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openMockedPage(page, "/devices", { authMode: "oidc" });
    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();

    const metrics = await page.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    }));
    expect(metrics.scrollWidth).toBeLessThanOrEqual(metrics.clientWidth + 1);

    const brand = await page.locator(".portal-brand").boundingBox();
    expect(brand?.width ?? 0).toBeGreaterThan(60);
    const regionSelect = page.locator("#region-switch");
    await expect(regionSelect).toBeVisible();
    const regionBox = await regionSelect.boundingBox();
    expect(regionBox?.width ?? 0).toBeGreaterThan(70);
    expect(regionBox?.height ?? 0).toBeGreaterThanOrEqual(28);

    const userSummary = page.locator(".user-menu summary");
    await expect(userSummary).toHaveText("用户菜单");
    await expect(userSummary).not.toContainText("oidc-operator-001");

    const helpSummary = page.locator(".help-menu summary");
    await helpSummary.click();
    const panelBox = await page.locator(".help-panel").boundingBox();
    expect(panelBox?.x ?? -1).toBeGreaterThanOrEqual(0);
    expect((panelBox?.x ?? 0) + (panelBox?.width ?? 0)).toBeLessThanOrEqual(390);

    await page.keyboard.press("Escape");
    await expect
      .poll(() => page.locator(".help-menu").evaluate((element) => (element as HTMLDetailsElement).open))
      .toBe(false);
    await expect(helpSummary).toBeFocused();

    await helpSummary.click();
    await page.locator("h2").first().click();
    await expect
      .poll(() => page.locator(".help-menu").evaluate((element) => (element as HTMLDetailsElement).open))
      .toBe(false);

    await helpSummary.click();
    await page.getByRole("button", { name: "打开导航", exact: true }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await expect
      .poll(() => page.locator(".help-menu").evaluate((element) => (element as HTMLDetailsElement).open))
      .toBe(false);
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  test("@states @a11y 640x360 顶栏控件不被压扁，会话说明默认折叠且说明卡片可展开", async ({ page }) => {
    await page.setViewportSize({ width: 640, height: 360 });
    await openMockedPage(page, "/rules", { authMode: "oidc", oidcRoles: ["ADMIN"] });
    await expect(page.getByRole("heading", { name: "规则治理", exact: true })).toBeVisible();

    const metrics = await page.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    }));
    expect(metrics.scrollWidth).toBeLessThanOrEqual(metrics.clientWidth + 1);

    const brand = await page.locator(".portal-brand").boundingBox();
    expect(brand?.width ?? 0).toBeGreaterThan(80);
    const regionBox = await page.locator("#region-switch").boundingBox();
    expect(regionBox?.width ?? 0).toBeGreaterThan(70);
    expect(regionBox?.height ?? 0).toBeGreaterThanOrEqual(28);

    await expect(page.locator(".scope-banner-text")).toContainText("数据范围：");
    await expect(page.locator(".scope-banner-hint")).toBeHidden();
    await page.locator(".scope-banner-details summary").click();
    await expect(page.locator(".scope-banner-hint")).toBeVisible();

    const notice = page.locator(".page-info-notice").filter({ hasText: "操作审计提示" });
    await expect(notice.locator(".page-info-notice-body")).toBeHidden();
    const toggle = notice.getByRole("button", { name: "展开说明", exact: true });
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    await toggle.click();
    await expect(notice.locator(".page-info-notice-body")).toBeVisible();
    await expect(page.getByRole("button", { name: "收起说明", exact: true })).toHaveAttribute(
      "aria-expanded",
      "true",
    );
  });

  test("@states 1024px 顶栏允许换行不拥挤，英文界面角色与数据范围本地化正确", async ({ page }) => {
    await page.setViewportSize({ width: 1024, height: 768 });
    await openMockedPage(page, "/devices", { authMode: "oidc" });
    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();

    const metrics = await page.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    }));
    expect(metrics.scrollWidth).toBeLessThanOrEqual(metrics.clientWidth + 1);

    const brand = await page.locator(".portal-brand").boundingBox();
    expect(brand?.width ?? 0).toBeGreaterThan(120);
    const search = await page.locator(".portal-search").boundingBox();
    expect(search?.width ?? 0).toBeGreaterThanOrEqual(150);
    const regionLabel = page.locator('label[for="region-switch"]');
    await expect(regionLabel).toBeVisible();
    const labelBox = await regionLabel.boundingBox();
    expect(labelBox?.height ?? 99).toBeLessThan(28);

    await page.locator(".user-menu summary").click();
    await page.locator("#locale-switch").selectOption("en-US");
    await expect(page.getByRole("heading", { name: "Devices", exact: true })).toBeVisible();
    await expect(page.getByText("Role: Regional Operator", { exact: true })).toBeVisible();
    await expect(
      page.getByText("Data scope: 华东制造集团 / 上海园区", { exact: true }),
    ).toBeVisible();
    await expect(page.locator(".user-menu summary")).toHaveText("User menu");
    await expect(page.locator(".help-menu summary")).toHaveText("Help");
    await expect(page.locator("body")).not.toContainText("Role: 区域运营");
    await expect(page.locator("body")).not.toContainText("Data scope:华东制造集团");
  });

  test("@states 窄屏保存视图默认折叠，展开后触控控件高度不低于 32px", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openMockedPage(page, "/devices", { authMode: "oidc" });
    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();

    const toggle = page.locator(".saved-view-toggle");
    await expect(toggle).toBeVisible();
    await expect(page.locator(".saved-view-bar")).toBeHidden();
    await toggle.click();
    await expect(page.locator(".saved-view-bar")).toBeVisible();
    const saveBox = await page
      .getByRole("button", { name: "保存当前视图", exact: true })
      .boundingBox();
    expect(saveBox?.height ?? 0).toBeGreaterThanOrEqual(32);
  });

  test("@states 中文按钮文案不插入多余空格", async ({ page }) => {
    await openMockedPage(page, "/devices", { authMode: "oidc" });
    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "刷新", exact: true })).toBeVisible();
    const spacedButtons = await page.evaluate(() =>
      [...document.querySelectorAll("button")]
        .map((button) => button.textContent?.trim() ?? "")
        .filter((text) => /^[\u4e00-\u9fa5][ \u3000]+[\u4e00-\u9fa5]$/.test(text)),
    );
    expect(spacedButtons).toEqual([]);
  });

  test("@states @a11y 390px 告警详情弹窗单列展示，标签不竖排", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openMockedPage(page, "/alerts", { authMode: "oidc" });
    await expect(page.getByRole("heading", { name: "告警中心", exact: true })).toBeVisible();

    await page.getByRole("button", { name: "详情与处理", exact: true }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    // 等待弹窗入场缩放动画结束（以弹窗宽度稳定为标志），避免量到动画中间态尺寸。
    await expect.poll(async () => (await dialog.boundingBox())?.width ?? 0).toBeGreaterThan(300);
    const metrics = await page.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    }));
    expect(metrics.scrollWidth).toBeLessThanOrEqual(metrics.clientWidth + 1);

    const labelBoxes = await dialog.locator(".ant-descriptions-item-label").evaluateAll((cells) =>
      cells.map((cell) => {
        const rect = cell.getBoundingClientRect();
        const inner = cell.querySelector("span") ?? cell;
        const innerRect = inner.getBoundingClientRect();
        return {
          width: rect.width,
          innerHeight: innerRect.height,
          whiteSpace: getComputedStyle(cell).whiteSpace,
          text: cell.textContent?.trim() ?? "",
        };
      }),
    );
    expect(labelBoxes.length).toBeGreaterThan(0);
    for (const box of labelBoxes) {
      const cjkCount = (box.text.match(/[\u4e00-\u9fa5]/g) ?? []).length;
      expect(box.whiteSpace, `标签 ${box.text} 不换行`).toBe("nowrap");
      expect(box.width, `标签 ${box.text} 宽度`).toBeGreaterThanOrEqual(cjkCount * 10);
      expect(box.innerHeight, `标签 ${box.text} 高度`).toBeLessThanOrEqual(32);
    }
  });
});
