import type { components as ActionComponents } from "../../api/generated/actions";
import type { components as AlertComponents } from "../../api/generated/alerts";
import type { components as AuditComponents } from "../../api/generated/audit";
import type { components as AuthComponents } from "../../api/generated/auth";
import type { components as AutonomyComponents } from "../../api/generated/autonomy";
import type { components as ComplianceComponents } from "../../api/generated/compliance-results";
import type { components as DeviceComponents } from "../../api/generated/devices";
import type { components as FalsePositiveComponents } from "../../api/generated/false-positives";
import type { components as FederationComponents } from "../../api/generated/federation";
import type { components as ListComponents } from "../../api/generated/lists";
import type { components as OperationComponents } from "../../api/generated/operations";
import type { components as ReportComponents } from "../../api/generated/reports";
import type { components as RuleComponents } from "../../api/generated/rules";
import type { RoleId } from "../portal/catalog";
import {
  PortalApiError,
  PortalConflictError,
  PortalForbiddenError,
  PortalTimeoutError,
  PortalUnauthorizedError,
  PortalUnavailableError,
  PortalValidationError,
  type PortalApiDetail,
} from "./errors";

export type Action = ActionComponents["schemas"]["Action"];
export type ActionState = ActionComponents["schemas"]["ActionState"];
export type ActionType = ActionComponents["schemas"]["ActionType"];
export type ActionApprovalRecord = ActionComponents["schemas"]["ActionApprovalRecord"];
export type ActionListResult = ActionComponents["schemas"]["ActionPage"];
export type Alert = AlertComponents["schemas"]["Alert"];
export type AlertEvent = AlertComponents["schemas"]["AlertEvent"];
export type AlertEventType = AlertComponents["schemas"]["AlertEventType"];
export type AlertLevel = AlertComponents["schemas"]["AlertLevel"];
export type AlertSource = AlertComponents["schemas"]["AlertSource"];
export type AlertState = AlertComponents["schemas"]["AlertState"];
export type AlertListResult = AlertComponents["schemas"]["AlertPage"];
export type PortalSession = AuthComponents["schemas"]["SessionResponse"];
export type AccessOverview = AuthComponents["schemas"]["AccessOverviewResponse"];
export type PortalLogoutResponse = AuthComponents["schemas"]["LogoutResponse"];
export type ComplianceResult = ComplianceComponents["schemas"]["ComplianceResult"];
export type ComplianceResultListResult = ComplianceComponents["schemas"]["ComplianceResultPage"];
export type RiskLevel = ComplianceComponents["schemas"]["RiskLevel"];
export type Verdict = ComplianceComponents["schemas"]["Verdict"];
export type FalsePositiveCategory = FalsePositiveComponents["schemas"]["FalsePositiveCategory"];
export type FalsePositiveReview = FalsePositiveComponents["schemas"]["FalsePositiveReview"];
export type RuleSample = FalsePositiveComponents["schemas"]["RuleSample"];
export type ImprovementItem = FalsePositiveComponents["schemas"]["ImprovementItem"];
export type ImprovementStatus = FalsePositiveComponents["schemas"]["ImprovementStatus"];
export type FalsePositiveMarkResponse = FalsePositiveComponents["schemas"]["FalsePositiveMarkResponse"];
export type DeviceStatus = DeviceComponents["schemas"]["DeviceStatus"];
export type DeviceSummary = DeviceComponents["schemas"]["DeviceSummary"];
export type DeviceListResult = DeviceComponents["schemas"]["DevicePage"];

export type ListRecord = ListComponents["schemas"]["ListResponse"];
export type ListEntry = ListComponents["schemas"]["EntryResponse"];
export type ListImportReport = ListComponents["schemas"]["ImportReport"];
export type ListRowError = ListComponents["schemas"]["RowError"];
export type ListUnblockResult = ListComponents["schemas"]["UnblockResult"];
export type ListRotateDekResult = ListComponents["schemas"]["RotateDEKResult"];
export type ListReclaimResult = ListComponents["schemas"]["ReclaimResult"];
export type ListFormat = ListComponents["schemas"]["ImportFormat"];
export type ListImportMode = ListComponents["schemas"]["ImportMode"];
export type ListMatchType = ListComponents["schemas"]["MatchType"];
export type ListState = ListComponents["schemas"]["ListState"];
export type ListEntryState = ListComponents["schemas"]["EntryState"];
export type FederationAggregate = FederationComponents["schemas"]["FederationAggregate"];
export type AutonomyStatus = AutonomyComponents["schemas"]["AutonomyStatus"];
export type AutonomyReport = AutonomyComponents["schemas"]["AutonomyReport"];
export type AutonomyDiff = AutonomyComponents["schemas"]["Diff"];
export type AutonomyConflictItem = AutonomyComponents["schemas"]["ConflictItem"];
export type ComplianceReportPage = ReportComponents["schemas"]["ComplianceReportPage"];
export type ReportMetrics = ReportComponents["schemas"]["ReportMetrics"];
export type RuleReport = ReportComponents["schemas"]["RuleReport"];
export type RegionComparison = ReportComponents["schemas"]["RegionComparison"];
export type RegionReportSnapshot = ReportComponents["schemas"]["RegionReportSnapshot"];
export type ReportExportResult = ReportComponents["schemas"]["ReportExportResult"];
export type ReportSubscription = ReportComponents["schemas"]["ReportSubscription"];
export type ReportSubscriptionListResult = ReportComponents["schemas"]["ReportSubscriptionPage"];
export type ReportSubscriptionRun = ReportComponents["schemas"]["ReportSubscriptionRun"];
export type ReportSubscriptionRunListResult = ReportComponents["schemas"]["ReportSubscriptionRunPage"];

