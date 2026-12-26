import "@testing-library/jest-dom/vitest";
import { configure } from "@testing-library/dom";
import { cleanup } from "@testing-library/react";
import { act } from "react";
import { message } from "antd";
import { afterEach, vi } from "vitest";
import type { Alert } from "./shared/api/bffClient";
import { REGIONS, TENANTS } from "./shared/portal/catalog";

document.documentElement.lang = "zh-CN";
document.title = "终端合规治理平台";

// 认证会话检查与懒加载模块在并行测试负载下需要更宽的等待窗口。
configure({ asyncUtilTimeout: 4000 });

// 单元测试用同步 DOM 节点替代 AntD 静态 message：后者会在组件树外创建独立 React 根并挂自动关闭定时器，
// 在并行测试负载下 jsdom 环境销毁后仍可能触发 Scheduler 回调访问 window（ReferenceError: window is not defined）。
// 同步节点既满足测试对提示文本的查询，又不会留下跨 teardown 的异步任务。
const messageNodes = new Set<HTMLElement>();

function showTestMessage(content: unknown) {
  const node = document.createElement("div");
  node.className = "ant-message-notice";
  node.setAttribute("role", "status");
  node.textContent = typeof content === "string" || typeof content === "number" ? String(content) : "";
  document.body.appendChild(node);
  messageNodes.add(node);
}

function destroyTestMessages() {
  for (const node of messageNodes) {
    node.remove();
  }
  messageNodes.clear();
}

const testMessage = message as unknown as Record<string, (...args: unknown[]) => void>;
for (const method of ["open", "success", "error", "warning", "info", "loading"]) {
  testMessage[method] = (content: unknown) => {
    showTestMessage(content);
  };
}
testMessage.destroy = destroyTestMessages;

// 清理同步提示节点并卸载组件，等待懒加载路由模块落地，避免测试间相互污染。
let emergencyStopStatus: Record<string, unknown> | null = null;
let alertMaintenanceWindows: Record<string, unknown>[] | null = null;
let alertSuppressionRules: Record<string, unknown>[] | null = null;
let ipPools: Record<string, unknown>[] | null = null;
let portalConfigs: Map<string, Record<string, unknown>> | null = null;
let portalVersions: Map<string, Record<string, unknown>[]> | null = null;

afterEach(async () => {
  emergencyStopStatus = null;
  alertMaintenanceWindows = null;
  alertSuppressionRules = null;
  ipPools = null;
  portalConfigs = null;
  portalVersions = null;
  try {
    window.localStorage.removeItem("tcgp.portal.locale");
    window.localStorage.removeItem("tcgp.portal.timezone");
  } catch {
    // 忽略禁用存储环境
  }
  destroyTestMessages();
  cleanup();
  await vi.dynamicImportSettled();
  await act(async () => {
    await new Promise((resolve) => {
      setTimeout(resolve, 15);
    });
  });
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
  {
    hostname: "FIN-WS-014-01",
    ip: "192.0.2.23",
    status: "ONLINE",
    riskLevel: "LOW",
    deviceType: "WORKSTATION",
  },
  {
    hostname: "FIN-WS-027-02",
    ip: "192.0.2.57",
    status: "QUARANTINED",
    riskLevel: "HIGH",
    deviceType: "WORKSTATION",
  },
  {
    hostname: "OPS-SRV-003-01",
    ip: "192.0.2.11",
    status: "ONLINE",
    riskLevel: "MEDIUM",
    deviceType: "SERVER",
  },
  {
    hostname: "LAB-DB-009-02",
    ip: "192.0.2.9",
    status: "BLOCKED",
    riskLevel: "CRITICAL",
    deviceType: "SERVER",
  },
  {
    hostname: "EDGE-NODE-002-01",
    ip: "192.0.2.8",
    status: "OFFLINE",
    riskLevel: "LOW",
    deviceType: "NETWORK_DEVICE",
  },
  {
    hostname: "DEV-BOX-118-03",
    ip: "192.0.2.118",
    status: "ONLINE",
    riskLevel: "MEDIUM",
    deviceType: "IOT",
  },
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
      sessionId: "sess-abc123def4567890",
      changedFields: ["priority", "status"],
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

function policyRecord(regionId: string, overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    policyId: "pol-demo-001",
    tenantId: tenantOf(regionId),
    name: "办公区 USB 隔离策略",
    description: "办公区 USB 违规接入统一隔离",
    priority: 10,
    actionType: "QUARANTINE",
    actionTarget: "vlan-999",
    requireApproval: false,
    matchRuleIds: ["R-DEMO-001"],
    matchRiskLevels: ["HIGH"],
    status: "ACTIVE",
    bindings: [
      {
        regionId,
        deviceGroup: "*",
        effectiveFrom: null,
        effectiveUntil: null,
      },
    ],
    createdBy: "portal-demo",
    updatedBy: "portal-demo",
    createdAt: now,
    updatedAt: now,
    version: 2,
    rolloutMode: "FULL",
    canaryPercent: null,
    ...overrides,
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

function modelVersions(regionId: string, name = "behavior-baseline") {
  const tenantId = tenantOf(regionId);
  const now = new Date().toISOString();
  const base = {
    tenantId,
    regionId,
    name,
    groupKey: "group-a",
    featureVersion: "features-v1",
    trainingRange: { from: "2026-11-01T00:00:00Z", to: "2026-12-01T00:00:00Z" },
    metrics: { precision: 0.92, recall: 0.88 },
    checksum: hex64(`model-checksum-${name}`),
    signature: "sig-model",
    owner: "team-ml",
    modelCard: { algorithm: "autoencoder" },
    createdBy: "portal-demo",
    createdAt: now,
    updatedAt: now,
  };
  return [
    { ...base, id: "10000000-0000-4000-8000-000000000003", version: 3, status: "CANARY" },
    { ...base, id: "10000000-0000-4000-8000-000000000002", version: 2, status: "PRODUCTION" },
    { ...base, id: "10000000-0000-4000-8000-000000000001", version: 1, status: "RETIRED" },
  ];
}

function modelSummary(name = "behavior-baseline") {
  return {
    name,
    productionVersion: 2,
    previousProductionVersion: 1,
    canaryVersion: 3,
    canaryDeviceGroups: ["group-a"],
    canaryPercent: 10,
    versionCount: 3,
    updatedAt: new Date().toISOString(),
  };
}

function modelDriftRecord(
  regionId: string,
  name = "behavior-baseline",
  overrides: Record<string, unknown> = {},
) {
  const now = new Date().toISOString();
  return {
    id: "20000000-0000-4000-8000-000000000001",
    tenantId: tenantOf(regionId),
    regionId,
    name,
    version: 2,
    psi: 0.12,
    kl: 0.08,
    thresholdPsi: 0.25,
    thresholdKl: 0.2,
    featureVersion: "features-v1",
    breached: false,
    action: "NONE",
    rolledBack: false,
    activeVersion: 2,
    actor: "portal-demo",
    recordedAt: now,
    createdAt: now,
    ...overrides,
  };
}

function modelDetail(
  regionId: string,
  name = "behavior-baseline",
  overrides: Record<string, unknown> = {},
) {
  return {
    name,
    routing: {
      tenantId: tenantOf(regionId),
      regionId,
      name,
      productionVersion: 2,
      previousProductionVersion: 1,
      canaryVersion: 3,
      canaryDeviceGroups: ["group-a"],
      canaryPercent: 10,
      updatedBy: "portal-demo",
      updatedAt: new Date().toISOString(),
    },
    versions: modelVersions(regionId, name),
    driftRecords: [modelDriftRecord(regionId, name)],
    ...overrides,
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

function demoDeviceMerge(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    mergeId: "44444444-4444-4444-8444-444444444444",
    targetDeviceIdHash: "a".repeat(64),
    sourceDeviceIdHash: "b".repeat(64),
    status: "MERGED",
    movedHistoryCount: 2,
    movedResultCount: 3,
    reason: "重复资产合并",
    createdBy: "portal-demo",
    createdAt: now,
    ...overrides,
  };
}

function demoIdentityBinding(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    field: "ip",
    valueMasked: "192.0.**.*",
    source: "syslog-e2e",
    weight: 0.9,
    observedAt: now,
    ...overrides,
  };
}

function demoIPPool(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    poolId: "pool-0123456789abcdef",
    tenantId: tenantOf("22222222-2222-4222-8222-222222222222"),
    regionId: "22222222-2222-4222-8222-222222222222",
    name: "办公网段",
    cidr: "192.0.2.0/24",
    vlan: "20",
    description: "办公终端地址池",
    totalAddresses: 254,
    usedAddresses: 2,
    utilization: 0.0079,
    createdBy: "portal-demo",
    createdAt: now,
    updatedBy: "portal-demo",
    updatedAt: now,
    ...overrides,
  };
}

function demoIdentityConflict(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    conflictId: "77777777-7777-4777-8777-777777777777",
    tenantId: tenantOf("22222222-2222-4222-8222-222222222222"),
    regionId: "22222222-2222-4222-8222-222222222222",
    deviceIdHash: "a".repeat(64),
    conflictingDeviceIdHash: "b".repeat(64),
    field: "hostname",
    valueMasked: "sha***ost",
    source: "controller-1",
    weight: 1,
    observedAt: now,
    status: "OPEN",
    note: "",
    createdAt: now,
    ...overrides,
  };
}

function demoConfigSnapshot(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    snapshotId: "snap-0123456789abcdef",
    tenantId: tenantOf("22222222-2222-4222-8222-222222222222"),
    regionId: "22222222-2222-4222-8222-222222222222",
    deviceIdHash: "a".repeat(64),
    label: "基线",
    reason: "人工留档",
    source: "MANUAL",
    entries: [{ action: "DENY", value: "192.0.2.0/24" }],
    entryCount: 1,
    checksum: hex64("snapshot-demo-checksum"),
    capturedBy: "portal-demo",
    capturedAt: now,
    ...overrides,
  };
}

