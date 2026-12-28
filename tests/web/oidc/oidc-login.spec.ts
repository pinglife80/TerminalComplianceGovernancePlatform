import { expect, test, type Page } from "@playwright/test";

const FRONTEND_URL = process.env.WEB_OIDC_E2E_URL ?? "http://localhost:15173";
const TENANT_ID = "11111111-1111-4111-8111-111111111111";
const REGION_ID = "22222222-2222-4222-8222-222222222222";

async function signInWithKeycloak(page: Page, username: string, password: string) {
  await page.goto("/");
  const loginButton = page.getByRole("button", { name: "使用 OIDC 登录", exact: true });
  await expect(loginButton).toBeVisible();
  await loginButton.click();
  await page.waitForURL(/\/realms\/tcgp\/protocol\/openid-connect\/auth\?/);
  await page.locator("#username").fill(username);
  await page.locator("#password").fill(password);
  await page.locator("#kc-login").click();
  const frontendOrigin = new URL(FRONTEND_URL).origin;
  await page.waitForURL(
    (url) => url.origin === frontendOrigin && !url.pathname.startsWith("/api/"),
  );
  await page.locator(".user-menu summary").click();
  await expect(page.getByRole("button", { name: "退出登录", exact: true })).toBeVisible();
}

async function sessionOf(page: Page) {
  return page.evaluate(async () => {
    const response = await fetch("/api/v1/auth/session", { credentials: "include" });
    const body: unknown = await response.json();
    return { status: response.status, body };
  });
}

test("@oidc 演示运维账号通过 Keycloak 真实登录并派生 OPERATOR 会话", async ({ page }) => {
  await signInWithKeycloak(page, "operator", "operator123456");

  const session = await sessionOf(page);
  expect(session.status).toBe(200);
  const body = session.body as {
    userId: string;
    tenantId: string;
    regionId: string;
    roles: string[];
    csrfToken: string;
    mfaVerified: boolean;
  };
  expect(body.userId).toBeTruthy();
  expect(body.tenantId).toBe(TENANT_ID);
  expect(body.regionId).toBe(REGION_ID);
  expect(body.roles).toEqual(["OPERATOR"]);
  expect(body.csrfToken).toBeTruthy();
  expect(body.mfaVerified).toBe(true);
  await page.locator(".scope-banner-details summary").click();
  await expect(page.getByText(/当前身份由服务端 OIDC 会话派生/)).toBeVisible();
});

test("@oidc 演示管理员登录派生 ADMIN 角色并可访问权限只读概览与退出登录", async ({ page }) => {
  await signInWithKeycloak(page, "admin", "admin123456");

  const session = await sessionOf(page);
  expect(session.status).toBe(200);
  expect((session.body as { roles: string[] }).roles).toEqual(["ADMIN"]);

  await page.goto("/access");
  await expect(page.getByText("当前身份与数据范围", { exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "角色权限矩阵", exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "OIDC 组映射", exact: true })).toBeVisible();

  await page.locator(".user-menu summary").click();
  await page.getByRole("button", { name: "退出登录", exact: true }).click();
  await expect(page.getByRole("button", { name: "使用 OIDC 登录", exact: true })).toBeVisible();
});
