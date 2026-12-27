import { expect, test } from "@playwright/test";
import { createRequire } from "node:module";
import path from "node:path";
import { openMockedPage, PAGE_FIXTURES } from "../fixtures";

const fixtureOptions = (fixture: (typeof PAGE_FIXTURES)[number]) => ({
  authMode: fixture.authMode,
  oidcRoles: fixture.oidcRoles,
});

const frontendRequire = createRequire(path.resolve(__dirname, "../../../frontend/package.json"));
const { default: AxeBuilder } = frontendRequire("@axe-core/playwright") as typeof import("@axe-core/playwright");
const AXE_TAGS = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

for (const fixture of PAGE_FIXTURES) {
  test(`@states @axe ${fixture.title} 无 WCAG 2.2 AA 违规`, async ({ page }, testInfo) => {
    await openMockedPage(page, fixture.path, fixtureOptions(fixture));
    await expect(page.getByRole("heading", { name: fixture.title, exact: true })).toBeVisible();
    await expect(page.getByText(fixture.loading, { exact: true })).toHaveCount(0);

    const result = await new AxeBuilder({ page })
      .withTags(AXE_TAGS)
      .analyze();
    await testInfo.attach(`${fixture.title}-axe.json`, {
      contentType: "application/json",
      body: JSON.stringify(result.violations, null, 2),
    });
    expect(
      result.violations.map((violation) => ({
        id: violation.id,
        impact: violation.impact,
        nodes: violation.nodes.map((node) => ({
          target: node.target,
          failureSummary: node.failureSummary,
        })),
      })),
    ).toEqual([]);
  });
}

for (const fixture of PAGE_FIXTURES) {
  test(`@states @axe ${fixture.titleEn} 英文页面无 WCAG 2.2 AA 违规`, async ({ page }, testInfo) => {
    await openMockedPage(page, fixture.path, fixtureOptions(fixture));
    await page.locator(".user-menu summary").click();
    await page.locator("#locale-switch").selectOption("en-US");
    await expect(page.getByRole("heading", { name: fixture.titleEn, exact: true })).toBeVisible();
    await expect(page.getByText(fixture.loading, { exact: true })).toHaveCount(0);

    const result = await new AxeBuilder({ page })
      .withTags(AXE_TAGS)
      .analyze();
    await testInfo.attach(`${fixture.path.replace(/\//g, "")}-en-axe.json`, {
      contentType: "application/json",
      body: JSON.stringify(result.violations, null, 2),
    });
    expect(
      result.violations.map((violation) => ({
        id: violation.id,
        impact: violation.impact,
        nodes: violation.nodes.map((node) => ({
          target: node.target,
          failureSummary: node.failureSummary,
        })),
      })),
    ).toEqual([]);
  });
}
