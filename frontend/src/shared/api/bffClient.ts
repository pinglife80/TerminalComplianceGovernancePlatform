import type { components as ActionComponents } from "../../api/generated/actions";
import type { components as ComplianceComponents } from "../../api/generated/compliance-results";
import { REGIONS, type RoleId } from "../portal/catalog";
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

export type DeviceStatus = "ONLINE" | "OFFLINE" | "QUARANTINED" | "BLOCKED" | "UNKNOWN";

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

function siblingRegionName(tenantId: string, regionId: string): string {
  return (
    REGIONS.find((region) => region.tenantId === tenantId && region.id !== regionId)?.name ??
    "区域边缘聚合节点"
  );
}

const REQUEST_TIMEOUT_MS = 8000;

const ROLE_HEADERS: Record<RoleId, string> = {
  operator: "OPERATOR",
  auditor: "AUDITOR",
  observer: "VIEWER",
  admin: "ADMIN",
};

interface PortalRequestContext {
  tenantId: string;
  regionId: string;
  role: RoleId;
  state: PageState;
}

interface BffPage<T> {
  items: T[];
  page: number;
  pageSize: number;
  total: number;
  partial?: boolean;
  failedRegions?: string[];
}

/**
 * 门户 BFF 客户端边界：页面只请求控制面 `/api/v1/**`，不直连区域数据面。
 * 租户、区域与角色通过请求头透传，由 BFF 与数据面 RLS 双重校验。
 */
async function fetchPage<T>(
  path: string,
  params: URLSearchParams,
  options: PortalRequestContext,
): Promise<Required<BffPage<T>>> {
  const { tenantId, regionId, role, state } = options;
  const page = Number(params.get("page") ?? "1") || 1;
  const pageSize = Number(params.get("pageSize") ?? "20") || 20;

  if (state === "empty") {
    await simulateTransport(state);
    return { items: [], page, pageSize, total: 0, partial: false, failedRegions: [] };
  }
  if (state === "forbidden" || state === "timeout") {
    await simulateTransport(state);
  }

  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  try {
    const response = await fetch(`${path}?${params.toString()}`, {
      headers: {
        "X-Tenant-Id": tenantId,
        "X-Region-Id": regionId,
        "X-Roles": ROLE_HEADERS[role],
        "X-User-Id": "portal-demo",
      },
      signal: controller.signal,
    });
    if (response.status === 403) {
      throw new PortalForbiddenError();
    }
    if (response.status === 408 || response.status === 504) {
      throw new PortalTimeoutError();
    }
    if (!response.ok) {
      let message = `BFF 请求失败（HTTP ${response.status}）`;
      try {
        const body = (await response.json()) as { message?: string };
        if (body.message) {
          message = body.message;
        }
      } catch {
        // 非 JSON 错误体保持通用提示。
      }
      throw new Error(message);
    }
    const body = (await response.json()) as BffPage<T>;
    return {
      items: body.items,
      page: body.page,
      pageSize: body.pageSize,
      total: body.total,
      partial: state === "partial" ? true : Boolean(body.partial),
      failedRegions:
        state === "partial" ? [siblingRegionName(tenantId, regionId)] : (body.failedRegions ?? []),
    };
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") {
      throw new PortalTimeoutError();
    }
    throw error;
  } finally {
    clearTimeout(timer);
  }
}

interface RequestOptions {
  method?: string;
  body?: unknown;
  acceptStatuses?: number[];
}

