import "@testing-library/jest-dom/vitest";
import { configure } from "@testing-library/dom";
import { cleanup } from "@testing-library/react";
import { afterEach, vi } from "vitest";
import type { Alert } from "./shared/api/bffClient";
import { REGIONS } from "./shared/portal/catalog";

document.documentElement.lang = "zh-CN";
document.title = "终端合规治理平台";

// 认证会话检查与懒加载模块在并行测试负载下需要更宽的等待窗口。
configure({ asyncUtilTimeout: 4000 });

// 组件卸载后等待 React 调度器/React Query 的尾随回调在 jsdom 仍有效时执行完毕，避免环境销毁后抛 window is not defined。
// 1) cleanup 卸载组件；2) dynamicImportSettled 等待懒加载路由模块落地（Suspense 重试可能延后到并发负载下的 teardown 之后）；
// 3) 多轮宏任务让 React 19 通过 Scheduler（setImmediate/MessageChannel）延后的被动效果与过渡提交在环境卸载前排空。
afterEach(async () => {
  cleanup();
  await vi.dynamicImportSettled();
  for (let round = 0; round < 4; round += 1) {
    await new Promise((resolve) => {
      setTimeout(resolve, 10);
    });
  }
  await vi.dynamicImportSettled();
});

// Ant Design 组件依赖 matchMedia，jsdom 未实现，需要注入最小桩实现。
Object.defineProperty(window, "matchMedia", {
  writable: true,
  value: (query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => false,
  }),
});

if (typeof globalThis.ResizeObserver === "undefined") {
  class ResizeObserverStub {
    observe() {
      return undefined;
    }
    unobserve() {
      return undefined;
    }
    disconnect() {
      return undefined;
    }
  }
  vi.stubGlobal("ResizeObserver", ResizeObserverStub);
}

// 单元测试不启动真实后端，按 BFF 契约返回最小数据集。
const DEVICE_TEMPLATES = [
  { hostname: "FIN-WS-014-01", ip: "192.0.2.23", status: "ONLINE", riskLevel: "LOW" },
  { hostname: "FIN-WS-027-02", ip: "192.0.2.57", status: "QUARANTINED", riskLevel: "HIGH" },
  { hostname: "OPS-SRV-003-01", ip: "192.0.2.11", status: "ONLINE", riskLevel: "MEDIUM" },
  { hostname: "LAB-DB-009-02", ip: "192.0.2.9", status: "BLOCKED", riskLevel: "CRITICAL" },
  { hostname: "EDGE-NODE-002-01", ip: "192.0.2.8", status: "OFFLINE", riskLevel: "LOW" },
  { hostname: "DEV-BOX-118-03", ip: "192.0.2.118", status: "ONLINE", riskLevel: "MEDIUM" },
] as const;

function hashToken(seed: string): string {
  let hash = 2166136261;
  for (let index = 0; index < seed.length; index += 1) {
    hash ^= seed.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0).toString(16).padStart(8, "0");
}

function hex64(seed: string): string {
  return hashToken(seed).repeat(8);
}

function maskHostname(hostname: string): string {
  const parts = hostname.split("-");
  if (parts.length < 2) {
    return "***";
  }
  return [parts[0], "***", parts[parts.length - 1]].join("-");
}

function maskIp(ip: string): string {
  const parts = ip.split(".");
  if (parts.length !== 4) {
    return "***";
  }
  return [parts[0], parts[1], "***", parts[3]].join(".");
}

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function pagingOf(url: URL): { page: number; pageSize: number } {
  return {
    page: Number(url.searchParams.get("page") ?? "1") || 1,
    pageSize: Number(url.searchParams.get("pageSize") ?? "20") || 20,
  };
}

function slicePage<T>(items: T[], page: number, pageSize: number): T[] {
  return items.slice((page - 1) * pageSize, page * pageSize);
}

function headerValue(init: RequestInit | undefined, name: string): string | undefined {
  const headers = init?.headers;
  if (!headers || Array.isArray(headers)) {
    return undefined;
  }
  return (headers as Record<string, string>)[name];
}

function regionOf(init: RequestInit | undefined, url: URL): string {
  return (
    headerValue(init, "X-Region-Id") ??
    url.searchParams.get("regionId") ??
    REGIONS[0].id
  );
}

function tenantOf(regionId: string): string {
  return REGIONS.find((region) => region.id === regionId)?.tenantId ?? REGIONS[0].tenantId;
}

function auditRecords(regionId: string) {
  const tenantId = tenantOf(regionId);
  return Array.from({ length: 24 }, (_, index) => {
    const aliceAuditQuery = index < 4;
    const seqNo = 24 - index;
    return {
      id: `audit-${String(seqNo).padStart(4, "0")}`,
      tenantId,
      regionId,
      chainScope: `region:${regionId}`,
      seqNo,
      actor: aliceAuditQuery ? "alice" : index % 2 === 0 ? "bob" : "carol",
      roles: ["AUDITOR"],
      action: aliceAuditQuery ? "audit.query" : "rule.release.publish",
      resource: aliceAuditQuery ? "audit:chain" : "rule:R-DEMO-001",
      beforeState: "absent",
      afterState: "ruleVersion=1",
      decision: "ALLOW",
      reason: "mock",
      requestId: `req-${seqNo}`,
      userAgent: "vitest",
      at: new Date(Date.now() - index * 60_000).toISOString(),
      prevHash: hex64(`prev-${seqNo}`),
      hash: hex64(`hash-${seqNo}`),
    };
  });
}

function auditArchiveFixture(regionId: string, overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    archiveId: `arc-${regionId.slice(0, 8)}-0001`,
    tenantId: tenantOf(regionId),
    regionId,
    chainScope: `region:${regionId}`,
    archiveDate: "2026-06-30",
    fromSeq: 1,
    toSeq: 100,
    recordCount: 100,
    prevHash: hex64("archive-prev"),
    rootHash: hex64("archive-root"),
    objectKey: `audit-archive/${regionId}/2026-06-30/arc-0001.csv.gz`,
    objectChecksum: hex64("archive-checksum"),
    objectSize: 20480,
    format: "CSV_GZ",
    hotRetentionDays: 180,
    retentionYears: 3,
    deleteAfter: "2029-06-30T00:00:00Z",
    watermark: `TCGP-ARCHIVE|${regionId}|2026-06-30`,
    archivedAt: now,
    deletedAt: null,
    deletionProofId: null,
    ...overrides,
  };
}

function auditArchiveVerifyFixture(regionId: string) {
  return {
    valid: true,
    chain: {
      valid: true,
      chainScope: `region:${regionId}`,
      length: 24,
      rootHash: hex64("region-root"),
      problems: [],
    },
    archives: [
      {
        archiveId: `arc-${regionId.slice(0, 8)}-0001`,
        objectKey: `audit-archive/${regionId}/2026-06-30/arc-0001.csv.gz`,
        deleted: false,
        checksumValid: true,
        chainValid: true,
        valid: true,
        problems: [],
      },
    ],
    anchors: [
      {
        anchorDate: "2026-12-24",
        chainLength: 24,
        rootHash: hex64("anchor-root"),
        checksumValid: true,
        chainMatch: true,
        valid: true,
        problems: [],
      },
    ],
    deletionProofs: [],
    problems: [],
    checkedAt: new Date().toISOString(),
  };
}

