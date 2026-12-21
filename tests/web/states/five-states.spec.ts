import { expect, test } from "@playwright/test";
import { openMockedPage, PAGE_FIXTURES } from "../fixtures";

for (const fixture of PAGE_FIXTURES) {
  test.describe(fixture.title, () => {
    test(`@states ${fixture.title} loading 来自未完成的 HTTP 请求`, async ({ page }) => {
      const mock = await openMockedPage(page, fixture.path, { mode: "loading" });

      await expect(page.getByText(fixture.loading, { exact: true })).toBeVisible();
      expect(page.url()).not.toContain("state=");
      mock.release();
    });

    test(`@states ${fixture.title} empty 来自空响应`, async ({ page }) => {
      await openMockedPage(page, fixture.path, { mode: "empty" });

      await expect(page.getByText(fixture.empty, { exact: true }).first()).toBeVisible();
      expect(page.url()).not.toContain("state=");
    });

    test(`@states ${fixture.title} forbidden 来自 HTTP 403`, async ({ page }) => {
      await openMockedPage(page, fixture.path, { mode: "forbidden" });

      await expect(page.getByText(fixture.forbidden, { exact: true })).toBeVisible();
      expect(page.url()).not.toContain("state=");
    });

    test(`@states ${fixture.title} partial 保留成功模块`, async ({ page }) => {
      await openMockedPage(page, fixture.path, { mode: "partial" });

      await expect(page.getByText(fixture.partial, { exact: true })).toBeVisible();
      for (const table of fixture.retainedTables) {
        await expect(page.getByRole("table", { name: table, exact: true })).toBeVisible();
      }
      if (fixture.path === "/rules") {
        await expect(page.getByText("区域期望状态与实际对账加载失败", { exact: true })).toBeVisible();
      }
      if (fixture.path === "/audit") {
        await expect(page.getByText("链校验暂时不可用", { exact: true })).toBeVisible();
      }
      if (fixture.path === "/runtime") {
        await expect(page.getByText("edge health timeout", { exact: true })).toBeVisible();
        await expect(page.getByText("接入与标准化 /api/v1/ingest/stats", { exact: true })).toBeVisible();
      }
      expect(page.url()).not.toContain("state=");
    });

    test(`@states ${fixture.title} timeout 来自 HTTP 504`, async ({ page }) => {
      await openMockedPage(page, fixture.path, { mode: "timeout" });

      await expect(page.getByText("请求超时", { exact: true })).toBeVisible();
      await expect(page.getByRole("button", { name: /重\s*试/ })).toBeVisible();
      expect(page.url()).not.toContain("state=");
    });
  });
}