async function requestJson<T>(
  path: string,
  params: URLSearchParams | undefined,
  context: PortalRequestContext,
  options: RequestOptions = {},
): Promise<T> {
  const { tenantId, regionId, role, state } = context;
  if (state === "forbidden" || state === "timeout") {
    await simulateTransport(state);
  }
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  try {
    const query = params && params.toString() ? `?${params.toString()}` : "";
    const headers: Record<string, string> = {
      Accept: "application/json",
      "X-Tenant-Id": tenantId,
      "X-Region-Id": regionId,
      "X-Roles": ROLE_HEADERS[role],
      "X-User-Id": "portal-demo",
    };
    if (options.body !== undefined) {
      headers["Content-Type"] = "application/json";
    }
    const response = await fetch(`${path}${query}`, {
      method: options.method ?? "GET",
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      signal: controller.signal,
    });
    if (response.status === 403) {
      throw new PortalForbiddenError();
    }
    if (response.status === 408 || response.status === 504) {
      throw new PortalTimeoutError();
    }
    if (!response.ok && !(options.acceptStatuses ?? []).includes(response.status)) {
      let message = `BFF 请求失败（HTTP ${response.status}）`;
      try {
        const body = (await response.json()) as {
          message?: string;
          errors?: { message?: string }[];
        };
        if (body.message) {
          message = body.message;
        } else if (body.errors?.length) {
          message =
            body.errors
              .map((item) => item.message)
              .filter(Boolean)
              .join("; ") || message;
        }
      } catch {
        // 非 JSON 错误体保持通用提示。
      }
      throw new Error(message);
    }
    return (await response.json()) as T;
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") {
      throw new PortalTimeoutError();
    }
    throw error;
  } finally {
    clearTimeout(timer);
  }
}

export interface ListDevicesParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  state: PageState;
  status?: DeviceStatus;
  keyword?: string;
  page?: number;
  pageSize?: number;
}

export async function listDevices(params: ListDevicesParams): Promise<DeviceListResult> {
  const { tenantId, regionId, role, state, status, keyword, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    regionId,
    page: String(page),
    pageSize: String(pageSize),
  });
  if (status) {
    query.set("status", status);
  }
  if (keyword?.trim()) {
    query.set("keyword", keyword.trim());
  }
  return fetchPage<DeviceSummary>("/api/v1/devices", query, {
    tenantId,
    regionId,
    role,
    state,
  });
}

export interface ListComplianceResultsParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  state: PageState;
  verdict?: Verdict;
  riskLevel?: RiskLevel;
  page?: number;
  pageSize?: number;
}

export async function listComplianceResults(
  params: ListComplianceResultsParams,
): Promise<ComplianceResultListResult> {
  const { tenantId, regionId, role, state, verdict, riskLevel, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    regionId,
    page: String(page),
    pageSize: String(pageSize),
  });
  if (verdict) {
    query.set("verdict", verdict);
  }
  if (riskLevel) {
    query.set("riskLevel", riskLevel);
  }
  return fetchPage<ComplianceResult>("/api/v1/compliance-results", query, {
    tenantId,
    regionId,
    role,
    state,
  });
}

export interface ListActionsParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  state: PageState;
  actionState?: ActionState;
  page?: number;
  pageSize?: number;
}

export async function listActions(params: ListActionsParams): Promise<ActionListResult> {
  const { tenantId, regionId, role, state, actionState, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    regionId,
    page: String(page),
    pageSize: String(pageSize),
  });
  if (actionState) {
    query.set("state", actionState);
  }
  return fetchPage<Action>("/api/v1/actions", query, {
    tenantId,
    regionId,
    role,
    state,
  });
}

export interface SensitiveRevealResult {
  value: string;
  auditRecorded: boolean;
}

export interface RevealDeviceSensitiveParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  deviceIdHash: string;
  field: "hostname" | "ip";
}

/**
 * 查看 L3 明文必须显式请求，并由 BFF 校验 device:sensitive:read 权限后转发，
 * 数据面短暂解密单个字段，控制面写入 device.sensitive.reveal 审计。
 */
