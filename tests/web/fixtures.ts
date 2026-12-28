import type { Page, Route } from "@playwright/test";

export const TENANT_ID = "11111111-1111-4111-8111-111111111111";
export const REGION_ID = "22222222-2222-4222-8222-222222222222";
export const DEVICE_ID_HASH = "a".repeat(64);
export const RESULT_ID = "result-e2e-001";
export const ACTION_ID = "action-e2e-001";
export const PENDING_ACTION_ID = "action-e2e-pending";
export const ALERT_ID = "alert-e2e-001";
export const COMMAND_ID = "command-e2e-001";
export const CSRF_TOKEN = "csrf-e2e-token";
export const RULE_ID = "R-DEMO-001";
export const AUDIT_ID = "audit-e2e-001";
export const NOW = "2026-12-21T12:00:00Z";
const HASH = "b".repeat(64);

export interface PageFixture {
  path: string;
  title: string;
  titleEn: string;
  loading: string;
  empty: string;
  forbidden: string;
  partial?: string;
  tables: readonly string[];
  retainedTables: readonly string[];
  states?: "async" | "query-form";
  authMode?: AuthMode;
  oidcRoles?: string[];
}

export const PAGE_FIXTURES: readonly PageFixture[] = [
  {
    path: "/overview",
    title: "态势总览",
    titleEn: "Situation Overview",
    loading: "正在聚合态势指标、分布与实时告警…",
    empty: "当前数据范围暂无态势数据",
    forbidden: "无权限访问态势总览",
    partial: "部分态势模块加载失败",
    tables: ["区域地理分布", "设备类型分布", "合规率趋势", "实时告警流"],
    retainedTables: ["设备类型分布", "合规率趋势", "实时告警流"],
  },
  {
    path: "/devices",
    title: "设备资产",
    titleEn: "Devices",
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
    titleEn: "Compliance Results",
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
    titleEn: "Enforcement Status",
    loading: "正在加载处置状态…",
    empty: "当前数据范围暂无处置指令",
    forbidden: "无权限访问处置状态",
    partial: "部分区域数据加载失败",
    tables: ["处置状态列表"],
    retainedTables: ["处置状态列表"],
  },
  {
    path: "/alerts",
    title: "告警中心",
    titleEn: "Alert Center",
    loading: "正在加载告警…",
    empty: "当前数据范围暂无告警",
    forbidden: "无权限访问告警中心",
    partial: "部分区域数据加载失败",
    tables: ["告警列表"],
    retainedTables: ["告警列表"],
  },
  {
    path: "/rules",
    title: "规则治理",
    titleEn: "Rule Governance",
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
    titleEn: "Audit Query",
    loading: "正在加载审计事件…",
    empty: "当前数据范围暂无审计事件",
    forbidden: "无权限访问审计查询",
    partial: "部分审计模块加载失败",
    tables: ["审计事件列表"],
    retainedTables: ["审计事件列表"],
  },
  {
    path: "/runtime",
    title: "运行与应急",
    titleEn: "Runtime & Emergency",
    loading: "正在聚合控制面与数据面运行状态…",
    empty: "暂无运行数据",
    forbidden: "无权限访问运行与应急",
    partial: "部分区域数据加载失败",
    tables: [],
    retainedTables: [],
  },
  {
    path: "/models",
    title: "模型治理",
    titleEn: "Model Governance",
    loading: "正在加载模型治理数据…",
    empty: "当前数据范围暂无模型版本",
    forbidden: "无权限访问模型治理",
    partial: "模型详情加载失败",
    tables: ["模型治理列表", "模型版本列表", "模型漂移记录"],
    retainedTables: ["模型治理列表"],
  },
  {
    path: "/policies",
    title: "策略管理",
    titleEn: "Policy Management",
    loading: "正在加载策略列表…",
    empty: "当前区域暂无策略",
    forbidden: "无权限访问策略管理",
    partial: "部分区域数据加载失败",
    tables: ["策略列表"],
    retainedTables: ["策略列表"],
  },
  {
    path: "/configs",
    title: "配置版本管理",
    titleEn: "Configuration Versions",
    loading: "正在加载配置版本…",
    empty: "当前区域暂无配置版本",
    forbidden: "无权限访问配置版本管理",
    partial: "部分区域数据加载失败",
    tables: ["配置版本列表"],
    retainedTables: ["配置版本列表"],
  },
  {
    path: "/lists",
    title: "名单管理",
    titleEn: "Lists",
    loading: "正在加载名单与脱敏条目…",
    empty: "当前数据范围暂无名单",
    forbidden: "无权限访问名单管理",
    partial: "部分区域数据加载失败",
    tables: ["名单列表"],
    retainedTables: ["名单列表"],
  },
  {
    path: "/federation",
    title: "区域态势与联邦聚合",
    titleEn: "Region Overview & Federation",
    loading: "正在查询联邦聚合结果…",
    empty: "尚未发起联邦查询",
    forbidden: "无权限访问区域态势与联邦聚合",
    tables: ["联邦查询风险级别聚合", "联邦查询规则聚合", "联邦设备级脱敏下钻结果"],
    retainedTables: [],
    states: "query-form",
  },
  {
    path: "/autonomy",
    title: "区域自治对账",
    titleEn: "Region Autonomy Reconciliation",
    loading: "正在加载区域自治对账状态…",
    empty: "暂无对账记录",
    forbidden: "无权限访问区域自治对账",
    partial: "部分区域数据加载失败",
    tables: ["区域自治对账差异", "区域自治待确认冲突"],
    retainedTables: ["区域自治对账差异"],
  },
  {
    path: "/reports",
    title: "运营报表与订阅",
    titleEn: "Reports & Subscriptions",
    loading: "正在加载报表订阅…",
    empty: "当前数据范围暂无报表订阅",
    forbidden: "无权限访问报表订阅",
    partial: "部分区域数据加载失败",
    tables: ["合规报表规则维度", "区域对比聚合", "报表订阅列表"],
    retainedTables: ["报表订阅列表"],
  },
  {
    path: "/access",
    title: "用户与权限管理",
    titleEn: "Users & Permissions",
    loading: "正在加载用户与权限只读概览…",
    empty: "暂无可展示的权限信息",
    forbidden: "无权限访问用户与权限管理",
    partial: "部分区域数据加载失败",
    tables: ["角色权限矩阵", "OIDC 组映射"],
    retainedTables: ["角色权限矩阵"],
    authMode: "oidc",
    oidcRoles: ["ADMIN"],
  },
  {
    path: "/datasources",
    title: "数据源与采集任务",
    titleEn: "Data Sources & Tasks",
    loading: "正在加载数据源与采集任务…",
    empty: "当前区域暂无数据源",
    forbidden: "无权限访问数据源与采集任务",
    partial: "部分区域数据加载失败",
    tables: ["数据源列表", "采集任务列表", "执行记录列表"],
    retainedTables: ["数据源列表"],
  },
  {
    path: "/settings",
    title: "系统设置",
    titleEn: "Settings",
    loading: "正在加载租户与区域治理配置…",
    empty: "暂无租户治理配置",
    forbidden: "无权限访问系统设置",
    partial: "部分区域数据加载失败",
    tables: ["区域治理配置"],
    retainedTables: ["区域治理配置"],
  },
];

type MockMode = "success" | "empty" | "forbidden" | "partial" | "timeout" | "loading";
type AuthMode =
  | "dev"
  | "oidc"
  | "unauthorized"
  | "disabled"
  | "unavailable"
  | "timeout"
  | "error";
type MutationMode = "success" | "conflict" | "forbidden" | "validation";

interface MockOptions {
  mode?: MockMode;
  auditRecorded?: boolean;
  onRequest?: (
    path: string,
    role: string | undefined,
    headers: Record<string, string>,
    method: string,
  ) => void;
  authMode?: AuthMode;
  mutationMode?: MutationMode;
  replayed?: boolean;
  oidcRoles?: string[];
  rulesPaused?: boolean;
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
    deviceType: "WORKSTATION",
    lastSeenAt: NOW,
  };
}

function deviceMergeFixture(overrides: Record<string, unknown> = {}) {
  return {
    mergeId: "44444444-4444-4444-8444-444444444444",
    targetDeviceIdHash: DEVICE_ID_HASH,
    sourceDeviceIdHash: "c".repeat(64),
    status: "MERGED",
    movedHistoryCount: 2,
    movedResultCount: 3,
    reason: "重复资产合并",
    createdBy: "oidc-operator-001",
    createdAt: NOW,
    ...overrides,
  };
}

function deviceConfigSnapshotFixture(overrides: Record<string, unknown> = {}) {
  return {
    snapshotId: "snap-0123456789abcdef",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceIdHash: DEVICE_ID_HASH,
    label: "变更前基线",
    reason: "变更前留档",
    source: "MANUAL",
    entries: [{ action: "DENY", value: "192.0.2.0/24" }],
    entryCount: 1,
    checksum: "d".repeat(64),
    capturedBy: "oidc-operator-001",
    capturedAt: NOW,
    ...overrides,
  };
}

function deviceIdentityBindingFixture(overrides: Record<string, unknown> = {}) {
  return {
    field: "ip",
    valueMasked: "192.0.**.*",
    source: "syslog-e2e",
    weight: 0.9,
    observedAt: NOW,
    ...overrides,
  };
}

function ipPoolFixture(overrides: Record<string, unknown> = {}) {
  return {
    poolId: "pool-0123456789abcdef",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    name: "办公网段",
    cidr: "192.0.2.0/24",
    vlan: "20",
    description: "办公终端地址池",
    totalAddresses: 254,
    usedAddresses: 2,
    utilization: 0.0079,
    createdBy: "oidc-operator-001",
    createdAt: NOW,
    updatedBy: "oidc-operator-001",
    updatedAt: NOW,
    ...overrides,
  };
}

function identityConflictFixture(overrides: Record<string, unknown> = {}) {
  return {
    conflictId: "77777777-7777-4777-8777-777777777777",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceIdHash: DEVICE_ID_HASH,
    conflictingDeviceIdHash: "c".repeat(64),
    field: "hostname",
    valueMasked: "sha***ost",
    source: "controller-1",
    weight: 1,
    observedAt: NOW,
    status: "OPEN",
    note: "",
    createdAt: NOW,
    ...overrides,
  };
}

function fingerprintRuleFixture(overrides: Record<string, unknown> = {}) {
  return {
    fingerprintId: "fp-0123456789abcdef",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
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
    createdBy: "oidc-operator-001",
    createdAt: NOW,
    updatedBy: "oidc-operator-001",
    updatedAt: NOW,
    ...overrides,
  };
}

function fingerprintReviewFixture(overrides: Record<string, unknown> = {}) {
  return {
    reviewId: "66666666-6666-4666-8666-666666666666",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceId: "55555555-5555-4555-8555-555555555555",
    deviceIdHash: DEVICE_ID_HASH,
    eventId: "evt-fp-e2e-1",
    fingerprintId: "fp-0123456789abcdef",
    observedType: "WORKSTATION",
    observedConfidence: 0.55,
    signalType: "UA",
    signalValue: "Mozilla/5.0 (Windows NT 10.0)",
    status: "OPEN",
    reviewedType: "",
    reviewedBy: "",
    reviewNote: "",
    createdAt: NOW,
    ...overrides,
  };
}