function auditDeletionProofFixture(regionId: string, overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    proofId: `proof-${regionId.slice(0, 8)}-0001`,
    tenantId: tenantOf(regionId),
    regionId,
    chainScope: `region:${regionId}`,
    approvalId: "CHG-2026-031",
    purpose: "到期归档按留存策略清理",
    actor: "portal-demo",
    executedAt: now,
    deletedArchives: [
      {
        archiveId: `arc-${regionId.slice(0, 8)}-0001`,
        fromSeq: 1,
        toSeq: 100,
        objectKey: `audit-archive/${regionId}/2026-06-30/arc-0001.csv.gz`,
        objectChecksum: hex64("archive-checksum"),
        deleteAfter: "2029-06-30T00:00:00Z",
        deletedAt: now,
      },
    ],
    hotPurge: {
      fromSeq: 1,
      toSeq: 100,
      deletedCount: 100,
      checkpointSeq: 100,
      checkpointHash: hex64("checkpoint"),
    },
    anchorSnapshots: [
      {
        anchorDate: "2026-12-24",
        chainLength: 24,
        rootHash: hex64("anchor-root"),
      },
    ],
    objectKey: `audit-deletion-proof/${regionId}/proof-0001.json`,
    objectChecksum: hex64("proof-checksum"),
    ...overrides,
  };
}

function ruleRelease(regionId: string) {
  return {
    releaseId: "33333333-3333-4333-8333-333333333333",
    tenantId: tenantOf(regionId),
    regionId,
    ruleId: "R-DEMO-001",
    ruleVersion: 1,
    desiredVersion: 1,
    checksum: hex64("rule-checksum"),
    contentFingerprint: hex64("rule-fingerprint"),
    status: "ACTIVE",
    requiresApproval: true,
    approvedBy: "admin",
    rolloutMode: "FULL",
    canaryPercent: null,
    effectiveFrom: null,
    effectiveUntil: null,
    createdAt: new Date().toISOString(),
    updatedAt: new Date().toISOString(),
    dsl: { id: "R-DEMO-001" },
  };
}

function listRecord(regionId: string, overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    listId: "lst-demo-001",
    tenantId: tenantOf(regionId),
    regionId,
    name: "未授权 USB 设备名单",
    matchType: "EXACT",
    targetRegions: [regionId],
    state: "ACTIVE",
    source: "MANUAL",
    description: "演示名单（仅展示脱敏条目）",
    effectiveFrom: null,
    effectiveUntil: null,
    expireAt: null,
    version: 2,
    currentDekVersion: 1,
    createdBy: "portal-demo",
    updatedBy: "portal-demo",
    createdAt: now,
    updatedAt: now,
    ...overrides,
  };
}

function listEntry(regionId: string) {
  const now = new Date().toISOString();
  return {
    entryId: "ent-demo-001",
    listId: "lst-demo-001",
    tenantId: tenantOf(regionId),
    regionId,
    matchType: "EXACT",
    valueMasked: "已脱敏占位",
    valueHmac: hex64(`entry-${regionId}`),
    source: "IMPORT",
    state: "ACTIVE",
    reason: "演示导入",
    expireAt: null,
    effectiveFrom: null,
    effectiveUntil: null,
    listVersion: 2,
    dekVersion: 1,
    createdAt: now,
    updatedAt: now,
    expiredAt: null,
  };
}

function autonomyReport(regionId: string) {
  const now = new Date().toISOString();
  return {
    tenantId: tenantOf(regionId),
    regionId,
    state: "ONLINE",
    desiredVersion: 7,
    actualVersion: 7,
    cachedVersion: 7,
    inSync: true,
    diffs: [],
    consecutiveFailures: 0,
    offlineSince: null,
    offlineDuration: 0,
    reconciledAt: now,
    alertRaised: false,
  };
}

function autonomyStatus(regionId: string) {
  return {
    tenantId: tenantOf(regionId),
    regionId,
    state: "ONLINE",
    report: autonomyReport(regionId),
    cachedVersion: 7,
    pendingConflicts: [],
    bufferedEvents: 0,
  };
}


function reportMetrics() {
  return {
    totalDevices: 10,
    evaluatedDevices: 8,
    coverageRate: 0.8,
    complianceTotal: 20,
    pass: 15,
    fail: 4,
    unknown: 1,
    complianceRate: 0.75,
    actionTotal: 5,
    effective: 4,
    failed: 1,
    rolledBack: 0,
    otherActions: 0,
    enforcementRate: 0.8,
    falsePositiveRate: 0.0,
    alertTotal: 3,
    alertOpen: 1,
    alertResolved: 1,
    alertClosed: 1,
  };
}

function ruleReports() {
  return Array.from({ length: 25 }, (_, index) => ({
    ruleId: `R-REPORT-${String(index + 1).padStart(2, "0")}`,
    ruleVersion: "v1",
    total: 8,
    pass: 6,
    fail: 1,
    unknown: 1,
    complianceRate: 0.75,
    actionTotal: 2,
    effective: 2,
    failed: 0,
    rolledBack: 0,
    enforcementRate: 1,
    falsePositiveRate: 0,
  }));
}

function complianceReport(regionId: string, page: number, pageSize: number, timezone: string) {
  const rules = ruleReports();
  return {
    tenantId: tenantOf(regionId),
    regionId,
    from: "2026-12-23T00:00:00Z",
    to: "2026-12-24T00:00:00Z",
    fromLocal: "2026-12-23 08:00:00 +08:00",
    toLocal: "2026-12-24 08:00:00 +08:00",
    timezone,
    generatedAt: new Date().toISOString(),
    metricDefinitions: {
      complianceRate: "PASS / 检测结果总数（PASS+FAIL+UNKNOWN）",
      coverageRate: "窗口内有检测结果的设备数 / 区域内未删除设备总数",
      enforcementRate: "EFFECTIVE / (EFFECTIVE+FAILED+ROLLED_BACK)",
      falsePositiveRate: "被独立标记为误报的 FAIL 结果数 / FAIL 结果总数（false_positive=true 且原 verdict=FAIL）",
    },
    summary: reportMetrics(),
    byRule: slicePage(rules, page, pageSize),
    page,
    pageSize,
    total: rules.length,
  };
}

function reportSubscription(regionId: string, overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    subscriptionId: "sub-mock-001",
    tenantId: tenantOf(regionId),
    regionId,
    name: "每日合规日报",
    schedule: "DAILY",
    timezone: "Asia/Shanghai",
    ruleId: null,
    channel: "LOG",
    target: null,
    enabled: true,
    createdBy: "portal-demo",
    updatedBy: "portal-demo",
    createdAt: now,
    updatedAt: now,
    nextRunAt: "2026-12-25T16:00:00Z",
    lastRunAt: null,
    lastRunStatus: null,
    version: 1,
    ...overrides,
  };
}

