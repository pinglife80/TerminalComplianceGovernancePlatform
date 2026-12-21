import { expect, test } from "@playwright/test";
import { DEVICE_ID_HASH, openMockedPage } from "../fixtures";

const ROLE_MATRIX = [
  { id: "operator", header: "OPERATOR", canReveal: true },
  { id: "auditor", header: "AUDITOR", canReveal: false },
  { id: "observer", header: "VIEWER", canReveal: false },
  { id: "admin", header: "ADMIN", canReveal: true },
] as const;

test("@states @security 四种角色透传服务端角色并约束 L3 与写操作", async ({ page }) => {
  const seenRoles = new Set<string>();
  await openMockedPage(page, "/devices", {
    onRequest: (_path, role) => {
      if (role) seenRoles.add(role);
    },
  });

  for (const role of ROLE_MATRIX) {
    await page.locator("#role-switch").selectOption(role.id);
    await expect.poll(() => seenRoles.has(role.header)).toBe(true);
    const reveal = page
      .getByRole("region", { name: "设备资产列表，可横向滚动", exact: true })
      .getByRole("button")
      .filter({ hasText: "查看明文" })
      .first();
    if (role.canReveal) {
      await expect(reveal).toBeEnabled();
    } else {
      await expect(reveal).toBeDisabled();
    }
  }

  await page.getByRole("link", { name: "规则治理", exact: true }).click();
  await expect(page.getByRole("button", { name: "发布规则", exact: true })).toBeEnabled();
  await page.locator("#role-switch").selectOption("auditor");
  await expect(page.getByText("当前角色只读", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "发布规则", exact: true })).toBeDisabled();

  await page.getByRole("link", { name: "M1 运行验证", exact: true }).click();
  await expect(page.getByRole("button", { name: "运行演示链路", exact: true })).toBeDisabled();
  await page.locator("#role-switch").selectOption("operator");
  await expect(page.getByRole("button", { name: "运行演示链路", exact: true })).toBeEnabled();
});

for (const auditRecorded of [true, false]) {
  test(`@states @security L3 明文需确认且 auditRecorded=${auditRecorded} 提示准确`, async ({ page }) => {
    await openMockedPage(page, "/devices", { auditRecorded });

    const reveal = page.getByRole("button", { name: "查看明文：主机名", exact: true });
    await expect(reveal).toBeEnabled();
    await expect(page.getByText("FIN-***-01", { exact: true })).toBeVisible();
    await reveal.click();
    await expect(page.getByText("查看主机名明文", { exact: true }).last()).toBeVisible();
    await expect(page.getByText(/该字段属于 L3 敏感数据/).last()).toBeVisible();
    await page.getByRole("button", { name: "确认查看", exact: true }).click();

    await expect(page.getByText("FIN-WS-014-01", { exact: true })).toBeVisible();
    if (auditRecorded) {
      await expect(page.getByText("明文 · 审计已记录", { exact: true })).toBeVisible();
      await expect(page.getByText("已查看主机名明文，审计事件已记录", { exact: true }).first()).toBeVisible();
    } else {
      await expect(page.getByText("明文 · 审计待确认", { exact: true })).toBeVisible();
      await expect(page.getByText("已查看主机名明文，审计待确认，尚未确认落盘", { exact: true }).first()).toBeVisible();
      await expect(page.getByText("明文 · 审计已记录", { exact: true })).toHaveCount(0);
    }
  });
}

test("@states @security 设备 BLOCKED 只展示为已阻断", async ({ page }) => {
  await openMockedPage(page, "/devices");

  const table = page.getByRole("table", { name: "设备资产列表", exact: true });
  await expect(page.locator(`[title="${DEVICE_ID_HASH}"]`)).toBeVisible();
  await expect(table.getByText("已阻断", { exact: true })).toBeVisible();
  await expect(table.getByText("隔离中", { exact: true })).toHaveCount(0);
});
