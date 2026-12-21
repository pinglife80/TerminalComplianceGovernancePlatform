import type { components as ActionComponents } from "../../api/generated/actions";
import type { components as AuditComponents } from "../../api/generated/audit";
import type { components as ComplianceComponents } from "../../api/generated/compliance-results";
import type { components as DeviceComponents } from "../../api/generated/devices";
import type { components as OperationComponents } from "../../api/generated/operations";
import type { components as RuleComponents } from "../../api/generated/rules";
import type { RoleId } from "../portal/catalog";
import { PortalForbiddenError, PortalTimeoutError } from "./errors";

export type Action = ActionComponents["schemas"]["Action"];
export type ActionState = ActionComponents["schemas"]["ActionState"];
export type ActionType = ActionComponents["schemas"]["ActionType"];
export type ActionListResult = ActionComponents["schemas"]["ActionPage"];
export type ComplianceResult = ComplianceComponents["schemas"]["ComplianceResult"];
export type ComplianceResultListResult = ComplianceComponents["schemas"]["ComplianceResultPage"];
export type RiskLevel = ComplianceComponents["schemas"]["RiskLevel"];
export type Verdict = ComplianceComponents["schemas"]["Verdict"];
export type DeviceStatus = DeviceComponents["schemas"]["DeviceStatus"];
export type DeviceSummary = DeviceComponents["schemas"]["DeviceSummary"];
export type DeviceListResult = DeviceComponents["schemas"]["DevicePage"];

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
  const { tenantId, regionId, role } = options;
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
      partial: Boolean(body.partial),
      failedRegions: body.failedRegions ?? [],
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
  const { tenantId, regionId, role } = context;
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
    if ((options.method ?? "GET") !== "GET") {
      const randomBytes = crypto.getRandomValues(new Uint8Array(16));
      headers["Idempotency-Key"] = Array.from(randomBytes, (value) =>
        value.toString(16).padStart(2, "0"),
      ).join("");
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
  status?: DeviceStatus;
  keyword?: string;
  page?: number;
  pageSize?: number;
}

export async function listDevices(params: ListDevicesParams): Promise<DeviceListResult> {
  const { tenantId, regionId, role, status, keyword, page = 1, pageSize = 20 } = params;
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
  });
}

export interface ListComplianceResultsParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  verdict?: Verdict;
  riskLevel?: RiskLevel;
  page?: number;
  pageSize?: number;
}

export async function listComplianceResults(
  params: ListComplianceResultsParams,
): Promise<ComplianceResultListResult> {
  const { tenantId, regionId, role, verdict, riskLevel, page = 1, pageSize = 20 } = params;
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
  });
}

export interface ListActionsParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  actionState?: ActionState;
  page?: number;
  pageSize?: number;
}

export async function listActions(params: ListActionsParams): Promise<ActionListResult> {
  const { tenantId, regionId, role, actionState, page = 1, pageSize = 20 } = params;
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
  });
}

