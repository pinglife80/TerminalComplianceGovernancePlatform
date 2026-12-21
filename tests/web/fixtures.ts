import type { Page, Route } from "@playwright/test";

export const TENANT_ID = "11111111-1111-4111-8111-111111111111";
export const REGION_ID = "22222222-2222-4222-8222-222222222222";
export const DEVICE_ID_HASH = "a".repeat(64);
export const RESULT_ID = "result-e2e-001";
export const ACTION_ID = "action-e2e-001";
export const COMMAND_ID = "command-e2e-001";
export const RULE_ID = "R-DEMO-001";
export const AUDIT_ID = "audit-e2e-001";
export const NOW = "2026-12-21T12:00:00Z";
const HASH = "b".repeat(64);

export interface PageFixture {
  path: string;
  title: string;
  loading: string;
  empty: string;
  forbidden: string;
  partial: string;
  tables: readonly string[];
  retainedTables: readonly string[];
}

export const PAGE_FIXTURES: readonly PageFixture[] = [
  {
    path: "/devices",
    title: "设备资产",
    loading: "正在加载设备资产…",
    empty: "当前数据范围暂无设备",
    forbidden: "无权限访问设备资产",
    partial: "部分区域数据加载失败",
    tables: ["设备资产列表"],
    retainedTables: ["设备资产列表"],
  },
  {
    path: "/compliance-results",
    title: "检测结果",
    loading: "正在加载检测结果…",
    empty: "当前数据范围暂无检测结果",
    forbidden: "无权限访问检测结果",
    partial: "部分区域数据加载失败",
    tables: ["检测结果列表"],
    retainedTables: ["检测结果列表"],
  },
  {
    path: "/actions",
    title: "处置状态",
    loading: "正在加载处置状态…",
    empty: "当前数据范围暂无处置指令",
    forbidden: "无权限访问处置状态",
    partial: "部分区域数据加载失败",
    tables: ["处置状态列表"],
    retainedTables: ["处置状态列表"],
  },
  {
    path: "/rules",
    title: "规则治理",
    loading: "正在加载规则发布、期望状态与差异…",
    empty: "当前数据范围暂无规则发布",
    forbidden: "无权限访问规则治理",
    partial: "部分规则模块加载失败",
    tables: ["规则发布记录", "规则发布差异", "规则期望状态"],
    retainedTables: ["规则发布记录", "规则期望状态"],
  },
  {
    path: "/audit",
    title: "审计查询",
    loading: "正在加载审计事件…",
    empty: "当前数据范围暂无审计事件",
    forbidden: "无权限访问审计查询",
    partial: "部分审计模块加载失败",
    tables: ["审计事件列表"],
    retainedTables: ["审计事件列表"],
  },
  {
    path: "/runtime",
    title: "M1 运行验证",
    loading: "正在聚合控制面与数据面运行状态…",
    empty: "暂无运行数据",
    forbidden: "无权限访问运行验证",
    partial: "部分区域数据加载失败",
    tables: [],
    retainedTables: [],
  },
];

type MockMode = "success" | "empty" | "forbidden" | "partial" | "timeout" | "loading";

interface MockOptions {
  mode?: MockMode;
  auditRecorded?: boolean;
  onRequest?: (path: string, role: string | undefined) => void;
}

function pageBody(items: unknown[], partial = false) {
  return {
    items,
    page: 1,
    pageSize: 20,
    total: items.length,
    partial,
    failedRegions: partial ? ["edge-region-2"] : [],
  };
}

function device() {
  return {
    deviceIdHash: DEVICE_ID_HASH,
    hostnameMasked: "FIN-***-01",
    ipMasked: "192.0.***.23",
    status: "BLOCKED",
    riskLevel: "CRITICAL",
    lastSeenAt: NOW,
  };
}

function complianceResult() {
  return {
    resultId: RESULT_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceIdHash: DEVICE_ID_HASH,
    verdict: "FAIL",
    riskLevel: "HIGH",
    ruleId: RULE_ID,
    ruleVersion: "1",
    matchedEvidence: ["未授权 USB 存储接入"],
    evaluatedAt: NOW,
  };
}

function action() {
  return {
    actionId: ACTION_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceIdHash: DEVICE_ID_HASH,
    actionType: "BLOCK",
    target: "device",
    state: "EFFECTIVE",
    commandId: COMMAND_ID,
    ruleVersion: "1",
    rollbackState: null,
    createdAt: NOW,
    updatedAt: NOW,
  };
}

function auditRecord() {
  return {
    id: AUDIT_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    chainScope: `region:${REGION_ID}`,
    seqNo: 1,
    actor: "operator-e2e",
    roles: ["OPERATOR"],
    action: "enforcement.execute",
    resource: COMMAND_ID,
    beforeState: "PENDING",
    afterState: "EFFECTIVE",
    decision: "ALLOW",
    reason: "real HTTP fixture",
    requestId: "request-e2e-001",
    userAgent: "playwright",
    at: NOW,
    prevHash: HASH,
    hash: HASH,
  };
}

function ruleRelease() {
  return {
    releaseId: "release-e2e-001",
    tenantId: TENANT_ID,
    ruleId: RULE_ID,
    ruleVersion: 1,
    desiredVersion: 1,
    checksum: HASH,
    contentFingerprint: HASH,
    status: "ACTIVE",
    requiresApproval: true,
    approvedBy: "admin-e2e",
    createdAt: NOW,
    updatedAt: NOW,
    dsl: { id: RULE_ID, version: 1 },
  };
}

