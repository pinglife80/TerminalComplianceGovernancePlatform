import { defineConfig } from "@playwright/test";
import path from "node:path";

const ROOT_DIR = path.resolve(__dirname, "../..");
const ARTIFACT_DIR = path.join(ROOT_DIR, "frontend", ".artifacts", "web", "journey");
const BASE_URL = process.env.WEB_BASE_URL ?? "http://127.0.0.1:5173";
const PORT = new URL(BASE_URL).port || "5173";

export default defineConfig({
  testDir: path.join(__dirname, "journey"),
  globalSetup: path.join(__dirname, "global-setup.ts"),
  fullyParallel: false,
  workers: 1,
  retries: 0,
  timeout: 120_000,
  expect: { timeout: 30_000 },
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