function fingerprintAccuracyFixture(overrides: Record<string, unknown> = {}) {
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

function complianceResult() {
  return {
    resultId: RESULT_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceIdHash: DEVICE_ID_HASH,
    verdict: "FAIL",
    riskLevel: "HIGH",
    riskScore: 6.5,
    ruleId: RULE_ID,
    ruleVersion: "1",
    matchedEvidence: ["未授权 USB 存储接入"],
    evaluatedAt: NOW,
    falsePositive: false,
  };
}

function falsePositiveReview() {
  return {
    reviewId: "fp-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    resultId: RESULT_ID,
    ruleId: RULE_ID,
    ruleVersion: "1",
    deviceIdHash: DEVICE_ID_HASH,
    category: "LIST",
    reason: "名单误命中供应商设备",
    listUnblockRequested: true,
    listId: "lst-e2e-001",
    entryId: LIST_ENTRY_ID,
    listUnblocked: true,
    listUnblockCount: 1,
    sampleId: "smp-e2e-001",
    improvementId: "imp-e2e-001",
    markedBy: "oidc-admin-001",
    markedAt: NOW,
  };
}

function falsePositiveSample() {
  return {
    sampleId: "smp-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    ruleId: RULE_ID,
    ruleVersion: "1",
    resultId: RESULT_ID,
    eventId: "evt-e2e-001",
    deviceIdHash: DEVICE_ID_HASH,
    expectedVerdict: "PASS",
    matchedEvidence: ["未授权 USB 存储接入"],
    source: "FALSE_POSITIVE",
    reason: "名单误命中供应商设备",
    createdBy: "oidc-admin-001",
    createdAt: NOW,
  };
}

function improvementItem() {
  return {
    improvementId: "imp-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    ruleId: RULE_ID,
    ruleVersion: "1",
    category: "LIST",
    status: "OPEN",
    summary: `规则 ${RULE_ID}@1 误报复核：名单误命中供应商设备`,
    sourceReviewId: "fp-e2e-001",
    createdBy: "oidc-admin-001",
    createdAt: NOW,
    updatedAt: NOW,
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
    requireApproval: true,
    approvalState: "APPROVED",
    requiredApprovals: 2,
    approvedBy: "reviewer-a,reviewer-b",
    approvalNote: "已完成双人复核",
    effectiveFrom: NOW,
    effectiveUntil: "2026-12-21T13:00:00Z",
    approvals: [
      {
        approver: "reviewer-a",
        decision: "APPROVED",
        note: "同意阻断",
        singleOperator: false,
        decidedAt: NOW,
      },
    ],
    createdAt: NOW,
    updatedAt: NOW,
  };
}

function pendingAction() {
  return {
    actionId: PENDING_ACTION_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceIdHash: DEVICE_ID_HASH,
    actionType: "QUARANTINE",
    target: "device",
    state: "CREATED",
    commandId: COMMAND_ID,
    ruleVersion: "1",
    rollbackState: null,
    requireApproval: true,
    approvalState: "PENDING",
    requiredApprovals: 2,
    approvalExpiresAt: "2026-12-21T12:30:00Z",
    approvals: [
      {
        approver: "reviewer-a",
        decision: "APPROVED",
        note: "等待第二人复核",
        singleOperator: false,
        decidedAt: NOW,
      },
    ],
    createdAt: NOW,
    updatedAt: NOW,
  };
}

function alert() {
  return {
    alertId: ALERT_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    source: "DELIVERY",
    kind: "NOTIFICATION_FAILED",
    level: "HIGH",
    state: "NEW",
    title: "通知渠道投递失败",
    message: "Webhook 投递连续失败 3 次后降级到本地日志通道",
    deviceIdHash: DEVICE_ID_HASH,
    ruleId: RULE_ID,
    commandId: COMMAND_ID,
    occurrences: 3,
    escalationCount: 0,
    firstSeenAt: NOW,
    lastSeenAt: NOW,
    createdAt: NOW,
    updatedAt: NOW,
    version: 1,
    events: [
      {
        eventId: "event-created-001",
        type: "CREATED",
        toState: "NEW",
        actor: "system",
        note: "通知投递失败降级",
        occurredAt: NOW,
        traceId: "trace-alert-001",
      },
      {
        eventId: "event-notification-001",
        type: "NOTIFICATION_FAILED",
        fromState: "NEW",
        toState: "NEW",
        actor: "system",
        note: "webhook 连续失败 3 次",
        occurredAt: NOW,
        traceId: "trace-alert-001",
      },
    ],
  };
}

function oidcSession(roles: string[] = ["OPERATOR"]) {
  return {
    userId: "oidc-operator-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    regions: [REGION_ID, "33333333-3333-4333-8333-333333333333"],
    roles,
    csrfToken: CSRF_TOKEN,
    mfaVerified: true,
    absoluteExpiresAt: "2026-12-21T20:00:00Z",
    idleExpiresAt: "2026-12-21T12:30:00Z",
  };
}

function accessOverviewFixture(regionId: string) {
  const viewerPermissions = [
    "device:read",
    "rule:read",
    "policy:read",
    "node:read",
    "tenant:read",
    "region:read",
    "config:read",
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
  const auditorPermissions = [...viewerPermissions, "audit:export", "report:export"];
  const adminPermissions = [
    ...new Set([
      ...operatorPermissions,
      ...auditorPermissions,
      "rule:write",
      "policy:write",
      "node:write",
      "tenant:write",
      "region:write",
      "config:write",
      "audit:archive",
      "audit:archive:delete",
      "auth:breakglass",
      "access:read",
      "model:write",
    ]),
  ];
  return {
    tenantId: TENANT_ID,
    regionId,
    userId: "oidc-admin-001",
    roles: ["ADMIN"],
    effectivePermissions: adminPermissions,
    roleMatrix: [
      { role: "VIEWER", permissions: viewerPermissions },
      { role: "OPERATOR", permissions: operatorPermissions },
      { role: "AUDITOR", permissions: auditorPermissions },
      { role: "ADMIN", permissions: adminPermissions },
    ],
    oidcEnabled: true,
    managementMode: "IDP_GROUP_MAPPING",
    identitySource: "OIDC",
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

function auditArchiveFixture(empty = false, overrides: Record<string, unknown> = {}) {
  if (empty) {
    return null;
  }
  return {
    archiveId: "arc-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    chainScope: `region:${REGION_ID}`,
    archiveDate: "2026-06-30",
    fromSeq: 1,
    toSeq: 100,
    recordCount: 100,
    prevHash: HASH,
    rootHash: HASH,
    objectKey: `audit-archive/${REGION_ID}/2026-06-30/arc-e2e-001.csv.gz`,
    objectChecksum: HASH,
    objectSize: 20480,
    format: "CSV_GZ",
    hotRetentionDays: 180,
    retentionYears: 3,
    deleteAfter: "2029-06-30T00:00:00Z",
    watermark: `TCGP-ARCHIVE|${REGION_ID}|2026-06-30`,
    archivedAt: NOW,
    deletedAt: null,
    deletionProofId: null,
    ...overrides,
  };
}

function auditArchiveVerifyFixture(empty = false) {
  return {
    valid: true,
    chain: {
      valid: true,
      chainScope: `region:${REGION_ID}`,
      length: empty ? 0 : 1,
      rootHash: HASH,
      problems: [],
    },
    archives: empty
      ? []
      : [
          {
            archiveId: "arc-e2e-001",
            objectKey: `audit-archive/${REGION_ID}/2026-06-30/arc-e2e-001.csv.gz`,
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
        chainLength: empty ? 0 : 1,
        rootHash: HASH,
        checksumValid: true,
        chainMatch: true,
        valid: true,
        problems: [],
      },
    ],
    deletionProofs: [],
    problems: [],
    checkedAt: NOW,
  };
}

function auditDeletionProofFixture(approvalId = "CHG-2026-031", purpose = "到期归档清理") {
  return {
    proofId: "proof-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    chainScope: `region:${REGION_ID}`,
    approvalId,
    purpose,
    actor: "oidc-admin-001",
    executedAt: NOW,
    deletedArchives: [
      {
        archiveId: "arc-e2e-001",
        fromSeq: 1,
        toSeq: 100,
        objectKey: `audit-archive/${REGION_ID}/2026-06-30/arc-e2e-001.csv.gz`,
        objectChecksum: HASH,
        deleteAfter: "2029-06-30T00:00:00Z",
        deletedAt: NOW,
      },
    ],
    hotPurge: {
      fromSeq: 1,
      toSeq: 100,
      deletedCount: 100,
      checkpointSeq: 100,
      checkpointHash: HASH,
    },
    anchorSnapshots: [{ anchorDate: "2026-12-24", chainLength: 1, rootHash: HASH }],
    objectKey: `audit-deletion-proof/${REGION_ID}/proof-e2e-001.json`,
    objectChecksum: HASH,
  };
}

function auditExportResult(approvalId: string, purpose: string) {
  const watermark = `TCGP-EXPORT|${TENANT_ID}|${REGION_ID}|oidc-admin-001|${purpose}|${NOW}`;
  const record = auditRecord();
  return {
    exportId: "export-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    chainRoots: [
      { source: "control-plane", chainScope: `region:${REGION_ID}`, length: 1, rootHash: HASH },
      { source: "data-plane", chainScope: `region:${REGION_ID}`, length: 1, rootHash: HASH },
    ],
    watermark,
    signatureAlgorithm: "hmac-sha256",
    signature: HASH,
    approvalId,
    purpose,
    exportedBy: "oidc-admin-001",
    exportedAt: NOW,
    records: [
      {
        id: record.id,
        chainScope: record.chainScope,
        seqNo: record.seqNo,
        actor: record.actor,
        action: record.action,
        resource: record.resource,
        beforeState: record.beforeState,
        afterState: record.afterState,
        decision: record.decision,
        reason: record.reason,
        requestId: record.requestId,
        userAgent: record.userAgent,
        at: record.at,
        prevHash: record.prevHash,
        hash: record.hash,
        watermark,
      },
    ],
  };
}

function deadLetterFixture(overrides: Record<string, unknown> = {}) {
  return {
    eventId: "evt-dlq-e2e-001",
    sourceId: "src-http-1",
    sourceType: "HTTP_PULL",
    protocol: "HTTP_PULL",
    reason: "schema validation failed",
    truncated: false,
    failedAt: NOW,
    replayState: "PENDING",
    replayAttempts: 0,
    ...overrides,
  };
}

function ruleSampleFixture(overrides: Record<string, unknown> = {}) {
  return {
    resultId: "res-sample-e2e-001",
    eventId: "evt-sample-e2e-001",
    ruleId: RULE_ID,
    ruleVersion: "1",
    verdict: "FAIL",
    riskLevel: "HIGH",
    matchedEvidence: ["device.type=storage"],
    deviceIdHash: DEVICE_ID_HASH,
    evaluatedAt: NOW,
    ...overrides,
  };
}

function ruleRelease() {
  return {
    releaseId: "release-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    ruleId: RULE_ID,
    ruleVersion: 1,
    desiredVersion: 1,
    checksum: HASH,
    contentFingerprint: HASH,
    status: "ACTIVE",
    requiresApproval: true,
    submittedBy: "publisher-e2e",
    approvedBy: "admin-e2e",
    rolloutMode: "FULL",
    canaryPercent: null,
    effectiveFrom: null,
    effectiveUntil: null,
    createdAt: NOW,
    updatedAt: NOW,
    dsl: { id: RULE_ID, version: 1 },
  };
}

function ruleApprovalFixture(releaseId: string) {
  return {
    approvalRecordId: "approval-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    releaseId,
    ruleId: RULE_ID,
    decision: "APPROVED",
    approver: "admin-e2e",
    approvalId: "CHG-2026-001",
    comment: "已复核影响面与回滚方案",
    decidedAt: NOW,
  };
}

const POLICY_ID = "pol-e2e-001";

function regionGovernanceFixture(overrides: Record<string, unknown> = {}) {
  return {
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    name: "上海园区",
    timezone: "Asia/Shanghai",
    dataRetentionDays: 365,
    crossBorderPolicy: "DENY",
    status: "ACTIVE",
    createdBy: "oidc-admin-001",
    updatedBy: "oidc-admin-001",
    createdAt: NOW,
    updatedAt: NOW,
    version: 1,
    ...overrides,
  };
}

function datasourceFixture(overrides: Record<string, unknown> = {}) {
  return {
    datasourceId: "ds-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    name: "边界 HTTP 拉取",
    protocol: "HTTP_PULL",
    mode: "PULL",
    endpoint: "https://ingest.example.test/events",
    sourceId: "src-http-1",
    description: "E2E 演示数据源",
    ratePerSecond: 100,
    burst: 200,
    maxInFlight: 16,
    config: { format: "json" },
    enabled: true,
    createdBy: "oidc-operator-001",
    updatedBy: "oidc-operator-001",
    createdAt: NOW,
    updatedAt: NOW,
    version: 1,
    ...overrides,
  };
}

function collectionTaskFixture(overrides: Record<string, unknown> = {}) {
  return {
    taskId: "task-e2e-001",
    datasourceId: "ds-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    name: "每五分钟拉取",
    enabled: true,
    cron: "*/5 * * * *",
    timezone: "Asia/Shanghai",
    batchParams: { limit: "100" },
    nextRunAt: NOW,
    lastRunAt: null,
    lastStatus: "",
    createdBy: "oidc-operator-001",
    updatedBy: "oidc-operator-001",
    createdAt: NOW,
    updatedAt: NOW,
    version: 1,
    ...overrides,
  };
}

function taskRunFixture(overrides: Record<string, unknown> = {}) {
  return {
    runId: "run-e2e-001",
    taskId: "task-e2e-001",
    datasourceId: "ds-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    trigger: "MANUAL",
    status: "FAILED",
    attempt: 1,
    startedAt: NOW,
    finishedAt: NOW,
    durationMs: 12,
    eventsIngested: 0,
    summary: "拉取失败（上游非 2xx）",
    errorCode: "INGEST_PULL_HTTP_ERROR",
    errorMessage: "上游返回 HTTP 500",
    actor: "oidc-operator-001",
    ...overrides,
  };
}

function configVersionFixture(overrides: Record<string, unknown> = {}) {
  return {
    configId: "cfg-e2e-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    type: "INGESTION",
    scope: `region:${REGION_ID}`,
    version: 1,
    checksum: HASH,
    contentRef: "config://cfg-e2e-001/v1",
    content: { batchSize: 100, format: "json" },
    rolloutMode: "FULL",
    canaryPercent: null,
    effectiveFrom: null,
    effectiveUntil: null,
    status: "DRAFT",
    createdBy: "oidc-admin-001",
    publishedBy: null,
    publishedAt: null,
    createdAt: NOW,
    updatedAt: NOW,
    ...overrides,
  };
}

function portalConfigFixture(overrides: Record<string, unknown> = {}) {
  return {
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    brandName: "终端合规治理平台",
    logoText: "TCGP",
    themePrimaryColor: "#1f5eff",
    themeHeaderBg: "#0b1b3a",
    themeSiderBg: "#0b1b3a",
    defaultLocale: "zh-CN",
    timezone: "Asia/Shanghai",
    copy: {},
    version: 0,
    updatedBy: null,
    updatedAt: null,
    ...overrides,
  };
}

function tenantGovernanceFixture(overrides: Record<string, unknown> = {}) {
  return {
    tenantId: TENANT_ID,
    name: "华东制造集团",
    status: "ACTIVE",
    regions: [regionGovernanceFixture()],
    createdBy: "oidc-admin-001",
    updatedBy: "oidc-admin-001",
    createdAt: NOW,
    updatedAt: NOW,
    version: 1,
    ...overrides,
  };
}

function policyRecord(overrides: Record<string, unknown> = {}) {
  return {
    policyId: POLICY_ID,
    tenantId: TENANT_ID,
    name: "办公区 USB 隔离策略",
    description: "办公区 USB 违规接入统一隔离",
    priority: 10,
    actionType: "QUARANTINE",
    actionTarget: "vlan-999",
    requireApproval: false,
    matchRuleIds: [RULE_ID],
    matchRiskLevels: ["HIGH"],
    status: "ACTIVE",
    bindings: [
      {
        regionId: REGION_ID,
        deviceGroup: "*",
        effectiveFrom: null,
        effectiveUntil: null,
      },
    ],
    createdBy: "oidc-admin-001",
    updatedBy: "oidc-admin-001",
    createdAt: NOW,
    updatedAt: NOW,
    version: 2,
    rolloutMode: "FULL",
    canaryPercent: null,
    ...overrides,
  };
}

const LIST_ID = "lst-e2e-001";
const LIST_ENTRY_ID = "ent-e2e-001";

function listRecord(overrides: Record<string, unknown> = {}) {
  return {
    listId: LIST_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    name: "未授权 USB 设备名单",
    matchType: "EXACT",
    targetRegions: [REGION_ID],
    state: "ACTIVE",
    source: "MANUAL",
    description: "E2E 演示名单（仅展示脱敏占位与 HMAC）",
    effectiveFrom: NOW,
    effectiveUntil: "2026-12-25T00:00:00Z",
    expireAt: null,
    version: 2,
    currentDekVersion: 1,
    createdBy: "operator-e2e",
    updatedBy: "operator-e2e",
    createdAt: NOW,
    updatedAt: NOW,
    ...overrides,
  };
}

function listEntry() {
  return {
    entryId: LIST_ENTRY_ID,
    listId: LIST_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    matchType: "EXACT",
    valueMasked: "已脱敏占位",
    valueHmac: HASH,
    source: "IMPORT",
    state: "ACTIVE",
    reason: "E2E 导入",
    expireAt: null,
    effectiveFrom: NOW,
    effectiveUntil: "2026-12-25T00:00:00Z",
    listVersion: 2,
    dekVersion: 1,
    createdAt: NOW,
    updatedAt: NOW,
    expiredAt: null,
  };
}

function federationAggregate(regionId: string) {
  return {
    tenantId: TENANT_ID,
    regionId,
    total: 10,
    pass: 4,
    fail: 5,
    unknown: 1,
    byRiskLevel: [
      { riskLevel: "HIGH", count: 3 },
      { riskLevel: "CRITICAL", count: 2 },
    ],
    byRule: [{ ruleId: RULE_ID, ruleVersion: "1", count: 5, failCount: 5 }],
  };
}

function autonomyReport(state: "ONLINE" | "OFFLINE" | "OUT_OF_SYNC", empty = false) {
  if (state === "ONLINE") {
    return {
      tenantId: TENANT_ID,
      regionId: REGION_ID,
      state: "ONLINE",
      desiredVersion: 7,
      actualVersion: 7,
      cachedVersion: 7,
      inSync: true,
      diffs: [],
      consecutiveFailures: 0,
      offlineSince: null,
      offlineDuration: 0,
      reconciledAt: NOW,
      alertRaised: false,
    };
  }
  return {
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    state:
      state === "OFFLINE" ? "OFFLINE" : empty ? "ONLINE" : "OUT_OF_SYNC",
    desiredVersion: empty ? 7 : 7,
    actualVersion: empty ? 7 : 6,
    cachedVersion: empty ? 7 : 6,
    inSync: empty,
    diffs: empty
      ? []
      : [
          {
            ruleId: "R-MISSING-1",
            kind: "MISSING",
            desiredVersion: 7,
            desiredChecksum: "c".repeat(64),
            requiresManualConfirm: false,
          },
          {
            ruleId: "R-CONFLICT-1",
            kind: "CONFLICT",
            desiredVersion: 7,
            desiredChecksum: "d".repeat(64),
            actualVersion: 8,
            actualChecksum: "e".repeat(64),
            requiresManualConfirm: true,
          },
        ],
    consecutiveFailures: empty ? 0 : 3,
    offlineSince: empty ? null : "2026-12-21T11:00:00Z",
    offlineDuration: empty ? 0 : 3_600_000_000_000,
    reconciledAt: NOW,
    alertRaised: !empty,
  };
}

function autonomyStatus(empty = false) {
  const report = autonomyReport(empty ? "ONLINE" : "OUT_OF_SYNC", empty);
  return {
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    state: report.state,
    report,
    cachedVersion: report.cachedVersion,
    pendingConflicts: empty
      ? []
      : [
          {
            diff: {
              ruleId: "R-CONFLICT-1",
              kind: "CONFLICT",
              desiredVersion: 7,
              actualVersion: 8,
              requiresManualConfirm: true,
            },
            status: "PENDING",
          },
        ],
    bufferedEvents: empty ? 0 : 3,
  };
}

function emergencyStopStatus(enabled = false) {
  const item = {
    stopId: "stop-e2e-001",
    scope: "REGION",
    regionId: REGION_ID,
    deviceGroup: "",
    enabled,
    reason: "E2E 急停演练",
    approvalId: "CHG-2026-E2E",
    approvedBy: "reviewer-e2e",
    actor: "oidc-admin-001",
    createdAt: NOW,
    updatedAt: NOW,
    version: 1,
  };
  return {
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    items: [item],
    effective: {
      tenantId: TENANT_ID,
      regionId: REGION_ID,
      stopped: enabled,
      global: false,
      region: enabled,
      deviceGroups: [],
      updatedAt: enabled ? NOW : null,
    },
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


function reportMetricsFixture(empty = false) {
  if (empty) {
    return {
      totalDevices: 0,
      evaluatedDevices: 0,
      coverageRate: 0,
      complianceTotal: 0,
      pass: 0,
      fail: 0,
      unknown: 0,
      complianceRate: 0,
      actionTotal: 0,
      effective: 0,
      failed: 0,
      rolledBack: 0,
      otherActions: 0,
      enforcementRate: 0,
      falsePositiveRate: 0,
      alertTotal: 0,
      alertOpen: 0,
      alertResolved: 0,
      alertClosed: 0,
    };
  }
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

function reportRulesFixture() {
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

function complianceReportFixture(
  regionId: string,
  page: number,
  pageSize: number,
  timezone: string,
  empty = false,
) {
  const rules = empty ? [] : reportRulesFixture();
  return {
    tenantId: TENANT_ID,
    regionId,
    from: "2026-12-20T12:00:00Z",
    to: NOW,
    fromLocal: "2026-12-20 20:00:00 +08:00",
    toLocal: "2026-12-21 20:00:00 +08:00",
    timezone,
    generatedAt: NOW,
    metricDefinitions: {
      complianceRate: "PASS / 检测结果总数（PASS+FAIL+UNKNOWN）",
      coverageRate: "窗口内有检测结果的设备数 / 区域内未删除设备总数",
      enforcementRate: "EFFECTIVE / (EFFECTIVE+FAILED+ROLLED_BACK)",
      falsePositiveRate: "被独立标记为误报的 FAIL 结果数 / FAIL 结果总数（false_positive=true 且原 verdict=FAIL）",
    },
    summary: reportMetricsFixture(empty),
    byRule: rules.slice((page - 1) * pageSize, page * pageSize),
    page,
    pageSize,
    total: rules.length,
  };
}

function modelVersionFixture(overrides: Record<string, unknown> = {}) {
  return {
    id: "10000000-0000-4000-8000-000000000002",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    name: "behavior-baseline",
    version: 2,
    groupKey: "group-a",
    featureVersion: "features-v1",
    trainingRange: { from: "2026-11-01T00:00:00Z", to: "2026-12-01T00:00:00Z" },
    metrics: { precision: 0.92, recall: 0.88 },
    checksum: HASH,
    signature: "sig-model",
    owner: "team-ml",
    status: "PRODUCTION",
    modelCard: { algorithm: "autoencoder" },
    createdBy: "oidc-admin-001",
    createdAt: NOW,
    updatedAt: NOW,
    ...overrides,
  };
}

function defaultModelVersions() {
  return [
    modelVersionFixture({
      id: "10000000-0000-4000-8000-000000000003",
      version: 3,
      status: "CANARY",
    }),
    modelVersionFixture(),
    modelVersionFixture({
      id: "10000000-0000-4000-8000-000000000001",
      version: 1,
      status: "RETIRED",
    }),
  ];
}

function modelRoutingFixture(overrides: Record<string, unknown> = {}) {
  return {
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    name: "behavior-baseline",
    productionVersion: 2,
    previousProductionVersion: 1,
    canaryVersion: 3,
    canaryDeviceGroups: ["group-a"],
    canaryPercent: 10,
    updatedBy: "oidc-admin-001",
    updatedAt: NOW,
    ...overrides,
  };
}

function modelSummaryFixture(overrides: Record<string, unknown> = {}) {
  return {
    name: "behavior-baseline",
    productionVersion: 2,
    previousProductionVersion: 1,
    canaryVersion: 3,
    canaryDeviceGroups: ["group-a"],
    canaryPercent: 10,
    versionCount: 3,
    updatedAt: NOW,
    ...overrides,
  };
}

function modelDriftRecordFixture(overrides: Record<string, unknown> = {}) {
  return {
    id: "20000000-0000-4000-8000-000000000001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    name: "behavior-baseline",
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
    actor: "oidc-admin-001",
    recordedAt: NOW,
    createdAt: NOW,
    ...overrides,
  };
}

function modelDetailFixture(overrides: Record<string, unknown> = {}) {
  return {
    name: "behavior-baseline",
    routing: modelRoutingFixture(),
    versions: defaultModelVersions(),
    driftRecords: [modelDriftRecordFixture()],
    ...overrides,
  };
}

function reportSubscriptionFixture(regionId: string, overrides: Record<string, unknown> = {}) {
  return {
    subscriptionId: "sub-e2e-001",
    tenantId: TENANT_ID,
    regionId,
    name: "每日合规日报",
    schedule: "DAILY",
    timezone: "Asia/Shanghai",
    ruleId: null,
    channel: "LOG",
    target: null,
    enabled: true,
    createdBy: "oidc-admin-001",
    updatedBy: "oidc-admin-001",
    createdAt: NOW,
    updatedAt: NOW,
    nextRunAt: "2026-12-22T16:00:00Z",
    lastRunAt: null,
    lastRunStatus: null,
    version: 1,
    ...overrides,
  };
}

function reportSubscriptionRunFixture(regionId: string, subscriptionId: string) {
  return {
    runId: "run-e2e-001",
    subscriptionId,
    tenantId: TENANT_ID,
    regionId,
    trigger: "MANUAL",
    status: "SUCCEEDED",
    attempt: 1,
    maxAttempts: 3,
    nextAttemptAt: null,
    from: "2026-12-20T12:00:00Z",
    to: NOW,
    timezone: "Asia/Shanghai",
    capturedAt: NOW,
    completedAt: NOW,
    lastError: null,
    summary: reportMetricsFixture(),
    createdBy: "oidc-admin-001",
    createdAt: NOW,
    updatedAt: NOW,
  };
}

function successBody(path: string, url: URL, empty: boolean, auditRecorded: boolean): unknown {
  if (path === "/api/v1/devices") return pageBody(empty ? [] : [device()]);
  if (path === "/api/v1/compliance-results") {
    return pageBody(empty ? [] : [complianceResult()]);
  }
  if (path === "/api/v1/false-positives") {
    return pageBody(empty ? [] : [falsePositiveReview()]);
  }
  if (path === "/api/v1/false-positive-samples") {
    return pageBody(empty ? [] : [falsePositiveSample()]);
  }
  if (path === "/api/v1/improvement-items") {
    return pageBody(empty ? [] : [improvementItem()]);
  }
  if (path === "/api/v1/actions") return pageBody(empty ? [] : [action(), pendingAction()]);
  if (path === "/api/v1/alerts") return pageBody(empty ? [] : [alert()]);
  if (path === "/api/v1/alert-maintenance-windows") return { items: [], total: 0 };
  if (path === "/api/v1/alert-suppression-rules") return { items: [], total: 0 };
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
  if (path === "/api/v1/audit:archives") {
    const archive = auditArchiveFixture(empty);
    return { items: archive ? [archive] : [] };
  }
  if (path === "/api/v1/audit:archives:verify") {
    return auditArchiveVerifyFixture(empty);
  }
  if (path === "/api/v1/audit:deletion-proofs") {
    return { items: empty ? [] : [auditDeletionProofFixture()] };
  }
  if (path === "/api/v1/audit:region-anchors") {
    return {
      tenantId: TENANT_ID,
      regionId: REGION_ID,
      chainScope: `region:${REGION_ID}`,
      valid: true,
      problems: [],
      latestAnchorDate: "2026-12-24",
      latestRootHash: HASH,
      latestChainLength: empty ? 0 : 1,
      anchors: empty
        ? []
        : [
            {
              tenantId: TENANT_ID,
              regionId: REGION_ID,
              chainScope: `region:${REGION_ID}`,
              anchorDate: "2026-12-24",
              chainLength: 1,
              rootHash: HASH,
              objectKey: `audit-anchor/anchors/${TENANT_ID}/${REGION_ID}/2026-12-24.json`,
              objectChecksum: HASH,
              previousAnchorDate: null,
              previousRootHash: null,
              anchoredAt: NOW,
            },
          ],
      checkedAt: NOW,
    };
  }
  if (path === "/api/v1/rules:releases") return empty ? [] : [ruleRelease()];
  if (path === "/api/v1/policies") return pageBody(empty ? [] : [policyRecord()]);
  if (path === "/api/v1/configs") {
    return pageBody(empty ? [] : [configVersionFixture()]);
  }
  const deviceMergesPathSuccess = path.match(/^\/api\/v1\/devices\/[0-9a-f]{64}\/merges$/);
  if (deviceMergesPathSuccess) {
    return { items: empty ? [] : [deviceMergeFixture()] };
  }
  if (path === "/api/v1/datasources") {
    return pageBody(empty ? [] : [datasourceFixture()]);
  }
  const datasourceTasksPath = path.match(/^\/api\/v1\/datasources\/([^/]+)\/tasks$/);
  if (datasourceTasksPath) {
    const datasourceId = decodeURIComponent(datasourceTasksPath[1]);
    return pageBody(empty ? [] : [collectionTaskFixture({ datasourceId })]);
  }
  const taskRunsPath = path.match(/^\/api\/v1\/tasks\/([^/]+)\/runs$/);
  if (taskRunsPath) {
    const taskId = decodeURIComponent(taskRunsPath[1]);
    return pageBody(empty ? [] : [taskRunFixture({ taskId })]);
  }
  if (path === "/api/v1/tenants") {
    return {
      items: empty ? [] : [tenantGovernanceFixture()],
      page: 1,
      pageSize: 20,
      total: empty ? 0 : 1,
    };
  }
  if (path.startsWith("/api/v1/regions/") && !path.includes("/autonomy/")) {
    return regionGovernanceFixture();
  }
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
  if (path === "/api/v1/control/emergency-stop") return emergencyStopStatus(false);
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

async function fulfill(
  route: Route,
  status: number,
  body: unknown,
  headers: Record<string, string> = {},
) {
  await route.fulfill({
    status,
    contentType: "application/json",
    headers,
    body: JSON.stringify(body),
  });
}

function apiErrorBody(code: string, message: string, reason: string) {
  return {
    code,
    message,
    details: [{ field: "reason", reason }],
    traceId: `trace-${code.toLowerCase()}`,
    retryable: false,
  };
}

function mutationError(mode: MutationMode) {
  if (mode === "conflict") {
    return {
      status: 409,
      body: {
        code: "CONFLICT_409",
        message: "状态冲突或非法迁移",
        details: [{ field: "state", reason: "非法迁移或已被其他操作人处理" }],
        traceId: "trace-conflict-409",
        retryable: false,
      },
    };
  }
  if (mode === "forbidden") {
    return {
      status: 403,
      body: apiErrorBody("AUTHZ_403", "无权限或越域", "缺少写权限或 CSRF 校验失败"),
    };
  }
  if (mode === "validation") {
    return {
      status: 422,
      body: {
        code: "VAL_422",
        message: "请求参数或正文校验失败",
        details: [{ field: "note", reason: "note 不能为空" }],
        traceId: "trace-val-422",
        retryable: false,
      },
    };
  }
  return null;
}

export async function mockPortalApi(page: Page, options: MockOptions = {}) {
  const mode = options.mode ?? "success";
  const authMode = options.authMode ?? "dev";
  const mutationMode = options.mutationMode ?? "success";
  const portalConfigs = new Map<string, Record<string, unknown>>();
  const modelState = {
    name: "behavior-baseline",
    productionVersion: 2 as number | null,
    previousProductionVersion: 1 as number | null,
    canaryVersion: 3 as number | null,
    canaryDeviceGroups: ["group-a"] as string[],
    canaryPercent: 10 as number | null,
    versions: defaultModelVersions(),
    driftRecords: [modelDriftRecordFixture()],
  };
  const currentModelDetail = () =>
    modelDetailFixture({
      name: modelState.name,
      routing: modelRoutingFixture({
        name: modelState.name,
        productionVersion: modelState.productionVersion,
        previousProductionVersion: modelState.previousProductionVersion,
        canaryVersion: modelState.canaryVersion,
        canaryDeviceGroups: modelState.canaryDeviceGroups,
        canaryPercent: modelState.canaryPercent,
        updatedAt: NOW,
      }),
      versions: modelState.versions,
      driftRecords: modelState.driftRecords,
    });
  let openGate: () => void = () => undefined;
  const gate = new Promise<void>((resolve) => {
    openGate = () => resolve();
  });

  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname;
    const method = request.method();
    const headers = request.headers();
    options.onRequest?.(path, headers["x-roles"], headers, method);

    const shellEndpoint =
      ["/api/v1/auth/session", "/api/v1/auth/login", "/api/v1/auth/callback", "/api/v1/auth/refresh", "/api/v1/auth/logout"].includes(path) ||
      path === "/api/v1/portal/config" ||
      path === "/api/v1/portal/config:reset" ||
      path === "/api/v1/bff/events" ||
      path === "/api/v1/portal/config:versions";
    if (!shellEndpoint) {
      if (mode === "loading") await gate;
      if (mode === "forbidden") {
        await fulfill(route, 403, { message: "forbidden by HTTP fixture" });
        return;
      }
      if (mode === "timeout") {
        await fulfill(route, 504, { message: "timeout by HTTP fixture" });
        return;
      }
    }

    if (path === "/api/v1/configs" && method === "GET") {
      await fulfill(
        route,
        200,
        mode === "empty"
          ? { items: [], page: 1, pageSize: 100, total: 0 }
          : {
              items: [configVersionFixture()],
              page: 1,
              pageSize: 100,
              total: 1,
              ...(mode === "partial" ? { partial: true, failedRegions: ["edge-region-2"] } : {}),
            },
      );
      return;
    }
    if (path === "/api/v1/configs" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      await fulfill(
        route,
        201,
        configVersionFixture({
          configId: "cfg-e2e-new",
          type: String(body.type ?? "INGESTION").toUpperCase(),
          scope: String(body.scope ?? `region:${REGION_ID}`),
          version: 2,
          contentRef: "config://cfg-e2e-new/v2",
          content: body.content ?? {},
          rolloutMode: String(body.rolloutMode ?? "FULL"),
          canaryPercent: body.canaryPercent ?? null,
          effectiveFrom: body.effectiveFrom ?? null,
          effectiveUntil: body.effectiveUntil ?? null,
          status: "DRAFT",
        }),
      );
      return;
    }
    const configPublishPath = path.match(/^\/api\/v1\/configs\/([^/]+):publish$/);
    if (configPublishPath && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      await fulfill(
        route,
        200,
        configVersionFixture({
          configId: decodeURIComponent(configPublishPath[1]),
          status: "PUBLISHED",
          publishedBy: "oidc-admin-001",
          publishedAt: NOW,
        }),
      );
      return;
    }
    if (path === "/api/v1/datasources" && method === "GET") {
      await fulfill(
        route,
        200,
        mode === "empty"
          ? { items: [], page: 1, pageSize: 50, total: 0 }
          : {
              items: [datasourceFixture()],
              page: 1,
              pageSize: 50,
              total: 1,
              ...(mode === "partial" ? { partial: true, failedRegions: ["edge-region-2"] } : {}),
            },
      );
      return;
    }
    if (path === "/api/v1/datasources" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      await fulfill(
        route,
        201,
        datasourceFixture({
          datasourceId: "ds-e2e-new",
          name: String(body.name ?? "新数据源"),
          protocol: String(body.protocol ?? "SYSLOG"),
          mode: String(body.mode ?? "PUSH"),
          endpoint: String(body.endpoint ?? ""),
          sourceId: String(body.sourceId ?? "ds-e2e-new"),
          description: String(body.description ?? ""),
          ratePerSecond: Number(body.ratePerSecond ?? 1000),
          burst: Number(body.burst ?? 1000),
          maxInFlight: Number(body.maxInFlight ?? 256),
          config: body.config ?? {},
        }),
      );
      return;
    }
    const datasourceTestPath = path.match(/^\/api\/v1\/datasources\/([^/]+)\/test$/);
    if (datasourceTestPath && method === "POST") {
      await fulfill(route, 200, {
        datasourceId: decodeURIComponent(datasourceTestPath[1]),
        protocol: "HTTP_PULL",
        mode: "PULL",
        reachable: true,
        statusCode: 200,
        latencyMs: 12,
        message: "连通性测试通过",
        testedAt: NOW,
      });
      return;
    }
    const datasourceTasksPath = path.match(/^\/api\/v1\/datasources\/([^/]+)\/tasks$/);
    if (datasourceTasksPath && method === "GET") {
      const datasourceId = decodeURIComponent(datasourceTasksPath[1]);
      await fulfill(route, 200, {
        items: mode === "empty" ? [] : [collectionTaskFixture({ datasourceId })],
        page: 1,
        pageSize: 50,
        total: mode === "empty" ? 0 : 1,
      });
      return;
    }
    if (datasourceTasksPath && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const datasourceId = decodeURIComponent(datasourceTasksPath[1]);
      await fulfill(
        route,
        201,
        collectionTaskFixture({
          datasourceId,
          taskId: "task-e2e-new",
          name: String(body.name ?? "新任务"),
          cron: String(body.cron ?? "*/5 * * * *"),
          timezone: String(body.timezone ?? "UTC"),
          batchParams: body.batchParams ?? {},
        }),
      );
      return;
    }
    const taskRunPath = path.match(/^\/api\/v1\/tasks\/([^/]+):run$/);
    if (taskRunPath && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      await fulfill(
        route,
        200,
        taskRunFixture({
          taskId: decodeURIComponent(taskRunPath[1]),
          status: "SUCCEEDED",
          eventsIngested: 5,
          summary: "拉取成功，解析 5 条记录",
          errorCode: undefined,
          errorMessage: undefined,
        }),
      );
      return;
    }
    const taskRunsPath = path.match(/^\/api\/v1\/tasks\/([^/]+)\/runs$/);
    if (taskRunsPath && method === "GET") {
      const taskId = decodeURIComponent(taskRunsPath[1]);
      await fulfill(route, 200, {
        items: mode === "empty" ? [] : [taskRunFixture({ taskId })],
        page: 1,
        pageSize: 50,
        total: mode === "empty" ? 0 : 1,
      });
      return;
    }
    const taskRetryPath = path.match(/^\/api\/v1\/tasks\/([^/]+)\/runs\/([^/]+):retry$/);
    if (taskRetryPath && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      await fulfill(
        route,
        200,
        taskRunFixture({
          taskId: decodeURIComponent(taskRetryPath[1]),
          runId: "run-e2e-retried",
          trigger: "RETRY",
          status: "SUCCEEDED",
          attempt: 2,
          retryOf: decodeURIComponent(taskRetryPath[2]),
          eventsIngested: 3,
          summary: "重试拉取成功，解析 3 条记录",
          errorCode: undefined,
          errorMessage: undefined,
        }),
      );
      return;
    }
    if (path === "/api/v1/tenants" && method === "GET") {
      await fulfill(
        route,
        200,
        mode === "empty"
          ? { items: [], page: 1, pageSize: 20, total: 0 }
          : {
              items: [tenantGovernanceFixture()],
              page: 1,
              pageSize: 20,
              total: 1,
              ...(mode === "partial" ? { partial: true, failedRegions: ["edge-region-2"] } : {}),
            },
      );
      return;
    }
    if (path === "/api/v1/tenants" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const region = regionGovernanceFixture({
        name: String(body.regionName ?? body.name ?? "上海园区"),
        timezone: String(body.timezone ?? "UTC"),
        dataRetentionDays: Number(body.dataRetentionDays ?? 365),
        crossBorderPolicy: String(body.crossBorderPolicy ?? "DENY"),
      });
      await fulfill(route, 201, tenantGovernanceFixture({ name: String(body.name ?? "租户"), regions: [region] }));
      return;
    }
    if (/^\/api\/v1\/regions\/[^/]+$/.test(path) && method === "PATCH") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const base = regionGovernanceFixture();
      await fulfill(route, 200, {
        ...base,
        name: String(body.name ?? base.name),
        timezone: String(body.timezone ?? base.timezone),
        dataRetentionDays: Number(body.dataRetentionDays ?? base.dataRetentionDays),
        crossBorderPolicy: String(body.crossBorderPolicy ?? base.crossBorderPolicy),
        status: String(body.status ?? base.status),
        updatedBy: "oidc-admin-001",
        version: base.version + 1,
      });
      return;
    }
    if (/^\/api\/v1\/regions\/[^/]+$/.test(path) && method === "GET") {
      await fulfill(route, 200, regionGovernanceFixture());
      return;
    }

    if (path === "/api/v1/control/emergency-stop") {
      if (method === "GET") {
        await fulfill(route, 200, emergencyStopStatus(false));
        return;
      }
      if (method === "POST") {
        const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
        const enabled = Boolean(body.enabled);
        const status = emergencyStopStatus(enabled);
        status.items[0].scope = String(body.scope ?? "REGION");
        status.items[0].deviceGroup = String(body.deviceGroup ?? "");
        status.items[0].reason = String(body.reason ?? "");
        status.items[0].approvalId = String(body.approvalId ?? "");
        status.items[0].approvedBy = String(body.secondApprover ?? "");
        status.effective.global = enabled && body.scope === "GLOBAL";
        status.effective.region = enabled && body.scope === "REGION";
        status.effective.deviceGroups =
          enabled && body.scope === "DEVICE_GROUP" && body.deviceGroup
            ? [String(body.deviceGroup)]
            : [];
        await fulfill(route, 200, status);
        return;
      }
    }

    if (path.startsWith("/api/v1/auth/")) {
      if (path === "/api/v1/auth/session" && method === "GET") {
        if (authMode === "oidc") {
          await fulfill(route, 200, oidcSession(options.oidcRoles));
          return;
        }
        if (authMode === "unauthorized") {
          await fulfill(route, 401, apiErrorBody("AUTH_401", "未通过认证", "session_expired"));
          return;
        }
        if (authMode === "disabled") {
          await fulfill(route, 503, apiErrorBody("DEP_503", "OIDC 认证未启用", "oidc_disabled"));
          return;
        }
        if (authMode === "unavailable") {
          await fulfill(route, 503, apiErrorBody("DEP_503", "IdP 暂时不可用", "idp_unavailable"));
          return;
        }
        if (authMode === "timeout") {
          await fulfill(route, 504, { code: "TIMEOUT_504", message: "会话查询超时", details: [] });
          return;
        }
        if (authMode === "error") {
          await fulfill(route, 500, apiErrorBody("INTERNAL_500", "服务内部错误", "internal_error"));
          return;
        }
        await fulfill(route, 503, apiErrorBody("DEP_503", "OIDC 认证未启用", "oidc_disabled"));
        return;
      }
      if (path === "/api/v1/auth/access" && method === "GET") {
        const roles = (headers["x-roles"] ?? options.oidcRoles?.join(",") ?? "")
          .toUpperCase()
          .split(",")
          .map((item) => item.trim());
        if (!roles.includes("ADMIN")) {
          await fulfill(route, 403, apiErrorBody("AUTHZ_403", "无权限访问用户与权限管理", "access"));
          return;
        }
        await fulfill(route, 200, {
          ...accessOverviewFixture(headers["x-region-id"] ?? REGION_ID),
          ...(mode === "empty" ? { roleMatrix: [], groupMappings: [] } : {}),
          ...(mode === "partial" ? { partial: true, failedRegions: ["edge-region-2"] } : {}),
        });
        return;
      }
      if (path === "/api/v1/auth/refresh" && method === "POST") {
        await fulfill(route, 200, oidcSession(options.oidcRoles));
        return;
      }
      if (path === "/api/v1/auth/logout" && method === "POST") {
        await fulfill(route, 200, { logoutUrl: null, postLogoutRedirect: "/" });
        return;
      }
      if (path === "/api/v1/auth/login" && method === "GET") {
        await route.fulfill({
          status: 302,
          headers: {
            Location: "https://idp.example.test/authorize?state=state-e2e",
            "Set-Cookie": "TCGP_AUTH_TX=tx-e2e; Path=/api/v1/auth; HttpOnly",
          },
          body: "",
        });
        return;
      }
      await fulfill(route, 404, apiErrorBody("RES_404", "认证端点不存在", "not_found"));
      return;
    }

    if (path === "/api/v1/bff/events" && method === "GET") {
      // 模拟保持打开的 SSE 连接，避免测试期间触发无意义断线重连与轮询降级。
      await new Promise<void>((resolve) => {
        if (page.isClosed()) {
          resolve();
          return;
        }
        page.once("close", () => resolve());
      });
      try {
        await route.abort();
      } catch {
        // 页面已关闭时路由可能已被销毁
      }
      return;
    }

    const portalTenantId = headers["x-tenant-id"] ?? TENANT_ID;
    const portalRegionId = headers["x-region-id"] ?? REGION_ID;
    const portalKey = `${portalTenantId}:${portalRegionId}`;
    const currentPortalConfig = () => {
      let config = portalConfigs.get(portalKey);
      if (!config) {
        config = portalConfigFixture({ tenantId: portalTenantId, regionId: portalRegionId });
        portalConfigs.set(portalKey, config);
      }
      return config;
    };

    if (path === "/api/v1/portal/config" && method === "GET") {
      await fulfill(route, 200, currentPortalConfig());
      return;
    }
    if (path === "/api/v1/portal/config" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const colorPattern = /^#[0-9a-fA-F]{6}$/;
      const colors = [body.themePrimaryColor, body.themeHeaderBg, body.themeSiderBg].map((value) =>
        String(value ?? ""),
      );
      if (
        !String(body.brandName ?? "").trim() ||
        colors.some((value) => !colorPattern.test(value)) ||
        (body.defaultLocale !== "zh-CN" && body.defaultLocale !== "en-US")
      ) {
        await fulfill(route, 422, apiErrorBody("VAL_422", "请求参数或正文校验失败", "portal_config"));
        return;
      }
      const current = currentPortalConfig();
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
        version: Number(current.version ?? 0) + 1,
        updatedBy: "oidc-admin-001",
        updatedAt: NOW,
      };
      portalConfigs.set(portalKey, saved);
      await fulfill(route, 200, saved);
      return;
    }
    if (path === "/api/v1/portal/config:reset" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const current = currentPortalConfig();
      const reset = portalConfigFixture({
        tenantId: portalTenantId,
        regionId: portalRegionId,
        version: Number(current.version ?? 0) + 1,
        updatedBy: "oidc-admin-001",
        updatedAt: NOW,
      });
      portalConfigs.set(portalKey, reset);
      await fulfill(route, 200, reset);
      return;
    }

    const approveMatch = path.match(/^\/api\/v1\/actions\/([^/]+):approve$/);
    if (approveMatch && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as {
        approved?: boolean;
        note?: string;
        changeTicket?: string;
        validUntil?: string;
      };
      const base = decodeURIComponent(approveMatch[1]) === PENDING_ACTION_ID ? pendingAction() : action();
      const approvals = [
        ...base.approvals,
        {
          approver: "oidc-operator-001",
          decision: body.approved ? "APPROVED" : "REJECTED",
          note: body.note ?? "",
          changeTicket: body.changeTicket,
          singleOperator: Boolean(body.changeTicket),
          decidedAt: NOW,
        },
      ];
      const extraHeaders = options.replayed ? { "Idempotency-Replayed": "true" } : {};
      await fulfill(
        route,
        200,
        {
          ...base,
          state: body.approved ? "APPROVED" : "REJECTED",
          approvalState: body.approved ? "APPROVED" : "REJECTED",
          approvedBy: approvals
            .filter((item) => item.decision === "APPROVED")
            .map((item) => item.approver)
            .join(","),
          approvalNote: body.note ?? "",
          approvals,
          effectiveFrom: body.approved ? NOW : undefined,
          effectiveUntil: body.approved ? (body.validUntil ?? "2026-12-21T13:00:00Z") : undefined,
          updatedAt: NOW,
        },
        extraHeaders,
      );
      return;
    }

    const alertDetailMatch = path.match(/^\/api\/v1\/alerts\/([^/:]+)$/);
    if (alertDetailMatch && method === "GET") {
      if (decodeURIComponent(alertDetailMatch[1]) !== ALERT_ID) {
        await fulfill(route, 404, apiErrorBody("RES_404", "告警不存在", "not_found"));
        return;
      }
      await fulfill(route, 200, alert());
      return;
    }

    const alertActionMatch = path.match(/^\/api\/v1\/alerts\/([^/]+):(ack|escalate|resolve|close)$/);
    if (alertActionMatch && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as { note?: string };
      const action = alertActionMatch[2];
      const base = alert();
      const nextState: Record<string, string> = {
        ack: "ACKNOWLEDGED",
        escalate: "ESCALATED",
        resolve: "RESOLVED",
        close: "CLOSED",
      };
      const extraHeaders = options.replayed ? { "Idempotency-Replayed": "true" } : {};
      await fulfill(
        route,
        200,
        {
          ...base,
          state: nextState[action],
          version: base.version + 1,
          acknowledgedBy: action === "ack" ? "oidc-operator-001" : undefined,
          escalatedBy: action === "escalate" ? "oidc-operator-001" : undefined,
          escalationCount: action === "escalate" ? 1 : 0,
          resolvedBy: action === "resolve" ? "oidc-operator-001" : undefined,
          closedBy: action === "close" ? "oidc-operator-001" : undefined,
          events: [
            ...base.events,
            {
              eventId: `event-${action}-001`,
              type: action === "ack" ? "ACKNOWLEDGED" : action.toUpperCase(),
              fromState: base.state,
              toState: nextState[action],
              actor: "oidc-operator-001",
              note: body.note ?? "",
              occurredAt: NOW,
              traceId: "trace-alert-001",
            },
          ],
        },
        extraHeaders,
      );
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
    if (mode === "partial" && path === "/api/v1/reports/regions") {
      await fulfill(route, 503, { message: "region comparison unavailable" });
      return;
    }
    if (mode === "partial" && /^\/api\/v1\/models\/[^/:]+$/.test(path)) {
      await fulfill(route, 503, { message: "model detail unavailable" });
      return;
    }


    if (path === "/api/v1/audit:archives:run" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      await fulfill(route, 200, {
        archived: [auditArchiveFixture(false, { archiveId: "arc-e2e-new" })],
        anchor: { anchorDate: "2026-12-24", chainLength: 1, rootHash: HASH },
        pending: 0,
        dropped: 0,
        executedAt: NOW,
      });
      return;
    }
    if (path === "/api/v1/audit:archives:delete" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as {
        approvalId?: string;
        purpose?: string;
      };
      const proof = auditDeletionProofFixture(body.approvalId ?? "", body.purpose ?? "");
      await fulfill(route, 200, {
        executed: true,
        proof,
        proofObjectKey: proof.objectKey,
        proofChecksum: proof.objectChecksum,
        deletedArchives: proof.deletedArchives,
        hotPurge: proof.hotPurge,
        executedAt: NOW,
      });
      return;
    }
    if (path === "/api/v1/audit:export" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as {
        approvalId?: string;
        purpose?: string;
      };
      await fulfill(route, 200, auditExportResult(body.approvalId ?? "", body.purpose ?? ""));
      return;
    }
    if (path === "/api/v1/reports/compliance" && method === "GET") {
      const page = Number(url.searchParams.get("page") ?? "1") || 1;
      const pageSize = Number(url.searchParams.get("pageSize") ?? "20") || 20;
      const timezone = url.searchParams.get("timezone") ?? "Asia/Shanghai";
      const regionId = headers["x-region-id"] ?? REGION_ID;
      if (mode === "empty") {
        await fulfill(route, 200, complianceReportFixture(regionId, page, pageSize, timezone, true));
        return;
      }
      const base = complianceReportFixture(regionId, page, pageSize, timezone);
      const from = url.searchParams.get("from");
      if (!from) {
        await fulfill(route, 200, base);
        return;
      }
      const dayIndex = Math.abs(Math.floor(Date.parse(from) / 86_400_000)) % 7;
      const pass = 10 + dayIndex;
      await fulfill(route, 200, {
        ...base,
        summary: {
          ...base.summary,
          pass,
          fail: 20 - pass - base.summary.unknown,
          complianceRate: pass / base.summary.complianceTotal,
        },
      });
      return;
    }
    if (path === "/api/v1/reports/regions" && method === "GET") {
      const regionId = headers["x-region-id"] ?? REGION_ID;
      const roles = headers["x-roles"] ?? options.oidcRoles?.join(",") ?? "OPERATOR";
      const tenantScope = roles.toUpperCase().includes("ADMIN");
      const regions = tenantScope
        ? [REGION_ID, "33333333-3333-4333-8333-333333333333"]
        : [regionId];
      await fulfill(route, 200, {
        tenantId: TENANT_ID,
        currentRegionId: regionId,
        scope: tenantScope ? "TENANT" : "CURRENT_REGION",
        generatedAt: NOW,
        metricDefinitions: {
          complianceRate: "PASS / 检测结果总数（PASS+FAIL+UNKNOWN）",
          falsePositiveRate: "被独立标记为误报的 FAIL 结果数 / FAIL 结果总数（false_positive=true 且原 verdict=FAIL）",
        },
        regions: regions.map((item) => ({
          tenantId: TENANT_ID,
          regionId: item,
          timezone: "Asia/Shanghai",
          from: "2026-12-20T12:00:00Z",
          to: NOW,
          generatedAt: NOW,
          capturedAt: NOW,
          summary: reportMetricsFixture(),
        })),
      });
      return;
    }
    if (path === "/api/v1/models" && method === "GET") {
      const page = Number(url.searchParams.get("page") ?? "1") || 1;
      const pageSize = Number(url.searchParams.get("pageSize") ?? "20") || 20;
      await fulfill(
        route,
        200,
        mode === "empty"
          ? { items: [], page, pageSize, total: 0 }
          : {
              items: [
                modelSummaryFixture({
                  name: modelState.name,
                  productionVersion: modelState.productionVersion,
                  previousProductionVersion: modelState.previousProductionVersion,
                  canaryVersion: modelState.canaryVersion,
                  canaryDeviceGroups: modelState.canaryDeviceGroups,
                  canaryPercent: modelState.canaryPercent,
                  versionCount: modelState.versions.length,
                  updatedAt: NOW,
                }),
              ],
              page,
              pageSize,
              total: 1,
            },
      );
      return;
    }
    if (path === "/api/v1/models" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const name = String(body.name ?? modelState.name);
      const version = Number(body.version ?? 1);
      modelState.name = name;
      modelState.productionVersion = null;
      modelState.previousProductionVersion = null;
      modelState.canaryVersion = null;
      modelState.canaryDeviceGroups = [];
      modelState.canaryPercent = null;
      modelState.versions = [
        modelVersionFixture({
          id: "10000000-0000-4000-8000-000000000009",
          name,
          version,
          groupKey: String(body.groupKey ?? "group-a"),
          featureVersion: String(body.featureVersion ?? "features-v1"),
          checksum: String(body.checksum ?? HASH),
          signature: String(body.signature ?? "sig-model"),
          owner: String(body.owner ?? "team-ml"),
          status: "CANDIDATE",
          metrics: (body.metrics ?? {}) as Record<string, unknown>,
          createdAt: NOW,
          updatedAt: NOW,
        }),
      ];
      modelState.driftRecords = [];
      await fulfill(route, 201, currentModelDetail());
      return;
    }
    const modelPublishMatch = path.match(/^\/api\/v1\/models\/([^/:]+):publish$/);
    if (modelPublishMatch && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const name = decodeURIComponent(modelPublishMatch[1]);
      const version = Number(body.version ?? 1);
      const publishMode = String(body.mode ?? "CANARY");
      const previousProduction = modelState.productionVersion;
      modelState.name = name;
      if (publishMode === "PRODUCTION") {
        modelState.previousProductionVersion = previousProduction;
        modelState.productionVersion = version;
        modelState.canaryVersion = null;
        modelState.canaryDeviceGroups = [];
        modelState.canaryPercent = null;
      } else {
        modelState.canaryVersion = version;
        modelState.canaryDeviceGroups = Array.isArray(body.deviceGroups)
          ? body.deviceGroups.map(String)
          : [];
        modelState.canaryPercent =
          body.canaryPercent === null || body.canaryPercent === undefined
            ? null
            : Number(body.canaryPercent);
      }
      modelState.versions = modelState.versions.map((item) => ({
        ...item,
        status:
          item.version === version
            ? publishMode === "PRODUCTION"
              ? "PRODUCTION"
              : "CANARY"
            : publishMode === "PRODUCTION" && item.version === previousProduction
              ? "RETIRED"
              : item.status,
      }));
      await fulfill(route, 200, currentModelDetail());
      return;
    }
    const modelRollbackMatch = path.match(/^\/api\/v1\/models\/([^/:]+):rollback$/);
    if (modelRollbackMatch && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as { targetVersion?: number };
      const name = decodeURIComponent(modelRollbackMatch[1]);
      const previousProduction = modelState.productionVersion;
      const targetVersion = Number(body.targetVersion ?? modelState.previousProductionVersion ?? 1);
      modelState.name = name;
      modelState.previousProductionVersion = previousProduction;
      modelState.productionVersion = targetVersion;
      modelState.canaryVersion = null;
      modelState.canaryDeviceGroups = [];
      modelState.canaryPercent = null;
      modelState.versions = modelState.versions.map((item) => ({
        ...item,
        status:
          item.version === targetVersion
            ? "PRODUCTION"
            : item.version === previousProduction
              ? "RETIRED"
              : item.status,
      }));
      await fulfill(route, 200, currentModelDetail());
      return;
    }
    const modelDriftMatch = path.match(/^\/api\/v1\/models\/([^/:]+):drift$/);
    if (modelDriftMatch && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const name = decodeURIComponent(modelDriftMatch[1]);
      const psi = Number(body.psi ?? 0);
      const kl = Number(body.kl ?? 0);
      const thresholdPsi =
        body.thresholdPsi === null || body.thresholdPsi === undefined
          ? 0.25
          : Number(body.thresholdPsi);
      const thresholdKl =
        body.thresholdKl === null || body.thresholdKl === undefined
          ? 0.2
          : Number(body.thresholdKl);
      const breached = psi > thresholdPsi || kl > thresholdKl;
      const record = modelDriftRecordFixture({
        id: `20000000-0000-4000-8000-00000000000${modelState.driftRecords.length + 2}`,
        name,
        version: Number(body.version ?? 1),
        psi,
        kl,
        thresholdPsi,
        thresholdKl,
        featureVersion: String(body.featureVersion ?? "features-v1"),
        breached,
        action: breached ? "ALERT" : "NONE",
        rolledBack: false,
        activeVersion: modelState.productionVersion,
        recordedAt: NOW,
        createdAt: NOW,
      });
      modelState.driftRecords = [record, ...modelState.driftRecords];
      await fulfill(route, 200, {
        record,
        activeVersion: modelState.productionVersion,
        rolledBack: false,
        alert: breached,
      });
      return;
    }
    const modelRoutingMatch = path.match(/^\/api\/v1\/models\/([^/:]+):routing$/);
    if (modelRoutingMatch && method === "GET") {
      const name = decodeURIComponent(modelRoutingMatch[1]);
      const deviceGroup = url.searchParams.get("deviceGroup") ?? null;
      const canaryMatches =
        modelState.canaryVersion !== null &&
        deviceGroup !== null &&
        (modelState.canaryDeviceGroups.length > 0
          ? modelState.canaryDeviceGroups.includes(deviceGroup)
          : modelState.canaryPercent !== null);
      const resolvedVersion = canaryMatches
        ? modelState.canaryVersion
        : modelState.productionVersion;
      const status =
        modelState.versions.find((item) => item.version === resolvedVersion)?.status ?? null;
      await fulfill(route, 200, {
        name,
        deviceGroup,
        version: resolvedVersion,
        status,
        productionVersion: modelState.productionVersion,
        previousProductionVersion: modelState.previousProductionVersion,
        canaryVersion: modelState.canaryVersion,
        canaryDeviceGroups: modelState.canaryDeviceGroups,
        canaryPercent: modelState.canaryPercent,
        updatedAt: NOW,
      });
      return;
    }
    const modelDetailMatch = path.match(/^\/api\/v1\/models\/([^/]+)$/);
    if (modelDetailMatch && method === "GET") {
      await fulfill(route, 200, currentModelDetail());
      return;
    }
    if (path === "/api/v1/reports/export" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as {
        approvalId?: string;
        purpose?: string;
      };
      const regionId = headers["x-region-id"] ?? REGION_ID;
      const watermark = `TCGP-REPORT|${TENANT_ID}|${regionId}|oidc-admin-001|${body.purpose ?? ""}|${NOW}`;
      await fulfill(route, 200, {
        exportId: "exp-e2e-001",
        tenantId: TENANT_ID,
        regionId,
        approvalId: body.approvalId ?? "",
        purpose: body.purpose ?? "",
        exportedBy: "oidc-admin-001",
        exportedAt: NOW,
        watermark,
        signatureAlgorithm: "hmac-sha256",
        signature: HASH,
        report: complianceReportFixture(regionId, 1, 25, "Asia/Shanghai"),
      });
      return;
    }
    if (path === "/api/v1/reports/subscriptions" && method === "GET") {
      const page = Number(url.searchParams.get("page") ?? "1") || 1;
      const pageSize = Number(url.searchParams.get("pageSize") ?? "20") || 20;
      const regionId = headers["x-region-id"] ?? REGION_ID;
      const items = mode === "empty" ? [] : [reportSubscriptionFixture(regionId)];
      await fulfill(route, 200, {
        items: items.slice((page - 1) * pageSize, page * pageSize),
        page,
        pageSize,
        total: items.length,
        ...(mode === "partial" ? { partial: true, failedRegions: ["edge-region-2"] } : {}),
      });
      return;
    }
    if (path === "/api/v1/reports/subscriptions" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const regionId = headers["x-region-id"] ?? REGION_ID;
      await fulfill(route, 201, reportSubscriptionFixture(regionId, {
        subscriptionId: "sub-e2e-new",
        name: body.name ?? "新建订阅",
        schedule: body.schedule ?? "DAILY",
        timezone: body.timezone ?? "Asia/Shanghai",
        channel: body.channel ?? "LOG",
        target: body.target ?? null,
        ruleId: body.ruleId ?? null,
        enabled: body.enabled ?? true,
        version: 1,
      }));
      return;
    }
    const reportSubscriptionUpdateMatch = path.match(/^\/api\/v1\/reports\/subscriptions\/([^/:]+)$/);
    if (reportSubscriptionUpdateMatch && method === "PUT") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const regionId = headers["x-region-id"] ?? REGION_ID;
      await fulfill(route, 200, reportSubscriptionFixture(regionId, {
        subscriptionId: decodeURIComponent(reportSubscriptionUpdateMatch[1]),
        name: body.name ?? "订阅",
        schedule: body.schedule ?? "DAILY",
        timezone: body.timezone ?? "Asia/Shanghai",
        channel: body.channel ?? "LOG",
        target: body.target ?? null,
        ruleId: body.ruleId ?? null,
        enabled: body.enabled ?? true,
        nextRunAt: body.enabled === false ? null : "2026-12-22T16:00:00Z",
        version: 2,
      }));
      return;
    }
    const reportSubscriptionRunMatch = path.match(/^\/api\/v1\/reports\/subscriptions\/([^/]+):run$/);
    if (reportSubscriptionRunMatch && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const regionId = headers["x-region-id"] ?? REGION_ID;
      await fulfill(route, 200, reportSubscriptionRunFixture(
        regionId,
        decodeURIComponent(reportSubscriptionRunMatch[1]),
      ));
      return;
    }
    const reportSubscriptionRunsMatch = path.match(/^\/api\/v1\/reports\/subscriptions\/([^/]+)\/runs$/);
    if (reportSubscriptionRunsMatch && method === "GET") {
      const regionId = headers["x-region-id"] ?? REGION_ID;
      const items = [reportSubscriptionRunFixture(regionId, decodeURIComponent(reportSubscriptionRunsMatch[1]))];
      await fulfill(route, 200, pageBody(items));
      return;
    }

    if (path === "/api/v1/ingest/dead-letters" && method === "GET") {
      const sourceId = url.searchParams.get("sourceId");
      const replayState = url.searchParams.get("replayState");
      await fulfill(
        route,
        200,
        mode === "empty"
          ? { items: [], count: 0 }
          : {
              items: [
                deadLetterFixture({
                  ...(sourceId ? { sourceId } : {}),
                  ...(replayState ? { replayState } : {}),
                }),
              ],
              count: 1,
            },
      );
      return;
    }
    const deadLetterReplayPath = path.match(
      /^\/api\/v1\/ingest\/dead-letters\/([^/]+):replay$/,
    );
    if (deadLetterReplayPath && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const eventId = decodeURIComponent(deadLetterReplayPath[1]);
      await fulfill(route, 200, {
        eventId,
        outcome: "emitted",
        replayed: true,
        alreadyReplayed: false,
        attempts: 1,
      });
      return;
    }
    if (path === "/api/v1/rule-samples:extract" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const ruleId = String(body.ruleId ?? RULE_ID);
      const verdict =
        typeof body.verdict === "string" && body.verdict ? body.verdict : undefined;
      const limit = typeof body.limit === "number" ? body.limit : 100;
      const items =
        mode === "empty"
          ? []
          : [ruleSampleFixture({ ruleId, ...(verdict ? { verdict } : {}) })];
      await fulfill(route, 200, {
        items,
        ruleId,
        ...(verdict ? { verdict } : {}),
        limit,
        returned: items.length,
      });
      return;
    }

    const ruleApprovalsMatch = path.match(/^\/api\/v1\/rules:releases\/([^/]+)\/approvals$/);
    if (ruleApprovalsMatch && method === "GET") {
      await fulfill(
        route,
        200,
        mode === "empty" ? [] : [ruleApprovalFixture(decodeURIComponent(ruleApprovalsMatch[1]))],
      );
      return;
    }
    if (path === "/api/v1/rules:releases" && method === "GET") {
      const release = ruleRelease();
      await fulfill(
        route,
        200,
        mode === "empty"
          ? []
          : [
              options.rulesPaused
                ? {
                    ...release,
                    status: "PAUSED",
                    rolloutMode: "INCREMENTAL",
                    canaryPercent: 30,
                    effectiveFrom: NOW,
                    effectiveUntil: "2026-12-25T00:00:00Z",
                  }
                : release,
            ],
      );
      return;
    }
    if (path === "/api/v1/rules:release" && method === "POST") {
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      await fulfill(route, 200, {
        ...ruleRelease(),
        status: "DISTRIBUTING",
        rolloutMode: body.rolloutMode ?? "FULL",
        canaryPercent: body.canaryPercent ?? null,
        effectiveFrom: body.effectiveFrom ?? null,
        effectiveUntil: body.effectiveUntil ?? null,
      });
      return;
    }

    if (path === "/api/v1/false-positives" && method === "GET") {
      await fulfill(route, 200, pageBody(mode === "empty" ? [] : [falsePositiveReview()]));
      return;
    }
    if (path === "/api/v1/false-positive-samples" && method === "GET") {
      await fulfill(route, 200, pageBody(mode === "empty" ? [] : [falsePositiveSample()]));
      return;
    }
    if (path === "/api/v1/improvement-items" && method === "GET") {
      await fulfill(route, 200, pageBody(mode === "empty" ? [] : [improvementItem()]));
      return;
    }
    if (path === "/api/v1/false-positives" && method === "POST") {
      const body = JSON.parse(request.postData() ?? "{}") as {
        resultId?: string;
        reason?: string;
        category?: string;
        listId?: string;
        entryId?: string;
      };
      const unblocked = Boolean(body.listId && body.entryId);
      const review = {
        ...falsePositiveReview(),
        resultId: body.resultId ?? RESULT_ID,
        category: body.category ?? (unblocked ? "LIST" : "RULE"),
        reason: body.reason ?? "",
        listUnblockRequested: unblocked,
        ...(unblocked ? { listId: body.listId, entryId: body.entryId } : {}),
        listUnblocked: unblocked,
        listUnblockCount: unblocked ? 1 : 0,
        markedBy: "oidc-admin-001",
      };
      await fulfill(route, 200, {
        alreadyMarked: false,
        review,
        sample: {
          ...falsePositiveSample(),
          resultId: review.resultId,
          reason: review.reason,
        },
        improvement: {
          ...improvementItem(),
          category: review.category,
          summary: `规则 ${RULE_ID}@1 误报复核：${review.reason}`,
        },
      });
      return;
    }

    if (path === "/api/v1/policies" && method === "GET") {
      await fulfill(route, 200, pageBody(mode === "empty" ? [] : [policyRecord()], mode === "partial"));
      return;
    }
    if (path === "/api/v1/policies" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      await fulfill(route, 201, {
        ...policyRecord(),
        policyId: "pol-e2e-new",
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
      });
      return;
    }
    if (path === "/api/v1/policies:diff" && method === "GET") {
      await fulfill(route, 200, [
        {
          policyId: POLICY_ID,
          name: "办公区 USB 隔离策略",
          deviceGroup: "*",
          desiredVersion: 2,
          actualVersion: 2,
          inSync: true,
          status: "ACTIVE",
          updatedAt: NOW,
        },
      ]);
      return;
    }
    const policyDetailMatch = path.match(/^\/api\/v1\/policies\/([^/]+)$/);
    if (policyDetailMatch && method === "PUT") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const base = policyRecord({ policyId: decodeURIComponent(policyDetailMatch[1]) });
      await fulfill(route, 200, {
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
        updatedAt: NOW,
      });
      return;
    }
    const policyVersionsMatch = path.match(/^\/api\/v1\/policies\/([^/]+)\/versions$/);
    if (policyVersionsMatch && method === "GET") {
      const base = policyRecord({ policyId: decodeURIComponent(policyVersionsMatch[1]) });
      const { version, updatedAt, ...snapshot } = base;
      await fulfill(route, 200, [
        { ...snapshot, version, createdAt: updatedAt },
        { ...snapshot, version: Math.max(version - 1, 1), createdAt: updatedAt },
      ]);
      return;
    }
    const policyRollbackMatch = path.match(/^\/api\/v1\/policies\/([^/]+)\/rollback$/);
    if (policyRollbackMatch && method === "POST") {
      const base = policyRecord({ policyId: decodeURIComponent(policyRollbackMatch[1]) });
      await fulfill(route, 200, {
        ...base,
        version: base.version + 1,
        updatedAt: NOW,
      });
      return;
    }
    const policyBindingMatch = path.match(/^\/api\/v1\/policies\/([^/]+)\/bindings$/);
    if (policyBindingMatch && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const base = policyRecord({ policyId: decodeURIComponent(policyBindingMatch[1]) });
      const deviceGroup = String(body.deviceGroup ?? "*");
      await fulfill(route, 200, {
        ...base,
        bindings: [
          ...(base.bindings as Record<string, unknown>[]).filter(
            (item) => item.deviceGroup !== deviceGroup,
          ),
          {
            regionId: String(body.regionId ?? REGION_ID),
            deviceGroup,
            effectiveFrom: body.effectiveFrom ?? null,
            effectiveUntil: body.effectiveUntil ?? null,
          },
        ],
        version: base.version + 1,
        updatedAt: NOW,
      });
      return;
    }
    if (path === "/api/v1/lists" && method === "GET") {
      await fulfill(route, 200, pageBody(mode === "empty" ? [] : [listRecord()], mode === "partial"));
      return;
    }
    if (path === "/api/v1/lists" && method === "POST") {
      const body = JSON.parse(request.postData() ?? "{}") as {
        name?: string;
        matchType?: string;
        targetRegions?: string[];
      };
      await fulfill(route, 201, {
        ...listRecord(),
        listId: "lst-e2e-new",
        name: body.name ?? "新建名单",
        matchType: body.matchType ?? "EXACT",
        targetRegions: body.targetRegions?.length ? body.targetRegions : [REGION_ID],
        version: 1,
      });
      return;
    }
    if (path === "/api/v1/lists:reclaim" && method === "POST") {
      await fulfill(route, 200, {
        expiredEntries: 2,
        expiredLists: 1,
        listIds: ["lst-expired"],
        executedAt: NOW,
      });
      return;
    }
    const listEntriesMatch = path.match(/^\/api\/v1\/lists\/([^/]+)\/entries$/);
    if (listEntriesMatch && method === "GET") {
      await fulfill(route, 200, pageBody(mode === "empty" ? [] : [listEntry()]));
      return;
    }
    const listImportMatch = path.match(/^\/api\/v1\/lists\/([^/]+)\/entries:import$/);
    if (listImportMatch && method === "POST") {
      const body = JSON.parse(request.postData() ?? "{}") as {
        format?: string;
        mode?: string;
      };
      await fulfill(route, 200, {
        reportId: "imp-e2e-001",
        tenantId: TENANT_ID,
        regionId: REGION_ID,
        listId: decodeURIComponent(listImportMatch[1]),
        format: body.format ?? "CSV",
        mode: body.mode ?? "CREATE",
        total: 2,
        created: 1,
        updated: 0,
        skipped: 0,
        failed: 1,
        errors: [{ row: 2, field: "value", reason: "匹配值格式非法（不返回明文）" }],
        importedBy: "operator-e2e",
        importedAt: NOW,
        listVersion: 3,
      });
      return;
    }
    const listUnblockMatch = path.match(/^\/api\/v1\/lists\/([^/]+)\/entries:unblock$/);
    if (listUnblockMatch && method === "POST") {
      const body = JSON.parse(request.postData() ?? "{}") as {
        entryId?: string;
        reason?: string;
      };
      await fulfill(route, 200, {
        listId: decodeURIComponent(listUnblockMatch[1]),
        entryId: body.entryId ?? LIST_ENTRY_ID,
        updated: 1,
        state: "DISABLED",
        reason: body.reason ?? "误报解封",
        version: 4,
      });
      return;
    }
    const listRotateMatch = path.match(/^\/api\/v1\/lists\/([^/]+)\/dek:rotate$/);
    if (listRotateMatch && method === "POST") {
      await fulfill(route, 200, {
        listId: decodeURIComponent(listRotateMatch[1]),
        dekVersion: 2,
        listVersion: 5,
        regions: [REGION_ID],
        rotatedAt: NOW,
      });
      return;
    }

    const federationMatch = path.match(/^\/api\/v1\/regions\/([^/]+)\/query$/);
    if (federationMatch && method === "POST") {
      const targetRegionId = decodeURIComponent(federationMatch[1]);
      const currentRegionId = headers["x-region-id"] ?? REGION_ID;
      if (targetRegionId !== currentRegionId) {
        await fulfill(
          route,
          403,
          apiErrorBody("AUTHZ_403", "无权限或越域访问", "DATA_SCOPE_MISMATCH"),
        );
        return;
      }
      await fulfill(route, 200, federationAggregate(targetRegionId));
      return;
    }
    const autonomyStatusMatch = path.match(/^\/api\/v1\/regions\/([^/]+)\/autonomy\/status$/);
    if (autonomyStatusMatch && method === "GET") {
      const targetRegionId = decodeURIComponent(autonomyStatusMatch[1]);
      const currentRegionId = headers["x-region-id"] ?? REGION_ID;
      if (targetRegionId !== currentRegionId) {
        await fulfill(
          route,
          403,
          apiErrorBody("AUTHZ_403", "无权限或越域访问", "DATA_SCOPE_MISMATCH"),
        );
        return;
      }
      await fulfill(route, 200, {
        ...autonomyStatus(mode === "empty"),
        ...(mode === "empty" ? { report: null } : {}),
        ...(mode === "partial" ? { partial: true, failedRegions: ["edge-region-2"] } : {}),
      });
      return;
    }
    const autonomyDiffMatch = path.match(/^\/api\/v1\/regions\/([^/]+)\/autonomy\/diff$/);
    if (autonomyDiffMatch && method === "GET") {
      const targetRegionId = decodeURIComponent(autonomyDiffMatch[1]);
      const currentRegionId = headers["x-region-id"] ?? REGION_ID;
      if (targetRegionId !== currentRegionId) {
        await fulfill(
          route,
          403,
          apiErrorBody("AUTHZ_403", "无权限或越域访问", "DATA_SCOPE_MISMATCH"),
        );
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: "text/csv; charset=utf-8",
        headers: {
          "Content-Disposition": 'attachment; filename="autonomy-diff.csv"',
        },
        body:
          "tenantId,regionId,state,desiredVersion,actualVersion,ruleId,kind,desiredRuleVersion,actualRuleVersion,requiresManualConfirm\n" +
          `${TENANT_ID},${currentRegionId},OUT_OF_SYNC,7,6,R-MISSING-1,MISSING,7,0,false\n` +
          `${TENANT_ID},${currentRegionId},OUT_OF_SYNC,7,6,R-CONFLICT-1,CONFLICT,7,8,true\n`,
      });
      return;
    }
    const autonomyReconcileMatch = path.match(/^\/api\/v1\/regions\/([^/]+)\/autonomy\/reconcile$/);
    if (autonomyReconcileMatch && method === "POST") {
      const targetRegionId = decodeURIComponent(autonomyReconcileMatch[1]);
      const currentRegionId = headers["x-region-id"] ?? REGION_ID;
      if (targetRegionId !== currentRegionId) {
        await fulfill(
          route,
          403,
          apiErrorBody("AUTHZ_403", "无权限或越域访问", "DATA_SCOPE_MISMATCH"),
        );
        return;
      }
      await fulfill(route, 200, autonomyReport("ONLINE"));
      return;
    }
    const autonomyConfirmMatch = path.match(
      /^\/api\/v1\/regions\/([^/]+)\/autonomy\/conflicts\/([^/]+):confirm$/,
    );
    if (autonomyConfirmMatch && method === "POST") {
      await fulfill(route, 200, {
        diff: {
          ruleId: decodeURIComponent(autonomyConfirmMatch[2]),
          kind: "CONFLICT",
          desiredVersion: 7,
          actualVersion: 8,
          requiresManualConfirm: true,
        },
        status: "CONFIRMED",
        confirmedBy: "oidc-admin-001",
        confirmedAt: NOW,
      });
      return;
    }
    if (path === "/api/v1/fingerprints" && method === "GET") {
      await fulfill(
        route,
        200,
        mode === "empty"
          ? { items: [] }
          : { items: [fingerprintRuleFixture()] },
      );
      return;
    }
    if (path === "/api/v1/fingerprints" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      await fulfill(
        route,
        200,
        fingerprintRuleFixture({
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
      return;
    }
    if (path === "/api/v1/fingerprints/accuracy" && method === "GET") {
      await fulfill(route, 200, fingerprintAccuracyFixture());
      return;
    }
    if (path === "/api/v1/fingerprint-reviews" && method === "GET") {
      const status = url.searchParams.get("status");
      await fulfill(
        route,
        200,
        mode === "empty" || (status && status !== "OPEN")
          ? { items: [] }
          : { items: [fingerprintReviewFixture()] },
      );
      return;
    }
    const fingerprintReviewResolvePath = path.match(
      /^\/api\/v1\/fingerprint-reviews\/([0-9a-f-]{36})\/resolve$/,
    );
    if (fingerprintReviewResolvePath && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const decision = String(body.decision ?? "CONFIRMED");
      await fulfill(
        route,
        200,
        fingerprintReviewFixture({
          reviewId: fingerprintReviewResolvePath[1],
          status: decision,
          reviewedType:
            decision === "CORRECTED"
              ? String(body.deviceType ?? "")
              : decision === "CONFIRMED"
                ? "WORKSTATION"
                : "",
          reviewedBy: "oidc-operator-001",
          reviewNote: String(body.note ?? ""),
          reviewedAt: NOW,
        }),
      );
      return;
    }
    if (path === "/api/v1/identity-conflicts" && method === "GET") {
      const status = url.searchParams.get("status");
      const conflict = identityConflictFixture();
      await fulfill(
        route,
        200,
        {
          items: !status || status === conflict.status ? [conflict] : [],
        },
      );
      return;
    }
    const identityConflictResolvePath = path.match(
      /^\/api\/v1\/identity-conflicts\/([0-9a-f-]{36})\/resolve$/,
    );
    if (identityConflictResolvePath && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const decision = String(body.decision ?? "CONFIRMED");
      await fulfill(
        route,
        200,
        identityConflictFixture({
          conflictId: identityConflictResolvePath[1],
          status: decision,
          note: String(body.note ?? ""),
          resolvedBy: "oidc-operator-001",
          resolvedAt: NOW,
        }),
      );
      return;
    }
    const deviceIdentitiesPath = path.match(/^\/api\/v1\/devices\/([0-9a-f]{64})\/identities$/);
    if (deviceIdentitiesPath && method === "GET") {
      await fulfill(
        route,
        200,
        mode === "empty"
          ? { items: [] }
          : {
              items: [
                deviceIdentityBindingFixture({
                  field: "hostname",
                  valueMasked: "FIN-***-01",
                  source: "dhcp-snoop",
                  weight: 0.8,
                }),
                deviceIdentityBindingFixture(),
                deviceIdentityBindingFixture({
                  field: "mac",
                  valueMasked: "00:00:5E:**:**:**",
                  source: "syslog-e2e",
                  weight: 0.95,
                }),
              ],
            },
      );
      return;
    }
    if (path === "/api/v1/ip-pools" && method === "GET") {
      await fulfill(
        route,
        200,
        mode === "empty" ? { items: [] } : { items: [ipPoolFixture()] },
      );
      return;
    }
    if (path === "/api/v1/ip-pools" && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      const cidr = String(body.cidr ?? "192.0.2.0/24");
      const prefix = Number(cidr.split("/")[1] ?? "24");
      const total = prefix >= 31 ? 2 ** (32 - prefix) : 2 ** (32 - prefix) - 2;
      await fulfill(
        route,
        201,
        ipPoolFixture({
          poolId: "pool-fedcba9876543210",
          name: String(body.name ?? ""),
          cidr,
          vlan: String(body.vlan ?? ""),
          description: String(body.description ?? ""),
          totalAddresses: total,
          usedAddresses: 0,
          utilization: 0,
        }),
      );
      return;
    }
    const deviceSnapshotsPath = path.match(
      /^\/api\/v1\/devices\/([0-9a-f]{64})\/config-snapshots$/,
    );
    if (deviceSnapshotsPath && method === "GET") {
      await fulfill(
        route,
        200,
        mode === "empty"
          ? { items: [] }
          : { items: [deviceConfigSnapshotFixture({ deviceIdHash: deviceSnapshotsPath[1] })] },
      );
      return;
    }
    if (deviceSnapshotsPath && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      await fulfill(
        route,
        201,
        deviceConfigSnapshotFixture({
          deviceIdHash: deviceSnapshotsPath[1],
          label: String(body.label ?? ""),
          reason: String(body.reason ?? ""),
        }),
      );
      return;
    }
    const deviceSnapshotDiffPath = path.match(
      /^\/api\/v1\/devices\/([0-9a-f]{64})\/config-snapshots\/(snap-[0-9a-f]{16})\/diff$/,
    );
    if (deviceSnapshotDiffPath && method === "GET") {
      await fulfill(route, 200, {
        snapshotId: deviceSnapshotDiffPath[2],
        deviceIdHash: deviceSnapshotDiffPath[1],
        against: url.searchParams.get("against") ?? "current",
        baseChecksum: "d".repeat(64),
        targetChecksum: "e".repeat(64),
        identical: false,
        added: [{ action: "VLAN", value: "999" }],
        removed: [{ action: "DENY", value: "192.0.2.0/24" }],
      });
      return;
    }
    const deviceSnapshotRestorePath = path.match(
      /^\/api\/v1\/devices\/([0-9a-f]{64})\/config-snapshots\/(snap-[0-9a-f]{16})\/restore$/,
    );
    if (deviceSnapshotRestorePath && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      await fulfill(route, 200, {
        snapshotId: deviceSnapshotRestorePath[2],
        deviceIdHash: deviceSnapshotRestorePath[1],
        preRestoreSnapshotId: "snap-fedcba9876543210",
        checksum: "d".repeat(64),
        entryCount: 1,
        verified: true,
        reason: String(body.reason ?? ""),
        restoredBy: "oidc-operator-001",
        restoredAt: NOW,
      });
      return;
    }
    const deviceMergesPath = path.match(/^\/api\/v1\/devices\/([0-9a-f]{64})\/merges$/);
    if (deviceMergesPath && method === "GET") {
      await fulfill(
        route,
        200,
        mode === "empty"
          ? { items: [] }
          : { items: [deviceMergeFixture({ targetDeviceIdHash: deviceMergesPath[1] })] },
      );
      return;
    }
    const deviceMergePath = path.match(/^\/api\/v1\/devices\/([0-9a-f]{64})\/merge$/);
    if (deviceMergePath && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      await fulfill(
        route,
        200,
        deviceMergeFixture({
          targetDeviceIdHash: deviceMergePath[1],
          sourceDeviceIdHash: String(body.sourceDeviceIdHash ?? "c".repeat(64)),
          reason: String(body.reason ?? ""),
        }),
      );
      return;
    }
    const deviceSplitPath = path.match(/^\/api\/v1\/devices\/([0-9a-f]{64})\/split$/);
    if (deviceSplitPath && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as Record<string, unknown>;
      await fulfill(
        route,
        200,
        deviceMergeFixture({
          targetDeviceIdHash: deviceSplitPath[1],
          mergeId: String(body.mergeId ?? "44444444-4444-4444-8444-444444444444"),
          status: "SPLIT",
          splitBy: "oidc-operator-001",
          splitReason: String(body.reason ?? ""),
          splitAt: NOW,
        }),
      );
      return;
    }
    if (
      ["/api/v1/devices", "/api/v1/compliance-results", "/api/v1/actions", "/api/v1/alerts"].includes(
        path,
      )
    ) {
      const items =
        mode === "empty"
          ? []
          : path === "/api/v1/devices"
            ? [device()]
            : path === "/api/v1/actions"
              ? [action(), pendingAction()]
              : path === "/api/v1/alerts"
                ? [alert()]
                : [complianceResult()];
      await fulfill(route, 200, pageBody(items, mode === "partial"));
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
