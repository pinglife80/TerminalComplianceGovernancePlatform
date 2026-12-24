import { expect, test, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import path from "node:path";
import { CSRF_TOKEN, openMockedPage, REGION_ID } from "../fixtures";

const OTHER_REGION_ID = "33333333-3333-4333-8333-333333333333";

const frontendRequire = createRequire(path.resolve(__dirname, "../../../frontend/package.json"));
const { default: AxeBuilder } = frontendRequire("@axe-core/playwright") as typeof import("@axe-core/playwright");

interface CapturedRequest {
  path: string;
  method: string;
  headers: Record<string, string>;
  body?: unknown;
}

function trackApiRequests(page: Page): CapturedRequest[] {
  const captured: CapturedRequest[] = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (!url.pathname.startsWith("/api/v1/")) {
      return;
    }
    const rawBody = request.postData();
    let body: unknown;
    if (rawBody) {
      try {
        body = JSON.parse(rawBody) as unknown;
      } catch {
        body = rawBody;
      }
    }
    captured.push({
      path: url.pathname,
      method: request.method(),
      headers: request.headers(),
      body,
    });
  });
  return captured;
}

test.describe("M3-12 治理运营页面", () => {
  test("@states @security 名单管理仅展示脱敏占位与 HMAC 并返回导入错误回执", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/lists", { authMode: "oidc" });

    await expect(page.getByRole("heading", { name: "名单管理", exact: true })).toBeVisible();
    await expect(page.getByRole("table", { name: "名单列表", exact: true })).toBeVisible();
    await expect(
      page.getByText("未授权 USB 设备名单", { exact: true }).first(),
    ).toBeVisible();

    await page.getByRole("button", { name: "条目与导入", exact: true }).click();
    await expect(
      page.getByRole("table", { name: "名单条目（脱敏与 HMAC 索引）", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("已脱敏占位", { exact: true }).first()).toBeVisible();
    await expect(page.getByText(/^HMAC /).first()).toBeVisible();
    await expect(page.getByText("203.0.113.9", { exact: true })).toHaveCount(0);

    await page.getByRole("button", { name: "批量导入", exact: true }).click();
    await page.getByRole("button", { name: "开始导入", exact: true }).click();
    await expect(page.getByText("导入回执 imp-e2e-001", { exact: true })).toBeVisible();
    await expect(page.getByRole("table", { name: "导入错误回执", exact: true })).toBeVisible();
    await expect(page.getByText("匹配值格式非法（不返回明文）", { exact: true })).toBeVisible();

    const importRequest = captured.find((item) =>
      item.path.endsWith("/entries:import") && item.method === "POST",
    );
    expect(importRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(importRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(importRequest?.headers["x-roles"]).toBeUndefined();
    expect(importRequest?.body).toMatchObject({ format: "CSV", mode: "CREATE" });

    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);

    await page.getByRole("button", { name: "轮换 DEK", exact: true }).click();
    await page.getByRole("button", { name: "确认轮换", exact: true }).click();
    await expect(page.getByText(/DEK 已轮换到 v2/)).toBeVisible();

    await page.getByRole("button", { name: "到期回收", exact: true }).click();
    await page.getByRole("button", { name: "确认回收", exact: true }).click();
    await expect(page.getByText(/过期条目 2 条，过期名单 1 个/)).toBeVisible();

    const mutatePaths = captured
      .filter((item) => item.method === "POST" && item.path.startsWith("/api/v1/lists"))
      .map((item) => item.path);
    expect(mutatePaths).toEqual(
      expect.arrayContaining([
        `/api/v1/lists/lst-e2e-001/entries:import`,
        `/api/v1/lists/lst-e2e-001/dek:rotate`,
        `/api/v1/lists:reclaim`,
      ]),
    );
  });

  test("@states @security 名单管理 OIDC 审计员只读且写操作禁用", async ({ page }) => {
    await openMockedPage(page, "/lists", { authMode: "oidc", oidcRoles: ["AUDITOR"] });

    await expect(page.getByText("角色：审计员", { exact: true })).toBeVisible();
    await expect(page.getByText("当前角色只读", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "新建名单", exact: true })).toBeDisabled();
    await expect(page.getByRole("button", { name: "到期回收", exact: true })).toBeDisabled();

    await page.getByRole("button", { name: "条目与导入", exact: true }).click();
    await expect(
      page.getByRole("table", { name: "名单条目（脱敏与 HMAC 索引）", exact: true }),
    ).toBeVisible();
    await expect(page.getByRole("button", { name: "批量导入", exact: true })).toBeDisabled();
    await expect(page.getByRole("button", { name: "轮换 DEK", exact: true })).toBeDisabled();
  });

  test("@states @security 联邦聚合仅展示聚合结果，跨区域返回 403 并提示 DENY 审计", async ({
    page,
  }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/federation", { authMode: "oidc" });

    await expect(
      page.getByRole("heading", { name: "区域态势与联邦聚合", exact: true }),
    ).toBeVisible();
    // AntD 按钮结束 loading 后保留 0 宽度的离场动画图标（aria-label=loading），
    // 使用正则匹配可避免把该隐藏图标算入精确可访问名称。
    await page.getByRole("button", { name: /查询聚合结果/ }).click();

    await expect(page.getByText("仅返回聚合结果", { exact: true })).toBeVisible();
    await expect(
      page.getByRole("table", { name: "联邦查询风险级别聚合", exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole("table", { name: "联邦查询规则聚合", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("R-DEMO-001", { exact: true })).toBeVisible();
    await expect(page.getByText("FIN-***-01", { exact: true })).toHaveCount(0);
    await expect(page.getByText("192.0.2.23", { exact: true })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "查看本次联邦查询审计", exact: true })).toBeVisible();

    const successQuery = captured.find(
      (item) => item.path === `/api/v1/regions/${REGION_ID}/query` && item.method === "POST",
    );
    expect(successQuery?.headers["idempotency-key"]).toBeTruthy();
    expect(successQuery?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(successQuery?.headers["x-roles"]).toBeUndefined();

    await page.getByLabel("联邦查询目标区域", { exact: true }).selectOption(OTHER_REGION_ID);
    await page.getByRole("button", { name: /查询聚合结果/ }).click();
    await expect(page.getByText("越域或无权限（403）", { exact: true })).toBeVisible();
    await expect(page.getByText(/控制面已写入 DENY 审计/)).toBeVisible();
    await expect(page.getByRole("link", { name: "查看访问拒绝审计", exact: true })).toBeVisible();
    await expect(page.getByText("仅返回聚合结果", { exact: true })).toHaveCount(0);
  });

  test("@states @security 区域自治对账展示差异与冲突并支持人工确认", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/autonomy", { authMode: "oidc", oidcRoles: ["ADMIN"] });

    await expect(page.getByRole("heading", { name: "区域自治对账", exact: true })).toBeVisible();
    await expect(page.getByText("存在版本差异，需要处理", { exact: true })).toBeVisible();
    await expect(
      page.getByRole("table", { name: "区域自治对账差异", exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole("table", { name: "区域自治待确认冲突", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("已触发（RECONCILE_FAILED）", { exact: true })).toBeVisible();
    await expect(page.getByRole("link", { name: "查看自治对账审计", exact: true })).toBeVisible();

    await page.getByRole("button", { name: "立即对账", exact: true }).click();
    await expect(page.getByText(/对账完成：状态 ONLINE/)).toBeVisible();

    const reconcileRequest = captured.find(
      (item) => item.path === `/api/v1/regions/${REGION_ID}/autonomy/reconcile`,
    );
    expect(reconcileRequest?.method).toBe("POST");
    expect(reconcileRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(reconcileRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);

    await page.getByRole("button", { name: "导出差异 CSV", exact: true }).click();
    await expect(page.getByText(/差异 CSV 已导出：2 条差异行/)).toBeVisible();
    const diffRequest = captured.find(
      (item) => item.path === `/api/v1/regions/${REGION_ID}/autonomy/diff`,
    );
    expect(diffRequest?.method).toBe("GET");

    await page.getByRole("button", { name: "人工确认", exact: true }).click();
    await page.getByRole("button", { name: "确认冲突", exact: true }).click();
    await expect(page.getByText(/已由 oidc-admin-001 人工确认/)).toBeVisible();

    const confirmRequest = captured.find((item) =>
      item.path.endsWith("/autonomy/conflicts/R-CONFLICT-1:confirm"),
    );
    expect(confirmRequest?.method).toBe("POST");
    expect(confirmRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(confirmRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
  });

  test("@states @security 规则治理展示 PAUSED 并提交灰度与生效窗口", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/rules", {
      authMode: "oidc",
      oidcRoles: ["ADMIN"],
      rulesPaused: true,
    });

    await expect(page.getByRole("heading", { name: "规则治理", exact: true })).toBeVisible();
    await expect(page.getByText("存在自动暂停的发布（PAUSED）", { exact: true })).toBeVisible();
    await expect(page.getByRole("link", { name: "查看暂停审计", exact: true })).toHaveAttribute(
      "href",
      "/audit?action=rule.release.paused",
    );
    await expect(page.getByText("INCREMENTAL 30%", { exact: true }).first()).toBeVisible();

    await page.getByLabel("下发模式", { exact: true }).selectOption("CANARY");
    await page.getByLabel("灰度比例（%）", { exact: true }).fill("25");
    await page.getByLabel("生效开始时间（RFC3339）", { exact: true }).fill("2026-12-24T00:00:00Z");
    await page.getByLabel("生效结束时间（RFC3339）", { exact: true }).fill("2026-12-25T00:00:00Z");
    await page.getByRole("button", { name: "发布规则", exact: true }).click();

    await expect(page.getByText(/已提交发布/)).toBeVisible();
    const releaseRequest = captured.find(
      (item) => item.path === "/api/v1/rules:release" && item.method === "POST",
    );
    expect(releaseRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(releaseRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(releaseRequest?.headers["x-roles"]).toBeUndefined();
    expect(releaseRequest?.body).toMatchObject({
      rolloutMode: "CANARY",
      canaryPercent: 25,
      effectiveFrom: "2026-12-24T00:00:00Z",
      effectiveUntil: "2026-12-25T00:00:00Z",
    });
  });

  test("@states @security 报表与订阅展示聚合指标、区域对比、导出水印签名并提交订阅投递", async ({
    page,
  }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/reports", { authMode: "oidc", oidcRoles: ["ADMIN"] });

    await expect(page.getByRole("heading", { name: "运营报表与订阅", exact: true })).toBeVisible();
    await expect(page.getByRole("table", { name: "报表订阅列表", exact: true })).toBeVisible();
    await expect(page.getByText("每日合规日报", { exact: true }).first()).toBeVisible();

    await page.getByRole("button", { name: /查询报表/ }).first().click();
    await expect(page.getByText("汇总指标", { exact: true })).toBeVisible();
    await expect(
      page.getByRole("table", { name: "合规报表规则维度", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("R-REPORT-01", { exact: true })).toBeVisible();
    await expect(page.getByText("FIN-***-01", { exact: true })).toHaveCount(0);
    await expect(page.locator("body")).not.toContainText("deviceIdHash");

    await page.getByRole("button", { name: "刷新区域对比", exact: true }).click();
    await expect(page.getByText(/同租户全区域聚合/)).toBeVisible();
    await expect(page.getByRole("table", { name: "区域对比聚合", exact: true })).toBeVisible();

    await page.getByLabel("导出审批编号", { exact: true }).fill("CHG-2026-010");
    await page.getByLabel("导出用途", { exact: true }).fill("监管核查导出");
    await page.getByRole("button", { name: /导出报表/ }).click();
    await expect(page.getByText("报表导出成功", { exact: true })).toBeVisible();
    await expect(page.getByText(/TCGP-REPORT/)).toBeVisible();
    const exportRequest = captured.find(
      (item) => item.path === "/api/v1/reports/export" && item.method === "POST",
    );
    expect(exportRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(exportRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(exportRequest?.headers["x-roles"]).toBeUndefined();
    expect(exportRequest?.body).toMatchObject({
      approvalId: "CHG-2026-010",
      purpose: "监管核查导出",
    });

    await page.getByLabel("订阅名称", { exact: true }).fill("夜间合规日报");
    await page.getByLabel("调度周期", { exact: true }).selectOption("HOURLY");
    await page.getByRole("button", { name: /创建订阅/ }).click();
    await expect(page.getByText(/已创建订阅/)).toBeVisible();
    const createRequest = captured.find(
      (item) => item.path === "/api/v1/reports/subscriptions" && item.method === "POST",
    );
    expect(createRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(createRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(createRequest?.headers["x-roles"]).toBeUndefined();
    expect(createRequest?.body).toMatchObject({
      name: "夜间合规日报",
      schedule: "HOURLY",
      channel: "LOG",
    });

    await page.getByRole("button", { name: /立即投递/ }).first().click();
    await expect(page.getByText(/投递成功（尝试/)).toBeVisible();
    await expect(
      page.getByRole("table", { name: "报表订阅投递运行记录", exact: true }),
    ).toBeVisible();
    const runRequest = captured.find(
      (item) => item.method === "POST" && item.path.endsWith(":run"),
    );
    expect(runRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(runRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
  });

  test("@states @security 报表订阅 OIDC 审计员只读但可导出报表", async ({ page }) => {
    await openMockedPage(page, "/reports", { authMode: "oidc", oidcRoles: ["AUDITOR"] });

    await expect(page.getByText("当前角色只读", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: /创建订阅/ })).toBeDisabled();
    await expect(page.getByRole("button", { name: /立即投递/ }).first()).toBeDisabled();
    await expect(page.getByRole("button", { name: /导出报表/ })).toBeEnabled();
  });

  test("@states @security 用户与权限管理只读展示角色矩阵与组映射，非管理员 403", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/access", { authMode: "oidc", oidcRoles: ["ADMIN"] });

    await expect(
      page.getByRole("heading", { name: "用户与权限管理", exact: true }),
    ).toBeVisible();
    await expect(page.getByRole("table", { name: "角色权限矩阵", exact: true })).toBeVisible();
    await expect(page.getByText("access:read", { exact: true }).first()).toBeVisible();
    await expect(page.getByRole("table", { name: "OIDC 组映射", exact: true })).toBeVisible();
    await expect(page.getByText("tcgp-security-admin", { exact: true })).toBeVisible();
    await expect(page.getByText(/ADMIN 组必须独占/).first()).toBeVisible();
    const request = captured.find((item) => item.path === "/api/v1/auth/access");
    expect(request?.headers["x-roles"]).toBeUndefined();
    expect(request?.headers["x-region-id"]).toBe(REGION_ID);
  });

  test("@states @security 用户与权限管理非管理员不可见角色矩阵", async ({ page }) => {
    await openMockedPage(page, "/access", { authMode: "oidc", oidcRoles: ["AUDITOR"] });

    await expect(
      page.getByRole("heading", { name: "用户与权限管理", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("无权限访问用户与权限管理", { exact: true })).toBeVisible();
    await expect(page.getByRole("table", { name: "角色权限矩阵", exact: true })).toHaveCount(0);
  });

  test("@states @security 审计归档与导出需审批编号且写幂等与 CSRF 头", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/audit", { authMode: "oidc", oidcRoles: ["ADMIN"] });

    await expect(page.getByRole("table", { name: "审计归档清单", exact: true })).toBeVisible();
    await expect(page.getByText("arc-e2e-001", { exact: true })).toBeVisible();
    await expect(page.getByRole("table", { name: "审计删除证明", exact: true })).toBeVisible();

    await page.getByRole("button", { name: "立即归档", exact: true }).click();
    await expect(page.getByText(/归档任务已执行：新增归档 1 个/)).toBeVisible();

    const deleteButton = page.getByRole("button", { name: "执行到期删除", exact: true });
    await expect(deleteButton).toBeDisabled();
    await page.getByLabel("删除审批编号").fill("CHG-2026-032");
    await page.getByLabel("删除用途").fill("留存到期清理");
    await deleteButton.click();
    await expect(page.getByText(/到期删除已执行：删除归档 1 个/)).toBeVisible();
    await expect(page.getByText("已执行删除", { exact: true })).toBeVisible();

    const exportButton = page.getByRole("button", { name: "导出审计", exact: true });
    await expect(exportButton).toBeDisabled();
    await page.getByLabel("导出审批编号").fill("CHG-2026-099");
    await page.getByLabel("导出用途").fill("监管核查");
    await exportButton.click();
    await expect(page.getByText(/审计已导出：exportId export-e2e-001/)).toBeVisible();
    await expect(
      page.getByRole("table", { name: "审计导出记录", exact: true }),
    ).toBeVisible();

    for (const suffix of [":run", ":delete", "/audit:export"]) {
      const request = captured.find(
        (item) => item.method === "POST" && item.path.endsWith(suffix),
      );
      expect(request?.headers["idempotency-key"]).toBeTruthy();
      expect(request?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    }
  });
});

const AXE_PAGES = [
  { path: "/lists", title: "名单管理", readyTable: "名单列表" },
  { path: "/federation", title: "区域态势与联邦聚合", readyText: "查询条件" },
  { path: "/autonomy", title: "区域自治对账", readyText: "对账状态总览" },
  { path: "/reports", title: "运营报表与订阅", readyTable: "报表订阅列表" },
  { path: "/access", title: "用户与权限管理", readyTable: "角色权限矩阵", oidcRoles: ["ADMIN"] },
] as const;

for (const target of AXE_PAGES) {
  test(`@states @axe ${target.title} 无 WCAG 2.1 A/AA 违规`, async ({ page }, testInfo) => {
    await openMockedPage(
      page,
      target.path,
      "oidcRoles" in target ? { authMode: "oidc", oidcRoles: [...target.oidcRoles] } : {},
    );
    await expect(page.getByRole("heading", { name: target.title, exact: true })).toBeVisible();
    if ("readyTable" in target) {
      await expect(
        page.getByRole("table", { name: target.readyTable, exact: true }),
      ).toBeVisible();
    } else {
      await expect(page.getByText(target.readyText, { exact: true })).toBeVisible();
    }

    const result = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
      .analyze();
    await testInfo.attach(`${target.title}-axe.json`, {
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