function reportSubscriptionRun(regionId: string, subscriptionId: string) {
  const now = new Date().toISOString();
  return {
    runId: "run-mock-001",
    subscriptionId,
    tenantId: tenantOf(regionId),
    regionId,
    trigger: "MANUAL",
    status: "SUCCEEDED",
    attempt: 1,
    maxAttempts: 3,
    nextAttemptAt: null,
    from: "2026-12-23T00:00:00Z",
    to: "2026-12-24T00:00:00Z",
    timezone: "Asia/Shanghai",
    capturedAt: now,
    completedAt: now,
    lastError: null,
    summary: reportMetrics(),
    createdBy: "portal-demo",
    createdAt: now,
    updatedAt: now,
  };
}

function forbiddenBody(message: string) {
  return {
    code: "AUTHZ_403",
    message,
    details: [],
    traceId: "mock-trace-authz",
    retryable: false,
  };
}

function alertsFixture(regionId: string): Alert[] {
  const tenantId = tenantOf(regionId);
  const now = Date.now();
  return [
    {
      alertId: "alert-notif-001",
      tenantId,
      regionId,
      source: "DELIVERY",
      kind: "NOTIFICATION_FAILED",
      level: "HIGH",
      state: "NEW",
      title: "通知渠道投递失败",
      message: "Webhook 投递连续失败 3 次后降级到本地日志通道（L3 字段已脱敏）",
      deviceIdHash: hex64("alert-device"),
      ruleId: "R-DEMO-001",
      commandId: `cmd-${hashToken("alert-command")}`,
      occurrences: 3,
      escalationCount: 0,
      firstSeenAt: new Date(now - 300_000).toISOString(),
      lastSeenAt: new Date(now - 60_000).toISOString(),
      createdAt: new Date(now - 300_000).toISOString(),
      updatedAt: new Date(now - 60_000).toISOString(),
      version: 2,
      events: [
        {
          eventId: "evt-created-1",
          type: "CREATED",
          toState: "NEW",
          actor: "system",
          note: "通知投递失败降级",
          occurredAt: new Date(now - 300_000).toISOString(),
          traceId: "trace-alert-1",
        },
        {
          eventId: "evt-notif-1",
          type: "NOTIFICATION_FAILED",
          fromState: "NEW",
          toState: "NEW",
          actor: "system",
          note: "webhook 连续失败 3 次",
          occurredAt: new Date(now - 60_000).toISOString(),
          traceId: "trace-alert-1",
        },
      ],
    },
    {
      alertId: "alert-enf-002",
      tenantId,
      regionId,
      source: "ENFORCEMENT",
      kind: "EXECUTION_FAILED",
      level: "CRITICAL",
      state: "ACKNOWLEDGED",
      title: "处置执行失败",
      message: "设备拒绝执行 BLOCK 动作，已进入补偿流程（设备摘要已脱敏）",
      deviceIdHash: hex64("alert-device-2"),
      ruleId: "R-DEMO-001",
      commandId: `cmd-${hashToken("alert-command-2")}`,
      occurrences: 1,
      escalationCount: 0,
      owner: "region-ops",
      acknowledgedBy: "operator-a",
      acknowledgedAt: new Date(now - 120_000).toISOString(),
      firstSeenAt: new Date(now - 240_000).toISOString(),
      lastSeenAt: new Date(now - 120_000).toISOString(),
      createdAt: new Date(now - 240_000).toISOString(),
      updatedAt: new Date(now - 120_000).toISOString(),
      version: 2,
      events: [
        {
          eventId: "evt-created-2",
          type: "CREATED",
          toState: "NEW",
          actor: "system",
          note: "设备拒绝动作",
          occurredAt: new Date(now - 240_000).toISOString(),
          traceId: "trace-alert-2",
        },
        {
          eventId: "evt-ack-2",
          type: "ACKNOWLEDGED",
          fromState: "NEW",
          toState: "ACKNOWLEDGED",
          actor: "operator-a",
          note: "已确认开始排查",
          occurredAt: new Date(now - 120_000).toISOString(),
          traceId: "trace-alert-2",
        },
      ],
    },
  ];
}

