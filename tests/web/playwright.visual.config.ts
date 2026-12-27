import { defineConfig } from "@playwright/test";
import path from "node:path";
import baseConfig from "./playwright.config";

const VISUAL_DIR = path.join(__dirname, "..", "..", "frontend", ".artifacts", "web", "visual");

/**
 * 视觉回归基线（STD-FE-001 §8/§10）：主题/表格/表单/态势页截图对比。
 */
export default defineConfig({
  ...baseConfig,
  testIgnore: ["journey/**", "oidc/**"],
  testIgnore: ["journey/**", "oidc/**"],
  testMatch: ["visual/**/*.spec.ts"],
  outputDir: path.join(VISUAL_DIR, "test-results"),
  reporter: [
    ["list"],
    ["junit", { outputFile: path.join(VISUAL_DIR, "junit.xml") }],
  ],
  use: {
    ...baseConfig.use,
    viewport: { width: 1280, height: 720 },
  },
  expect: {
    ...baseConfig.expect,
    toHaveScreenshot: { maxDiffPixelRatio: 0.02, animations: "disabled" },
  },
});
