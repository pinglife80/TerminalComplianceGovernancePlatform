import { expect, test } from "@playwright/test";
import { openMockedPage, PAGE_FIXTURES } from "../fixtures";

const asyncFixtures = PAGE_FIXTURES.filter((fixture) => (fixture.states ?? "async") === "async");
const fixtureOptions = (fixture: (typeof PAGE_FIXTURES)[number]) => ({
  authMode: fixture.authMode,
  oidcRoles: fixture.oidcRoles,
});

for (const fixture of asyncFixtures) {
  test.describe(fixture.title, () => {
    test(`@states ${fixture.title} loading 来自未完成的 HTTP 请求`, async ({ page }) => {
      const mock = await openMockedPage(page, fixture.path, { ...fixtureOptions(fixture), mode: "loading" });

      await expect(page.getByText(fixture.loading, { exact: true })).toBeVisible();
      expect(page.url()).not.toContain("state=");
      mock.release();
    });

    test(`@states ${fixture.title} empty 来自空响应`, async ({ page }) => {
      await openMockedPage(page, fixture.path, { ...fixtureOptions(fixture), mode: "empty" });

      await expect(page.getByText(fixture.empty, { exact: true }).first()).toBeVisible();
      expect(page.url()).not.toContain("state=");
    });

    test(`@states ${fixture.title} forbidden 来自 HTTP 403`, async ({ page }) => {
      await openMockedPage(page, fixture.path, { ...fixtureOptions(fixture), mode: "forbidden" });

      await expect(page.getByText(fixture.forbidden, { exact: true })).toBeVisible();
      expect(page.url()).not.toContain("state=");
    });

    if (fixture.partial) {
      test(`@states ${fixture.title} partial 保留成功模块`, async ({ page }) => {
        await openMockedPage(page, fixture.path, { ...fixtureOptions(fixture), mode: "partial" });

        await expect(page.getByText(fixture.partial!, { exact: true })).toBeVisible();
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
    }

    test(`@states ${fixture.title} timeout 来自 HTTP 504`, async ({ page }) => {
      await openMockedPage(page, fixture.path, { ...fixtureOptions(fixture), mode: "timeout" });

      await expect(page.getByText("请求超时", { exact: true })).toBeVisible();
      await expect(page.getByRole("button", { name: /重\s*试/ })).toBeVisible();
      expect(page.url()).not.toContain("state=");
    });
  });
}

test("@states 区域态势与联邦聚合：初始空态、查询加载态与成功聚合", async ({ page }) => {
  const mock = await openMockedPage(page, "/federation", { mode: "loading" });
  await expect(page.getByRole("heading", { name: "区域态势与联邦聚合", exact: true })).toBeVisible();
  await expect(page.getByText("尚未发起联邦查询", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "查询聚合结果", exact: true }).click();
  await expect(page.getByText("正在查询联邦聚合结果…", { exact: true })).toBeVisible();
  mock.release();
  await expect(page.getByText("仅返回聚合结果", { exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "联邦查询规则聚合", exact: true })).toBeVisible();
});