const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
  const url = new URL(String(input), "http://localhost");
  const regionId = regionOf(init, url);
  const { page, pageSize } = pagingOf(url);
  const method = (init?.method ?? "GET").toUpperCase();

  if (url.pathname === "/api/v1/auth/session" && method === "GET") {
    // 单测默认模拟本地 dev 后端（OIDC 未启用），门户回退到测试身份选择器。
    return json(
      {
        code: "DEP_503",
        message: "OIDC 认证未启用",
        details: [{ field: "reason", reason: "oidc_disabled" }],
        traceId: "mock-trace-auth",
        retryable: false,
      },
      503,
    );
  }

  const sensitiveMatch = url.pathname.match(/^\/api\/v1\/devices\/([^/]+)\/sensitive$/);
  if (sensitiveMatch) {
    const field = url.searchParams.get("field");
    return json({
      deviceIdHash: sensitiveMatch[1],
      field,
      value: field === "ip" ? "192.0.2.23" : "FIN-WS-014-01",
      auditRecorded: true,
      revealedAt: new Date().toISOString(),
    });
  }

  if (url.pathname === "/api/v1/auth/access" && method === "GET") {
    const roles = (headerValue(init, "X-Roles") ?? "ADMIN").toUpperCase();
    if (!roles.split(",").map((item) => item.trim()).includes("ADMIN")) {
      return json(
        {
          code: "AUTHZ_403",
          message: "无权限访问用户与权限管理",
          details: [],
          traceId: "mock-trace-access",
          retryable: false,
        },
        403,
      );
    }
    const viewerPermissions = [
      "device:read",
      "rule:read",
      "policy:read",
      "list:read",
      "enforcement:read",
      "alert:read",
      "audit:read",
      "false_positive:read",
      "report:read",
    ];
    const operatorPermissions = [
      ...viewerPermissions,
      "device:write",
      "device:sensitive:read",
      "list:write",
      "enforcement:execute",
      "alert:write",
      "false_positive:write",
      "report:write",
    ];
    const auditorPermissions = [
      ...viewerPermissions,
      "audit:export",
      "report:export",
    ];
    const adminPermissions = [
      ...new Set([
        ...operatorPermissions,
        ...auditorPermissions,
        "rule:write",
        "policy:write",
        "audit:archive",
        "audit:archive:delete",
        "auth:breakglass",
        "access:read",
      ]),
    ];
    return json({
      tenantId: tenantOf(regionId),
      regionId,
      userId: "portal-demo",
      roles: ["ADMIN"],
      effectivePermissions: adminPermissions,
      roleMatrix: [
        { role: "VIEWER", permissions: viewerPermissions },
        { role: "OPERATOR", permissions: operatorPermissions },
        { role: "AUDITOR", permissions: auditorPermissions },
        { role: "ADMIN", permissions: adminPermissions },
      ],
      oidcEnabled: false,
      managementMode: "IDP_GROUP_MAPPING",
      identitySource: "DEV_TRUSTED_HEADERS",
      groupClaim: "groups",
      tenantClaim: "tenant_id",
      regionClaim: "region_ids",
      mfaRequiredRoles: ["ADMIN", "AUDITOR"],
      groupMappings: [
        { group: "tcgp-auditor", role: "AUDITOR" },
        { group: "tcgp-observer", role: "VIEWER" },
        { group: "tcgp-operator", role: "OPERATOR" },
        { group: "tcgp-security-admin", role: "ADMIN" },
      ],
      boundary:
        "用户身份与组成员由企业 IdP 管理，平台按 OIDC 组映射授权；本接口仅返回当前租户/区域范围内的角色矩阵与组映射，不返回口令、令牌、跨租户用户或 L3 明文。",
    });
  }

  if (url.pathname === "/api/v1/devices") {
    const status = url.searchParams.get("status");
    const keyword = url.searchParams.get("keyword")?.toLowerCase();
    const items = DEVICE_TEMPLATES.map((template, index) => ({
      deviceIdHash: hex64(`${regionId}:${index}`),
      hostnameMasked: maskHostname(template.hostname),
      ipMasked: maskIp(template.ip),
      status: template.status,
      riskLevel: template.riskLevel,
      lastSeenAt: new Date(Date.now() - index * 7 * 60 * 1000).toISOString(),
    })).filter((item) => {
      const matchesStatus = status ? item.status === status : true;
      const matchesKeyword = keyword
        ? item.hostnameMasked.toLowerCase().includes(keyword) ||
          item.deviceIdHash.toLowerCase().includes(keyword)
        : true;
      return matchesStatus && matchesKeyword;
    });
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
      partial: false,
      failedRegions: [],
    });
  }

  if (url.pathname === "/api/v1/compliance-results") {
    const items = [
      {
        resultId: `${regionId}-res-001`,
        tenantId: tenantOf(regionId),
        regionId,
        deviceIdHash: hex64(`${regionId}:0`),
        verdict: "FAIL",
        riskLevel: "HIGH",
        ruleId: "RULE-DISK-ENCRYPT-001",
        ruleVersion: "v3",
        matchedEvidence: ["磁盘加密未启用（证据已脱敏）"],
        evaluatedAt: new Date().toISOString(),
        falsePositive: false,
      },
    ];
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
      partial: false,
      failedRegions: [],
    });
  }

  if (url.pathname === "/api/v1/false-positives" && method === "GET") {
    const items = [
      {
        reviewId: "fp-demo-001",
        tenantId: tenantOf(regionId),
        regionId,
        resultId: `${regionId}-res-001`,
        ruleId: "RULE-DISK-ENCRYPT-001",
        ruleVersion: "v3",
        deviceIdHash: hex64(`${regionId}:0`),
        category: "LIST",
        reason: "名单误命中供应商设备",
        listUnblockRequested: true,
        listId: "lst-demo-001",
        entryId: "ent-demo-001",
        listUnblocked: true,
        listUnblockCount: 1,
        sampleId: "smp-demo-001",
        improvementId: "imp-demo-001",
        markedBy: "portal-demo",
        markedAt: new Date().toISOString(),
      },
    ];
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
    });
  }

  if (url.pathname === "/api/v1/false-positive-samples" && method === "GET") {
    const items = [
      {
        sampleId: "smp-demo-001",
        tenantId: tenantOf(regionId),
        regionId,
        ruleId: "RULE-DISK-ENCRYPT-001",
        ruleVersion: "v3",
        resultId: `${regionId}-res-001`,
        eventId: "evt-demo-001",
        deviceIdHash: hex64(`${regionId}:0`),
        expectedVerdict: "PASS",
        matchedEvidence: ["名单误命中（证据已脱敏）"],
        source: "FALSE_POSITIVE",
        reason: "名单误命中供应商设备",
        createdBy: "portal-demo",
        createdAt: new Date().toISOString(),
      },
    ];
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
    });
  }

  if (url.pathname === "/api/v1/improvement-items" && method === "GET") {
    const items = [
      {
        improvementId: "imp-demo-001",
        tenantId: tenantOf(regionId),
        regionId,
        ruleId: "RULE-DISK-ENCRYPT-001",
        ruleVersion: "v3",
        category: "LIST",
        status: "OPEN",
        summary: "规则 RULE-DISK-ENCRYPT-001@v3 误报复核：名单误命中供应商设备",
        sourceReviewId: "fp-demo-001",
        createdBy: "portal-demo",
        createdAt: new Date().toISOString(),
        updatedAt: new Date().toISOString(),
      },
    ];
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
    });
  }

  if (url.pathname === "/api/v1/false-positives" && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as {
      resultId?: string;
      reason?: string;
      category?: string;
      listId?: string;
      entryId?: string;
    };
    const now = new Date().toISOString();
    const reviewId = "fp-demo-002";
    const sampleId = "smp-demo-002";
    const improvementId = "imp-demo-002";
    const listUnblocked = Boolean(body.listId && body.entryId);
    const category = body.category ?? (listUnblocked ? "LIST" : "RULE");
    return json({
      alreadyMarked: false,
      review: {
        reviewId,
        tenantId: tenantOf(regionId),
        regionId,
        resultId: body.resultId ?? `${regionId}-res-001`,
        ruleId: "RULE-DISK-ENCRYPT-001",
        ruleVersion: "v3",
        deviceIdHash: hex64(`${regionId}:0`),
        category,
        reason: body.reason ?? "",
        listUnblockRequested: listUnblocked,
        ...(listUnblocked ? { listId: body.listId, entryId: body.entryId } : {}),
        listUnblocked,
        listUnblockCount: listUnblocked ? 1 : 0,
        sampleId,
        improvementId,
        markedBy: "portal-demo",
        markedAt: now,
      },
      sample: {
        sampleId,
        tenantId: tenantOf(regionId),
        regionId,
        ruleId: "RULE-DISK-ENCRYPT-001",
        ruleVersion: "v3",
        resultId: body.resultId ?? `${regionId}-res-001`,
        deviceIdHash: hex64(`${regionId}:0`),
        expectedVerdict: "PASS",
        matchedEvidence: ["磁盘加密未启用（证据已脱敏）"],
        source: "FALSE_POSITIVE",
        reason: body.reason ?? "",
        createdBy: "portal-demo",
        createdAt: now,
      },
      improvement: {
        improvementId,
        tenantId: tenantOf(regionId),
        regionId,
        ruleId: "RULE-DISK-ENCRYPT-001",
        ruleVersion: "v3",
        category,
        status: "OPEN",
        summary: `规则 RULE-DISK-ENCRYPT-001@v3 误报复核：${body.reason ?? ""}`,
        sourceReviewId: reviewId,
        createdBy: "portal-demo",
        createdAt: now,
        updatedAt: now,
      },
    });
  }

  if (url.pathname === "/api/v1/actions") {
    const stateFilter = url.searchParams.get("state");
    const items = [
      {
        actionId: `${regionId}-act-001`,
        tenantId: tenantOf(regionId),
        regionId,
        deviceIdHash: hex64(`${regionId}:0`),
        actionType: "QUARANTINE",
        target: "device",
        state: "EFFECTIVE",
        commandId: `cmd-${hashToken(`${regionId}:0:command`)}`,
        ruleVersion: "v3",
        rollbackState: null,
        requireApproval: true,
        approvalState: "APPROVED",
        requiredApprovals: 2,
        approvedBy: "reviewer-a,reviewer-b",
        approvalNote: "已双人复核",
        effectiveFrom: new Date(Date.now() - 60_000).toISOString(),
        effectiveUntil: new Date(Date.now() + 3_600_000).toISOString(),
        approvals: [
          {
            approver: "reviewer-a",
            decision: "APPROVED",
            note: "同意隔离",
            singleOperator: false,
            decidedAt: new Date(Date.now() - 120_000).toISOString(),
          },
          {
            approver: "reviewer-b",
            decision: "APPROVED",
            note: "复核通过",
            singleOperator: false,
            decidedAt: new Date(Date.now() - 90_000).toISOString(),
          },
        ],
        createdAt: new Date().toISOString(),
        updatedAt: new Date().toISOString(),
      },
      {
        actionId: `${regionId}-act-002`,
        tenantId: tenantOf(regionId),
        regionId,
        deviceIdHash: hex64(`${regionId}:1`),
        actionType: "BLOCK",
        target: "device",
        state: "CREATED",
        commandId: `cmd-${hashToken(`${regionId}:1:command`)}`,
        ruleVersion: "v3",
        rollbackState: null,
        requireApproval: true,
        approvalState: "PENDING",
        requiredApprovals: 2,
        approvalExpiresAt: new Date(Date.now() + 30 * 60_000).toISOString(),
        approvals: [
          {
            approver: "reviewer-a",
            decision: "APPROVED",
            note: "等待第二人复核",
            singleOperator: false,
            decidedAt: new Date(Date.now() - 30_000).toISOString(),
          },
        ],
        createdAt: new Date().toISOString(),
        updatedAt: new Date().toISOString(),
      },
    ].filter((item) => (stateFilter ? item.state === stateFilter : true));
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
      partial: false,
      failedRegions: [],
    });
  }

  const approveMatch = url.pathname.match(/^\/api\/v1\/actions\/([^/]+):approve$/);
  if (approveMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as {
      approved?: boolean;
      note?: string;
      changeTicket?: string;
      validUntil?: string;
    };
    const baseAction = (await fetchMock("/api/v1/actions", { headers: init?.headers })) as Response;
    const pageBody = (await baseAction.json()) as { items: Array<Record<string, unknown>> };
    const current =
      pageBody.items.find((item) => item.actionId === decodeURIComponent(approveMatch[1])) ??
      pageBody.items[0];
    const approvals = Array.isArray(current.approvals)
      ? ([...current.approvals] as Array<Record<string, unknown>>)
      : [];
    const approved = Boolean(body.approved);
    approvals.push({
      approver: "portal-demo",
      decision: approved ? "APPROVED" : "REJECTED",
      note: body.note ?? "",
      changeTicket: body.changeTicket,
      singleOperator: Boolean(body.changeTicket),
      decidedAt: new Date().toISOString(),
    });
    const approvedCount = approvals.filter((item) => item.decision === "APPROVED").length;
    const required = Number(current.requiredApprovals ?? 2);
    const approvalState = approved
      ? approvedCount >= required
        ? "APPROVED"
        : "PENDING"
      : "REJECTED";
    return json({
      ...current,
      state: approved && approvedCount >= required ? "APPROVED" : approved ? "CREATED" : "REJECTED",
      approvalState,
      approvedBy: approvals
        .filter((item) => item.decision === "APPROVED")
        .map((item) => item.approver)
        .join(","),
      approvalNote: body.note ?? "",
      approvals,
      effectiveFrom: approved && approvedCount >= required ? new Date().toISOString() : undefined,
      effectiveUntil:
        approved && approvedCount >= required && body.validUntil ? body.validUntil : undefined,
      updatedAt: new Date().toISOString(),
    });
  }

  if (url.pathname === "/api/v1/alerts") {
    const stateFilter = url.searchParams.get("state");
    const levelFilter = url.searchParams.get("level");
    const sourceFilter = url.searchParams.get("source");
    const items = alertsFixture(regionId).filter((item) => {
      const matchesState = stateFilter ? item.state === stateFilter : true;
      const matchesLevel = levelFilter ? item.level === levelFilter : true;
      const matchesSource = sourceFilter ? item.source === sourceFilter : true;
      return matchesState && matchesLevel && matchesSource;
    });
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
      partial: false,
      failedRegions: [],
    });
  }

  const alertTransitionMatch = url.pathname.match(
    /^\/api\/v1\/alerts\/([^/]+):(ack|escalate|resolve|close)$/,
  );
  if (alertTransitionMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as { note?: string };
    const alertId = decodeURIComponent(alertTransitionMatch[1]);
    const action = alertTransitionMatch[2];
    const alert = alertsFixture(regionId).find((item) => item.alertId === alertId);
    if (!alert) {
      return json({ code: "RES_404", message: "告警不存在", details: [], traceId: "mock", retryable: false }, 404);
    }
    const nextState: Record<string, string> = {
      ack: "ACKNOWLEDGED",
      escalate: "ESCALATED",
      resolve: "RESOLVED",
      close: "CLOSED",
    };
    const eventType: Record<string, string> = {
      ack: "ACKNOWLEDGED",
      escalate: "ESCALATED",
      resolve: "RESOLVED",
      close: "CLOSED",
    };
    const occurredAt = new Date().toISOString();
    return json({
      ...alert,
      state: nextState[action],
      version: alert.version + 1,
      updatedAt: occurredAt,
      acknowledgedBy: action === "ack" ? "portal-demo" : alert.acknowledgedBy,
      acknowledgedAt: action === "ack" ? occurredAt : alert.acknowledgedAt,
      escalatedBy: action === "escalate" ? "portal-demo" : alert.escalatedBy,
      escalatedAt: action === "escalate" ? occurredAt : alert.escalatedAt,
      escalationCount: action === "escalate" ? alert.escalationCount + 1 : alert.escalationCount,
      resolvedBy: action === "resolve" ? "portal-demo" : alert.resolvedBy,
      resolvedAt: action === "resolve" ? occurredAt : alert.resolvedAt,
      closedBy: action === "close" ? "portal-demo" : alert.closedBy,
      closedAt: action === "close" ? occurredAt : alert.closedAt,
      events: [
        ...(alert.events ?? []),
        {
          eventId: `evt-${action}-${Date.now()}`,
          type: eventType[action],
          fromState: alert.state,
          toState: nextState[action],
          actor: "portal-demo",
          note: body.note ?? "",
          occurredAt,
          traceId: "mock-trace",
        },
      ],
    });
  }

  const alertDetailMatch = url.pathname.match(/^\/api\/v1\/alerts\/([^/:]+)$/);
  if (alertDetailMatch && method === "GET") {
    const alertId = decodeURIComponent(alertDetailMatch[1]);
    const alert = alertsFixture(regionId).find((item) => item.alertId === alertId);
    if (!alert) {
      return json({ code: "RES_404", message: "告警不存在", details: [], traceId: "mock", retryable: false }, 404);
    }
    return json(alert);
  }

  if (url.pathname === "/api/v1/audit") {
    const actor = url.searchParams.get("actor")?.toLowerCase();
    const action = url.searchParams.get("action");
    const resource = url.searchParams.get("resource")?.toLowerCase();
    const items = auditRecords(regionId).filter((record) => {
      const matchesActor = actor ? record.actor.toLowerCase().includes(actor) : true;
      const matchesAction = action ? record.action === action : true;
      const matchesResource = resource
        ? record.resource.toLowerCase().includes(resource)
        : true;
      return matchesActor && matchesAction && matchesResource;
    });
    return json({
      records: slicePage(items, page, pageSize),
      total: items.length,
      page,
      pageSize,
    });
  }

  if (url.pathname === "/api/v1/audit:verify") {
    return json({
      valid: true,
      chains: [
        {
          tenantId: tenantOf(regionId),
          chainScope: `region:${regionId}`,
          length: 24,
          rootHash: hex64("root-hash"),
          valid: true,
          problems: [],
        },
      ],
    });
  }
  if (url.pathname === "/api/v1/audit:archives" && method === "GET") {
    return json({ items: [auditArchiveFixture(regionId)] });
  }
  if (url.pathname === "/api/v1/audit:archives:run" && method === "POST") {
    return json({
      archived: [auditArchiveFixture(regionId, { archiveId: "arc-new-0002" })],
      anchor: {
        anchorDate: "2026-12-24",
        chainLength: 24,
        rootHash: hex64("anchor-root"),
      },
      pending: 0,
      dropped: 0,
      executedAt: new Date().toISOString(),
    });
  }
  if (url.pathname === "/api/v1/audit:archives:verify" && method === "GET") {
    return json(auditArchiveVerifyFixture(regionId));
  }
  if (url.pathname === "/api/v1/audit:deletion-proofs" && method === "GET") {
    return json({ items: [auditDeletionProofFixture(regionId)] });
  }
  if (url.pathname === "/api/v1/audit:region-anchors" && method === "GET") {
    const now = new Date().toISOString();
    return json({
      tenantId: tenantOf(regionId),
      regionId,
      chainScope: `region:${regionId}`,
      valid: true,
      problems: [],
      latestAnchorDate: "2026-12-24",
      latestRootHash: hex64("anchor-root"),
      latestChainLength: 24,
      anchors: [
        {
          tenantId: tenantOf(regionId),
          regionId,
          chainScope: `region:${regionId}`,
          anchorDate: "2026-12-24",
          chainLength: 24,
          rootHash: hex64("anchor-root"),
          objectKey: `audit-anchor/anchors/${tenantOf(regionId)}/${regionId}/2026-12-24.json`,
          objectChecksum: hex64("anchor-checksum"),
          previousAnchorDate: null,
          previousRootHash: null,
          anchoredAt: now,
        },
      ],
      checkedAt: now,
    });
  }
  if (url.pathname === "/api/v1/audit:archives:delete" && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as {
      approvalId?: string;
      purpose?: string;
    };
    const proof = auditDeletionProofFixture(regionId, {
      approvalId: body.approvalId ?? "CHG-2026-032",
      purpose: body.purpose ?? "到期删除测试",
    });
    return json({
      executed: true,
      proof,
      proofObjectKey: proof.objectKey,
      proofChecksum: proof.objectChecksum,
      deletedArchives: proof.deletedArchives,
      hotPurge: proof.hotPurge,
      executedAt: proof.executedAt,
    });
  }
  if (url.pathname === "/api/v1/audit:export" && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as {
      approvalId?: string;
      purpose?: string;
    };
    const watermark = `TCGP-EXPORT|${tenantOf(regionId)}|${regionId}|portal-demo|${body.purpose ?? ""}`;
    const exportedAt = new Date().toISOString();
    return json({
      exportId: "exp-audit-001",
      tenantId: tenantOf(regionId),
      regionId,
      chainRoots: [
        {
          source: "control-plane",
          chainScope: `region:${regionId}`,
          length: 2,
          rootHash: hex64("control-root"),
        },
        {
          source: "data-plane",
          chainScope: `region:${regionId}`,
          length: 24,
          rootHash: hex64("region-root"),
        },
      ],
      watermark,
      signatureAlgorithm: "hmac-sha256",
      signature: hex64("audit-signature"),
      approvalId: body.approvalId ?? "",
      purpose: body.purpose ?? "",
      exportedBy: "portal-demo",
      exportedAt,
      records: [
        {
          id: "audit-0001",
          chainScope: `region:${regionId}`,
          seqNo: 1,
          actor: "bob",
          action: "rule.release.publish",
          resource: "rule:R-DEMO-001",
          beforeState: "absent",
          afterState: "ruleVersion=1",
          decision: "ALLOW",
          reason: "mock",
          requestId: "req-1",
          userAgent: "vitest",
          at: exportedAt,
          prevHash: hex64("prev-1"),
          hash: hex64("hash-1"),
          watermark,
        },
      ],
    });
  }

  if (url.pathname === "/api/v1/lists" && method === "GET") {
    const stateFilter = url.searchParams.get("state");
    const nameFilter = url.searchParams.get("name")?.toLowerCase();
    const items = [listRecord(regionId)].filter((item) => {
      const matchesState = stateFilter ? item.state === stateFilter : true;
      const matchesName = nameFilter ? item.name.toLowerCase().includes(nameFilter) : true;
      return matchesState && matchesName;
    });
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
    });
  }
  if (url.pathname === "/api/v1/lists" && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as {
      name?: string;
      matchType?: string;
      targetRegions?: string[];
    };
    return json(
      listRecord(regionId, {
        listId: "lst-new-001",
        name: body.name ?? "新建名单",
        matchType: body.matchType ?? "EXACT",
        targetRegions: body.targetRegions?.length ? body.targetRegions : [regionId],
        version: 1,
      }),
      201,
    );
  }
  if (url.pathname === "/api/v1/lists:reclaim" && method === "POST") {
    return json({
      expiredEntries: 2,
      expiredLists: 1,
      listIds: ["lst-expired"],
      executedAt: new Date().toISOString(),
    });
  }
  const listEntriesMatch = url.pathname.match(/^\/api\/v1\/lists\/([^/]+)\/entries$/);
  if (listEntriesMatch && method === "GET") {
    const items = [listEntry(regionId)];
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
    });
  }
  const listImportMatch = url.pathname.match(/^\/api\/v1\/lists\/([^/]+)\/entries:import$/);
  if (listImportMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as {
      format?: string;
      mode?: string;
    };
    return json({
      reportId: "imp-demo-001",
      tenantId: tenantOf(regionId),
      regionId,
      listId: decodeURIComponent(listImportMatch[1]),
      format: body.format ?? "CSV",
      mode: body.mode ?? "CREATE",
      total: 2,
      created: 1,
      updated: 0,
      skipped: 0,
      failed: 1,
      errors: [{ row: 2, field: "value", reason: "匹配值格式非法（不返回明文）" }],
      importedBy: "portal-demo",
      importedAt: new Date().toISOString(),
      listVersion: 3,
    });
  }
  const listUnblockMatch = url.pathname.match(/^\/api\/v1\/lists\/([^/]+)\/entries:unblock$/);
  if (listUnblockMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as {
      entryId?: string;
      reason?: string;
    };
    return json({
      listId: decodeURIComponent(listUnblockMatch[1]),
      entryId: body.entryId ?? "ent-demo-001",
      updated: 1,
      state: "DISABLED",
      reason: body.reason ?? "误报解封",
      version: 4,
    });
  }
  const listRotateMatch = url.pathname.match(/^\/api\/v1\/lists\/([^/]+)\/dek:rotate$/);
  if (listRotateMatch && method === "POST") {
    return json({
      listId: decodeURIComponent(listRotateMatch[1]),
      dekVersion: 2,
      listVersion: 5,
      regions: [regionId],
      rotatedAt: new Date().toISOString(),
    });
  }

  if (url.pathname === "/api/v1/reports/compliance" && method === "GET") {
    const timezone = url.searchParams.get("timezone") ?? "Asia/Shanghai";
    return json(complianceReport(regionId, page, pageSize, timezone));
  }
  if (url.pathname === "/api/v1/reports/regions" && method === "GET") {
    const roleHeader = headerValue(init, "X-Roles") ?? "OPERATOR";
    const tenantId = tenantOf(regionId);
    const sameTenantRegions = REGIONS.filter((item) => item.tenantId === tenantId);
    const visibleRegions = roleHeader.includes("ADMIN")
      ? sameTenantRegions
      : sameTenantRegions.filter((item) => item.id === regionId);
    const now = new Date().toISOString();
    return json({
      tenantId,
      currentRegionId: regionId,
      scope: roleHeader.includes("ADMIN") ? "TENANT" : "CURRENT_REGION",
      generatedAt: now,
      metricDefinitions: {
        complianceRate: "PASS / 检测结果总数（PASS+FAIL+UNKNOWN）",
        falsePositiveRate: "被独立标记为误报的 FAIL 结果数 / FAIL 结果总数（false_positive=true 且原 verdict=FAIL）",
      },
      regions: visibleRegions.map((item) => ({
        tenantId,
        regionId: item.id,
        timezone: "Asia/Shanghai",
        from: "2026-12-23T00:00:00Z",
        to: "2026-12-24T00:00:00Z",
        generatedAt: now,
        capturedAt: now,
        summary: reportMetrics(),
      })),
    });
  }
  if (url.pathname === "/api/v1/reports/export" && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as {
      approvalId?: string;
      purpose?: string;
    };
    if (!body.approvalId?.trim() || !body.purpose?.trim()) {
      return json(
        {
          code: "VAL_422",
          message: "请求参数或正文校验失败",
          details: [{ field: "approvalId", reason: "审批编号与用途必填" }],
          traceId: "mock-trace-val",
          retryable: false,
        },
        422,
      );
    }
    const exportedAt = new Date().toISOString();
    const watermark = `TCGP-REPORT|${tenantOf(regionId)}|${regionId}|portal-demo|${body.purpose.trim()}|${exportedAt}`;
    const report = complianceReport(regionId, 1, 25, "Asia/Shanghai");
    return json({
      exportId: "exp-mock-001",
      tenantId: tenantOf(regionId),
      regionId,
      approvalId: body.approvalId.trim(),
      purpose: body.purpose.trim(),
      exportedBy: "portal-demo",
      exportedAt,
      watermark,
      signatureAlgorithm: "hmac-sha256",
      signature: hex64(`report-export-${watermark}`),
      report,
    });
  }
  if (url.pathname === "/api/v1/reports/subscriptions" && method === "GET") {
    const items = [reportSubscription(regionId)];
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
    });
  }
  if (url.pathname === "/api/v1/reports/subscriptions" && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    if (!body.name || !body.schedule) {
      return json(
        {
          code: "VAL_422",
          message: "请求参数或正文校验失败",
          details: [{ field: "name", reason: "订阅名称与周期必填" }],
          traceId: "mock-trace-val",
          retryable: false,
        },
        422,
      );
    }
    return json(
      reportSubscription(regionId, {
        subscriptionId: "sub-mock-new",
        name: body.name,
        schedule: body.schedule,
        timezone: body.timezone ?? "Asia/Shanghai",
        channel: body.channel ?? "LOG",
        target: body.target ?? null,
        ruleId: body.ruleId ?? null,
        enabled: body.enabled ?? true,
        version: 1,
      }),
      201,
    );
  }
  const reportSubscriptionUpdateMatch = url.pathname.match(
    /^\/api\/v1\/reports\/subscriptions\/([^/:]+)$/,
  );
  if (reportSubscriptionUpdateMatch && method === "PUT") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    return json(
      reportSubscription(regionId, {
        subscriptionId: decodeURIComponent(reportSubscriptionUpdateMatch[1]),
        name: body.name ?? "订阅",
        schedule: body.schedule ?? "DAILY",
        timezone: body.timezone ?? "Asia/Shanghai",
        channel: body.channel ?? "LOG",
        target: body.target ?? null,
        ruleId: body.ruleId ?? null,
        enabled: body.enabled ?? true,
        nextRunAt: body.enabled === false ? null : "2026-12-25T16:00:00Z",
        version: 2,
      }),
    );
  }
  const reportSubscriptionRunMatch = url.pathname.match(
    /^\/api\/v1\/reports\/subscriptions\/([^/]+):run$/,
  );
  if (reportSubscriptionRunMatch && method === "POST") {
    return json(reportSubscriptionRun(regionId, decodeURIComponent(reportSubscriptionRunMatch[1])));
  }
  const reportSubscriptionRunsMatch = url.pathname.match(
    /^\/api\/v1\/reports\/subscriptions\/([^/]+)\/runs$/,
  );
  if (reportSubscriptionRunsMatch && method === "GET") {
    const items = [
      reportSubscriptionRun(regionId, decodeURIComponent(reportSubscriptionRunsMatch[1])),
    ];
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
    });
  }

  const federationMatch = url.pathname.match(/^\/api\/v1\/regions\/([^/]+)\/query$/);
  if (federationMatch && method === "POST") {
    const targetRegionId = decodeURIComponent(federationMatch[1]);
    if (targetRegionId !== regionId) {
      return json(forbiddenBody("目标区域与当前会话区域不一致，联邦查询被拒绝"), 403);
    }
    return json({
      tenantId: tenantOf(regionId),
      regionId,
      total: 10,
      pass: 4,
      fail: 5,
      unknown: 1,
      byRiskLevel: [
        { riskLevel: "HIGH", count: 3 },
        { riskLevel: "CRITICAL", count: 2 },
      ],
      byRule: [{ ruleId: "R-DEMO-001", ruleVersion: "1", count: 5, failCount: 5 }],
    });
  }
  const autonomyStatusMatch = url.pathname.match(/^\/api\/v1\/regions\/([^/]+)\/autonomy\/status$/);
  if (autonomyStatusMatch && method === "GET") {
    const targetRegionId = decodeURIComponent(autonomyStatusMatch[1]);
    if (targetRegionId !== regionId) {
      return json(forbiddenBody("跨区域自治对账状态查询被拒绝"), 403);
    }
    return json(autonomyStatus(regionId));
  }
  const autonomyDiffMatch = url.pathname.match(/^\/api\/v1\/regions\/([^/]+)\/autonomy\/diff$/);
  if (autonomyDiffMatch && method === "GET") {
    const targetRegionId = decodeURIComponent(autonomyDiffMatch[1]);
    if (targetRegionId !== regionId) {
      return json(forbiddenBody("跨区域差异导出被拒绝"), 403);
    }
    const header =
      "tenantId,regionId,state,desiredVersion,actualVersion,ruleId,kind,desiredRuleVersion,actualRuleVersion,requiresManualConfirm";
    const rows = [
      `${tenantOf(regionId)},${regionId},ONLINE,7,7,,,,,`,
    ].join("\n");
    return new Response(`${header}\n${rows}\n`, {
      status: 200,
      headers: { "Content-Type": "text/csv; charset=utf-8" },
    });
  }
  const autonomyReconcileMatch = url.pathname.match(
    /^\/api\/v1\/regions\/([^/]+)\/autonomy\/reconcile$/,
  );
  if (autonomyReconcileMatch && method === "POST") {
    const targetRegionId = decodeURIComponent(autonomyReconcileMatch[1]);
    if (targetRegionId !== regionId) {
      return json(forbiddenBody("跨区域对账触发被拒绝"), 403);
    }
    return json(autonomyReport(regionId));
  }
  const autonomyConfirmMatch = url.pathname.match(
    /^\/api\/v1\/regions\/([^/]+)\/autonomy\/conflicts\/([^/]+):confirm$/,
  );
  if (autonomyConfirmMatch && method === "POST") {
    const targetRegionId = decodeURIComponent(autonomyConfirmMatch[1]);
    if (targetRegionId !== regionId) {
      return json(forbiddenBody("跨区域冲突确认被拒绝"), 403);
    }
    return json({
      diff: {
        ruleId: decodeURIComponent(autonomyConfirmMatch[2]),
        kind: "CONFLICT",
        desiredVersion: 7,
        actualVersion: 8,
        requiresManualConfirm: true,
      },
      status: "CONFIRMED",
      confirmedBy: "portal-demo",
      confirmedAt: new Date().toISOString(),
    });
  }

  if (url.pathname === "/api/v1/rules:releases" && method === "GET") {
    return json([ruleRelease(regionId)]);
  }
  if (url.pathname === "/api/v1/rules:desired-state" && method === "GET") {
    const release = ruleRelease(regionId);
    return json({
      tenantId: release.tenantId,
      regionId,
      releases: [
        {
          ruleId: release.ruleId,
          ruleVersion: release.ruleVersion,
          desiredVersion: release.desiredVersion,
          checksum: release.checksum,
          status: release.status,
          rolloutMode: release.rolloutMode,
          canaryPercent: release.canaryPercent,
          effectiveFrom: release.effectiveFrom,
          effectiveUntil: release.effectiveUntil,
          rule: release.dsl,
        },
      ],
    });
  }
  if (url.pathname === "/api/v1/rules:diff" && method === "GET") {
    const release = ruleRelease(regionId);
    return json([
      {
        regionId,
        ruleId: release.ruleId,
        desiredVersion: release.desiredVersion,
        desiredRuleVersion: release.ruleVersion,
        actualVersion: release.ruleVersion,
        actualDesiredVersion: release.desiredVersion,
        inSync: true,
        status: release.status,
        rolloutMode: release.rolloutMode,
        canaryPercent: release.canaryPercent,
        effectiveFrom: release.effectiveFrom,
        effectiveUntil: release.effectiveUntil,
      },
    ]);
  }
  if (url.pathname === "/api/v1/rules:validate" && method === "POST") {
    return json({ valid: true, errors: [] });
  }
  if (
    url.pathname.startsWith("/api/v1/rules:") &&
    ["release", "approve", "ack", "rollback"].some((name) =>
      url.pathname.endsWith(`:${name}`),
    ) &&
    method === "POST"
  ) {
    return json({ ...ruleRelease(regionId), status: "DISTRIBUTING" });
  }

  if (url.pathname === "/api/v1/bff/runtime") {
    return json({
      tenantId: tenantOf(regionId),
      regionId,
      partial: false,
      dataPlaneReachable: true,
      demoEnabled: true,
      controlPlane: { status: "UP", metrics: { rulesTotal: 1, reconciliationDiff: 0 } },
      dataPlane: {
        health: { status: "UP", region: regionId },
        ingest: { received: 12, normalized: 10, deadLetters: 2 },
        detection: { evaluated: 10, results: 3 },
        enforcement: { commands: 2, succeeded: 2, failed: 0 },
        metrics: { service: "data-plane", region: regionId },
      },
      collectedAt: new Date().toISOString(),
    });
  }

  if (url.pathname === "/api/v1/demo/journey" && method === "POST") {
    return json({
      status: "PASS",
      case: url.searchParams.get("failure") ?? "happy_path",
      event_id: "evt-mock-001",
      result_id: "res-mock-001",
      rule_id: "R-DEMO-001",
      risk_level: "HIGH",
      device_id_hash: hex64("demo-device"),
      command_id: "cmd-mock-001",
      action_state: "succeeded",
      attempts: 1,
      readback: "matched",
      audit_visible: true,
      steps: [
        { name: "ingest", status: "PASS", detail: "normalized" },
        { name: "evaluate", status: "PASS", detail: "matched R-DEMO-001" },
        { name: "enforce", status: "PASS", detail: "succeeded" },
      ],
      duration_ms: 12,
    });
  }

  return json({ code: "NOT_FOUND", message: "未找到测试桩响应" }, 404);
});

vi.stubGlobal("fetch", fetchMock);