function demoFingerprintRule(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    fingerprintId: "fp-0123456789abcdef",
    tenantId: tenantOf("22222222-2222-4222-8222-222222222222"),
    regionId: "22222222-2222-4222-8222-222222222222",
    name: "Windows 10 工作站",
    signalType: "UA",
    matchType: "CONTAINS",
    pattern: "Windows NT 10.0",
    deviceType: "WORKSTATION",
    vendor: "Microsoft",
    model: "",
    osType: "Windows",
    confidence: 0.55,
    priority: 90,
    enabled: true,
    version: 1,
    createdBy: "portal-demo",
    createdAt: now,
    updatedBy: "portal-demo",
    updatedAt: now,
    ...overrides,
  };
}

function demoFingerprintReview(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    reviewId: "66666666-6666-4666-8666-666666666666",
    tenantId: tenantOf("22222222-2222-4222-8222-222222222222"),
    regionId: "22222222-2222-4222-8222-222222222222",
    deviceId: "55555555-5555-4555-8555-555555555555",
    deviceIdHash: "a".repeat(64),
    eventId: "evt-fp-demo-1",
    fingerprintId: "fp-0123456789abcdef",
    observedType: "WORKSTATION",
    observedConfidence: 0.55,
    signalType: "UA",
    signalValue: "Mozilla/5.0 (Windows NT 10.0)",
    status: "OPEN",
    reviewedType: "",
    reviewedBy: "",
    reviewNote: "",
    createdAt: now,
    ...overrides,
  };
}

function demoFingerprintAccuracy(overrides: Record<string, unknown> = {}) {
  return {
    ruleCount: 1,
    enabledRuleCount: 1,
    reviewedCount: 1,
    confirmedCount: 1,
    correctedCount: 0,
    dismissedCount: 0,
    openReviewCount: 0,
    accuracy: 1,
    byDeviceType: [
      {
        deviceType: "WORKSTATION",
        total: 1,
        confirmed: 1,
        corrected: 0,
        dismissed: 0,
        open: 0,
        accuracy: 1,
      },
    ],
    ...overrides,
  };
}

function demoConfig(regionId: string, overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  const configId = "cfg-demo-001";
  return {
    configId,
    tenantId: tenantOf(regionId),
    regionId,
    type: "INGESTION",
    scope: `region:${regionId}`,
    version: 1,
    checksum: hex64("config-demo-checksum"),
    contentRef: `config://${configId}/v1`,
    content: { batchSize: 100, format: "json" },
    rolloutMode: "FULL",
    canaryPercent: null,
    effectiveFrom: null,
    effectiveUntil: null,
    status: "DRAFT",
    createdBy: "portal-demo",
    publishedBy: null,
    publishedAt: null,
    createdAt: now,
    updatedAt: now,
    ...overrides,
  };
}

function demoDatasource(regionId: string, overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    datasourceId: "ds-demo-001",
    tenantId: tenantOf(regionId),
    regionId,
    name: "边界 HTTP 拉取",
    protocol: "HTTP_PULL",
    mode: "PULL",
    endpoint: "https://ingest.example.test/events",
    sourceId: "src-http-1",
    description: "演示数据源",
    ratePerSecond: 100,
    burst: 200,
    maxInFlight: 16,
    config: { format: "json" },
    enabled: true,
    createdBy: "portal-demo",
    updatedBy: "portal-demo",
    createdAt: now,
    updatedAt: now,
    version: 1,
    ...overrides,
  };
}

function demoTask(regionId: string, datasourceId: string, overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  const next = new Date(Date.now() + 5 * 60_000).toISOString();
  return {
    taskId: "task-demo-001",
    datasourceId,
    tenantId: tenantOf(regionId),
    regionId,
    name: "每五分钟拉取",
    enabled: true,
    cron: "*/5 * * * *",
    timezone: "Asia/Shanghai",
    batchParams: { limit: "100" },
    nextRunAt: next,
    lastRunAt: null,
    lastStatus: "",
    createdBy: "portal-demo",
    updatedBy: "portal-demo",
    createdAt: now,
    updatedAt: now,
    version: 1,
    ...overrides,
  };
}

function demoRun(regionId: string, taskId: string, overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    runId: "run-demo-001",
    taskId,
    datasourceId: "ds-demo-001",
    tenantId: tenantOf(regionId),
    regionId,
    trigger: "MANUAL",
    status: "SUCCEEDED",
    attempt: 1,
    startedAt: now,
    finishedAt: now,
    durationMs: 12,
    eventsIngested: 5,
    summary: "拉取成功，解析 5 条记录",
    actor: "portal-demo",
    ...overrides,
  };
}

function portalConfigFixture(
  tenantId: string,
  regionId: string,
  overrides: Record<string, unknown> = {},
) {
  return {
    tenantId,
    regionId,
    brandName: "终端合规治理平台",
    logoText: "TCGP",
    themePrimaryColor: "#1f5eff",
    themeHeaderBg: "#0b1b3a",
    themeSiderBg: "#0b1b3a",
    defaultLocale: "zh-CN",
    timezone: "Asia/Shanghai",
    copy: {},
    notificationTemplates: {},
    glossary: {},
    version: 0,
    updatedBy: null,
    updatedAt: null,
    ...overrides,
  };
}

function portalVersionsFor(tenantId: string, regionId: string): Record<string, unknown>[] {
  portalVersions ??= new Map<string, Record<string, unknown>[]>();
  const key = `${tenantId}:${regionId}`;
  let versions = portalVersions.get(key);
  if (!versions) {
    versions = [];
    portalVersions.set(key, versions);
  }
  return versions;
}

