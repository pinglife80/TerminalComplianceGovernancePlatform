import { expect, test } from "@playwright/test";
import { openMockedPage } from "../fixtures";

test.describe("门户壳层与 UX 回归（STD-FE-001、NFR-I18N-01、FR-POR-03）", () => {
  test("@states @a11y 1744px 桌面壳层：分组侧栏、三区顶栏、无中部空洞且上下文不重复", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1744, height: 945 });
    await openMockedPage(page, "/devices", { authMode: "oidc" });
    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();

    const metrics = await page.evaluate(() => {
      const box = (sel: string) => {
        const el = document.querySelector(sel);
        if (!el) return null;
        const rect = el.getBoundingClientRect();
        return { x: rect.x, y: rect.y, w: rect.width, h: rect.height };
      };
      const header = document.querySelector(".portal-header");
      const controls = header
        ? [...header.querySelectorAll("a,button,summary,select,input")].filter((el) => {
            const rect = el.getBoundingClientRect();
            return rect.x >= 0 && rect.width > 0 && rect.height >= 24;
          }).length
        : -1;
      const scopeText = `${
        document.querySelector(".scope-tenant")?.textContent ?? ""
      } ${
        (document.querySelector("#region-switch") as HTMLSelectElement | null)?.selectedOptions[0]
          ?.textContent ?? ""
      }`;
      const breadcrumbText =
        document.querySelector(".portal-content .ant-breadcrumb")?.textContent ?? "";
      const siderScroll = document.querySelector(".sider-scroll");
      return {
        docScrollW: document.documentElement.scrollWidth,
        docClientW: document.documentElement.clientWidth,
        docScrollH: document.documentElement.scrollHeight,
        docClientH: document.documentElement.clientHeight,
        header: box(".portal-header"),
        brandZone: box(".portal-brand-zone"),
        brand: box(".portal-brand"),
        scope: box(".scope-switcher"),
        search: box(".portal-search"),
        actions: box(".portal-actions"),
        sider: box(".portal-sider"),
        title: box(".portal-content h2"),
        controls,
        groups: [...document.querySelectorAll(".portal-sider .nav-group-title")].map((el) =>
          (el.textContent ?? "").trim(),
        ),
        navLinks: document.querySelectorAll(".portal-sider .nav-item").length,
        navIcons: document.querySelectorAll(".portal-sider .nav-item svg").length,
        activeNav: document.querySelector(".portal-sider .nav-item[aria-current]")?.textContent?.trim(),
        activeAria: document.querySelector(".portal-sider .nav-item[aria-current]")?.getAttribute("aria-current"),
        siderScrollH: siderScroll?.scrollHeight ?? 0,
        siderClientH: siderScroll?.clientHeight ?? 0,
        regionChrome:
          (scopeText.match(/上海园区/g) ?? []).length +
          (breadcrumbText.match(/上海园区/g) ?? []).length,
        regionBody: (document.body.innerText.match(/上海园区/g) ?? []).length,
        scopeBanners: document.querySelectorAll(".scope-banner").length,
      };
    });

    expect(metrics.docScrollW).toBeLessThanOrEqual(metrics.docClientW + 1);
    expect(metrics.docScrollH).toBe(metrics.docClientH);
    expect(metrics.header?.h).toBeGreaterThanOrEqual(54);
    expect(metrics.header?.h).toBeLessThanOrEqual(58);
    expect(metrics.brandZone?.w).toBe(240);
    expect(metrics.brand?.w ?? 0).toBeGreaterThan(100);
    expect(metrics.sider?.w).toBe(240);
    expect(metrics.sider?.h ?? 0).toBeGreaterThan(800);
    expect(metrics.groups).toEqual(["态势与资产", "规则与策略", "区域协同", "审计与报表", "平台治理"]);
    expect(metrics.navLinks).toBe(18);
    expect(metrics.navIcons).toBe(18);
    expect(metrics.activeNav).toBe("设备资产");
    expect(metrics.activeAria).toBe("page");
    expect(metrics.siderScrollH).toBeLessThanOrEqual(metrics.siderClientH + 1);
    expect(metrics.controls).toBeLessThanOrEqual(5);
    expect(metrics.search?.w ?? 0).toBeGreaterThanOrEqual(360);
    expect(metrics.title?.y ?? 999).toBeLessThan(140);
    expect(metrics.regionChrome).toBeLessThanOrEqual(2);
    expect(metrics.regionBody).toBeLessThanOrEqual(4);
    expect(metrics.scopeBanners).toBe(0);

    // 搜索框在顶栏主区域居中，左右不出现旧版 700px 级空洞。
    const topbarCenter = (240 + 1744) / 2;
    const searchCenter = (metrics.search?.x ?? 0) + (metrics.search?.w ?? 0) / 2;
    expect(Math.abs(searchCenter - topbarCenter)).toBeLessThanOrEqual(20);
    const scopeEnd = (metrics.scope?.x ?? 0) + (metrics.scope?.w ?? 0);
    const searchStart = metrics.search?.x ?? 0;
    const searchEnd = searchStart + (metrics.search?.w ?? 0);
    const actionsStart = metrics.actions?.x ?? 0;
    expect(searchStart - scopeEnd).toBeLessThan(400);
    expect(actionsStart - searchEnd).toBeLessThan(400);
  });

  test("@states @a11y 1024 与 700 高度：折叠图标栏、单行顶栏、内部滚动且页面不滚动", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1024, height: 768 });
    await openMockedPage(page, "/devices", { authMode: "oidc" });
    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();

    const desktop = await page.evaluate(() => {
      const box = (sel: string) => {
        const el = document.querySelector(sel);
        if (!el) return null;
        const rect = el.getBoundingClientRect();
        return { x: rect.x, y: rect.y, w: rect.width, h: rect.height };
      };
      const sider = document.querySelector(".portal-sider");
      const scroll = document.querySelector(".sider-scroll");
      return {
        docScrollW: document.documentElement.scrollWidth,
        docClientW: document.documentElement.clientWidth,
        docScrollH: document.documentElement.scrollHeight,
        docClientH: document.documentElement.clientHeight,
        header: box(".portal-header"),
        brandMark: box(".brand-mark"),
        search: box(".portal-search"),
        sider: box(".portal-sider"),
        collapsed: sider?.classList.contains("is-collapsed"),
        overflowY: scroll ? getComputedStyle(scroll).overflowY : null,
        siderScrollH: scroll?.scrollHeight ?? 0,
        siderClientH: scroll?.clientHeight ?? 0,
        title: box(".portal-content h2"),
      };
    });
    expect(desktop.docScrollW).toBeLessThanOrEqual(desktop.docClientW + 1);
    expect(desktop.docScrollH).toBe(desktop.docClientH);
    expect(desktop.header?.h).toBeGreaterThanOrEqual(54);
    expect(desktop.header?.h).toBeLessThanOrEqual(58);
    expect(desktop.collapsed).toBe(true);
    expect(desktop.sider?.w).toBe(64);
    expect(desktop.brandMark?.w ?? 0).toBeGreaterThanOrEqual(24);
    expect(desktop.search?.w ?? 0).toBeGreaterThanOrEqual(180);
    expect(desktop.overflowY).toBe("auto");
    expect(desktop.siderScrollH).toBeGreaterThan(desktop.siderClientH);
    expect(desktop.title?.y ?? 999).toBeLessThan(140);
    await expect(page.getByRole("link", { name: "设备资产", exact: true })).toBeVisible();

    await page.getByRole("button", { name: "展开导航", exact: true }).click();
    await expect
      .poll(() => page.locator(".portal-sider").evaluate((el) => el.getBoundingClientRect().width))
      .toBe(240);
    expect(await page.evaluate(() => window.localStorage.getItem("tcgp.portal.siderCollapsed"))).toBe("0");
    await expect(page.locator(".portal-sider .nav-item-label").first()).toBeVisible();
    const expandedDoc = await page.evaluate(() => ({
      scrollW: document.documentElement.scrollWidth,
      clientW: document.documentElement.clientWidth,
      headerH: document.querySelector(".portal-header")?.getBoundingClientRect().height ?? 0,
    }));
    expect(expandedDoc.scrollW).toBeLessThanOrEqual(expandedDoc.clientW + 1);
    expect(expandedDoc.headerH).toBeLessThanOrEqual(58);
    await page.getByRole("button", { name: "收起导航", exact: true }).click();
    await expect
      .poll(() => page.locator(".portal-sider").evaluate((el) => el.getBoundingClientRect().width))
      .toBe(64);

    await page.setViewportSize({ width: 1744, height: 700 });
    await openMockedPage(page, "/overview", { authMode: "oidc" });
    await expect(page.getByRole("heading", { name: "态势总览", exact: true })).toBeVisible();
    const shortViewport = await page.evaluate(() => {
      const scroll = document.querySelector(".sider-scroll");
      const content = document.querySelector(".portal-content");
      if (content) content.scrollTop = 240;
      const headerRect = document.querySelector(".portal-header")?.getBoundingClientRect();
      const siderRect = document.querySelector(".portal-sider")?.getBoundingClientRect();
      return {
        docScrollH: document.documentElement.scrollHeight,
        docClientH: document.documentElement.clientHeight,
        headerY: headerRect?.y ?? -1,
        siderY: siderRect?.y ?? -1,
        siderOverflowY: scroll ? getComputedStyle(scroll).overflowY : null,
        siderScrollH: scroll?.scrollHeight ?? 0,
        siderClientH: scroll?.clientHeight ?? 0,
        contentScrollTop: content?.scrollTop ?? 0,
      };
    });
    expect(shortViewport.docScrollH).toBe(shortViewport.docClientH);
    expect(shortViewport.headerY).toBe(0);
    expect(shortViewport.siderY).toBe(56);
    expect(shortViewport.siderOverflowY).toBe("auto");
    expect(shortViewport.siderScrollH).toBeGreaterThan(shortViewport.siderClientH);
    expect(shortViewport.contentScrollTop).toBeGreaterThan(0);
  });

  test("@states @a11y 390px 移动端：单行顶栏、抽屉分组导航、菜单不越界并可关闭", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openMockedPage(page, "/devices", { authMode: "oidc" });
    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();

    const metrics = await page.evaluate(() => {
      const header = document.querySelector(".portal-header");
      const controls = header
        ? [...header.querySelectorAll("a,button,summary,select,input")].filter((el) => {
            const rect = el.getBoundingClientRect();
            return rect.x >= 0 && rect.width > 0 && rect.height >= 24;
          }).length
        : -1;
      const brand = document.querySelector(".portal-brand")?.getBoundingClientRect();
      return {
        scrollW: document.documentElement.scrollWidth,
        clientW: document.documentElement.clientWidth,
        headerH: header?.getBoundingClientRect().height ?? 0,
        brandW: brand?.width ?? 0,
        controls,
      };
    });
    expect(metrics.scrollW).toBeLessThanOrEqual(metrics.clientW + 1);
    expect(metrics.headerH).toBeLessThanOrEqual(58);
    expect(metrics.brandW).toBeGreaterThan(80);
    expect(metrics.controls).toBeLessThanOrEqual(5);

    const regionSelect = page.locator("#region-switch");
    await expect(regionSelect).toBeVisible();
    const regionBox = await regionSelect.boundingBox();
    expect(regionBox?.width ?? 0).toBeGreaterThan(60);
    expect(regionBox?.height ?? 0).toBeGreaterThanOrEqual(24);
    await expect(page.locator(".portal-sider")).toBeHidden();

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
    await page.mouse.click(20, 250);
    await expect
      .poll(() => page.locator(".help-menu").evaluate((element) => (element as HTMLDetailsElement).open))
      .toBe(false);

    const userSummary = page.locator(".user-menu summary");
    await expect(userSummary).toHaveAttribute("aria-label", /用户菜单/);
    await expect(userSummary).not.toContainText("oidc-operator-001");
    await userSummary.click();
    await expect(page.getByText("角色：区域运营", { exact: true })).toBeVisible();
    await expect(page.getByText("MFA 已验证", { exact: true })).toBeVisible();
    await expect(page.locator(".menu-session-hint")).toContainText("当前身份由服务端 OIDC 会话派生");
    await page.keyboard.press("Escape");

    await page.getByRole("button", { name: "打开导航", exact: true }).click();
    const drawer = page.getByRole("dialog");
    await expect(drawer).toBeVisible();
    await expect(drawer.locator(".nav-group")).toHaveCount(5);
    await expect(drawer.locator(".nav-item")).toHaveCount(18);
    await drawer.getByRole("link", { name: "告警中心", exact: true }).click();
    await expect(page.getByRole("heading", { name: "告警中心", exact: true })).toBeVisible();
    await expect(drawer).toHaveCount(0);
  });

  test("@states 640x360 说明卡片与窄屏保存视图可折叠展开", async ({ page }) => {
    await page.setViewportSize({ width: 640, height: 360 });
    await openMockedPage(page, "/rules", { authMode: "oidc", oidcRoles: ["ADMIN"] });
    await expect(page.getByRole("heading", { name: "规则治理", exact: true })).toBeVisible();
    expect(
      await page.evaluate(() => ({
        scrollW: document.documentElement.scrollWidth,
        clientW: document.documentElement.clientWidth,
        scrollH: document.documentElement.scrollHeight,
        clientH: document.documentElement.clientHeight,
        headerH: document.querySelector(".portal-header")?.getBoundingClientRect().height ?? 0,
      })),
    ).toEqual(expect.objectContaining({ scrollW: 640, clientW: 640, scrollH: 360, clientH: 360 }));
    const headerH = await page.locator(".portal-header").evaluate((el) => el.getBoundingClientRect().height);
    expect(headerH).toBeLessThanOrEqual(58);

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

    await page.setViewportSize({ width: 390, height: 844 });
    await openMockedPage(page, "/devices", { authMode: "oidc" });
    const savedToggle = page.locator(".saved-view-toggle");
    await expect(savedToggle).toBeVisible();
    await expect(page.locator(".saved-view-bar")).toBeHidden();
    await savedToggle.click();
    await expect(page.locator(".saved-view-bar")).toBeVisible();
    const saveBox = await page
      .getByRole("button", { name: "保存当前视图", exact: true })
      .boundingBox();
    expect(saveBox?.height ?? 0).toBeGreaterThanOrEqual(32);
  });

  test("@states 1280 英文界面：角色、数据范围与菜单本地化且间距正确", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await openMockedPage(page, "/devices", { authMode: "oidc" });
    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();

    await page.locator(".user-menu summary").click();
    await page.locator("#locale-switch").selectOption("en-US");
    await expect(page.getByRole("heading", { name: "Devices", exact: true })).toBeVisible();
    await expect(page.locator(".user-trigger-label")).toHaveText("Regional Operator");
    await expect(page.locator(".scope-switcher")).toContainText("华东制造集团");
    await expect(page.locator(".scope-switcher")).toContainText("上海园区");
    await expect(page.locator(".help-menu summary")).toHaveAttribute("aria-label", "Help");
    await expect(page.locator(".user-menu summary")).toHaveAttribute("aria-label", /^User menu /);
    const menuOpen = await page
      .locator(".user-menu")
      .evaluate((element) => (element as HTMLDetailsElement).open);
    if (!menuOpen) {
      await page.locator(".user-menu summary").click();
    }
    await expect(page.getByText("Role: Regional Operator", { exact: true })).toBeVisible();
    await expect(page.locator(".menu-session-hint")).toContainText(
      "Identity is derived from the server OIDC session",
    );
    await expect(page.locator("body")).not.toContainText("Data scope:华东制造集团");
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
