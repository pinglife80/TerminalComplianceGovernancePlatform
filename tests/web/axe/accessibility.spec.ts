import { expect, test } from "@playwright/test";
import { createRequire } from "node:module";
import path from "node:path";
import { openMockedPage, PAGE_FIXTURES } from "../fixtures";

const frontendRequire = createRequire(path.resolve(__dirname, "../../../frontend/package.json"));
const { default: AxeBuilder } = frontendRequire("@axe-core/playwright") as typeof import("@axe-core/playwright");

for (const fixture of PAGE_FIXTURES) {
  test(`@states @axe ${fixture.title} 无 WCAG 2.1 A/AA 违规`, async ({ page }, testInfo) => {
    await openMockedPage(page, fixture.path);
    await expect(page.getByRole("heading", { name: fixture.title, exact: true })).toBeVisible();
    await expect(page.getByText(fixture.loading, { exact: true })).toHaveCount(0);

    const result = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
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

test("@states @axe 英文业务明细页面无 WCAG 2.1 A/AA 违规", async ({ page }, testInfo) => {
  await openMockedPage(page, "/overview");
  await page.locator("#locale-switch").selectOption("en-US");
  await expect(page.getByRole("heading", { name: "Situation Overview", exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "Regional distribution", exact: true })).toBeVisible();

  const result = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
    .analyze();
  await testInfo.attach("overview-en-axe.json", {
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
