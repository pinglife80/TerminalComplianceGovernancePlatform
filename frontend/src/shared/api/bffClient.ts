import type { components as ActionComponents } from "../../api/generated/actions";
import type { components as ComplianceComponents } from "../../api/generated/compliance-results";
import { REGIONS } from "../portal/catalog";
import { PortalForbiddenError, PortalTimeoutError } from "./errors";

export type Action = ActionComponents["schemas"]["Action"];
export type ActionState = ActionComponents["schemas"]["ActionState"];
export type ActionType = ActionComponents["schemas"]["ActionType"];
export type ComplianceResult = ComplianceComponents["schemas"]["ComplianceResult"];
export type RiskLevel = ComplianceComponents["schemas"]["RiskLevel"];
export type Verdict = ComplianceComponents["schemas"]["Verdict"];

export type PageState = "normal" | "empty" | "forbidden" | "partial" | "timeout";

export const PAGE_STATE_OPTIONS: readonly { value: PageState; label: string }[] = [
  { value: "normal", label: "正常" },
  { value: "empty", label: "空数据" },
  { value: "forbidden", label: "无权限" },
  { value: "partial", label: "部分失败" },
  { value: "timeout", label: "超时" },
];

export function parsePageState(value: string | null): PageState {
  const matched = PAGE_STATE_OPTIONS.find((option) => option.value === value);
  return matched ? matched.value : "normal";
}

export type DeviceStatus = "ONLINE" | "OFFLINE" | "QUARANTINED" | "BLOCKED";

export interface DeviceSummary {
  deviceIdHash: string;
  hostnameMasked: string;
  ipMasked: string;
  status: DeviceStatus;
  riskLevel: RiskLevel;
  lastSeenAt: string;
}

export interface DeviceListResult {
  items: DeviceSummary[];
  page: number;
  pageSize: number;
  total: number;
  partial: boolean;
  failedRegions: string[];
}

export interface ComplianceResultListResult {
  items: ComplianceResult[];
  page: number;
  pageSize: number;
  total: number;
  partial: boolean;
  failedRegions: string[];
}

export interface ActionListResult {
  items: Action[];
  page: number;
  pageSize: number;
  total: number;
  partial: boolean;
  failedRegions: string[];
}

interface DeviceFixture extends DeviceSummary {
  hostnamePlain: string;
  ipPlain: string;
}

const DEVICE_TEMPLATES = [
  { hostname: "FIN-WS-014-01", ip: "10.20.31.23", status: "ONLINE", riskLevel: "LOW" },
  { hostname: "FIN-WS-027-02", ip: "10.20.31.57", status: "QUARANTINED", riskLevel: "HIGH" },
  { hostname: "OPS-SRV-003-01", ip: "10.20.40.11", status: "ONLINE", riskLevel: "MEDIUM" },
  { hostname: "LAB-DB-009-02", ip: "10.20.52.9", status: "BLOCKED", riskLevel: "CRITICAL" },
  { hostname: "EDGE-NODE-002-01", ip: "10.20.60.8", status: "OFFLINE", riskLevel: "LOW" },
  { hostname: "DEV-BOX-118-03", ip: "10.20.71.118", status: "ONLINE", riskLevel: "MEDIUM" },
] as const;

const VERDICTS: readonly Verdict[] = ["FAIL", "FAIL", "PASS", "FAIL", "UNKNOWN", "PASS"];
const COMPLIANCE_RISKS: readonly RiskLevel[] = [
  "MEDIUM",
  "HIGH",
  "LOW",
  "CRITICAL",
  "LOW",
  "LOW",
];

const ACTION_STATES: readonly ActionState[] = [
  "EFFECTIVE",
  "RETRYING",
  "ROLLED_BACK",
  "FAILED",
  "DISPATCHING",
  "CREATED",
];

const ACTION_TYPES: readonly ActionType[] = [
  "QUARANTINE",
  "BLOCK",
  "VLAN_MOVE",
  "PORT_ISOLATE",
  "QUARANTINE",
  "BLOCK",
];

function wait(milliseconds: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, milliseconds);
  });
}

async function simulateTransport(state: PageState): Promise<void> {
  if (state === "timeout") {
    await wait(10);
    throw new PortalTimeoutError();
  }
  if (state === "forbidden") {
    await wait(10);
    throw new PortalForbiddenError();
  }
  await wait(30);
}