export type SensitiveRevealResult = DeviceComponents["schemas"]["SensitiveReveal"];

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
  return requestJson<SensitiveRevealResult>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/sensitive`,
    new URLSearchParams({ field }),
    { tenantId, regionId, role },
  );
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

export interface AuditChainSegment {
  valid: boolean;
  recordCount: number;
  rootHash: string | null;
  problems: string[];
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
  controlPlane: AuditChainSegment;
  region: AuditChainSegment;
}

type BackendAuditRecord = AuditComponents["schemas"]["AuditRecord"];
type BackendAuditPage = AuditComponents["schemas"]["AuditPage"];
type BackendAuditVerification = AuditComponents["schemas"]["AuditVerification"];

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
  from?: string;
  to?: string;
  actor?: string;
  action?: string;
  resource?: string;
  traceId?: string;
  deviceIdHash?: string;
  page?: number;
  pageSize?: number;
}

export async function listAuditEvents(params: ListAuditEventsParams): Promise<AuditListResult> {
  const {
    tenantId,
    regionId,
    role,
    from,
    to,
    actor,
    action,
    resource,
    traceId,
    deviceIdHash,
    page = 1,
    pageSize = 20,
  } = params;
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
  if (traceId?.trim()) {
    query.set("traceId", traceId.trim());
  }
  if (deviceIdHash?.trim()) {
    query.set("deviceIdHash", deviceIdHash.trim());
  }
  const body = await requestJson<BackendAuditPage>("/api/v1/audit", query, {
    tenantId,
    regionId,
    role,
  });
  return {
    items: body.records.map(mapAuditRecord),
    page: body.page ?? page,
    pageSize: body.pageSize ?? pageSize,
    total: body.total ?? body.records.length,
    partial: false,
    failedRegions: [],
  };
}

export interface VerifyAuditChainParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
}

/**
 * 链校验独立于列表筛选，校验当前区域完整链域。
 * 列表与链校验分别请求，任一模块失败都不会清空另一模块的真实结果。
 */
export async function verifyAuditChain(
  params: VerifyAuditChainParams,
): Promise<AuditChainVerification> {
  const { tenantId, regionId, role } = params;
  const body = await requestJson<BackendAuditVerification>(
    "/api/v1/audit:verify",
    undefined,
    { tenantId, regionId, role },
  );
  const chainScope = `region:${regionId}`;
  const hasSource = body.chains.some((item) => Boolean(item.source));
  const regionChain = body.chains.find((item) =>
    hasSource
      ? item.source === "data-plane" && item.chainScope === chainScope
      : item.chainScope === chainScope,
  );
  const controlChain = body.chains.find(
    (item) => item.source === "control-plane" && item.chainScope === chainScope,
  );
  const checkedAt = new Date().toISOString();
  const segment = (
    item: (typeof body.chains)[number] | undefined,
  ): AuditChainSegment => ({
    valid: item ? item.valid : true,
    recordCount: item?.length ?? 0,
    rootHash: item?.rootHash ?? null,
    problems: item?.problems ?? [],
  });
  const region = segment(regionChain);
  const controlPlane = segment(controlChain);
  const recordCount = region.recordCount;
  const problems = [...controlPlane.problems, ...region.problems];
  const valid = body.valid && body.chains.every((item) => item.valid);
  return {
    valid,
    chainScope: regionChain?.chainScope ?? controlChain?.chainScope ?? chainScope,
    fromSequence: recordCount > 0 ? 1 : 0,
    toSequence: recordCount,
    recordCount,
    rootHash: region.rootHash,
    checkedAt,
    failureReason: valid ? null : problems.join("; ") || "审计链校验未通过",
    controlPlane,
    region,
  };
}

// ---------------------------------------------------------------------------
// 规则治理（M1-07/M1-11）：校验、发布、审批、上报、回滚、期望状态与差异
// ---------------------------------------------------------------------------

export type RuleReleaseStatus = RuleComponents["schemas"]["RuleReleaseStatus"];
export type RuleValidationError = RuleComponents["schemas"]["RuleValidationError"];
export type RuleValidationResponse = RuleComponents["schemas"]["RuleValidationResponse"];
export type RuleRelease = RuleComponents["schemas"]["RuleRelease"];
export type DesiredRuleRelease = RuleComponents["schemas"]["DesiredRuleRelease"];
export type RuleDesiredState = RuleComponents["schemas"]["RuleDesiredState"];
export type RuleReleaseDiff = RuleComponents["schemas"]["RuleReleaseDiff"];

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
}

export async function listRuleReleases(params: RuleContext): Promise<RuleRelease[]> {
  return requestJson<RuleRelease[]>("/api/v1/rules:releases", undefined, params);
}

export async function getRuleDesiredState(params: RuleContext): Promise<RuleDesiredState> {
  return requestJson<RuleDesiredState>("/api/v1/rules:desired-state", undefined, params);
}

export async function getRuleDiff(params: RuleContext): Promise<RuleReleaseDiff[]> {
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

export type RuntimeOverview = OperationComponents["schemas"]["RuntimeOverview"];
export type DemoJourneyStep = OperationComponents["schemas"]["DemoJourneyStep"];
export type DemoJourneyReport = OperationComponents["schemas"]["DemoJourneyReport"];

export async function getRuntimeOverview(params: RuleContext): Promise<RuntimeOverview> {
  return requestJson<RuntimeOverview>("/api/v1/bff/runtime", undefined, params);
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