const REQUEST_TIMEOUT_MS = 8000;

const ROLE_HEADERS: Record<RoleId, string> = {
  operator: "OPERATOR",
  auditor: "AUDITOR",
  observer: "VIEWER",
  admin: "ADMIN",
};

export type PortalAuthMode = "dev-headers" | "oidc";

interface AuthRuntimeConfig {
  mode: PortalAuthMode;
  csrfToken?: string;
}

let authRuntime: AuthRuntimeConfig = { mode: "dev-headers" };

/**
 * 由 PortalProvider 在会话确定后写入认证模式。
 * OIDC 模式下禁止透传任何前端伪造身份头，写请求必须携带双提交 CSRF 令牌。
 */
export function configurePortalAuth(config: AuthRuntimeConfig): void {
  authRuntime = config;
}

export function getPortalAuthMode(): PortalAuthMode {
  return authRuntime.mode;
}

export function currentCsrfToken(): string | undefined {
  return authRuntime.csrfToken;
}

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

export interface MutationOutcome<T> {
  data: T;
  replayed: boolean;
}

interface ApiErrorBody {
  code?: string;
  message?: string;
  details?: PortalApiDetail[];
  errors?: { message?: string }[];
  traceId?: string;
  retryable?: boolean;
}

function buildIdentityHeaders(context: PortalRequestContext): Record<string, string> {
  if (authRuntime.mode === "oidc") {
    // 生产 OIDC 会话：租户/用户/角色只由服务端会话派生；前端仅选择授权区域。
    return { "X-Region-Id": context.regionId };
  }
  return {
    "X-Tenant-Id": context.tenantId,
    "X-Region-Id": context.regionId,
    "X-Roles": ROLE_HEADERS[context.role],
    "X-User-Id": "portal-demo",
  };
}

export function generateIdempotencyKey(): string {
  const randomBytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(randomBytes, (value) => value.toString(16).padStart(2, "0")).join("");
}

function detailText(details: PortalApiDetail[] | undefined): string {
  if (!details?.length) {
    return "";
  }
  return details
    .map((detail) => detail.reason || detail.field || "")
    .filter(Boolean)
    .join("；");
}

async function apiErrorFromResponse(response: Response): Promise<PortalApiError> {
  let body: ApiErrorBody = {};
  try {
    body = (await response.json()) as ApiErrorBody;
  } catch {
    // 非 JSON 错误体保持通用提示。
  }
  const baseMessage = body.message || `BFF 请求失败（HTTP ${response.status}）`;
  const detail = detailText(body.details);
  const message = detail ? `${baseMessage}（${detail}）` : baseMessage;
  const init = {
    status: response.status,
    code: body.code,
    traceId: body.traceId,
    details: body.details,
    retryable: body.retryable,
  };
  if (response.status === 401) {
    return new PortalUnauthorizedError(message, init);
  }
  if (response.status === 403) {
    return new PortalForbiddenError(message, init);
  }
  if (response.status === 409) {
    return new PortalConflictError(message, init);
  }
  if (response.status === 422) {
    return new PortalValidationError(message, init);
  }
  if (response.status === 503) {
    return new PortalUnavailableError(message, init);
  }
  return new PortalApiError(message, init);
}

/**
 * 门户 BFF 客户端边界：页面只请求控制面 `/api/v1/**`，不直连区域数据面。
 * 开发/测试身份模式透传身份头；OIDC 模式由服务端会话派生身份并校验 CSRF。
 */