function hashToken(seed: string): string {
  let hash = 2166136261;
  for (let index = 0; index < seed.length; index += 1) {
    hash ^= seed.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0).toString(16).padStart(8, "0");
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

function createDeviceFixtures(regionId: string): DeviceFixture[] {
  return DEVICE_TEMPLATES.map((template, index) => ({
    deviceIdHash: `hmac:${hashToken(`${regionId}:${index}`)}`,
    hostnameMasked: maskHostname(template.hostname),
    ipMasked: maskIp(template.ip),
    status: template.status,
    riskLevel: template.riskLevel,
    lastSeenAt: new Date(Date.now() - index * 7 * 60 * 1000).toISOString(),
    hostnamePlain: template.hostname,
    ipPlain: template.ip,
  }));
}

function siblingRegionName(tenantId: string, regionId: string): string {
  return (
    REGIONS.find((region) => region.tenantId === tenantId && region.id !== regionId)?.name ??
    "区域边缘聚合节点"
  );
}

function toSummary(fixture: DeviceFixture): DeviceSummary {
  return {
    deviceIdHash: fixture.deviceIdHash,
    hostnameMasked: fixture.hostnameMasked,
    ipMasked: fixture.ipMasked,
    status: fixture.status,
    riskLevel: fixture.riskLevel,
    lastSeenAt: fixture.lastSeenAt,
  };
}

function paginate<T>(items: T[], page: number, pageSize: number): T[] {
  const start = (page - 1) * pageSize;
  return items.slice(start, start + pageSize);
}

export interface ListDevicesParams {
  tenantId: string;
  regionId: string;
  state: PageState;
  status?: DeviceStatus;
  keyword?: string;
  page?: number;
  pageSize?: number;
}

/**
 * BFF 客户端边界。M1 使用前端内存数据模拟 BFF 聚合结果，
 * 后续由 control-plane/bff 的 HTTP 实现替换，页面不直连领域服务。
 */
export async function listDevices(params: ListDevicesParams): Promise<DeviceListResult> {
  const { tenantId, regionId, state, status, keyword, page = 1, pageSize = 20 } = params;
  await simulateTransport(state);

  if (state === "empty") {
    return { items: [], page, pageSize, total: 0, partial: false, failedRegions: [] };
  }

  const fixtures = createDeviceFixtures(regionId);
  const normalizedKeyword = keyword?.trim().toLowerCase();
  const filtered = fixtures.filter((fixture) => {
    const matchesStatus = status ? fixture.status === status : true;
    const matchesKeyword = normalizedKeyword
      ? fixture.hostnameMasked.toLowerCase().includes(normalizedKeyword) ||
        fixture.deviceIdHash.toLowerCase().includes(normalizedKeyword)
      : true;
    return matchesStatus && matchesKeyword;
  });

  return {
    items: paginate(filtered, page, pageSize).map(toSummary),
    page,
    pageSize,
    total: filtered.length,
    partial: state === "partial",
    failedRegions: state === "partial" ? [siblingRegionName(tenantId, regionId)] : [],
  };
}

export interface ListComplianceResultsParams {
  tenantId: string;
  regionId: string;
  state: PageState;
  verdict?: Verdict;
  riskLevel?: RiskLevel;
  page?: number;
  pageSize?: number;
}

function createComplianceFixtures(tenantId: string, regionId: string): ComplianceResult[] {
  return DEVICE_TEMPLATES.map((_, index) => ({
    resultId: `${regionId}-res-${String(index + 1).padStart(3, "0")}`,
    tenantId,
    regionId,
    deviceIdHash: `hmac:${hashToken(`${regionId}:${index}`)}`,
    verdict: VERDICTS[index],
    riskLevel: COMPLIANCE_RISKS[index],
    ruleId: index % 2 === 0 ? "RULE-DISK-ENCRYPT-001" : "RULE-EDR-HEARTBEAT-004",
    ruleVersion: "v3",
    matchedEvidence: [
      index % 2 === 0 ? "磁盘加密未启用（证据已脱敏）" : "EDR 心跳超过阈值（证据已脱敏）",
    ],
    evaluatedAt: new Date(Date.now() - index * 11 * 60 * 1000).toISOString(),
  }));
}

export async function listComplianceResults(
  params: ListComplianceResultsParams,
): Promise<ComplianceResultListResult> {
  const { tenantId, regionId, state, verdict, riskLevel, page = 1, pageSize = 20 } = params;
  await simulateTransport(state);

  if (state === "empty") {
    return { items: [], page, pageSize, total: 0, partial: false, failedRegions: [] };
  }

  const filtered = createComplianceFixtures(tenantId, regionId).filter((item) => {
    const matchesVerdict = verdict ? item.verdict === verdict : true;
    const matchesRisk = riskLevel ? item.riskLevel === riskLevel : true;
    return matchesVerdict && matchesRisk;
  });

  return {
    items: paginate(filtered, page, pageSize),
    page,
    pageSize,
    total: filtered.length,
    partial: state === "partial",
    failedRegions: state === "partial" ? [siblingRegionName(tenantId, regionId)] : [],
  };
}

export interface ListActionsParams {
  tenantId: string;
  regionId: string;
  state: PageState;
  actionState?: ActionState;
  page?: number;
  pageSize?: number;
}

function createActionFixtures(tenantId: string, regionId: string): Action[] {
  return DEVICE_TEMPLATES.map((_, index) => {
    const createdAt = new Date(Date.now() - (index + 1) * 13 * 60 * 1000).toISOString();
    return {
      actionId: `${regionId}-act-${String(index + 1).padStart(3, "0")}`,
      tenantId,
      regionId,
      deviceIdHash: `hmac:${hashToken(`${regionId}:${index}`)}`,
      actionType: ACTION_TYPES[index],
      target: ACTION_TYPES[index] === "VLAN_MOVE" ? "vlan-207" : undefined,
      state: ACTION_STATES[index],
      commandId: `cmd-${hashToken(`${regionId}:${index}:command`)}`,
      ruleVersion: "v3",
      rollbackState: ACTION_STATES[index] === "ROLLED_BACK" ? "回滚已完成" : null,
      createdAt,
      updatedAt: new Date(Date.now() - index * 5 * 60 * 1000).toISOString(),
    };
  });
}

export async function listActions(params: ListActionsParams): Promise<ActionListResult> {
  const { tenantId, regionId, state, actionState, page = 1, pageSize = 20 } = params;
  await simulateTransport(state);

  if (state === "empty") {
    return { items: [], page, pageSize, total: 0, partial: false, failedRegions: [] };
  }

  const filtered = createActionFixtures(tenantId, regionId).filter((item) =>
    actionState ? item.state === actionState : true,
  );

  return {
    items: paginate(filtered, page, pageSize),
    page,
    pageSize,
    total: filtered.length,
    partial: state === "partial",
    failedRegions: state === "partial" ? [siblingRegionName(tenantId, regionId)] : [],
  };
}

export interface SensitiveRevealResult {
  value: string;
  auditEventId: string;
}

/**
 * 查看 L3 明文必须显式请求，并由 BFF 完成权限校验与审计记录。
 * 默认列表响应只包含脱敏值。
 */
export async function revealDeviceSensitive(
  deviceIdHash: string,
  field: "hostname" | "ip",
): Promise<SensitiveRevealResult> {
  await wait(120);
  for (const region of REGIONS) {
    const fixture = createDeviceFixtures(region.id).find((item) => item.deviceIdHash === deviceIdHash);
    if (fixture) {
      return {
        value: field === "hostname" ? fixture.hostnamePlain : fixture.ipPlain,
        auditEventId: `audit-${hashToken(`${deviceIdHash}:${field}`)}`,
      };
    }
  }
  throw new Error("设备摘要不存在或已过期");
}

export type AuditOutcome = "SUCCESS" | "FAILURE";

export interface AuditEvent {
  eventId: string;
  occurredAt: string;
  actor: string;
  action: string;
  resource: string;
  outcome: AuditOutcome;
  chainSequence: number;
  detail: string;
}

export interface AuditListResult {
  items: AuditEvent[];
  page: number;
  pageSize: number;
  total: number;
  partial: boolean;
  failedRegions: string[];
}

export interface AuditChainVerification {
  valid: boolean;
  chainScope: string;
  fromSequence: number;
  toSequence: number;
  recordCount: number;
  checkedAt: string;
  failureReason: string | null;
}

const AUDIT_TEMPLATES = [
  {
    actor: "alice",
    action: "rule.release.publish",
    resource: "rule:R-USB-001",
    outcome: "SUCCESS" as AuditOutcome,
    detail: "desiredVersion=3",
  },
  {
    actor: "bob",
    action: "device.sensitive.reveal",
    resource: "device:hmac:4f2a91c3",
    outcome: "SUCCESS" as AuditOutcome,
    detail: "field=hostname",
  },
  {
    actor: "carol",
    action: "enforcement.execute",
    resource: "action:cm-77a1",
    outcome: "FAILURE" as AuditOutcome,
    detail: "device unreachable",
  },
  {
    actor: "alice",
    action: "audit.query",
    resource: "audit:chain",
    outcome: "SUCCESS" as AuditOutcome,
    detail: "page=1,pageSize=20",
  },
  {
    actor: "bob",
    action: "rule.release.rollback",
    resource: "rule:R-DISK-001",
    outcome: "SUCCESS" as AuditOutcome,
    detail: "targetVersion=2",
  },
  {
    actor: "carol",
    action: "audit.verify",
    resource: "audit:chain",
    outcome: "SUCCESS" as AuditOutcome,
    detail: "chainScope=region",
  },
];

function createAuditFixtures(regionId: string): AuditEvent[] {
  return Array.from({ length: 24 }, (_, index) => {
    const template = AUDIT_TEMPLATES[index % AUDIT_TEMPLATES.length];
    return {
      eventId: `${regionId}-audit-${String(index + 1).padStart(3, "0")}`,
      occurredAt: new Date(Date.now() - index * 3 * 60 * 60 * 1000).toISOString(),
      actor: template.actor,
      action: template.action,
      resource: template.resource,
      outcome: template.outcome,
      chainSequence: index + 1,
      detail: template.detail,
    };
  });
}

export interface ListAuditEventsParams {
  tenantId: string;
  regionId: string;
  state: PageState;
  from?: string;
  to?: string;
  actor?: string;
  action?: string;
  resource?: string;
  page?: number;
  pageSize?: number;
}

export async function listAuditEvents(params: ListAuditEventsParams): Promise<AuditListResult> {
  const {
    tenantId,
    regionId,
    state,
    from,
    to,
    actor,
    action,
    resource,
    page = 1,
    pageSize = 20,
  } = params;
  await simulateTransport(state);

  if (state === "empty") {
    return { items: [], page, pageSize, total: 0, partial: false, failedRegions: [] };
  }

  const fromMs = from ? Date.parse(`${from}T00:00:00.000Z`) : null;
  const toMs = to ? Date.parse(`${to}T23:59:59.999Z`) : null;
  const normalizedActor = actor?.trim().toLowerCase();
  const normalizedResource = resource?.trim().toLowerCase();
  const filtered = createAuditFixtures(regionId)
    .filter((item) => {
      const occurredMs = Date.parse(item.occurredAt);
      const matchesFrom = fromMs === null ? true : occurredMs >= fromMs;
      const matchesTo = toMs === null ? true : occurredMs <= toMs;
      const matchesActor = normalizedActor
        ? item.actor.toLowerCase().includes(normalizedActor)
        : true;
      const matchesAction = action ? item.action === action : true;
      const matchesResource = normalizedResource
        ? item.resource.toLowerCase().includes(normalizedResource)
        : true;
      return matchesFrom && matchesTo && matchesActor && matchesAction && matchesResource;
    })
    .sort((left, right) => right.occurredAt.localeCompare(left.occurredAt));

  return {
    items: paginate(filtered, page, pageSize),
    page,
    pageSize,
    total: filtered.length,
    partial: state === "partial",
    failedRegions: state === "partial" ? [siblingRegionName(tenantId, regionId)] : [],
  };
}

export interface VerifyAuditChainParams {
  tenantId: string;
  regionId: string;
  state: PageState;
}

/**
 * 链校验独立于列表筛选，校验当前区域完整链域。
 * 部分失败状态模拟一个区域链不可达，返回 valid=false 与明确原因。
 */
export async function verifyAuditChain(
  params: VerifyAuditChainParams,
): Promise<AuditChainVerification> {
  const { tenantId, regionId, state } = params;
  await simulateTransport(state);
  const fixtures = createAuditFixtures(regionId);
  const checkedAt = new Date().toISOString();
  const chainScope = `region:${regionId}`;
  if (state === "partial") {
    return {
      valid: false,
      chainScope,
      fromSequence: fixtures[0].chainSequence,
      toSequence: fixtures[fixtures.length - 1].chainSequence,
      recordCount: fixtures.length - 1,
      checkedAt,
      failureReason: `${siblingRegionName(tenantId, regionId)} 审计链序号 12 缺失，校验未通过`,
    };
  }
  return {
    valid: true,
    chainScope,
    fromSequence: fixtures[0].chainSequence,
    toSequence: fixtures[fixtures.length - 1].chainSequence,
    recordCount: fixtures.length,
    checkedAt,
    failureReason: null,
  };
}
