import { defineConfig } from "@playwright/test";
import path from "node:path";

const ROOT_DIR = path.resolve(__dirname, "../..");
const ARTIFACT_DIR = path.join(ROOT_DIR, "frontend", ".artifacts", "web", "oidc");
const BASE_URL = process.env.WEB_OIDC_E2E_URL ?? "http://localhost:15173";

export default defineConfig({
  testDir: path.join(__dirname, "oidc"),
  fullyParallel: false,
  workers: 1,
  retries: 0,
  timeout: 120_000,
  expect: { timeout: 20_000 },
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
});
