import { expect, test, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import path from "node:path";
import { CSRF_TOKEN, DEVICE_ID_HASH, openMockedPage, REGION_ID } from "../fixtures";

const OTHER_REGION_ID = "33333333-3333-4333-8333-333333333333";

const frontendRequire = createRequire(path.resolve(__dirname, "../../../frontend/package.json"));
const { default: AxeBuilder } = frontendRequire("@axe-core/playwright") as typeof import("@axe-core/playwright");

interface CapturedRequest {
  path: string;
  query: string;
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
      query: url.search,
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

    await page.locator(".user-menu summary").click();
    await expect(page.getByText("角色：审计员", { exact: true })).toBeVisible();
    await page.keyboard.press("Escape");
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
    await page
      .locator(".page-info-notice")
      .filter({ hasText: "自治对账审计与边界" })
      .getByRole("button", { name: "展开说明", exact: true })
      .click();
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
    await page.getByRole("dialog").getByLabel("操作原因", { exact: true }).fill("E2E 规则灰度发布");
    await page.getByRole("button", { name: "确认发布", exact: true }).click();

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
    await page
      .locator(".page-info-notice")
      .filter({ hasText: "IdP 组映射模式（只读）" })
      .getByRole("button", { name: "展开说明", exact: true })
      .click();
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

  test("@states @security 配置版本管理 OIDC 管理员创建草稿并发布", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/configs", { authMode: "oidc", oidcRoles: ["ADMIN"] });

    await expect(
      page.getByRole("heading", { name: "配置版本管理", exact: true }),
    ).toBeVisible();
    await expect(page.getByRole("table", { name: "配置版本列表", exact: true })).toBeVisible();
    await expect(page.getByText("INGESTION", { exact: true }).first()).toBeVisible();

    await page.getByRole("button", { name: "新建配置草稿", exact: true }).click();
    await page.getByLabel("配置类型", { exact: true }).fill("detection");
    await page.getByLabel("作用范围（可选）", { exact: true }).fill("device-group:office");
    await page
      .getByLabel("配置正文（JSON 对象，禁止内嵌凭据）", { exact: true })
      .fill('{"batchSize":200}');
    await page.getByRole("button", { name: "创建配置草稿", exact: true }).click();
    await expect(page.getByText(/v2 草稿已创建/)).toBeVisible();
    const createRequest = captured.find(
      (item) => item.path === "/api/v1/configs" && item.method === "POST",
    );
    expect(createRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(createRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(createRequest?.headers["x-roles"]).toBeUndefined();
    expect(createRequest?.body).toMatchObject({
      type: "detection",
      scope: "device-group:office",
      rolloutMode: "FULL",
    });

    await page.getByRole("button", { name: /发\s*布/ }).first().click();
    await page.getByRole("dialog").getByLabel("操作原因", { exact: true }).fill("E2E 配置发布");
    await page.getByRole("button", { name: "确认发布", exact: true }).click();
    await expect(page.getByText(/已写入 config\.publish 审计/)).toBeVisible();
    const publishRequest = captured.find(
      (item) => item.method === "POST" && item.path.endsWith(":publish"),
    );
    expect(publishRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(publishRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
  });

  test("@states @security 设备资产 OIDC 操作员合并与拆分设备并写入审计", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/devices", { authMode: "oidc" });

    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();
    await expect(page.getByRole("table", { name: "设备资产列表", exact: true })).toBeVisible();

    await page.getByRole("button", { name: "合并/拆分", exact: true }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText("已合并来源（可拆分）", { exact: true })).toBeVisible();

    const sourceHash = "c".repeat(64);
    await page.getByLabel("来源设备摘要（sourceDeviceIdHash）", { exact: true }).fill(sourceHash);
    await page.getByLabel("合并原因", { exact: true }).fill("重复资产合并");
    await page.getByRole("button", { name: "合并到当前设备", exact: true }).click();
    await expect(page.getByText(/已写入 device\.merge 审计/)).toBeVisible();

    const mergeRequest = captured.find(
      (item) => item.method === "POST" && item.path.endsWith("/merge"),
    );
    expect(mergeRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(mergeRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(mergeRequest?.headers["x-roles"]).toBeUndefined();
    expect(mergeRequest?.body).toMatchObject({
      sourceDeviceIdHash: sourceHash,
      reason: "重复资产合并",
    });

    await expect(dialog.getByText(/mergeId 44444444-4444-4444-8444-444444444444/)).toBeVisible();
    await page.getByLabel("拆分原因", { exact: true }).fill("确认不是同一终端");
    await dialog.getByRole("button", { name: /^拆\s*分$/ }).click();
    await expect(page.getByText(/已写入 device\.split 审计/)).toBeVisible();

    const splitRequest = captured.find(
      (item) => item.method === "POST" && item.path.endsWith("/split"),
    );
    expect(splitRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(splitRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(splitRequest?.headers["x-roles"]).toBeUndefined();
    expect(splitRequest?.body).toMatchObject({
      mergeId: "44444444-4444-4444-8444-444444444444",
      reason: "确认不是同一终端",
    });
  });

  test("@states @security 设备资产 OIDC 操作员抓取配置快照、比对差异并一键恢复", async ({
    page,
  }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/devices", { authMode: "oidc" });

    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "快照/恢复", exact: true }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText("snap-0123456789abcdef", { exact: true })).toBeVisible();

    await page.getByLabel("快照标签（可选）", { exact: true }).fill("变更前基线");
    await page.getByLabel("快照原因（可选）", { exact: true }).fill("变更前留档");
    await dialog.getByRole("button", { name: "抓取当前配置快照", exact: true }).click();
    await expect(page.getByText(/已写入 device\.config_snapshot\.create 审计/)).toBeVisible();

    const captureRequest = captured.find(
      (item) => item.method === "POST" && item.path.endsWith("/config-snapshots"),
    );
    expect(captureRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(captureRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(captureRequest?.headers["x-roles"]).toBeUndefined();
    expect(captureRequest?.body).toMatchObject({
      label: "变更前基线",
      reason: "变更前留档",
    });

    await dialog.getByRole("button", { name: "比对当前", exact: true }).click();
    await expect(dialog.getByText(/新增 1 项、移除 1 项/)).toBeVisible();
    await expect(dialog.getByText("+ VLAN 999", { exact: true })).toBeVisible();
    const diffRequest = captured.find(
      (item) => item.method === "GET" && item.path.endsWith("/diff"),
    );
    expect(diffRequest?.path).toContain("/snap-0123456789abcdef/diff");

    await page.getByLabel("恢复原因（可选）", { exact: true }).fill("回退误配置");
    await dialog.getByRole("button", { name: "一键恢复", exact: true }).click();
    await expect(page.getByText(/已写入 device\.config_snapshot\.restore 审计/)).toBeVisible();
    const restoreRequest = captured.find(
      (item) => item.method === "POST" && item.path.endsWith("/restore"),
    );
    expect(restoreRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(restoreRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(restoreRequest?.headers["x-roles"]).toBeUndefined();
    expect(restoreRequest?.body).toMatchObject({ reason: "回退误配置" });
  });

  test("@states @security 设备资产 OIDC 操作员管理指纹库并处理误识别复核", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/devices", { authMode: "oidc" });

    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "指纹库", exact: true }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText(/Windows 10 工作站/)).toBeVisible();
    await expect(dialog.getByText(/复核准确率 100\.0%/)).toBeVisible();

    await page.getByLabel("规则名称", { exact: true }).fill("JA3 摄像头");
    await page.getByLabel("信号类型", { exact: true }).selectOption("JA3");
    await page.getByLabel("匹配模式", { exact: true }).selectOption("PREFIX");
    await page.getByLabel("匹配模式值", { exact: true }).fill("771,4865");
    await page.getByLabel("设备类型", { exact: true }).fill("IOT_CAMERA");
    await page.getByLabel("厂商（可选）", { exact: true }).fill("Hikvision");
    await page.getByLabel("置信度", { exact: true }).fill("0.95");
    await page.getByLabel("优先级", { exact: true }).fill("20");
    await dialog.getByRole("button", { name: "新增指纹规则", exact: true }).click();
    await expect(page.getByText(/已写入 fingerprint\.upsert 审计/)).toBeVisible();

    const ruleRequest = captured.find(
      (item) => item.method === "POST" && item.path === "/api/v1/fingerprints",
    );
    expect(ruleRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(ruleRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(ruleRequest?.headers["x-roles"]).toBeUndefined();
    expect(ruleRequest?.body).toMatchObject({
      name: "JA3 摄像头",
      signalType: "JA3",
      matchType: "PREFIX",
      pattern: "771,4865",
      deviceType: "IOT_CAMERA",
      vendor: "Hikvision",
      confidence: 0.95,
      priority: 20,
    });

    await page.getByLabel("纠正设备类型", { exact: true }).fill("LAPTOP");
    await page.getByLabel("复核备注", { exact: true }).fill("实为笔记本");
    await dialog.getByRole("button", { name: /^纠\s*正$/ }).click();
    await expect(page.getByText(/已写入 fingerprint\.review\.resolve 审计/)).toBeVisible();

    const reviewRequest = captured.find(
      (item) => item.method === "POST" && item.path.endsWith("/resolve"),
    );
    expect(reviewRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(reviewRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(reviewRequest?.headers["x-roles"]).toBeUndefined();
    expect(reviewRequest?.body).toMatchObject({
      decision: "CORRECTED",
      deviceType: "LAPTOP",
      note: "实为笔记本",
    });
  });

  test("@states @security 设备资产 OIDC 操作员查看绑定历史并创建 IP 池", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/devices", { authMode: "oidc" });

    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "绑定历史", exact: true }).click();
    const historyDialog = page.getByRole("dialog");
    await expect(historyDialog).toBeVisible();
    await expect(historyDialog.getByText("192.0.**.*", { exact: true })).toBeVisible();
    await expect(historyDialog.getByText("00:00:5E:**:**:**", { exact: true })).toBeVisible();
    await expect(historyDialog.getByText(/来源 syslog-e2e · 权重 0\.95/)).toBeVisible();
    await expect(historyDialog.getByText("192.0.2.23", { exact: true })).toHaveCount(0);
    await page.keyboard.press("Escape");

    await page.getByRole("button", { name: "IP 池", exact: true }).click();
    const poolDialog = page.getByRole("dialog");
    await expect(poolDialog).toBeVisible();
    await expect(poolDialog.getByText("pool-0123456789abcdef", { exact: true })).toBeVisible();
    await expect(poolDialog.getByText("192.0.2.0/24", { exact: true }).first()).toBeVisible();
    await page.getByLabel("名称", { exact: true }).fill("访客网段");
    await page.getByLabel("IPv4 CIDR", { exact: true }).fill("198.51.100.0/24");
    await page.getByLabel("VLAN（可选）", { exact: true }).fill("30");
    await page.getByLabel("描述（可选）", { exact: true }).fill("访客终端地址池");
    await poolDialog.getByRole("button", { name: /创\s*建\s*IP\s*池/ }).click();
    await expect(page.getByText(/已写入 ip_pool\.create 审计/)).toBeVisible();

    const createRequest = captured.find(
      (item) => item.method === "POST" && item.path === "/api/v1/ip-pools",
    );
    expect(createRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(createRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(createRequest?.headers["x-roles"]).toBeUndefined();
    expect(createRequest?.body).toMatchObject({
      name: "访客网段",
      cidr: "198.51.100.0/24",
      vlan: "30",
      description: "访客终端地址池",
    });
  });

  test("@states @security 设备资产 OIDC 操作员处理身份冲突队列", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/devices", { authMode: "oidc" });

    await expect(page.getByRole("heading", { name: "设备资产", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "身份冲突", exact: true }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText("sha***ost", { exact: true }).first()).toBeVisible();
    await expect(dialog.getByText(/来源 controller-1 · 权重 1/)).toBeVisible();
    await page.getByLabel("处理备注", { exact: true }).fill("确认归属新设备");
    await dialog.getByRole("button", { name: "确认新归属", exact: true }).click();
    await expect(page.getByText(/已写入 identity\.conflict\.resolve 审计/)).toBeVisible();

    const resolveRequest = captured.find(
      (item) => item.method === "POST" && item.path.endsWith("/resolve"),
    );
    expect(resolveRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(resolveRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(resolveRequest?.headers["x-roles"]).toBeUndefined();
    expect(resolveRequest?.body).toMatchObject({
      decision: "CONFIRMED",
      note: "确认归属新设备",
    });
  });

  test("@states @security 数据源死信队列支持筛选、幂等重放与展开态无障碍", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/datasources", {
      authMode: "oidc",
      oidcRoles: ["OPERATOR"],
    });

    await expect(page.getByRole("heading", { name: "数据源与采集任务", exact: true })).toBeVisible();
    await expect(page.getByRole("table", { name: "数据源列表", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "加载死信队列", exact: true }).click();
    await expect(page.getByRole("table", { name: "死信列表", exact: true })).toBeVisible();
    await expect(page.getByText("evt-dlq-e2e-001", { exact: true })).toBeVisible();

    const initialList = captured.filter((item) => item.path === "/api/v1/ingest/dead-letters");
    expect(initialList.at(-1)?.query).toContain("limit=20");
    expect(initialList.at(-1)?.query).toContain("offset=0");

    await page.getByLabel("死信来源 ID", { exact: true }).fill("src-http-1");
    await page.getByRole("button", { name: "查询", exact: true }).click();
    await expect
      .poll(() =>
        captured.some(
          (item) =>
            item.path === "/api/v1/ingest/dead-letters" &&
            item.query.includes("sourceId=src-http-1"),
        ),
      )
      .toBe(true);
    await expect(page.getByRole("table", { name: "死信列表", exact: true })).toBeVisible();

    const dlqCard = page.locator(".ant-card", { hasText: "死信队列（DLQ）" });
    await dlqCard.getByRole("button", { name: /^重\s*放$/ }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.getByRole("button", { name: "确认重放", exact: true }).click();
    await expect(page.getByText(/死信重放成功：evt-dlq-e2e-001/)).toBeVisible();
    await expect(page.getByRole("dialog")).toBeHidden();

    const replayRequest = captured.find(
      (item) =>
        item.method === "POST" &&
        item.path === "/api/v1/ingest/dead-letters/evt-dlq-e2e-001:replay",
    );
    expect(replayRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(replayRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(replayRequest?.headers["x-roles"]).toBeUndefined();

    const axe = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(axe.violations).toEqual([]);
  });

  test("@states @security 规则治理样本抽取展示脱敏结果并携带幂等键", async ({ page }) => {
    const captured = trackApiRequests(page);
    await openMockedPage(page, "/rules", { authMode: "oidc", oidcRoles: ["ADMIN"] });

    await expect(page.getByRole("heading", { name: "规则治理", exact: true })).toBeVisible();
    await expect(page.getByText("发布记录（含待审批）", { exact: true })).toBeVisible();
    await page.getByLabel("抽取样本规则 ID", { exact: true }).fill("R-USB-001");
    await page.getByRole("button", { name: "抽取样本", exact: true }).click();
    await expect(page.getByRole("table", { name: "规则样本抽取结果", exact: true })).toBeVisible();
    await expect(page.getByText("res-sample-e2e-001", { exact: true })).toBeVisible();
    await expect(page.getByText("device.type=storage", { exact: true })).toBeVisible();
    await expect(page.getByText(DEVICE_ID_HASH, { exact: true })).toHaveCount(0);

    const extractRequest = captured.find(
      (item) => item.path === "/api/v1/rule-samples:extract" && item.method === "POST",
    );
    expect(extractRequest?.headers["idempotency-key"]).toBeTruthy();
    expect(extractRequest?.headers["x-csrf-token"]).toBe(CSRF_TOKEN);
    expect(extractRequest?.headers["x-roles"]).toBeUndefined();
    expect(extractRequest?.body).toMatchObject({ ruleId: "R-USB-001", limit: 100 });

    const axe = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(axe.violations).toEqual([]);
  });

  test("@states @security 规则治理展示独立审批记录（#389）", async ({ page }) => {
    await openMockedPage(page, "/rules", { authMode: "oidc", oidcRoles: ["ADMIN"] });

    await expect(page.getByText("发布记录（含待审批）", { exact: true })).toBeVisible();
    await page.getByRole("button", { name: "审批记录", exact: true }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await expect(page.getByRole("table", { name: "规则发布审批记录", exact: true })).toBeVisible();
    await expect(page.getByText("CHG-2026-001", { exact: true })).toBeVisible();
    await expect(page.getByText("已复核影响面与回滚方案", { exact: true })).toBeVisible();

    const axe = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(axe.violations).toEqual([]);
  });

  test("@states @security 观察员在规则页样本抽取为只读禁用", async ({ page }) => {
    await openMockedPage(page, "/rules", { authMode: "oidc", oidcRoles: ["VIEWER"] });

    await expect(page.getByText("发布记录（含待审批）", { exact: true })).toBeVisible();
    await expect(
      page.getByText("当前角色只读：仅可查看规则与样本抽取结果，不可执行抽取。", { exact: true }),
    ).toBeVisible();
    await expect(page.getByRole("button", { name: "抽取样本", exact: true })).toBeDisabled();
  });
});

test.describe("M3 策略治理页面", () => {
  test("@states @security 策略管理 OIDC 审计员只读并展示优先级与区域绑定", async ({ page }) => {
    await openMockedPage(page, "/policies", { authMode: "oidc", oidcRoles: ["AUDITOR"] });

    await expect(page.getByRole("heading", { name: "策略管理", exact: true })).toBeVisible();
    await expect(page.getByRole("table", { name: "策略列表", exact: true })).toBeVisible();
    await expect(page.getByText("办公区 USB 隔离策略", { exact: true }).first()).toBeVisible();
    await expect(page.getByText("当前角色只读", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "新建策略", exact: true })).toBeDisabled();

    await page.getByRole("button", { name: "查看/编辑", exact: true }).click();
    await expect(page.getByText(/策略详情：办公区 USB 隔离策略/)).toBeVisible();
    await expect(
      page.getByRole("table", { name: "策略区域与设备组绑定", exact: true }),
    ).toBeVisible();
    await expect(page.getByRole("button", { name: "编辑策略", exact: true })).toBeDisabled();
    await expect(page.getByRole("button", { name: "禁用策略", exact: true })).toBeDisabled();
    await expect(page.getByRole("button", { name: "添加绑定", exact: true })).toBeDisabled();
  });
});

const AXE_PAGES = [
  { path: "/policies", title: "策略管理", readyTable: "策略列表" },
  { path: "/configs", title: "配置版本管理", readyTable: "配置版本列表" },
  { path: "/lists", title: "名单管理", readyTable: "名单列表" },
  { path: "/federation", title: "区域态势与联邦聚合", readyText: "查询条件" },
  { path: "/autonomy", title: "区域自治对账", readyText: "对账状态总览" },
  { path: "/reports", title: "运营报表与订阅", readyTable: "报表订阅列表" },
  { path: "/access", title: "用户与权限管理", readyTable: "角色权限矩阵", oidcRoles: ["ADMIN"] },
  { path: "/settings", title: "系统设置", readyTable: "区域治理配置" },
  { path: "/datasources", title: "数据源与采集任务", readyTable: "数据源列表" },
] as const;

for (const target of AXE_PAGES) {
  test(`@states @axe ${target.title} 无 WCAG 2.2 AA 违规`, async ({ page }, testInfo) => {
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
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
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
