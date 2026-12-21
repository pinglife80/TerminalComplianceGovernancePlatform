import { defineConfig } from "@playwright/test";
import path from "node:path";

const ROOT_DIR = path.resolve(__dirname, "../..");
const ARTIFACT_DIR = path.join(ROOT_DIR, "frontend", ".artifacts", "web", "states");
const BASE_URL = process.env.WEB_BASE_URL ?? "http://127.0.0.1:5173";
const PORT = new URL(BASE_URL).port || "5173";

export default defineConfig({
  testDir: __dirname,
  testIgnore: ["journey/**"],
  fullyParallel: true,
  workers: process.env.CI ? 2 : 4,
  retries: 0,
  timeout: 45_000,
  expect: { timeout: 10_000 },
  outputDir: path.join(ARTIFACT_DIR, "test-results"),
  reporter: [
    ["list"],
    ["html", { outputFolder: path.join(ARTIFACT_DIR, "html"), open: "never" }],
    ["junit", { outputFile: path.join(ARTIFACT_DIR, "junit.xml") }],
  ],
  use: {
    baseURL: BASE_URL,
    browserName: "chromium",
    headless: true,
    screenshot: "only-on-failure",
    trace: "retain-on-failure",
    video: "off",
  },
  webServer: {
    command: `pnpm --dir frontend dev --host 0.0.0.0 --port ${PORT} --strictPort --bypass-lock`,
    cwd: ROOT_DIR,
    url: BASE_URL,
    reuseExistingServer: !process.env.CI,
    timeout: 120_000,
    env: {
      BFF_PROXY_TARGET: process.env.BFF_PROXY_TARGET ?? "http://localhost:18080",
    },
  },
});