function portalConfigFor(tenantId: string, regionId: string) {
  portalConfigs ??= new Map<string, Record<string, unknown>>();
  const key = `${tenantId}:${regionId}`;
  let config = portalConfigs.get(key);
  if (!config) {
    config = portalConfigFixture(tenantId, regionId);
    portalConfigs.set(key, config);
  }
  return config;
}

function eventStreamResponse(init?: RequestInit, tenantId?: string, regionId?: string): Response {
  const encoder = new TextEncoder();
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      const ready = {
        eventId: "evt-ready",
        type: "ready",
        tenantId,
        regionId,
        at: new Date().toISOString(),
      };
      controller.enqueue(
        encoder.encode(`event: ready\ndata: ${JSON.stringify(ready)}\n\n`),
      );
      const signal = init?.signal;
      const abort = () => {
        try {
          controller.error(new DOMException("Aborted", "AbortError"));
        } catch {
          // 流已关闭
        }
      };
      if (signal) {
        if (signal.aborted) {
          abort();
          return;
        }
        signal.addEventListener("abort", abort, { once: true });
      }
    },
  });
  return new Response(stream, {
    status: 200,
    headers: { "Content-Type": "text/event-stream" },
  });
}

const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
  const url = new URL(String(input), "http://localhost");
  const regionId = regionOf(init, url);
  const { page, pageSize } = pagingOf(url);
  const method = (init?.method ?? "GET").toUpperCase();
  const tenantId = tenantOf(regionId);

  if (url.pathname === "/api/v1/bff/events" && method === "GET") {
    return eventStreamResponse(init, tenantId, regionId);
  }

  if (url.pathname === "/api/v1/portal/config" && method === "GET") {
    return json(portalConfigFor(tenantId, regionId));
  }
  if (url.pathname === "/api/v1/portal/config" && method === "POST") {
    const body = JSON.parse(typeof init?.body === "string" ? init.body : "{}") as Record<
      string,
      unknown
    >;
    const colorPattern = /^#[0-9a-fA-F]{6}$/;
    const colors = [
      body.themePrimaryColor,
      body.themeHeaderBg,
      body.themeSiderBg,
    ].map((value) => String(value ?? ""));
    if (
      !String(body.brandName ?? "").trim() ||
      colors.some((value) => !colorPattern.test(value)) ||
      (body.defaultLocale !== "zh-CN" && body.defaultLocale !== "en-US")
    ) {
      return json(
        {
          code: "VAL_422",
          message: "请求参数或正文校验失败",
          details: [{ field: "brandName", reason: "门户配置参数非法" }],
          traceId: "mock-trace-val",
          retryable: false,
        },
        422,
      );
    }
    const current = portalConfigFor(tenantId, regionId);
    const saved = {
      ...current,
      brandName: String(body.brandName).trim(),
      logoText: String(body.logoText ?? current.logoText),
      themePrimaryColor: String(body.themePrimaryColor).toLowerCase(),
      themeHeaderBg: String(body.themeHeaderBg).toLowerCase(),
      themeSiderBg: String(body.themeSiderBg).toLowerCase(),
      defaultLocale: body.defaultLocale,
      timezone: String(body.timezone ?? current.timezone),
      copy: (body.copy ?? {}) as Record<string, Record<string, string>>,
      notificationTemplates: (body.notificationTemplates ?? {}) as Record<string, string>,
      glossary: (body.glossary ?? {}) as Record<string, string>,
      version: Number(current.version ?? 0) + 1,
      updatedBy: "portal-demo",
      updatedAt: new Date().toISOString(),
    };
    portalConfigs ??= new Map();
    portalConfigs.set(`${tenantId}:${regionId}`, saved);
    const versions = portalVersionsFor(tenantId, regionId);
    versions.forEach((item) => {
      if (item.status === "PUBLISHED") {
        item.status = "SUPERSEDED";
      }
    });
    versions.unshift({
      tenantId,
      regionId,
      version: saved.version,
      status: "PUBLISHED",
      config: saved,
      sourceVersion: null,
      createdBy: "portal-demo",
      createdAt: saved.updatedAt,
      publishedBy: "portal-demo",
      publishedAt: saved.updatedAt,
    });
    return json(saved);
  }
  if (url.pathname === "/api/v1/portal/config/versions" && method === "GET") {
    return json(portalVersionsFor(tenantId, regionId));
  }
  if (url.pathname === "/api/v1/portal/config:draft" && method === "POST") {
    const body = JSON.parse(typeof init?.body === "string" ? init.body : "{}") as Record<
      string,
      unknown
    >;
    const current = portalConfigFor(tenantId, regionId);
    const versions = portalVersionsFor(tenantId, regionId);
    const nextVersion =
      Math.max(
        versions.reduce((max, item) => Math.max(max, Number(item.version ?? 0)), 0),
        Number(current.version ?? 0),
      ) + 1;
    const configVersion = portalConfigFixture(tenantId, regionId, {
      brandName: String(body.brandName ?? current.brandName),
      logoText: String(body.logoText ?? current.logoText),
      themePrimaryColor: String(body.themePrimaryColor ?? current.themePrimaryColor).toLowerCase(),
      themeHeaderBg: String(body.themeHeaderBg ?? current.themeHeaderBg).toLowerCase(),
      themeSiderBg: String(body.themeSiderBg ?? current.themeSiderBg).toLowerCase(),
      defaultLocale: body.defaultLocale ?? current.defaultLocale,
      timezone: String(body.timezone ?? current.timezone),
      copy: (body.copy ?? {}) as Record<string, Record<string, string>>,
      notificationTemplates: (body.notificationTemplates ?? {}) as Record<string, string>,
      glossary: (body.glossary ?? {}) as Record<string, string>,
      version: nextVersion,
      updatedBy: "portal-demo",
      updatedAt: new Date().toISOString(),
    });
    const draft = {
      tenantId,
      regionId,
      version: nextVersion,
      status: "DRAFT",
      config: configVersion,
      sourceVersion: null,
      createdBy: "portal-demo",
      createdAt: new Date().toISOString(),
      publishedBy: null,
      publishedAt: null,
    };
    versions.unshift(draft);
    return json(draft);
  }
  if (url.pathname === "/api/v1/portal/config:preview" && method === "POST") {
    const body = JSON.parse(typeof init?.body === "string" ? init.body : "{}") as Record<
      string,
      unknown
    >;
    const current = portalConfigFor(tenantId, regionId);
    const changedFields = ["brandName", "logoText", "themePrimaryColor", "themeHeaderBg", "themeSiderBg", "defaultLocale", "timezone", "copy", "notificationTemplates", "glossary"].filter(
      (field) => JSON.stringify(body[field] ?? "") !== JSON.stringify(current[field] ?? {}),
    );
    return json({
      config: portalConfigFixture(tenantId, regionId, {
        ...current,
        ...body,
        version: Number(current.version ?? 0),
      }),
      changedFields,
    });
  }
  const publishMatch = url.pathname.match(/^\/api\/v1\/portal\/config\/versions\/(\d+):publish$/);
  if (publishMatch && method === "POST") {
    const version = Number(publishMatch[1]);
    const versions = portalVersionsFor(tenantId, regionId);
    const draft = versions.find((item) => Number(item.version) === version);
    if (!draft) {
      return json(
        {
          code: "VAL_422",
          message: "门户配置版本不存在",
          details: [],
          traceId: "mock-trace-val",
          retryable: false,
        },
        422,
      );
    }
    const saved = {
      ...(draft.config as Record<string, unknown>),
      version,
      updatedBy: "portal-demo",
      updatedAt: new Date().toISOString(),
    };
    draft.status = "PUBLISHED";
    draft.publishedBy = "portal-demo";
    draft.publishedAt = saved.updatedAt;
    versions.forEach((item) => {
      if (item !== draft && item.status === "PUBLISHED") {
        item.status = "SUPERSEDED";
      }
    });
    portalConfigs ??= new Map();
    portalConfigs.set(`${tenantId}:${regionId}`, saved);
    return json(saved);
  }
  if (url.pathname === "/api/v1/portal/config:rollback" && method === "POST") {
    const body = JSON.parse(typeof init?.body === "string" ? init.body : "{}") as Record<
      string,
      unknown
    >;
    const targetVersion = Number(body.targetVersion ?? 0);
    const versions = portalVersionsFor(tenantId, regionId);
    const target = versions.find((item) => Number(item.version) === targetVersion);
    if (!target) {
      return json(
        {
          code: "VAL_422",
          message: "回滚目标版本不存在",
          details: [],
          traceId: "mock-trace-val",
          retryable: false,
        },
        422,
      );
    }
    const current = portalConfigFor(tenantId, regionId);
    const nextVersion =
      Math.max(
        versions.reduce((max, item) => Math.max(max, Number(item.version ?? 0)), 0),
        Number(current.version ?? 0),
      ) + 1;
    const saved = {
      ...(target.config as Record<string, unknown>),
      version: nextVersion,
      updatedBy: "portal-demo",
      updatedAt: new Date().toISOString(),
    };
    versions.forEach((item) => {
      if (item.status === "PUBLISHED") {
        item.status = "SUPERSEDED";
      }
    });
    versions.unshift({
      tenantId,
      regionId,
      version: nextVersion,
      status: "PUBLISHED",
      config: saved,
      sourceVersion: targetVersion,
      createdBy: "portal-demo",
      createdAt: saved.updatedAt,
      publishedBy: "portal-demo",
      publishedAt: saved.updatedAt,
    });
    portalConfigs ??= new Map();
    portalConfigs.set(`${tenantId}:${regionId}`, saved);
    return json(saved);
  }
  if (url.pathname === "/api/v1/portal/config:reset" && method === "POST") {
    const current = portalConfigFor(tenantId, regionId);
    const reset = portalConfigFixture(tenantId, regionId, {
      version: Number(current.version ?? 0) + 1,
      updatedBy: "portal-demo",
      updatedAt: new Date().toISOString(),
    });
    portalConfigs ??= new Map();
    portalConfigs.set(`${tenantId}:${regionId}`, reset);
    return json(reset);
  }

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
      "node:read",
      "tenant:read",
      "region:read",
      "datasource:read",
      "task:read",
      "list:read",
      "enforcement:read",
      "alert:read",
      "audit:read",
      "false_positive:read",
      "report:read",
      "model:read",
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
      "datasource:write",
      "task:write",
      "control:emergency_stop",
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
        "node:write",
        "tenant:write",
        "region:write",
        "audit:archive",
        "audit:archive:delete",
        "auth:breakglass",
        "access:read",
        "model:write",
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

  if (url.pathname === "/api/v1/tenants" && method === "GET") {
    const tenantId = tenantOf(regionId);
    const tenantName = TENANTS.find((item) => item.id === tenantId)?.name ?? tenantId;
    const regionName = REGIONS.find((item) => item.id === regionId)?.name ?? regionId;
    const now = new Date().toISOString();
    return json({
      items: [
        {
          tenantId,
          name: tenantName,
          status: "ACTIVE",
          regions: [
            {
              tenantId,
              regionId,
              name: regionName,
              timezone: "Asia/Shanghai",
              dataRetentionDays: 365,
              crossBorderPolicy: "DENY",
              status: "ACTIVE",
              createdBy: "portal-demo",
              updatedBy: "portal-demo",
              createdAt: now,
              updatedAt: now,
              version: 1,
            },
          ],
          createdBy: "portal-demo",
          updatedBy: "portal-demo",
          createdAt: now,
          updatedAt: now,
          version: 1,
        },
      ],
      page: 1,
      pageSize: 20,
      total: 1,
    });
  }

  if (/^\/api\/v1\/regions\/[^/]+$/.test(url.pathname) && method === "GET") {
    const targetRegionId = url.pathname.split("/").pop() ?? regionId;
    const tenantId = tenantOf(regionId);
    const regionName = REGIONS.find((item) => item.id === targetRegionId)?.name ?? targetRegionId;
    const now = new Date().toISOString();
    return json({
      tenantId,
      regionId: targetRegionId,
      name: regionName,
      timezone: "Asia/Shanghai",
      dataRetentionDays: 365,
      crossBorderPolicy: "DENY",
      status: "ACTIVE",
      createdBy: "portal-demo",
      updatedBy: "portal-demo",
      createdAt: now,
      updatedAt: now,
      version: 1,
    });
  }

  if (url.pathname === "/api/v1/configs" && method === "GET") {
    const type = url.searchParams.get("type")?.toUpperCase();
    const scope = url.searchParams.get("scope");
    const status = url.searchParams.get("status");
    const items = [demoConfig(regionId)].filter(
      (item) =>
        (!type || item.type === type) &&
        (!scope || item.scope === scope) &&
        (!status || item.status === status),
    );
    return json({ items: slicePage(items, page, pageSize), page, pageSize, total: items.length });
  }
  if (url.pathname === "/api/v1/configs" && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    const content = (body.content ?? {}) as Record<string, unknown>;
    const rolloutMode = String(body.rolloutMode ?? "FULL");
    const configId = "cfg-created-001";
    const version = 2;
    return json(
      demoConfig(regionId, {
        configId,
        type: String(body.type ?? "INGESTION").toUpperCase(),
        scope: String(body.scope ?? `region:${regionId}`),
        version,
        checksum: hex64(JSON.stringify(content)),
        contentRef: `config://${configId}/v${version}`,
        content,
        rolloutMode,
        canaryPercent: rolloutMode === "CANARY" ? Number(body.canaryPercent ?? 10) : null,
        effectiveFrom: body.effectiveFrom ?? null,
        effectiveUntil: body.effectiveUntil ?? null,
        status: "DRAFT",
      }),
      201,
    );
  }
  const configPublishMatch = url.pathname.match(/^\/api\/v1\/configs\/([^/]+):publish$/);
  if (configPublishMatch && method === "POST") {
    return json(
      demoConfig(regionId, {
        configId: decodeURIComponent(configPublishMatch[1]),
        status: "PUBLISHED",
        publishedBy: "portal-demo",
        publishedAt: new Date().toISOString(),
      }),
    );
  }

  if (url.pathname === "/api/v1/datasources" && method === "GET") {
    const items = [demoDatasource(regionId)];
    return json({ items: slicePage(items, page, pageSize), page, pageSize, total: items.length });
  }
  if (url.pathname === "/api/v1/datasources" && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    return json(
      demoDatasource(regionId, {
        datasourceId: "ds-created-001",
        name: String(body.name ?? "新数据源"),
        protocol: String(body.protocol ?? "SYSLOG"),
        mode: String(body.mode ?? "PUSH"),
        endpoint: String(body.endpoint ?? ""),
        sourceId: String(body.sourceId ?? "ds-created-001"),
        description: String(body.description ?? ""),
        ratePerSecond: Number(body.ratePerSecond ?? 1000),
        burst: Number(body.burst ?? 1000),
        maxInFlight: Number(body.maxInFlight ?? 256),
        config: body.config ?? {},
        enabled: Boolean(body.enabled ?? true),
      }),
      201,
    );
  }
  const datasourceMatch = url.pathname.match(/^\/api\/v1\/datasources\/([^/]+)$/);
  if (datasourceMatch && method === "GET") {
    return json(
      demoDatasource(regionId, {
        datasourceId: decodeURIComponent(datasourceMatch[1]),
      }),
    );
  }
  if (datasourceMatch && method === "PATCH") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    return json(
      demoDatasource(regionId, {
        datasourceId: decodeURIComponent(datasourceMatch[1]),
        ...body,
        version: 2,
      }),
    );
  }
  const datasourceTestMatch = url.pathname.match(
    /^\/api\/v1\/datasources\/([^/]+)\/test$/,
  );
  if (datasourceTestMatch && method === "POST") {
    const datasourceId = decodeURIComponent(datasourceTestMatch[1]);
    return json({
      datasourceId,
      protocol: "HTTP_PULL",
      mode: "PULL",
      reachable: true,
      statusCode: 200,
      latencyMs: 12,
      message: "连通性测试通过",
      testedAt: new Date().toISOString(),
    });
  }
  const datasourceTasksMatch = url.pathname.match(
    /^\/api\/v1\/datasources\/([^/]+)\/tasks$/,
  );
  if (datasourceTasksMatch && method === "GET") {
    const datasourceId = decodeURIComponent(datasourceTasksMatch[1]);
    const items = [demoTask(regionId, datasourceId)];
    return json({ items: slicePage(items, page, pageSize), page, pageSize, total: items.length });
  }
  if (datasourceTasksMatch && method === "POST") {
    const datasourceId = decodeURIComponent(datasourceTasksMatch[1]);
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    return json(
      demoTask(regionId, datasourceId, {
        taskId: "task-created-001",
        name: String(body.name ?? "新任务"),
        cron: String(body.cron ?? "*/5 * * * *"),
        timezone: String(body.timezone ?? "UTC"),
        batchParams: body.batchParams ?? {},
      }),
      201,
    );
  }
  const taskMatch = url.pathname.match(/^\/api\/v1\/tasks\/([^/:]+)$/);
  if (taskMatch && method === "GET") {
    return json(demoTask(regionId, "ds-demo-001", { taskId: decodeURIComponent(taskMatch[1]) }));
  }
  if (taskMatch && method === "PATCH") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    return json(
      demoTask(regionId, "ds-demo-001", {
        taskId: decodeURIComponent(taskMatch[1]),
        ...body,
        version: 2,
      }),
    );
  }
  const taskRunMatch = url.pathname.match(/^\/api\/v1\/tasks\/([^/]+):run$/);
  if (taskRunMatch && method === "POST") {
    return json(demoRun(regionId, decodeURIComponent(taskRunMatch[1])));
  }
  const taskRunsMatch = url.pathname.match(/^\/api\/v1\/tasks\/([^/]+)\/runs$/);
  if (taskRunsMatch && method === "GET") {
    const taskId = decodeURIComponent(taskRunsMatch[1]);
    const items = [demoRun(regionId, taskId)];
    return json({ items: slicePage(items, page, pageSize), page, pageSize, total: items.length });
  }
  const taskRetryMatch = url.pathname.match(/^\/api\/v1\/tasks\/([^/]+)\/runs\/([^/]+):retry$/);
  if (taskRetryMatch && method === "POST") {
    return json(
      demoRun(regionId, decodeURIComponent(taskRetryMatch[1]), {
        runId: "run-retry-001",
        trigger: "RETRY",
        attempt: 2,
        retryOf: decodeURIComponent(taskRetryMatch[2]),
      }),
    );
  }

  if (url.pathname === "/api/v1/fingerprints") {
    if (method === "GET") {
      return json({ items: [demoFingerprintRule()] });
    }
    if (method === "POST") {
      const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
      return json(
        demoFingerprintRule({
          fingerprintId: String(body.fingerprintId ?? "fp-0123456789abcdef"),
          name: String(body.name ?? ""),
          signalType: String(body.signalType ?? "UA"),
          matchType: String(body.matchType ?? "CONTAINS"),
          pattern: String(body.pattern ?? ""),
          deviceType: String(body.deviceType ?? ""),
          vendor: String(body.vendor ?? ""),
          confidence: Number(body.confidence ?? 0.8),
          priority: Number(body.priority ?? 50),
          enabled: body.enabled === undefined ? true : Boolean(body.enabled),
          version: body.fingerprintId ? 2 : 1,
        }),
      );
    }
  }
  if (url.pathname === "/api/v1/fingerprints/accuracy" && method === "GET") {
    return json(demoFingerprintAccuracy());
  }
  if (url.pathname === "/api/v1/fingerprint-reviews" && method === "GET") {
    const status = url.searchParams.get("status");
    const review = demoFingerprintReview();
    return json({
      items: !status || status === review.status ? [review] : [],
    });
  }
  const fingerprintReviewResolveMatch = url.pathname.match(
    /^\/api\/v1\/fingerprint-reviews\/([0-9a-f-]{36})\/resolve$/,
  );
  if (fingerprintReviewResolveMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    const decision = String(body.decision ?? "CONFIRMED");
    return json(
      demoFingerprintReview({
        reviewId: fingerprintReviewResolveMatch[1],
        status: decision,
        reviewedType:
          decision === "CORRECTED"
            ? String(body.deviceType ?? "")
            : decision === "CONFIRMED"
              ? "WORKSTATION"
              : "",
        reviewedBy: "portal-demo",
        reviewNote: String(body.note ?? ""),
        reviewedAt: new Date().toISOString(),
      }),
    );
  }

  const deviceSnapshotsMatch = url.pathname.match(
    /^\/api\/v1\/devices\/([0-9a-f]{64})\/config-snapshots$/,
  );
  if (deviceSnapshotsMatch && method === "GET") {
    return json({ items: [demoConfigSnapshot({ deviceIdHash: deviceSnapshotsMatch[1] })] });
  }
  if (deviceSnapshotsMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    return json(
      demoConfigSnapshot({
        deviceIdHash: deviceSnapshotsMatch[1],
        label: String(body.label ?? ""),
        reason: String(body.reason ?? ""),
      }),
      201,
    );
  }
  const deviceSnapshotDiffMatch = url.pathname.match(
    /^\/api\/v1\/devices\/([0-9a-f]{64})\/config-snapshots\/(snap-[0-9a-f]{16})\/diff$/,
  );
  if (deviceSnapshotDiffMatch && method === "GET") {
    const base = demoConfigSnapshot({
      snapshotId: deviceSnapshotDiffMatch[2],
      deviceIdHash: deviceSnapshotDiffMatch[1],
    });
    return json({
      snapshotId: deviceSnapshotDiffMatch[2],
      deviceIdHash: deviceSnapshotDiffMatch[1],
      against: url.searchParams.get("against") ?? "current",
      baseChecksum: base.checksum,
      targetChecksum: hex64("snapshot-current-checksum"),
      identical: false,
      added: [{ action: "VLAN", value: "999" }],
      removed: [{ action: "DENY", value: "192.0.2.0/24" }],
    });
  }
  const deviceSnapshotRestoreMatch = url.pathname.match(
    /^\/api\/v1\/devices\/([0-9a-f]{64})\/config-snapshots\/(snap-[0-9a-f]{16})\/restore$/,
  );
  if (deviceSnapshotRestoreMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    return json({
      snapshotId: deviceSnapshotRestoreMatch[2],
      deviceIdHash: deviceSnapshotRestoreMatch[1],
      preRestoreSnapshotId: "snap-fedcba9876543210",
      checksum: hex64("snapshot-demo-checksum"),
      entryCount: 1,
      verified: true,
      reason: String(body.reason ?? ""),
      restoredBy: "portal-demo",
      restoredAt: new Date().toISOString(),
    });
  }

  if (url.pathname === "/api/v1/identity-conflicts" && method === "GET") {
    const status = url.searchParams.get("status");
    const conflict = demoIdentityConflict();
    return json({ items: !status || status === conflict.status ? [conflict] : [] });
  }
  const identityConflictResolveMatch = url.pathname.match(
    /^\/api\/v1\/identity-conflicts\/([0-9a-f-]{36})\/resolve$/,
  );
  if (identityConflictResolveMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    const decision = String(body.decision ?? "CONFIRMED");
    return json(
      demoIdentityConflict({
        conflictId: identityConflictResolveMatch[1],
        status: decision,
        note: String(body.note ?? ""),
        resolvedBy: "portal-demo",
        resolvedAt: new Date().toISOString(),
      }),
    );
  }

  const deviceIdentitiesMatch = url.pathname.match(
    /^\/api\/v1\/devices\/([0-9a-f]{64})\/identities$/,
  );
  if (deviceIdentitiesMatch && method === "GET") {
    return json({
      items: [
        demoIdentityBinding({
          field: "hostname",
          valueMasked: "FIN-***-01",
          source: "dhcp-snoop",
          weight: 0.8,
        }),
        demoIdentityBinding(),
        demoIdentityBinding({
          field: "mac",
          valueMasked: "00:00:5E:**:**:**",
          source: "syslog-e2e",
          weight: 0.95,
        }),
      ],
    });
  }

  if (url.pathname === "/api/v1/ip-pools") {
    if (ipPools === null) {
      ipPools = [demoIPPool()];
    }
    if (method === "GET") {
      return json({ items: ipPools });
    }
    if (method === "POST") {
      const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
      const cidr = String(body.cidr ?? "192.0.2.0/24");
      const prefix = Number(cidr.split("/")[1] ?? "24");
      const total = prefix >= 31 ? 2 ** (32 - prefix) : 2 ** (32 - prefix) - 2;
      const pool = demoIPPool({
        poolId: "pool-fedcba9876543210",
        name: String(body.name ?? ""),
        cidr,
        vlan: String(body.vlan ?? ""),
        description: String(body.description ?? ""),
        totalAddresses: total,
        usedAddresses: 0,
        utilization: 0,
      });
      ipPools = [...ipPools, pool];
      return json(pool, 201);
    }
  }

  const deviceMergesMatch = url.pathname.match(/^\/api\/v1\/devices\/([0-9a-f]{64})\/merges$/);
  if (deviceMergesMatch && method === "GET") {
    return json({
      items: [
        demoDeviceMerge({
          targetDeviceIdHash: deviceMergesMatch[1],
        }),
      ],
    });
  }
  const deviceMergeMatch = url.pathname.match(/^\/api\/v1\/devices\/([0-9a-f]{64})\/merge$/);
  if (deviceMergeMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    return json(
      demoDeviceMerge({
        targetDeviceIdHash: deviceMergeMatch[1],
        sourceDeviceIdHash: String(body.sourceDeviceIdHash ?? "b".repeat(64)),
        reason: String(body.reason ?? ""),
      }),
    );
  }
  const deviceSplitMatch = url.pathname.match(/^\/api\/v1\/devices\/([0-9a-f]{64})\/split$/);
  if (deviceSplitMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    return json(
      demoDeviceMerge({
        targetDeviceIdHash: deviceSplitMatch[1],
        sourceDeviceIdHash: String(body.sourceDeviceIdHash ?? "b".repeat(64)),
        status: "SPLIT",
        splitBy: "portal-demo",
        splitReason: String(body.reason ?? ""),
        splitAt: new Date().toISOString(),
      }),
    );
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
      deviceType: template.deviceType,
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
        riskScore: 6.5,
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

  if (url.pathname === "/api/v1/alert-maintenance-windows") {
    if (alertMaintenanceWindows === null) {
      alertMaintenanceWindows = [];
    }
    if (method === "GET") {
      return json({ items: alertMaintenanceWindows, total: alertMaintenanceWindows.length });
    }
    if (method === "POST") {
      const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
      const normalizeList = (value: unknown) =>
        Array.isArray(value)
          ? value
              .map((item) => String(item).trim().toUpperCase())
              .filter((item) => item.length > 0)
          : [];
      const window = {
        windowId: `mw-mock-${alertMaintenanceWindows.length + 1}`,
        name: String(body.name ?? ""),
        startsAt: String(body.startsAt ?? ""),
        endsAt: String(body.endsAt ?? ""),
        sources: normalizeList(body.sources),
        levels: normalizeList(body.levels),
        kinds: normalizeList(body.kinds),
        note: String(body.note ?? ""),
        createdBy: "portal-demo",
      };
      alertMaintenanceWindows.push(window);
      return json(window, 201);
    }
  }
  const alertWindowDeleteMatch = url.pathname.match(
    /^\/api\/v1\/alert-maintenance-windows\/([^/]+)$/,
  );
  if (alertWindowDeleteMatch && method === "DELETE") {
    const windowId = decodeURIComponent(alertWindowDeleteMatch[1]);
    const items = alertMaintenanceWindows ?? [];
    const index = items.findIndex((item) => item.windowId === windowId);
    if (index < 0) {
      return json(
        { code: "RES_404", message: "维护窗口不存在", details: [], traceId: "mock", retryable: false },
        404,
      );
    }
    items.splice(index, 1);
    alertMaintenanceWindows = items;
    return json({ deleted: true, windowId });
  }

  if (url.pathname === "/api/v1/alert-suppression-rules") {
    if (alertSuppressionRules === null) {
      alertSuppressionRules = [];
    }
    if (method === "GET") {
      return json({ items: alertSuppressionRules, total: alertSuppressionRules.length });
    }
    if (method === "POST") {
      const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
      const rule = {
        suppressionId: `sr-mock-${alertSuppressionRules.length + 1}`,
        name: String(body.name ?? ""),
        deviceIdHash: body.deviceIdHash ? String(body.deviceIdHash) : undefined,
        ruleId: body.ruleId ? String(body.ruleId) : undefined,
        actionType: body.actionType ? String(body.actionType) : undefined,
        enabled: body.enabled === undefined ? true : Boolean(body.enabled),
        startsAt: body.startsAt ? String(body.startsAt) : undefined,
        endsAt: body.endsAt ? String(body.endsAt) : undefined,
        note: String(body.note ?? ""),
        createdBy: "portal-demo",
      };
      alertSuppressionRules.push(rule);
      return json(rule, 201);
    }
  }
  const alertSuppressionDeleteMatch = url.pathname.match(
    /^\/api\/v1\/alert-suppression-rules\/([^/]+)$/,
  );
  if (alertSuppressionDeleteMatch && method === "DELETE") {
    const suppressionId = decodeURIComponent(alertSuppressionDeleteMatch[1]);
    const items = alertSuppressionRules ?? [];
    const index = items.findIndex((item) => item.suppressionId === suppressionId);
    if (index < 0) {
      return json(
        { code: "RES_404", message: "抑制规则不存在", details: [], traceId: "mock", retryable: false },
        404,
      );
    }
    items.splice(index, 1);
    alertSuppressionRules = items;
    return json({ deleted: true, suppressionId });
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

  if (url.pathname === "/api/v1/policies" && method === "GET") {
    const statusFilter = url.searchParams.get("status");
    const items = [policyRecord(regionId)].filter((item) =>
      statusFilter ? item.status === statusFilter : true,
    );
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
    });
  }
  if (url.pathname === "/api/v1/policies" && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    return json(
      policyRecord(regionId, {
        policyId: "pol-new-001",
        name: body.name ?? "新建策略",
        description: body.description ?? "",
        priority: body.priority ?? 100,
        actionType: body.actionType ?? "INHERIT",
        actionTarget: body.actionTarget ?? "",
        requireApproval: body.requireApproval ?? null,
        matchRuleIds: body.matchRuleIds ?? [],
        matchRiskLevels: body.matchRiskLevels ?? [],
        status: body.status ?? "ACTIVE",
        version: 1,
        rolloutMode: body.rolloutMode ?? "FULL",
        canaryPercent: body.canaryPercent ?? null,
      }),
      201,
    );
  }
  if (url.pathname === "/api/v1/policies:diff" && method === "GET") {
    return json([
      {
        policyId: "pol-demo-001",
        name: "办公区 USB 隔离策略",
        deviceGroup: "*",
        desiredVersion: 2,
        actualVersion: 2,
        inSync: true,
        status: "ACTIVE",
        updatedAt: new Date().toISOString(),
      },
    ]);
  }
  const policyDetailMatch = url.pathname.match(/^\/api\/v1\/policies\/([^/]+)$/);
  if (policyDetailMatch && method === "GET") {
    return json(policyRecord(regionId, { policyId: decodeURIComponent(policyDetailMatch[1]) }));
  }
  if (policyDetailMatch && method === "PUT") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    const base = policyRecord(regionId, { policyId: decodeURIComponent(policyDetailMatch[1]) });
    return json({
      ...base,
      name: body.name ?? base.name,
      description: body.description ?? base.description,
      priority: body.priority ?? base.priority,
      actionType: body.actionType ?? base.actionType,
      actionTarget: body.actionTarget ?? base.actionTarget,
      requireApproval: body.requireApproval ?? null,
      matchRuleIds: body.matchRuleIds ?? [],
      matchRiskLevels: body.matchRiskLevels ?? [],
      status: body.status ?? base.status,
      version: base.version + 1,
      rolloutMode: body.rolloutMode ?? base.rolloutMode,
      canaryPercent: body.canaryPercent ?? null,
      updatedAt: new Date().toISOString(),
    });
  }
  const policyVersionsMatch = url.pathname.match(/^\/api\/v1\/policies\/([^/]+)\/versions$/);
  if (policyVersionsMatch && method === "GET") {
    const base = policyRecord(regionId, { policyId: decodeURIComponent(policyVersionsMatch[1]) });
    const { version, updatedAt, ...snapshot } = base;
    return json([
      { ...snapshot, version, createdAt: updatedAt },
      { ...snapshot, version: Math.max(version - 1, 1), createdAt: updatedAt },
    ]);
  }
  const policyRollbackMatch = url.pathname.match(/^\/api\/v1\/policies\/([^/]+)\/rollback$/);
  if (policyRollbackMatch && method === "POST") {
    const base = policyRecord(regionId, { policyId: decodeURIComponent(policyRollbackMatch[1]) });
    return json({
      ...base,
      version: base.version + 1,
      updatedAt: new Date().toISOString(),
    });
  }
  const policyBindingMatch = url.pathname.match(/^\/api\/v1\/policies\/([^/]+)\/bindings$/);
  if (policyBindingMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    const base = policyRecord(regionId, { policyId: decodeURIComponent(policyBindingMatch[1]) });
    const deviceGroup = String(body.deviceGroup ?? "*");
    const bindings = [
      ...(base.bindings as Record<string, unknown>[]).filter(
        (item) => item.deviceGroup !== deviceGroup,
      ),
      {
        regionId: String(body.regionId ?? regionId),
        deviceGroup,
        effectiveFrom: body.effectiveFrom ?? null,
        effectiveUntil: body.effectiveUntil ?? null,
      },
    ];
    return json({
      ...base,
      bindings,
      version: base.version + 1,
      updatedAt: new Date().toISOString(),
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
  const listExportMatch = url.pathname.match(/^\/api\/v1\/lists\/([^/]+)\/export$/);
  if (listExportMatch && method === "GET") {
    const header =
      "entryId,listId,tenantId,regionId,matchType,valueMasked,valueHmac,source,state,reason,effectiveFrom,effectiveUntil,expireAt,listVersion,dekVersion,createdAt,updatedAt,expiredAt";
    const row = `ent-demo-001,${decodeURIComponent(listExportMatch[1])},${tenantOf(regionId)},${regionId},EXACT,***,${hex64(`entry-${regionId}`)},IMPORT,ACTIVE,演示导入,,,,\n`;
    return new Response(`${header}\n${row}`, {
      status: 200,
      headers: { "Content-Type": "text/csv; charset=utf-8" },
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
  const listRevokeMatch = url.pathname.match(/^\/api\/v1\/lists\/([^/]+)\/entries:revoke$/);
  if (listRevokeMatch && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as {
      all?: boolean;
      entryIds?: string[];
      reason?: string;
    };
    return json({
      listId: decodeURIComponent(listRevokeMatch[1]),
      mode: body.all ? "ALL" : "IDS",
      requested: body.all ? 0 : (body.entryIds?.length ?? 0),
      revoked: body.all ? 3 : (body.entryIds?.length ?? 0),
      version: 5,
      reason: body.reason ?? "应急批量撤销",
      revokedAt: new Date().toISOString(),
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
    const from = url.searchParams.get("from");
    const base = complianceReport(regionId, page, pageSize, timezone);
    if (!from) {
      return json(base);
    }
    const dayIndex = Math.abs(Math.floor(Date.parse(from) / 86_400_000)) % 7;
    const pass = 10 + dayIndex;
    return json({
      ...base,
      summary: {
        ...base.summary,
        pass,
        fail: 20 - pass - base.summary.unknown,
        complianceRate: pass / base.summary.complianceTotal,
      },
    });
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
  if (url.pathname === "/api/v1/models" && method === "GET") {
    return json({
      items: [modelSummary()],
      page,
      pageSize,
      total: 1,
    });
  }
  if (url.pathname === "/api/v1/models" && method === "POST") {
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    const name = String(body.name ?? "behavior-baseline");
    const version = Number(body.version ?? 1);
    const now = new Date().toISOString();
    return json(
      modelDetail(regionId, name, {
        routing: undefined,
        versions: [
          {
            ...modelVersions(regionId, name)[0],
            id: "10000000-0000-4000-8000-000000000009",
            name,
            version,
            groupKey: String(body.groupKey ?? "group-a"),
            featureVersion: String(body.featureVersion ?? "features-v1"),
            checksum: String(body.checksum ?? hex64(`model-checksum-${name}`)),
            signature: String(body.signature ?? "sig-model"),
            owner: String(body.owner ?? "team-ml"),
            status: "CANDIDATE",
            metrics: (body.metrics ?? {}) as Record<string, unknown>,
            createdAt: now,
            updatedAt: now,
          },
        ],
        driftRecords: [],
      }),
      201,
    );
  }
  const modelPublishMatch = url.pathname.match(/^\/api\/v1\/models\/([^/:]+):publish$/);
  if (modelPublishMatch && method === "POST") {
    const name = decodeURIComponent(modelPublishMatch[1]);
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    const version = Number(body.version ?? 1);
    const mode = String(body.mode ?? "CANARY");
    const base = modelDetail(regionId, name);
    const routing = {
      ...base.routing,
      ...(mode === "PRODUCTION"
        ? {
            productionVersion: version,
            previousProductionVersion: 2,
            canaryVersion: null,
            canaryDeviceGroups: [],
            canaryPercent: null,
          }
        : {
            canaryVersion: version,
            canaryDeviceGroups: (body.deviceGroups ?? []) as string[],
            canaryPercent: body.canaryPercent ?? null,
          }),
      updatedAt: new Date().toISOString(),
    };
    return json({
      ...base,
      routing,
      versions: base.versions.map((item) => ({
        ...item,
        status:
          item.version === version
            ? mode === "PRODUCTION"
              ? "PRODUCTION"
              : "CANARY"
            : item.version === 2 && mode === "PRODUCTION"
              ? "RETIRED"
              : item.status,
      })),
    });
  }
  const modelRollbackMatch = url.pathname.match(/^\/api\/v1\/models\/([^/:]+):rollback$/);
  if (modelRollbackMatch && method === "POST") {
    const name = decodeURIComponent(modelRollbackMatch[1]);
    const body = JSON.parse(String(init?.body ?? "{}")) as { targetVersion?: number };
    const base = modelDetail(regionId, name);
    const targetVersion = Number(body.targetVersion ?? base.routing.previousProductionVersion ?? 1);
    return json({
      ...base,
      routing: {
        ...base.routing,
        productionVersion: targetVersion,
        previousProductionVersion: 2,
        canaryVersion: null,
        canaryDeviceGroups: [],
        canaryPercent: null,
        updatedAt: new Date().toISOString(),
      },
      versions: base.versions.map((item) => ({
        ...item,
        status:
          item.version === targetVersion
            ? "PRODUCTION"
            : item.version === 2
              ? "RETIRED"
              : item.status,
      })),
    });
  }
  const modelDriftMatch = url.pathname.match(/^\/api\/v1\/models\/([^/:]+):drift$/);
  if (modelDriftMatch && method === "POST") {
    const name = decodeURIComponent(modelDriftMatch[1]);
    const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
    const psi = Number(body.psi ?? 0);
    const kl = Number(body.kl ?? 0);
    const thresholdPsi = body.thresholdPsi === null || body.thresholdPsi === undefined ? 0.25 : Number(body.thresholdPsi);
    const thresholdKl = body.thresholdKl === null || body.thresholdKl === undefined ? 0.2 : Number(body.thresholdKl);
    const breached = psi > thresholdPsi || kl > thresholdKl;
    const record = modelDriftRecord(regionId, name, {
      id: "20000000-0000-4000-8000-000000000002",
      version: Number(body.version ?? 1),
      psi,
      kl,
      thresholdPsi,
      thresholdKl,
      featureVersion: String(body.featureVersion ?? "features-v1"),
      breached,
      action: breached ? "ALERT" : "NONE",
      rolledBack: false,
      activeVersion: 2,
    });
    return json({ record, activeVersion: 2, rolledBack: false, alert: breached });
  }
  const modelRoutingMatch = url.pathname.match(/^\/api\/v1\/models\/([^/:]+):routing$/);
  if (modelRoutingMatch && method === "GET") {
    const name = decodeURIComponent(modelRoutingMatch[1]);
    const deviceGroup = url.searchParams.get("deviceGroup") ?? null;
    return json({
      name,
      deviceGroup,
      version: deviceGroup === "group-a" ? 3 : 2,
      status: deviceGroup === "group-a" ? "CANARY" : "PRODUCTION",
      productionVersion: 2,
      previousProductionVersion: 1,
      canaryVersion: 3,
      canaryDeviceGroups: ["group-a"],
      canaryPercent: 10,
      updatedAt: new Date().toISOString(),
    });
  }
  const modelDetailMatch = url.pathname.match(/^\/api\/v1\/models\/([^/]+)$/);
  if (modelDetailMatch && method === "GET") {
    return json(modelDetail(regionId, decodeURIComponent(modelDetailMatch[1])));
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

  if (url.pathname === "/api/v1/control/emergency-stop") {
    const regionId = headerValue(init, "X-Region-Id") ?? REGIONS[0].id;
    const tenantId = headerValue(init, "X-Tenant-Id") ?? REGIONS[0].tenantId;
    if (!emergencyStopStatus) {
      emergencyStopStatus = {
        tenantId,
        regionId,
        items: [],
        effective: {
          tenantId,
          regionId,
          stopped: false,
          global: false,
          region: false,
          deviceGroups: [],
          updatedAt: null,
        },
        readOnly: false,
        regionShed: false,
      };
    }
    if (method === "GET") {
      return json(emergencyStopStatus);
    }
    if (method === "POST") {
      const raw = typeof init?.body === "string" ? init.body : "{}";
      const payload = JSON.parse(raw) as Record<string, unknown>;
      const scope = String(payload.scope ?? "REGION");
      const enabled = Boolean(payload.enabled);
      const deviceGroup = scope === "DEVICE_GROUP" ? String(payload.deviceGroup ?? "") : "";
      const status = emergencyStopStatus as {
        items: Record<string, unknown>[];
        effective: Record<string, unknown>;
      };
      const existing = status.items.find(
        (item) =>
          item.scope === scope &&
          (scope !== "DEVICE_GROUP" || item.deviceGroup === deviceGroup),
      );
      const now = new Date().toISOString();
      if (existing) {
        existing.enabled = enabled;
        existing.reason = payload.reason;
        existing.approvalId = payload.approvalId;
        existing.approvedBy = payload.secondApprover;
        existing.updatedAt = now;
        existing.version = Number(existing.version ?? 0) + 1;
      } else {
        status.items.push({
          stopId: `stop-${status.items.length + 1}`,
          scope,
          regionId: scope === "GLOBAL" ? "00000000-0000-0000-0000-000000000000" : regionId,
          deviceGroup,
          enabled,
          reason: payload.reason,
          approvalId: payload.approvalId,
          approvedBy: payload.secondApprover,
          actor: "portal-demo",
          createdAt: now,
          updatedAt: now,
          version: 1,
        });
      }
      const active = status.items.filter((item) => item.enabled);
      status.effective = {
        tenantId,
        regionId,
        stopped: active.length > 0,
        global: active.some((item) => item.scope === "GLOBAL"),
        region: active.some((item) => item.scope === "REGION"),
        deviceGroups: active
          .filter((item) => item.scope === "DEVICE_GROUP")
          .map((item) => String(item.deviceGroup)),
        updatedAt: now,
      };
      return json(status);
    }
  }

  if (
    method === "POST" &&
    (url.pathname === "/api/v1/control/read-only" || url.pathname === "/api/v1/control/region-shed")
  ) {
    const regionId = headerValue(init, "X-Region-Id") ?? REGIONS[0].id;
    const tenantId = headerValue(init, "X-Tenant-Id") ?? REGIONS[0].tenantId;
    const payload = JSON.parse(typeof init?.body === "string" ? init.body : "{}") as Record<
      string,
      unknown
    >;
    const scope = String(payload.scope ?? "REGION");
    const enabled = Boolean(payload.enabled);
    const mode = url.pathname.endsWith("read-only") ? "READ_ONLY" : "REGION_SHED";
    const now = new Date().toISOString();
    const status = (emergencyStopStatus ??= {
      tenantId,
      regionId,
      items: [],
      effective: {
        tenantId,
        regionId,
        stopped: false,
        global: false,
        region: false,
        deviceGroups: [],
        updatedAt: null,
      },
      readOnly: false,
      regionShed: false,
    }) as {
      readOnly?: boolean;
      regionShed?: boolean;
    };
    if (mode === "READ_ONLY") {
      status.readOnly = enabled;
    } else {
      status.regionShed = enabled;
    }
    const item = {
      modeId: `mode-${mode.toLowerCase()}`,
      mode,
      scope,
      regionId: scope === "GLOBAL" ? "00000000-0000-0000-0000-000000000000" : regionId,
      enabled,
      reason: payload.reason,
      approvalId: payload.approvalId,
      approvedBy: payload.secondApprover,
      actor: "portal-demo",
      createdAt: now,
      updatedAt: now,
      version: enabled ? 1 : 2,
    };
    return json({
      tenantId,
      regionId,
      mode,
      items: [item],
      effective: {
        active: enabled,
        global: scope === "GLOBAL" && enabled,
        region: scope === "REGION" && enabled,
        updatedAt: now,
      },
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