export async function revealDeviceSensitive(
  params: RevealDeviceSensitiveParams,
): Promise<SensitiveRevealResult> {
  const { tenantId, regionId, role, deviceIdHash, field } = params;
  const body = await requestJson<{ value: string; auditRecorded: boolean }>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/sensitive`,
    new URLSearchParams({ field }),
    { tenantId, regionId, role, state: "normal" },
  );
  return { value: body.value, auditRecorded: body.auditRecorded };
}

export type AuditOutcome = "SUCCESS" | "FAILURE";

export interface AuditEvent {
  eventId: string;
  occurredAt: string;
  actor: string;
  action: string;
  resource: string;
  outcome: AuditOutcome;
  decision: string;
  chainSequence: number;
  chainScope: string;
  hash: string;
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
  rootHash: string | null;
  checkedAt: string;
  failureReason: string | null;
}

interface BackendAuditRecord {
  id: string;
  tenantId: string;
  regionId: string;
  chainScope: string;
  seqNo: number;
  actor: string;
  roles: string[];
  action: string;
  resource: string | null;
  beforeState: string | null;
  afterState: string | null;
  decision: string;
  reason: string | null;
  requestId: string | null;
  userAgent: string | null;
  at: string;
  prevHash: string;
  hash: string;
}

interface BackendAuditPage {
  records: BackendAuditRecord[];
  total: number;
  page: number;
  pageSize: number;
}

interface BackendChainStatus {
  tenantId: string;
  chainScope: string;
  length: number;
  rootHash: string;
  valid: boolean;
  problems: string[];
}

const NEGATIVE_DECISIONS = new Set(["DENY", "FAIL", "OUT_OF_SYNC", "PENDING_APPROVAL"]);

function mapAuditRecord(record: BackendAuditRecord): AuditEvent {
  const stateChange =
    record.beforeState && record.afterState
      ? `${record.beforeState} → ${record.afterState}`
      : null;
  return {
    eventId: record.id,
    occurredAt: record.at,
    actor: record.actor,
    action: record.action,
    resource: record.resource ?? "—",
    outcome: NEGATIVE_DECISIONS.has(record.decision) ? "FAILURE" : "SUCCESS",
    decision: record.decision,
    chainSequence: record.seqNo,
    chainScope: record.chainScope,
    hash: record.hash,
    detail: [record.reason, stateChange].filter(Boolean).join(" · ") || "—",
  };
}

export interface ListAuditEventsParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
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
    role,
    state,
    from,
    to,
    actor,
    action,
    resource,
    page = 1,
    pageSize = 20,
  } = params;
  if (state === "empty") {
    await simulateTransport(state);
    return { items: [], page, pageSize, total: 0, partial: false, failedRegions: [] };
  }
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  if (from) {
    query.set("from", `${from}T00:00:00Z`);
  }
  if (to) {
    query.set("to", `${to}T23:59:59Z`);
  }
  if (actor?.trim()) {
    query.set("actor", actor.trim());
  }
  if (action) {
    query.set("action", action);
  }
  if (resource?.trim()) {
    query.set("resource", resource.trim());
  }
  const body = await requestJson<BackendAuditPage>("/api/v1/audit", query, {
    tenantId,
    regionId,
    role,
    state,
  });
  return {
    items: body.records.map(mapAuditRecord),
    page: body.page,
    pageSize: body.pageSize,
    total: body.total,
    partial: state === "partial",
    failedRegions: state === "partial" ? [siblingRegionName(tenantId, regionId)] : [],
  };
}

export interface VerifyAuditChainParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  state: PageState;
}

/**
 * 链校验独立于列表筛选，校验当前区域完整链域。
 * 部分失败状态模拟一个区域链不可达，返回 valid=false 与明确原因。
 */
export async function verifyAuditChain(
  params: VerifyAuditChainParams,
): Promise<AuditChainVerification> {
  const { tenantId, regionId, role, state } = params;
  const body = await requestJson<{ valid: boolean; chains: BackendChainStatus[] }>(
    "/api/v1/audit:verify",
    undefined,
    { tenantId, regionId, role, state },
  );
  const chainScope = `region:${regionId}`;
  const chain = body.chains.find((item) => item.chainScope === chainScope);
  const checkedAt = new Date().toISOString();
  if (state === "partial") {
    const recordCount = chain ? Math.max(0, chain.length - 1) : 0;
    return {
      valid: false,
      chainScope,
      fromSequence: recordCount > 0 ? 1 : 0,
      toSequence: recordCount,
      recordCount,
      rootHash: chain?.rootHash ?? null,
      checkedAt,
      failureReason: `${siblingRegionName(tenantId, regionId)} 审计链序号缺失，校验未通过`,
    };
  }
  if (!chain) {
    return {
      valid: body.valid,
      chainScope,
      fromSequence: 0,
      toSequence: 0,
      recordCount: 0,
      rootHash: null,
      checkedAt,
      failureReason: body.valid ? null : "审计链校验未通过",
    };
  }
  const recordCount = chain.length;
  return {
    valid: body.valid && chain.valid,
    chainScope,
    fromSequence: recordCount > 0 ? 1 : 0,
    toSequence: recordCount,
    recordCount,
    rootHash: chain.rootHash,
    checkedAt,
    failureReason: chain.valid ? null : chain.problems.join("; "),
  };
}

// ---------------------------------------------------------------------------
// 规则治理（M1-07/M1-11）：校验、发布、审批、上报、回滚、期望状态与差异
// ---------------------------------------------------------------------------

export type RuleReleaseStatus =
  | "VALIDATED"
  | "DISTRIBUTING"
  | "ACKED"
  | "ACTIVE"
  | "FAILED"
  | "ROLLED_BACK";

export interface RuleValidationError {
  path: string;
  code: string;
  message: string;
}

export interface RuleValidationResponse {
  valid: boolean;
  errors: RuleValidationError[];
}

export interface RuleRelease {
  releaseId: string;
  tenantId: string;
  ruleId: string;
  ruleVersion: number;
  desiredVersion: number;
  checksum: string;
  contentFingerprint: string;
  status: RuleReleaseStatus;
  requiresApproval: boolean;
  approvedBy: string | null;
  createdAt: string;
  updatedAt: string;
  dsl: Record<string, unknown>;
}

export interface DesiredRuleRelease {
  ruleId: string;
  ruleVersion: number;
  desiredVersion: number;
  checksum: string;
  status: RuleReleaseStatus;
  rule: Record<string, unknown>;
}

export interface RuleDesiredState {
  tenantId: string;
  regionId: string;
  releases: DesiredRuleRelease[];
}

export interface RuleReleaseDiff {
  regionId: string;
  ruleId: string;
  desiredVersion: number;
  desiredRuleVersion: number;
  actualVersion: number | null;
  actualDesiredVersion: number | null;
  inSync: boolean;
  status: RuleReleaseStatus;
}

export type RuleValidationResult = RuleValidationResponse;

export function isRuleValidationResponse(value: unknown): value is RuleValidationResponse {
  return (
    typeof value === "object" &&
    value !== null &&
    "valid" in value &&
    "errors" in value &&
    Array.isArray((value as { errors?: unknown }).errors)
  );
}

export interface RuleContext {
  tenantId: string;
  regionId: string;
  role: RoleId;
  state: PageState;
}

export async function listRuleReleases(params: RuleContext): Promise<RuleRelease[]> {
  if (params.state === "empty") {
    await simulateTransport(params.state);
    return [];
  }
  return requestJson<RuleRelease[]>("/api/v1/rules:releases", undefined, params);
}

export async function getRuleDesiredState(params: RuleContext): Promise<RuleDesiredState> {
  if (params.state === "empty") {
    await simulateTransport(params.state);
    return { tenantId: params.tenantId, regionId: params.regionId, releases: [] };
  }
  return requestJson<RuleDesiredState>("/api/v1/rules:desired-state", undefined, params);
}

export async function getRuleDiff(params: RuleContext): Promise<RuleReleaseDiff[]> {
  if (params.state === "empty") {
    await simulateTransport(params.state);
    return [];
  }
  return requestJson<RuleReleaseDiff[]>("/api/v1/rules:diff", undefined, params);
}

export async function validateRule(
  params: RuleContext & { rule: unknown },
): Promise<RuleValidationResponse> {
  const { rule, ...context } = params;
  return requestJson<RuleValidationResponse>("/api/v1/rules:validate", undefined, context, {
    method: "POST",
    body: rule,
    acceptStatuses: [422],
  });
}

export async function releaseRule(
  params: RuleContext & { rule: unknown; approvalId?: string },
): Promise<RuleRelease | RuleValidationResponse> {
  const { rule, approvalId, ...context } = params;
  const body: Record<string, unknown> = { rule };
  if (approvalId?.trim()) {
    body.approvalId = approvalId.trim();
  }
  return requestJson<RuleRelease | RuleValidationResponse>(
    "/api/v1/rules:release",
    undefined,
    context,
    { method: "POST", body, acceptStatuses: [422] },
  );
}

export async function approveRule(
  params: RuleContext & { releaseId: string },
): Promise<RuleRelease | RuleValidationResponse> {
  const { releaseId, ...context } = params;
  return requestJson<RuleRelease | RuleValidationResponse>(
    "/api/v1/rules:approve",
    undefined,
    context,
    { method: "POST", body: { releaseId }, acceptStatuses: [422] },
  );
}

export async function ackRule(
  params: RuleContext & {
    ruleId: string;
    desiredVersion: number;
    actualVersion: number;
    outcome: string;
  },
): Promise<RuleRelease | RuleValidationResponse> {
  const { ruleId, desiredVersion, actualVersion, outcome, ...context } = params;
  return requestJson<RuleRelease | RuleValidationResponse>("/api/v1/rules:ack", undefined, context, {
    method: "POST",
    body: { ruleId, desiredVersion, actualVersion, outcome },
    acceptStatuses: [422],
  });
}

export async function rollbackRule(
  params: RuleContext & { ruleId: string; targetVersion?: number },
): Promise<RuleRelease | RuleValidationResponse> {
  const { ruleId, targetVersion, ...context } = params;
  const body: Record<string, unknown> = { ruleId };
  if (typeof targetVersion === "number" && Number.isFinite(targetVersion)) {
    body.targetVersion = targetVersion;
  }
  return requestJson<RuleRelease | RuleValidationResponse>(
    "/api/v1/rules:rollback",
    undefined,
    context,
    { method: "POST", body, acceptStatuses: [422] },
  );
}

// ---------------------------------------------------------------------------
// M1 运行验证聚合与演示旅程
// ---------------------------------------------------------------------------

export interface RuntimeOverview {
  tenantId: string;
  regionId: string;
  partial: boolean;
  dataPlaneReachable: boolean;
  controlPlane: {
    status?: string;
    metrics?: Record<string, unknown>;
    [key: string]: unknown;
  };
  dataPlane: {
    health?: Record<string, unknown>;
    ingest?: Record<string, unknown>;
    detection?: Record<string, unknown>;
    enforcement?: Record<string, unknown>;
    metrics?: Record<string, unknown>;
    [key: string]: unknown;
  };
  collectedAt: string;
}

export async function getRuntimeOverview(params: RuleContext): Promise<RuntimeOverview> {
  const overview = await requestJson<RuntimeOverview>("/api/v1/bff/runtime", undefined, params);
  if (params.state === "partial") {
    return { ...overview, partial: true };
  }
  return overview;
}

export interface DemoJourneyStep {
  name: string;
  status: string;
  detail?: string;
}

export interface DemoJourneyReport {
  status: string;
  case?: string;
  tenant_id?: string;
  region_id?: string;
  event_id?: string;
  trace_id?: string;
  result_id?: string;
  rule_id?: string;
  risk_level?: string;
  device_id_hash?: string;
  command_id?: string;
  action_state?: string;
  attempts?: number;
  readback?: string;
  audit_visible?: boolean;
  steps?: DemoJourneyStep[];
  duration_ms?: number;
  error?: string;
}

export async function runDemoJourney(
  params: RuleContext & { failure?: string },
): Promise<DemoJourneyReport> {
  const { failure, ...context } = params;
  const query = new URLSearchParams();
  if (failure) {
    query.set("failure", failure);
  }
  return requestJson<DemoJourneyReport>("/api/v1/demo/journey", query, context, {
    method: "POST",
  });
}