function runtime(empty = false, partial = false) {
  return {
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    partial,
    dataPlaneReachable: !empty && !partial,
    demoEnabled: true,
    controlPlane: {
      status: empty ? "UNKNOWN" : "UP",
      metrics: {
        tenantId: TENANT_ID,
        regionId: REGION_ID,
        rulesTotal: empty ? 0 : 1,
        reconciliationDiff: 0,
      },
    },
    dataPlane: empty
      ? {}
      : {
          health: partial ? { error: "edge health timeout" } : { status: "UP", region: REGION_ID },
          ingest: { received: 12, normalized: 12, deadLetters: 0 },
          detection: { evaluated: 12, results: 1 },
          enforcement: { commands: 1, succeeded: 1, failed: 0 },
          metrics: { service: "data-plane", region: REGION_ID },
        },
    collectedAt: NOW,
  };
}

function successBody(path: string, url: URL, empty: boolean, auditRecorded: boolean): unknown {
  if (path === "/api/v1/devices") return pageBody(empty ? [] : [device()]);
  if (path === "/api/v1/compliance-results") {
    return pageBody(empty ? [] : [complianceResult()]);
  }
  if (path === "/api/v1/actions") return pageBody(empty ? [] : [action()]);
  if (path === "/api/v1/audit") {
    return {
      records: empty ? [] : [auditRecord()],
      total: empty ? 0 : 1,
      page: 1,
      pageSize: 10,
    };
  }
  if (path === "/api/v1/audit:verify") {
    return {
      valid: true,
      chains: [
        {
          tenantId: TENANT_ID,
          chainScope: `region:${REGION_ID}`,
          length: empty ? 0 : 1,
          rootHash: HASH,
          valid: true,
          problems: [],
        },
      ],
    };
  }
  if (path === "/api/v1/rules:releases") return empty ? [] : [ruleRelease()];
  if (path === "/api/v1/rules:desired-state") {
    return {
      tenantId: TENANT_ID,
      regionId: REGION_ID,
      releases: empty
        ? []
        : [
            {
              ruleId: RULE_ID,
              ruleVersion: 1,
              desiredVersion: 1,
              checksum: HASH,
              status: "ACTIVE",
              rule: { id: RULE_ID, version: 1 },
            },
          ],
    };
  }
  if (path === "/api/v1/rules:diff") {
    return empty
      ? []
      : [
          {
            regionId: REGION_ID,
            ruleId: RULE_ID,
            desiredVersion: 1,
            desiredRuleVersion: 1,
            actualVersion: 1,
            actualDesiredVersion: 1,
            inSync: true,
            status: "ACTIVE",
          },
        ];
  }
  if (path === "/api/v1/rules:validate") return { valid: true, errors: [] };
  if (path === "/api/v1/bff/runtime") return runtime(empty);
  if (path.endsWith("/sensitive")) {
    return {
      deviceIdHash: DEVICE_ID_HASH,
      field: url.searchParams.get("field") ?? "hostname",
      value: url.searchParams.get("field") === "ip" ? "192.0.2.23" : "FIN-WS-014-01",
      auditRecorded,
      revealedAt: NOW,
    };
  }
  return { message: `未登记的测试接口：${path}` };
}

async function fulfill(route: Route, status: number, body: unknown) {
  await route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(body),
  });
}

export async function mockPortalApi(page: Page, options: MockOptions = {}) {
  const mode = options.mode ?? "success";
  let openGate: () => void = () => undefined;
  const gate = new Promise<void>((resolve) => {
    openGate = () => resolve();
  });

  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname;
    options.onRequest?.(path, request.headers()["x-roles"]);

    if (mode === "loading") await gate;
    if (mode === "forbidden") {
      await fulfill(route, 403, { message: "forbidden by HTTP fixture" });
      return;
    }
    if (mode === "timeout") {
      await fulfill(route, 504, { message: "timeout by HTTP fixture" });
      return;
    }
    if (mode === "partial" && path === "/api/v1/rules:diff") {
      await fulfill(route, 503, { message: "rule diff unavailable" });
      return;
    }
    if (mode === "partial" && path === "/api/v1/audit:verify") {
      await fulfill(route, 503, { message: "audit verification unavailable" });
      return;
    }
    if (["/api/v1/devices", "/api/v1/compliance-results", "/api/v1/actions"].includes(path)) {
      const item = path === "/api/v1/devices" ? device() : path === "/api/v1/actions" ? action() : complianceResult();
      await fulfill(route, 200, pageBody(mode === "empty" ? [] : [item], mode === "partial"));
      return;
    }
    if (mode === "partial" && path === "/api/v1/bff/runtime") {
      await fulfill(route, 200, runtime(false, true));
      return;
    }
    await fulfill(
      route,
      200,
      successBody(path, url, mode === "empty", options.auditRecorded ?? true),
    );
  });

  return { release: () => openGate() };
}

export async function openMockedPage(
  page: Page,
  path: string,
  options: MockOptions = {},
) {
  const mock = await mockPortalApi(page, options);
  await page.goto(path);
  return mock;
}
