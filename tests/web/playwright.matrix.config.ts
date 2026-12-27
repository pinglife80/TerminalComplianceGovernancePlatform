import { defineConfig } from "@playwright/test";
import baseConfig from "./playwright.config";

/**
 * 跨浏览器回归矩阵（STD-FE-001 §10）：Firefox/WebKit/Chromium 夜间或发布前执行。
 * 业务回归主配置仍默认 Chromium，避免日常 PR 过重。
 */
export default defineConfig({
  ...baseConfig,
  testMatch: [
    "states/portal-customization.spec.ts",
    "security/security.spec.ts",
    "ops/ops.spec.ts",
    "axe/accessibility.spec.ts",
  ],
  projects: [
    { name: "chromium", use: { browserName: "chromium" } },
    { name: "firefox", use: { browserName: "firefox" } },
    { name: "webkit", use: { browserName: "webkit" } },
  ],
});
