import { axe } from "vitest-axe";

export async function expectNoA11yViolations(container: HTMLElement): Promise<void> {
  const results = await axe(container, {
    runOnly: {
      type: "tag",
      values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"],
    },
  });
  expect(results.violations.map((violation) => `${violation.id}: ${violation.help}`)).toEqual([]);
}