async function fetchPage<T>(
  path: string,
  params: URLSearchParams,
  options: PortalRequestContext,
): Promise<Required<BffPage<T>>> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  try {
    const response = await fetch(`${path}?${params.toString()}`, {
      credentials: "include",
      headers: {
        Accept: "application/json",
        ...buildIdentityHeaders(options),
      },
      signal: controller.signal,
    });
    if (response.status === 403) {
      throw await apiErrorFromResponse(response);
    }
    if (response.status === 408 || response.status === 504) {
      throw new PortalTimeoutError();
    }
    if (!response.ok) {
      throw await apiErrorFromResponse(response);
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
  idempotencyKey?: string;
  csrfToken?: string;
}

async function requestJsonDetailed<T>(
  path: string,
  params: URLSearchParams | undefined,
  context: PortalRequestContext,
  options: RequestOptions = {},
): Promise<{ data: T; replayed: boolean }> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  try {
    const query = params && params.toString() ? `?${params.toString()}` : "";
    const headers: Record<string, string> = {
      Accept: "application/json",
      ...buildIdentityHeaders(context),
    };
    if (options.body !== undefined) {
      headers["Content-Type"] = "application/json";
    }
    if ((options.method ?? "GET") !== "GET") {
      headers["Idempotency-Key"] = options.idempotencyKey ?? generateIdempotencyKey();
      const csrfToken = options.csrfToken ?? authRuntime.csrfToken;
      if (authRuntime.mode === "oidc" && csrfToken) {
        headers["X-CSRF-Token"] = csrfToken;
      }
    }
    const response = await fetch(`${path}${query}`, {
      method: options.method ?? "GET",
      credentials: "include",
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      signal: controller.signal,
    });
    if (response.status === 403) {
      throw await apiErrorFromResponse(response);
    }
    if (response.status === 408 || response.status === 504) {
      throw new PortalTimeoutError();
    }
    if (!response.ok && !(options.acceptStatuses ?? []).includes(response.status)) {
      throw await apiErrorFromResponse(response);
    }
    return {
      data: (await response.json()) as T,
      replayed: response.headers?.get("Idempotency-Replayed") === "true",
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

async function requestJson<T>(
  path: string,
  params: URLSearchParams | undefined,
  context: PortalRequestContext,
  options: RequestOptions = {},
): Promise<T> {
  const result = await requestJsonDetailed<T>(path, params, context, options);
  return result.data;
}

async function requestText(
  path: string,
  params: URLSearchParams | undefined,
  context: PortalRequestContext,
  accept = "text/csv",
): Promise<string> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  try {
    const query = params && params.toString() ? `?${params.toString()}` : "";
    const response = await fetch(`${path}${query}`, {
      method: "GET",
      credentials: "include",
      headers: { Accept: accept, ...buildIdentityHeaders(context) },
      signal: controller.signal,
    });
    if (response.status === 403) {
      throw await apiErrorFromResponse(response);
    }
    if (response.status === 408 || response.status === 504) {
      throw new PortalTimeoutError();
    }
    if (!response.ok) {
      throw await apiErrorFromResponse(response);
    }
    return await response.text();
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") {
      throw new PortalTimeoutError();
    }
    throw error;
  } finally {
    clearTimeout(timer);
  }
}

async function requestAuth<T>(
  path: string,
  options: {
    method?: string;
    regionId?: string;
    csrfToken?: string;
    idempotencyKey?: string;
  } = {},
): Promise<T> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  try {
    const headers: Record<string, string> = { Accept: "application/json" };
    if (options.regionId) {
      headers["X-Region-Id"] = options.regionId;
    }
    if ((options.method ?? "GET") !== "GET") {
      headers["Idempotency-Key"] = options.idempotencyKey ?? generateIdempotencyKey();
      if (options.csrfToken) {
        headers["X-CSRF-Token"] = options.csrfToken;
      }
    }
    const response = await fetch(path, {
      method: options.method ?? "GET",
      credentials: "include",
      headers,
      signal: controller.signal,
    });
    if (response.status === 408 || response.status === 504) {
      throw new PortalTimeoutError();
    }
    if (!response.ok) {
      throw await apiErrorFromResponse(response);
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

export const OIDC_LOGIN_PATH = "/api/v1/auth/login";

export async function getAuthSession(params?: { regionId?: string }): Promise<PortalSession> {
  return requestAuth<PortalSession>("/api/v1/auth/session", { regionId: params?.regionId });
}

export async function getAccessOverview(
  params: PortalRequestContext,
): Promise<AccessOverview> {
  return requestJson<AccessOverview>("/api/v1/auth/access", undefined, params);
}

export async function refreshAuthSession(csrfToken: string): Promise<PortalSession> {
  return requestAuth<PortalSession>("/api/v1/auth/refresh", {
    method: "POST",
    csrfToken,
  });
}

export async function logoutAuthSession(csrfToken: string): Promise<PortalLogoutResponse> {
  return requestAuth<PortalLogoutResponse>("/api/v1/auth/logout", {
    method: "POST",
    csrfToken,
  });
}

/**
 * 发起 OIDC 登录：先手动探测登录入口，若未启用(503)或依赖不可用则留在登录页提示，
 * 避免浏览器跳转到原始 JSON 错误页；正常 302 时再导航到授权端点。
 */
export async function startOidcLogin(): Promise<void> {
  let response: Response;
  try {
    response = await fetch(OIDC_LOGIN_PATH, {
      method: "GET",
      credentials: "include",
      redirect: "manual",
    });
  } catch {
    throw new PortalTimeoutError();
  }
  if (
    response.type === "opaqueredirect" ||
    (response.status >= 300 && response.status < 400)
  ) {
    if (typeof window !== "undefined") {
      window.location.assign(OIDC_LOGIN_PATH);
    }
    return;
  }
  if (!response.ok) {
    throw await apiErrorFromResponse(response);
  }
  throw new PortalApiError("OIDC 登录入口返回了非预期响应", {
    status: response.status,
    traceId: response.headers?.get("X-Trace-Id") ?? undefined,
  });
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

export interface MarkFalsePositiveParams extends PortalRequestContext {
  resultId: string;
  reason: string;
  category?: FalsePositiveCategory;
  listId?: string;
  entryId?: string;
  idempotencyKey?: string;
}

/** 标记检测结果为独立误报（UC-05），联动名单解封、样例反馈与改进项。 */
export async function markFalsePositive(
  params: MarkFalsePositiveParams,
): Promise<MutationOutcome<FalsePositiveMarkResponse>> {
  const { tenantId, regionId, role, resultId, reason, category, listId, entryId, idempotencyKey } =
    params;
  const body: Record<string, unknown> = { resultId: resultId.trim(), reason: reason.trim() };
  if (category) {
    body.category = category;
  }
  if (listId?.trim() && entryId?.trim()) {
    body.listId = listId.trim();
    body.entryId = entryId.trim();
  }
  return requestJsonDetailed<FalsePositiveMarkResponse>(
    "/api/v1/false-positives",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface ListFalsePositivesParams extends PortalRequestContext {
  resultId?: string;
  ruleId?: string;
  category?: FalsePositiveCategory;
  page?: number;
  pageSize?: number;
}

export async function listFalsePositives(
  params: ListFalsePositivesParams,
): Promise<Required<BffPage<FalsePositiveReview>>> {
  const { tenantId, regionId, role, resultId, ruleId, category, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (resultId?.trim()) {
    query.set("resultId", resultId.trim());
  }
  if (ruleId?.trim()) {
    query.set("ruleId", ruleId.trim());
  }
  if (category) {
    query.set("category", category);
  }
  return fetchPage<FalsePositiveReview>("/api/v1/false-positives", query, {
    tenantId,
    regionId,
    role,
  });
}

export interface ListFalsePositiveSamplesParams extends PortalRequestContext {
  ruleId?: string;
  resultId?: string;
  page?: number;
  pageSize?: number;
}

export async function listFalsePositiveSamples(
  params: ListFalsePositiveSamplesParams,
): Promise<Required<BffPage<RuleSample>>> {
  const { tenantId, regionId, role, ruleId, resultId, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (ruleId?.trim()) {
    query.set("ruleId", ruleId.trim());
  }
  if (resultId?.trim()) {
    query.set("resultId", resultId.trim());
  }
  return fetchPage<RuleSample>("/api/v1/false-positive-samples", query, {
    tenantId,
    regionId,
    role,
  });
}

export interface ListImprovementItemsParams extends PortalRequestContext {
  ruleId?: string;
  status?: ImprovementStatus;
  page?: number;
  pageSize?: number;
}

export async function listImprovementItems(
  params: ListImprovementItemsParams,
): Promise<Required<BffPage<ImprovementItem>>> {
  const { tenantId, regionId, role, ruleId, status, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (ruleId?.trim()) {
    query.set("ruleId", ruleId.trim());
  }
  if (status) {
    query.set("status", status);
  }
  return fetchPage<ImprovementItem>("/api/v1/improvement-items", query, {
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

export interface ApproveActionParams extends PortalRequestContext {
  actionId: string;
  approved: boolean;
  note: string;
  validUntil?: string;
  changeTicket?: string;
  idempotencyKey?: string;
}

/**
 * 高风险动作审批（FR-ENF-05）：审批决定、意见、生效窗口与单人替代变更单号
 * 由 BFF 写入审批记录与审计；幂等键用于安全重放。
 */
export async function approveAction(
  params: ApproveActionParams,
): Promise<MutationOutcome<Action>> {
  const { actionId, approved, note, validUntil, changeTicket, idempotencyKey, ...context } =
    params;
  const body: Record<string, unknown> = { approved, note };
  if (validUntil?.trim()) {
    body.validUntil = validUntil.trim();
  }
  if (changeTicket?.trim()) {
    body.changeTicket = changeTicket.trim();
  }
  return requestJsonDetailed<Action>(
    `/api/v1/actions/${encodeURIComponent(actionId)}:approve`,
    undefined,
    context,
    { method: "POST", body, idempotencyKey },
  );
}

export interface ListAlertsParams extends PortalRequestContext {
  state?: AlertState;
  level?: AlertLevel;
  source?: AlertSource;
  page?: number;
  pageSize?: number;
}

export async function listAlerts(params: ListAlertsParams): Promise<AlertListResult> {
  const { tenantId, regionId, role, state, level, source, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  if (state) {
    query.set("state", state);
  }
  if (level) {
    query.set("level", level);
  }
  if (source) {
    query.set("source", source);
  }
  return fetchPage<Alert>("/api/v1/alerts", query, {
    tenantId,
    regionId,
    role,
  });
}

export interface GetAlertParams extends PortalRequestContext {
  alertId: string;
}

export async function getAlert(params: GetAlertParams): Promise<Alert> {
  const { alertId, ...context } = params;
  return requestJson<Alert>(
    `/api/v1/alerts/${encodeURIComponent(alertId)}`,
    undefined,
    context,
  );
}

export type AlertTransitionAction = "ack" | "escalate" | "resolve" | "close";

export interface TransitionAlertParams extends PortalRequestContext {
  alertId: string;
  action: AlertTransitionAction;
  note: string;
  idempotencyKey?: string;
}

/**
 * 告警生命周期流转（FR-ALT-01/02）：非法迁移由服务端返回 409，
 * 控制面在成功后写入 alert.<action> 审计。
 */
export async function transitionAlert(
  params: TransitionAlertParams,
): Promise<MutationOutcome<Alert>> {
  const { alertId, action, note, idempotencyKey, ...context } = params;
  return requestJsonDetailed<Alert>(
    `/api/v1/alerts/${encodeURIComponent(alertId)}:${action}`,
    undefined,
    context,
    { method: "POST", body: { note }, idempotencyKey },
  );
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

export interface AuditArchiveItem {
  archiveId: string;
  tenantId: string;
  regionId: string;
  chainScope: string;
  archiveDate: string;
  fromSeq: number;
  toSeq: number;
  recordCount: number;
  prevHash: string;
  rootHash: string;
  objectKey: string;
  objectChecksum: string;
  objectSize: number;
  format: string;
  hotRetentionDays: number;
  retentionYears: number;
  deleteAfter: string;
  watermark: string;
  archivedAt: string;
  deletedAt?: string | null;
  deletionProofId?: string | null;
}

export interface AuditArchiveList {
  items: AuditArchiveItem[];
}

export interface AuditArchiveRunResult {
  archived: AuditArchiveItem[];
  anchor: Record<string, unknown> | null;
  pending: number;
  dropped: number;
  executedAt: string;
}

export interface AuditArchiveChainCheck {
  valid: boolean;
  chainScope: string;
  length: number;
  rootHash: string;
  problems: string[];
}

export interface AuditArchiveVerifyItem {
  archiveId: string;
  objectKey: string;
  deleted: boolean;
  deletionProofId?: string | null;
  checksumValid: boolean;
  chainValid: boolean;
  valid: boolean;
  problems: string[];
}

export interface AuditAnchorVerifyItem {
  anchorDate: string;
  chainLength: number;
  rootHash: string;
  checksumValid: boolean;
  chainMatch: boolean;
  valid: boolean;
  problems: string[];
}

export interface AuditDeletionProofVerifyItem {
  proofId: string;
  objectKey: string;
  checksumValid: boolean;
  contentValid: boolean;
  valid: boolean;
  problems: string[];
}

export interface AuditArchiveVerifyResult {
  valid: boolean;
  chain: AuditArchiveChainCheck;
  archives: AuditArchiveVerifyItem[];
  anchors: AuditAnchorVerifyItem[];
  deletionProofs: AuditDeletionProofVerifyItem[];
  problems: string[];
  checkedAt: string;
}

export type AuditDeletionProofRecord = AuditComponents["schemas"]["AuditDeletionProofRecord"];
export type RegionAuditAnchorStatus = AuditComponents["schemas"]["RegionAuditAnchorStatus"];
export type AuditArchiveDeleteResult = AuditComponents["schemas"]["AuditArchiveDeleteResponse"];
export type AuditExportRequest = AuditComponents["schemas"]["AuditExportRequest"];
export type AuditExportResult = AuditComponents["schemas"]["AuditExportResult"];

export interface AuditArchiveScope {
  tenantId: string;
  regionId: string;
  role: RoleId;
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

export async function listAuditArchives(context: AuditArchiveScope): Promise<AuditArchiveList> {
  const body = await requestJson<AuditComponents["schemas"]["AuditArchiveListResponse"]>(
    "/api/v1/audit:archives",
    undefined,
    context,
  );
  return { items: (body.items ?? []) as unknown as AuditArchiveItem[] };
}

export async function runAuditArchive(
  context: AuditArchiveScope,
): Promise<MutationOutcome<AuditArchiveRunResult>> {
  const outcome = await requestJsonDetailed<AuditArchiveRunResult>(
    "/api/v1/audit:archives:run",
    undefined,
    context,
    { method: "POST" },
  );
  return { data: outcome.data, replayed: outcome.replayed };
}

export async function verifyAuditArchives(
  context: AuditArchiveScope,
): Promise<AuditArchiveVerifyResult> {
  const body = await requestJson<AuditArchiveVerifyResult>(
    "/api/v1/audit:archives:verify",
    undefined,
    context,
  );
  return {
    ...body,
    archives: body.archives ?? [],
    anchors: body.anchors ?? [],
    deletionProofs: body.deletionProofs ?? [],
    problems: body.problems ?? [],
  };
}

export interface DeleteExpiredAuditArchivesParams extends AuditArchiveScope {
  approvalId: string;
  purpose: string;
}

export async function deleteExpiredAuditArchives(
  params: DeleteExpiredAuditArchivesParams,
): Promise<MutationOutcome<AuditArchiveDeleteResult>> {
  const { tenantId, regionId, role, approvalId, purpose } = params;
  const outcome = await requestJsonDetailed<AuditArchiveDeleteResult>(
    "/api/v1/audit:archives:delete",
    undefined,
    { tenantId, regionId, role },
    {
      method: "POST",
      body: { approvalId: approvalId.trim(), purpose: purpose.trim() },
    },
  );
  return { data: outcome.data, replayed: outcome.replayed };
}

export async function listAuditDeletionProofs(
  context: AuditArchiveScope,
): Promise<{ items: AuditDeletionProofRecord[] }> {
  const body = await requestJson<{
    items?: AuditDeletionProofRecord[];
  }>("/api/v1/audit:deletion-proofs", undefined, context);
  return { items: body.items ?? [] };
}

export async function getRegionAuditAnchors(
  context: AuditArchiveScope,
): Promise<RegionAuditAnchorStatus> {
  const body = await requestJson<RegionAuditAnchorStatus>(
    "/api/v1/audit:region-anchors",
    undefined,
    context,
  );
  return {
    ...body,
    anchors: body.anchors ?? [],
    problems: body.problems ?? [],
  };
}

export interface ExportAuditRecordsParams extends AuditArchiveScope {
  approvalId: string;
  purpose: string;
  from?: string;
  to?: string;
  actor?: string;
  action?: string;
  resource?: string;
}

export async function exportAuditRecords(
  params: ExportAuditRecordsParams,
): Promise<MutationOutcome<AuditExportResult>> {
  const { tenantId, regionId, role, approvalId, purpose, from, to, actor, action, resource } =
    params;
  const body: AuditExportRequest = {
    approvalId: approvalId.trim(),
    purpose: purpose.trim(),
    from: from ? `${from}T00:00:00Z` : null,
    to: to ? `${to}T23:59:59Z` : null,
    actor: actor?.trim() || null,
    action: action || null,
    resource: resource?.trim() || null,
  };
  const outcome = await requestJsonDetailed<AuditExportResult>(
    "/api/v1/audit:export",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body },
  );
  return { data: outcome.data, replayed: outcome.replayed };
}

// ---------------------------------------------------------------------------
// 规则治理（M1-07/M1-11）：校验、发布、审批、上报、回滚、期望状态与差异
// ---------------------------------------------------------------------------

export type RuleReleaseStatus = RuleComponents["schemas"]["RuleReleaseStatus"];
export type RolloutMode = RuleComponents["schemas"]["RolloutMode"];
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
  params: RuleContext & {
    rule: unknown;
    approvalId?: string;
    rolloutMode?: RolloutMode;
    canaryPercent?: number;
    effectiveFrom?: string;
    effectiveUntil?: string;
  },
): Promise<RuleRelease | RuleValidationResponse> {
  const {
    rule,
    approvalId,
    rolloutMode,
    canaryPercent,
    effectiveFrom,
    effectiveUntil,
    ...context
  } = params;
  const body: Record<string, unknown> = { rule };
  if (approvalId?.trim()) {
    body.approvalId = approvalId.trim();
  }
  if (rolloutMode) {
    body.rolloutMode = rolloutMode;
  }
  if (typeof canaryPercent === "number" && Number.isFinite(canaryPercent)) {
    body.canaryPercent = canaryPercent;
  }
  if (effectiveFrom?.trim()) {
    body.effectiveFrom = effectiveFrom.trim();
  }
  if (effectiveUntil?.trim()) {
    body.effectiveUntil = effectiveUntil.trim();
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
// M3-12 / M3-04 名单高级能力（经控制面 BFF 转发，响应不返回 L3 明文）
// ---------------------------------------------------------------------------

export interface ListListsParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
  state?: ListState;
  name?: string;
}

export async function listLists(
  params: ListListsParams,
): Promise<ListComponents["schemas"]["ListPage"]> {
  const { tenantId, regionId, role, state, name, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  if (state) {
    query.set("state", state);
  }
  if (name?.trim()) {
    query.set("name", name.trim());
  }
  return fetchPage<ListRecord>("/api/v1/lists", query, { tenantId, regionId, role });
}

export interface ListEntriesParams extends PortalRequestContext {
  listId: string;
  page?: number;
  pageSize?: number;
  state?: ListEntryState;
}

export async function listListEntries(
  params: ListEntriesParams,
): Promise<ListComponents["schemas"]["EntryPage"]> {
  const { tenantId, regionId, role, listId, state, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  if (state) {
    query.set("state", state);
  }
  return fetchPage<ListEntry>(
    `/api/v1/lists/${encodeURIComponent(listId)}/entries`,
    query,
    { tenantId, regionId, role },
  );
}

export interface CreateListParams extends PortalRequestContext {
  name: string;
  matchType: ListMatchType;
  targetRegions?: string[];
  source?: string;
  description?: string;
  effectiveFrom?: string;
  effectiveUntil?: string;
  expireAt?: string;
  idempotencyKey?: string;
}

export async function createList(params: CreateListParams): Promise<MutationOutcome<ListRecord>> {
  const {
    tenantId,
    regionId,
    role,
    idempotencyKey,
    name,
    matchType,
    targetRegions,
    source,
    description,
    effectiveFrom,
    effectiveUntil,
    expireAt,
  } = params;
  const body: Record<string, unknown> = { name: name.trim(), matchType };
  if (targetRegions?.length) {
    body.targetRegions = targetRegions;
  }
  if (source?.trim()) {
    body.source = source.trim();
  }
  if (description?.trim()) {
    body.description = description.trim();
  }
  if (effectiveFrom?.trim()) {
    body.effectiveFrom = effectiveFrom.trim();
  }
  if (effectiveUntil?.trim()) {
    body.effectiveUntil = effectiveUntil.trim();
  }
  if (expireAt?.trim()) {
    body.expireAt = expireAt.trim();
  }
  return requestJsonDetailed<ListRecord>("/api/v1/lists", undefined, {
    tenantId,
    regionId,
    role,
  }, { method: "POST", body, idempotencyKey });
}

export interface ImportListEntriesParams extends PortalRequestContext {
  listId: string;
  format: ListFormat;
  mode: ListImportMode;
  content: string;
  idempotencyKey?: string;
}

export async function importListEntries(
  params: ImportListEntriesParams,
): Promise<MutationOutcome<ListImportReport>> {
  const { tenantId, regionId, role, listId, format, mode, content, idempotencyKey } = params;
  return requestJsonDetailed<ListImportReport>(
    `/api/v1/lists/${encodeURIComponent(listId)}/entries:import`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: { format, mode, content }, idempotencyKey },
  );
}

export interface UnblockListEntryParams extends PortalRequestContext {
  listId: string;
  entryId?: string;
  value?: string;
  reason: string;
  idempotencyKey?: string;
}

export async function unblockListEntry(
  params: UnblockListEntryParams,
): Promise<MutationOutcome<ListUnblockResult>> {
  const { tenantId, regionId, role, listId, entryId, value, reason, idempotencyKey } = params;
  const body: Record<string, unknown> = { reason: reason.trim() };
  if (entryId?.trim()) {
    body.entryId = entryId.trim();
  }
  if (value?.trim()) {
    body.value = value.trim();
  }
  return requestJsonDetailed<ListUnblockResult>(
    `/api/v1/lists/${encodeURIComponent(listId)}/entries:unblock`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface RotateListDekParams extends PortalRequestContext {
  listId: string;
  idempotencyKey?: string;
}

export async function rotateListDek(
  params: RotateListDekParams,
): Promise<MutationOutcome<ListRotateDekResult>> {
  const { tenantId, regionId, role, listId, idempotencyKey } = params;
  return requestJsonDetailed<ListRotateDekResult>(
    `/api/v1/lists/${encodeURIComponent(listId)}/dek:rotate`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function reclaimLists(
  params: PortalRequestContext & { idempotencyKey?: string },
): Promise<MutationOutcome<ListReclaimResult>> {
  const { tenantId, regionId, role, idempotencyKey } = params;
  return requestJsonDetailed<ListReclaimResult>(
    "/api/v1/lists:reclaim",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

// ---------------------------------------------------------------------------
// M3-12 / M3-05 区域联邦聚合查询（仅聚合结果，明细不出域）
// ---------------------------------------------------------------------------

export interface QueryRegionFederationParams extends PortalRequestContext {
  targetRegionId: string;
  verdict?: Verdict;
  riskLevel?: RiskLevel;
  ruleId?: string;
  startTime?: string;
  endTime?: string;
  idempotencyKey?: string;
}

export async function queryRegionFederation(
  params: QueryRegionFederationParams,
): Promise<FederationAggregate> {
  const {
    tenantId,
    regionId,
    role,
    targetRegionId,
    verdict,
    riskLevel,
    ruleId,
    startTime,
    endTime,
    idempotencyKey,
  } = params;
  const body: Record<string, unknown> = {};
  if (verdict) {
    body.verdict = verdict;
  }
  if (riskLevel) {
    body.riskLevel = riskLevel;
  }
  if (ruleId?.trim()) {
    body.ruleId = ruleId.trim();
  }
  if (startTime?.trim()) {
    body.startTime = startTime.trim();
  }
  if (endTime?.trim()) {
    body.endTime = endTime.trim();
  }
  const outcome = await requestJsonDetailed<FederationAggregate>(
    `/api/v1/regions/${encodeURIComponent(targetRegionId)}/query`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
  return outcome.data;
}

// ---------------------------------------------------------------------------
// M3-12 / M3-02 区域自治与对账（控制面 BFF）
// ---------------------------------------------------------------------------

export interface RegionAutonomyParams extends PortalRequestContext {
  regionId: string;
}

export async function getAutonomyStatus(
  params: RegionAutonomyParams,
): Promise<AutonomyStatus> {
  const { tenantId, regionId, role } = params;
  return requestJson<AutonomyStatus>(
    `/api/v1/regions/${encodeURIComponent(regionId)}/autonomy/status`,
    undefined,
    { tenantId, regionId, role },
  );
}

export async function reconcileAutonomy(
  params: RegionAutonomyParams & { idempotencyKey?: string },
): Promise<MutationOutcome<AutonomyReport>> {
  const { tenantId, regionId, role, idempotencyKey } = params;
  return requestJsonDetailed<AutonomyReport>(
    `/api/v1/regions/${encodeURIComponent(regionId)}/autonomy/reconcile`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function confirmAutonomyConflict(
  params: RegionAutonomyParams & { ruleId: string; idempotencyKey?: string },
): Promise<MutationOutcome<AutonomyConflictItem>> {
  const { tenantId, regionId, role, ruleId, idempotencyKey } = params;
  return requestJsonDetailed<AutonomyConflictItem>(
    `/api/v1/regions/${encodeURIComponent(regionId)}/autonomy/conflicts/${encodeURIComponent(ruleId)}:confirm`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function exportAutonomyDiff(params: RegionAutonomyParams): Promise<string> {
  const { tenantId, regionId, role } = params;
  return requestText(
    `/api/v1/regions/${encodeURIComponent(regionId)}/autonomy/diff`,
    undefined,
    { tenantId, regionId, role },
  );
}


// ---------------------------------------------------------------------------
// M3-08 报表与订阅（仅聚合指标，不含设备明细）
// ---------------------------------------------------------------------------

export interface ReportQueryParams extends PortalRequestContext {
  from?: string;
  to?: string;
  timezone?: string;
  ruleId?: string;
  page?: number;
  pageSize?: number;
}

export async function getComplianceReport(
  params: ReportQueryParams,
): Promise<ComplianceReportPage> {
  const { tenantId, regionId, role, from, to, timezone, ruleId, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  if (from?.trim()) {
    query.set("from", from.trim());
  }
  if (to?.trim()) {
    query.set("to", to.trim());
  }
  if (timezone?.trim()) {
    query.set("timezone", timezone.trim());
  }
  if (ruleId?.trim()) {
    query.set("ruleId", ruleId.trim());
  }
  return requestJson<ComplianceReportPage>("/api/v1/reports/compliance", query, {
    tenantId,
    regionId,
    role,
  });
}

export interface RegionComparisonParams extends PortalRequestContext {
  from?: string;
  to?: string;
  timezone?: string;
}

export async function getRegionReportComparison(
  params: RegionComparisonParams,
): Promise<RegionComparison> {
  const { tenantId, regionId, role, from, to, timezone } = params;
  const query = new URLSearchParams();
  if (from?.trim()) {
    query.set("from", from.trim());
  }
  if (to?.trim()) {
    query.set("to", to.trim());
  }
  if (timezone?.trim()) {
    query.set("timezone", timezone.trim());
  }
  return requestJson<RegionComparison>("/api/v1/reports/regions", query, {
    tenantId,
    regionId,
    role,
  });
}

export interface ExportReportParams extends PortalRequestContext {
  approvalId: string;
  purpose: string;
  from?: string;
  to?: string;
  timezone?: string;
  ruleId?: string;
  idempotencyKey?: string;
}

export async function exportReport(
  params: ExportReportParams,
): Promise<MutationOutcome<ReportExportResult>> {
  const { tenantId, regionId, role, approvalId, purpose, from, to, timezone, ruleId, idempotencyKey } =
    params;
  const body: Record<string, unknown> = {
    approvalId: approvalId.trim(),
    purpose: purpose.trim(),
  };
  if (from?.trim()) {
    body.from = from.trim();
  }
  if (to?.trim()) {
    body.to = to.trim();
  }
  if (timezone?.trim()) {
    body.timezone = timezone.trim();
  }
  if (ruleId?.trim()) {
    body.ruleId = ruleId.trim();
  }
  return requestJsonDetailed<ReportExportResult>(
    "/api/v1/reports/export",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface ListReportSubscriptionsParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
}

export async function listReportSubscriptions(
  params: ListReportSubscriptionsParams,
): Promise<ReportSubscriptionListResult> {
  const { tenantId, regionId, role, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  return requestJson<ReportSubscriptionListResult>(
    "/api/v1/reports/subscriptions",
    query,
    { tenantId, regionId, role },
  );
}

export interface ReportSubscriptionInput {
  name: string;
  schedule: "HOURLY" | "DAILY" | "WEEKLY";
  timezone?: string;
  ruleId?: string;
  channel: "LOG" | "WEBHOOK";
  target?: string;
  enabled?: boolean;
}

export interface CreateReportSubscriptionParams extends PortalRequestContext {
  subscription: ReportSubscriptionInput;
  idempotencyKey?: string;
}

export async function createReportSubscription(
  params: CreateReportSubscriptionParams,
): Promise<MutationOutcome<ReportSubscription>> {
  const { tenantId, regionId, role, subscription, idempotencyKey } = params;
  return requestJsonDetailed<ReportSubscription>(
    "/api/v1/reports/subscriptions",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: subscriptionBody(subscription), idempotencyKey },
  );
}

export interface UpdateReportSubscriptionParams extends PortalRequestContext {
  subscriptionId: string;
  subscription: ReportSubscriptionInput;
  idempotencyKey?: string;
}

export async function updateReportSubscription(
  params: UpdateReportSubscriptionParams,
): Promise<MutationOutcome<ReportSubscription>> {
  const { tenantId, regionId, role, subscriptionId, subscription, idempotencyKey } = params;
  return requestJsonDetailed<ReportSubscription>(
    `/api/v1/reports/subscriptions/${encodeURIComponent(subscriptionId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "PUT", body: subscriptionBody(subscription), idempotencyKey },
  );
}

export interface RunReportSubscriptionParams extends PortalRequestContext {
  subscriptionId: string;
  idempotencyKey?: string;
}

export async function runReportSubscription(
  params: RunReportSubscriptionParams,
): Promise<MutationOutcome<ReportSubscriptionRun>> {
  const { tenantId, regionId, role, subscriptionId, idempotencyKey } = params;
  return requestJsonDetailed<ReportSubscriptionRun>(
    `/api/v1/reports/subscriptions/${encodeURIComponent(subscriptionId)}:run`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export interface ListReportSubscriptionRunsParams extends PortalRequestContext {
  subscriptionId: string;
  page?: number;
  pageSize?: number;
}

export async function listReportSubscriptionRuns(
  params: ListReportSubscriptionRunsParams,
): Promise<ReportSubscriptionRunListResult> {
  const { tenantId, regionId, role, subscriptionId, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  return requestJson<ReportSubscriptionRunListResult>(
    `/api/v1/reports/subscriptions/${encodeURIComponent(subscriptionId)}/runs`,
    query,
    { tenantId, regionId, role },
  );
}

function subscriptionBody(subscription: ReportSubscriptionInput): Record<string, unknown> {
  const body: Record<string, unknown> = {
    name: subscription.name.trim(),
    schedule: subscription.schedule,
    channel: subscription.channel,
  };
  if (subscription.timezone?.trim()) {
    body.timezone = subscription.timezone.trim();
  }
  if (subscription.ruleId?.trim()) {
    body.ruleId = subscription.ruleId.trim();
  }
  if (subscription.channel === "WEBHOOK" && subscription.target?.trim()) {
    body.target = subscription.target.trim();
  }
  if (subscription.enabled !== undefined) {
    body.enabled = subscription.enabled;
  }
  return body;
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
