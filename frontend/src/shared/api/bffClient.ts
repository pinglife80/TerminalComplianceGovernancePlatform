import { tr } from "../portal/text";
import type { components as ActionComponents } from "../../api/generated/actions";
import type { components as AlertComponents } from "../../api/generated/alerts";
import type { components as AuditComponents } from "../../api/generated/audit";
import type { components as AuthComponents } from "../../api/generated/auth";
import type { components as AutonomyComponents } from "../../api/generated/autonomy";
import type { components as ComplianceComponents } from "../../api/generated/compliance-results";
import type { components as ConfigComponents } from "../../api/generated/configs";
import type { components as ControlComponents } from "../../api/generated/control";
import type { components as DeviceComponents } from "../../api/generated/devices";
import type { components as FalsePositiveComponents } from "../../api/generated/false-positives";
import type { components as FederationComponents } from "../../api/generated/federation";
import type { components as FingerprintComponents } from "../../api/generated/fingerprints";
import type { components as GovernanceComponents } from "../../api/generated/governance";
import type { components as IngestComponents } from "../../api/generated/ingest";
import type { components as ListComponents } from "../../api/generated/lists";
import type { components as ModelComponents } from "../../api/generated/models";
import type { components as OperationComponents } from "../../api/generated/operations";
import type { components as PoliciesComponents } from "../../api/generated/policies";
import type { components as PortalComponents } from "../../api/generated/portal";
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
export type AlertMaintenanceWindow = AlertComponents["schemas"]["MaintenanceWindow"];
export type AlertMaintenanceWindowPage = AlertComponents["schemas"]["MaintenanceWindowPage"];
export type AlertSuppressionRule = AlertComponents["schemas"]["SuppressionRule"];
export type AlertSuppressionRulePage = AlertComponents["schemas"]["SuppressionRulePage"];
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
export type DeviceIdentityBinding = DeviceComponents["schemas"]["DeviceIdentityBinding"];
export type DeviceIdentityBindingList =
  DeviceComponents["schemas"]["DeviceIdentityBindingList"];
export type IdentityConflict = DeviceComponents["schemas"]["IdentityConflict"];
export type IdentityConflictList = DeviceComponents["schemas"]["IdentityConflictList"];
export type IdentityConflictStatus = IdentityConflict["status"];
export type IPPool = DeviceComponents["schemas"]["IPPool"];
export type IPPoolList = DeviceComponents["schemas"]["IPPoolList"];
export type IPPoolCreateInput = DeviceComponents["schemas"]["IPPoolCreateRequest"];
export type DeviceMergeOperation = DeviceComponents["schemas"]["DeviceMergeOperation"];
export type DeviceMergeHistoryPage = DeviceComponents["schemas"]["DeviceMergeHistoryPage"];
export type ACLConfigEntry = DeviceComponents["schemas"]["ACLConfigEntry"];
export type DeviceConfigSnapshot = DeviceComponents["schemas"]["DeviceConfigSnapshot"];
export type DeviceConfigSnapshotList = DeviceComponents["schemas"]["DeviceConfigSnapshotList"];
export type DeviceConfigSnapshotDiff = DeviceComponents["schemas"]["DeviceConfigSnapshotDiff"];
export type DeviceConfigSnapshotRestoreResult =
  DeviceComponents["schemas"]["DeviceConfigSnapshotRestoreResult"];
export type FingerprintSignalType = FingerprintComponents["schemas"]["FingerprintSignalType"];
export type FingerprintMatchType = FingerprintComponents["schemas"]["FingerprintMatchType"];
export type FingerprintRule = FingerprintComponents["schemas"]["FingerprintRule"];
export type FingerprintRuleList = FingerprintComponents["schemas"]["FingerprintRuleList"];
export type FingerprintReviewStatus = FingerprintComponents["schemas"]["FingerprintReviewStatus"];
export type FingerprintReview = FingerprintComponents["schemas"]["FingerprintReview"];
export type FingerprintReviewList = FingerprintComponents["schemas"]["FingerprintReviewList"];
export type FingerprintAccuracy = FingerprintComponents["schemas"]["FingerprintAccuracy"];

export type ListRecord = ListComponents["schemas"]["ListResponse"];
export type ListEntry = ListComponents["schemas"]["EntryResponse"];
export type ListImportReport = ListComponents["schemas"]["ImportReport"];
export type ListRowError = ListComponents["schemas"]["RowError"];
export type ListUnblockResult = ListComponents["schemas"]["UnblockResult"];
export type ListRevokeResult = ListComponents["schemas"]["RevokeEntriesResult"];
export type ListRotateDekResult = ListComponents["schemas"]["RotateDEKResult"];
export type ListReclaimResult = ListComponents["schemas"]["ReclaimResult"];
export type ListFormat = ListComponents["schemas"]["ImportFormat"];
export type ListImportMode = ListComponents["schemas"]["ImportMode"];
export type ListMatchType = ListComponents["schemas"]["MatchType"];
export type ListState = ListComponents["schemas"]["ListState"];
export type ListEntryState = ListComponents["schemas"]["EntryState"];
export type PolicyActionType = PoliciesComponents["schemas"]["PolicyActionType"];
export type PolicyBinding = PoliciesComponents["schemas"]["PolicyBinding"];
export type PolicyRolloutMode = PoliciesComponents["schemas"]["PolicyRolloutMode"];
export type PolicyRecord = PoliciesComponents["schemas"]["Policy"];
export type PolicyPage = PoliciesComponents["schemas"]["PolicyPage"];
export type PolicyVersion = PoliciesComponents["schemas"]["PolicyVersion"];
export type PolicyDiff = PoliciesComponents["schemas"]["PolicyDiff"];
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
export type ModelGovernancePage = ModelComponents["schemas"]["ModelGovernancePage"];
export type ModelGovernanceSummary = ModelComponents["schemas"]["ModelGovernanceSummary"];
export type ModelGovernanceDetail = ModelComponents["schemas"]["ModelGovernanceDetail"];
export type ModelGovernanceVersion = ModelComponents["schemas"]["ModelGovernanceVersion"];
export type ModelGovernanceRouting = ModelComponents["schemas"]["ModelGovernanceRouting"];
export type ModelGovernanceDriftRecord = ModelComponents["schemas"]["ModelGovernanceDriftRecord"];
export type ModelRoutingView = ModelComponents["schemas"]["ModelRoutingView"];
export type ModelDriftResult = ModelComponents["schemas"]["ModelDriftResult"];
export type ModelRegisterInput = ModelComponents["schemas"]["ModelRegisterRequest"];
export type ModelPublishInput = ModelComponents["schemas"]["ModelPublishRequest"];
export type ModelRollbackInput = ModelComponents["schemas"]["ModelRollbackRequest"];
export type ModelDriftInput = ModelComponents["schemas"]["ModelDriftRequest"];
export type EmergencyStopScope = ControlComponents["schemas"]["EmergencyStopScope"];
export type EmergencyStopView = ControlComponents["schemas"]["EmergencyStopView"];
export type EmergencyStopStatus = ControlComponents["schemas"]["EmergencyStopStatus"];
export type EmergencyMode = ControlComponents["schemas"]["EmergencyMode"];
export type EmergencyModeStatus = ControlComponents["schemas"]["EmergencyModeStatus"];
export type GovernanceStatus = GovernanceComponents["schemas"]["GovernanceStatus"];
export type CrossBorderPolicy = GovernanceComponents["schemas"]["CrossBorderPolicy"];
export type RegionView = GovernanceComponents["schemas"]["RegionView"];
export type TenantView = GovernanceComponents["schemas"]["TenantView"];
export type TenantPage = GovernanceComponents["schemas"]["TenantPage"];
export type ConfigVersion = ConfigComponents["schemas"]["ConfigVersion"];
export type ConfigVersionPage = ConfigComponents["schemas"]["ConfigVersionPage"];
export type ConfigRolloutMode = ConfigComponents["schemas"]["ConfigRolloutMode"];
export type ConfigVersionStatus = ConfigComponents["schemas"]["ConfigVersionStatus"];
export type DatasourceModel = IngestComponents["schemas"]["Datasource"];
export type DatasourceProtocol = IngestComponents["schemas"]["DatasourceProtocol"];
export type DatasourceMode = IngestComponents["schemas"]["DatasourceMode"];
export type DatasourcePage = IngestComponents["schemas"]["DatasourcePage"];
export type DatasourceTestResult = IngestComponents["schemas"]["DatasourceTestResult"];
export type CollectionTask = IngestComponents["schemas"]["CollectionTask"];
export type TaskPage = IngestComponents["schemas"]["TaskPage"];
export type TaskRun = IngestComponents["schemas"]["TaskRun"];
export type TaskRunPage = IngestComponents["schemas"]["TaskRunPage"];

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
  const baseMessage = body.message || tr("BFF 请求失败（HTTP __p0__）", { p0: response.status });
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
  throw new PortalApiError(tr("OIDC 登录入口返回了非预期响应"), {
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

export async function listDeviceIdentities(
  params: PortalRequestContext & { deviceIdHash: string },
): Promise<DeviceIdentityBindingList> {
  const { tenantId, regionId, role, deviceIdHash } = params;
  return requestJson<DeviceIdentityBindingList>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/identities`,
    undefined,
    { tenantId, regionId, role },
  );
}

export interface ListIdentityConflictsParams extends PortalRequestContext {
  status?: IdentityConflictStatus;
}

export async function listIdentityConflicts(
  params: ListIdentityConflictsParams,
): Promise<IdentityConflictList> {
  const { tenantId, regionId, role, status } = params;
  const query = status ? new URLSearchParams({ status }) : undefined;
  return requestJson<IdentityConflictList>("/api/v1/identity-conflicts", query, {
    tenantId,
    regionId,
    role,
  });
}

export interface ResolveIdentityConflictParams extends PortalRequestContext {
  conflictId: string;
  decision: "CONFIRMED" | "DISMISSED";
  note?: string;
  idempotencyKey?: string;
}

export async function resolveIdentityConflict(
  params: ResolveIdentityConflictParams,
): Promise<MutationOutcome<IdentityConflict>> {
  const { tenantId, regionId, role, conflictId, decision, note, idempotencyKey } = params;
  const body: Record<string, unknown> = { decision };
  if (note?.trim()) body.note = note.trim();
  return requestJsonDetailed<IdentityConflict>(
    `/api/v1/identity-conflicts/${encodeURIComponent(conflictId)}/resolve`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listIPPools(context: PortalRequestContext): Promise<IPPoolList> {
  const { tenantId, regionId, role } = context;
  return requestJson<IPPoolList>("/api/v1/ip-pools", undefined, {
    tenantId,
    regionId,
    role,
  });
}

export interface CreateIPPoolParams extends PortalRequestContext {
  pool: IPPoolCreateInput;
  idempotencyKey?: string;
}

export async function createIPPool(
  params: CreateIPPoolParams,
): Promise<MutationOutcome<IPPool>> {
  const { tenantId, regionId, role, pool, idempotencyKey } = params;
  const body: Record<string, unknown> = {
    name: pool.name.trim(),
    cidr: pool.cidr.trim(),
  };
  if (pool.vlan?.trim()) body.vlan = pool.vlan.trim();
  if (pool.description?.trim()) body.description = pool.description.trim();
  return requestJsonDetailed<IPPool>(
    "/api/v1/ip-pools",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listDeviceMerges(
  params: PortalRequestContext & { targetDeviceIdHash: string },
): Promise<DeviceMergeHistoryPage> {
  const { tenantId, regionId, role, targetDeviceIdHash } = params;
  return requestJson<DeviceMergeHistoryPage>(
    `/api/v1/devices/${encodeURIComponent(targetDeviceIdHash)}/merges`,
    undefined,
    { tenantId, regionId, role },
  );
}

export interface MergeDeviceParams extends PortalRequestContext {
  targetDeviceIdHash: string;
  sourceDeviceIdHash: string;
  reason?: string;
  idempotencyKey?: string;
}

export async function mergeDevice(
  params: MergeDeviceParams,
): Promise<MutationOutcome<DeviceMergeOperation>> {
  const { tenantId, regionId, role, targetDeviceIdHash, sourceDeviceIdHash, reason, idempotencyKey } =
    params;
  const body: Record<string, unknown> = { sourceDeviceIdHash: sourceDeviceIdHash.trim() };
  if (reason?.trim()) body.reason = reason.trim();
  return requestJsonDetailed<DeviceMergeOperation>(
    `/api/v1/devices/${encodeURIComponent(targetDeviceIdHash)}/merge`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface SplitDeviceParams extends PortalRequestContext {
  targetDeviceIdHash: string;
  mergeId?: string;
  sourceDeviceIdHash?: string;
  reason?: string;
  idempotencyKey?: string;
}

export async function splitDevice(
  params: SplitDeviceParams,
): Promise<MutationOutcome<DeviceMergeOperation>> {
  const {
    tenantId,
    regionId,
    role,
    targetDeviceIdHash,
    mergeId,
    sourceDeviceIdHash,
    reason,
    idempotencyKey,
  } = params;
  const body: Record<string, unknown> = {};
  if (mergeId?.trim()) body.mergeId = mergeId.trim();
  if (sourceDeviceIdHash?.trim()) body.sourceDeviceIdHash = sourceDeviceIdHash.trim();
  if (reason?.trim()) body.reason = reason.trim();
  return requestJsonDetailed<DeviceMergeOperation>(
    `/api/v1/devices/${encodeURIComponent(targetDeviceIdHash)}/split`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listDeviceConfigSnapshots(
  params: PortalRequestContext & { deviceIdHash: string },
): Promise<DeviceConfigSnapshotList> {
  const { tenantId, regionId, role, deviceIdHash } = params;
  return requestJson<DeviceConfigSnapshotList>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/config-snapshots`,
    undefined,
    { tenantId, regionId, role },
  );
}

export interface CaptureDeviceConfigSnapshotParams extends PortalRequestContext {
  deviceIdHash: string;
  label?: string;
  reason?: string;
  idempotencyKey?: string;
}

export async function captureDeviceConfigSnapshot(
  params: CaptureDeviceConfigSnapshotParams,
): Promise<MutationOutcome<DeviceConfigSnapshot>> {
  const { tenantId, regionId, role, deviceIdHash, label, reason, idempotencyKey } = params;
  const body: Record<string, unknown> = {};
  if (label?.trim()) body.label = label.trim();
  if (reason?.trim()) body.reason = reason.trim();
  return requestJsonDetailed<DeviceConfigSnapshot>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/config-snapshots`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface DiffDeviceConfigSnapshotParams extends PortalRequestContext {
  deviceIdHash: string;
  snapshotId: string;
  against?: string;
}

export async function diffDeviceConfigSnapshot(
  params: DiffDeviceConfigSnapshotParams,
): Promise<DeviceConfigSnapshotDiff> {
  const { tenantId, regionId, role, deviceIdHash, snapshotId, against } = params;
  const query = against?.trim() ? new URLSearchParams({ against: against.trim() }) : undefined;
  return requestJson<DeviceConfigSnapshotDiff>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/config-snapshots/${encodeURIComponent(snapshotId)}/diff`,
    query,
    { tenantId, regionId, role },
  );
}

export interface RestoreDeviceConfigSnapshotParams extends PortalRequestContext {
  deviceIdHash: string;
  snapshotId: string;
  reason?: string;
  idempotencyKey?: string;
}

export async function restoreDeviceConfigSnapshot(
  params: RestoreDeviceConfigSnapshotParams,
): Promise<MutationOutcome<DeviceConfigSnapshotRestoreResult>> {
  const { tenantId, regionId, role, deviceIdHash, snapshotId, reason, idempotencyKey } = params;
  const body: Record<string, unknown> = {};
  if (reason?.trim()) body.reason = reason.trim();
  return requestJsonDetailed<DeviceConfigSnapshotRestoreResult>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/config-snapshots/${encodeURIComponent(snapshotId)}/restore`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listFingerprints(
  context: PortalRequestContext,
): Promise<FingerprintRuleList> {
  const { tenantId, regionId, role } = context;
  return requestJson<FingerprintRuleList>("/api/v1/fingerprints", undefined, {
    tenantId,
    regionId,
    role,
  });
}

export interface FingerprintRuleInput {
  fingerprintId?: string;
  name: string;
  signalType: FingerprintSignalType;
  matchType: FingerprintMatchType;
  pattern: string;
  deviceType: string;
  vendor?: string;
  model?: string;
  osType?: string;
  confidence: number;
  priority?: number;
  enabled?: boolean;
}

export interface UpsertFingerprintParams extends PortalRequestContext {
  rule: FingerprintRuleInput;
  idempotencyKey?: string;
}

export async function upsertFingerprint(
  params: UpsertFingerprintParams,
): Promise<MutationOutcome<FingerprintRule>> {
  const { tenantId, regionId, role, rule, idempotencyKey } = params;
  const body: Record<string, unknown> = {
    name: rule.name.trim(),
    signalType: rule.signalType,
    matchType: rule.matchType,
    pattern: rule.pattern.trim(),
    deviceType: rule.deviceType.trim(),
    confidence: rule.confidence,
  };
  if (rule.fingerprintId?.trim()) body.fingerprintId = rule.fingerprintId.trim();
  if (rule.vendor?.trim()) body.vendor = rule.vendor.trim();
  if (rule.model?.trim()) body.model = rule.model.trim();
  if (rule.osType?.trim()) body.osType = rule.osType.trim();
  if (rule.priority !== undefined) body.priority = rule.priority;
  if (rule.enabled !== undefined) body.enabled = rule.enabled;
  return requestJsonDetailed<FingerprintRule>(
    "/api/v1/fingerprints",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function getFingerprintAccuracy(
  context: PortalRequestContext,
): Promise<FingerprintAccuracy> {
  const { tenantId, regionId, role } = context;
  return requestJson<FingerprintAccuracy>("/api/v1/fingerprints/accuracy", undefined, {
    tenantId,
    regionId,
    role,
  });
}

export interface ListFingerprintReviewsParams extends PortalRequestContext {
  status?: FingerprintReviewStatus;
}

export async function listFingerprintReviews(
  params: ListFingerprintReviewsParams,
): Promise<FingerprintReviewList> {
  const { tenantId, regionId, role, status } = params;
  const query = status ? new URLSearchParams({ status }) : undefined;
  return requestJson<FingerprintReviewList>("/api/v1/fingerprint-reviews", query, {
    tenantId,
    regionId,
    role,
  });
}

export interface ResolveFingerprintReviewParams extends PortalRequestContext {
  reviewId: string;
  decision: "CONFIRMED" | "CORRECTED" | "DISMISSED";
  deviceType?: string;
  note?: string;
  idempotencyKey?: string;
}

export async function resolveFingerprintReview(
  params: ResolveFingerprintReviewParams,
): Promise<MutationOutcome<FingerprintReview>> {
  const { tenantId, regionId, role, reviewId, decision, deviceType, note, idempotencyKey } =
    params;
  const body: Record<string, unknown> = { decision };
  if (deviceType?.trim()) body.deviceType = deviceType.trim();
  if (note?.trim()) body.note = note.trim();
  return requestJsonDetailed<FingerprintReview>(
    `/api/v1/fingerprint-reviews/${encodeURIComponent(reviewId)}/resolve`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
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

export async function listAlertMaintenanceWindows(
  context: PortalRequestContext,
): Promise<AlertMaintenanceWindowPage> {
  return requestJson<AlertMaintenanceWindowPage>(
    "/api/v1/alert-maintenance-windows",
    undefined,
    context,
  );
}

export interface CreateAlertMaintenanceWindowParams extends PortalRequestContext {
  name: string;
  startsAt: string;
  endsAt: string;
  sources?: string[];
  levels?: string[];
  kinds?: string[];
  note?: string;
  idempotencyKey?: string;
}

export async function createAlertMaintenanceWindow(
  params: CreateAlertMaintenanceWindowParams,
): Promise<MutationOutcome<AlertMaintenanceWindow>> {
  const { tenantId, regionId, role, idempotencyKey, ...fields } = params;
  const body: Record<string, unknown> = {
    name: fields.name.trim(),
    startsAt: fields.startsAt.trim(),
    endsAt: fields.endsAt.trim(),
  };
  if (fields.sources?.length) body.sources = fields.sources;
  if (fields.levels?.length) body.levels = fields.levels;
  if (fields.kinds?.length) body.kinds = fields.kinds;
  if (fields.note?.trim()) body.note = fields.note.trim();
  return requestJsonDetailed<AlertMaintenanceWindow>(
    "/api/v1/alert-maintenance-windows",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface DeleteAlertMaintenanceWindowParams extends PortalRequestContext {
  windowId: string;
}

export async function deleteAlertMaintenanceWindow(
  params: DeleteAlertMaintenanceWindowParams,
): Promise<MutationOutcome<{ deleted: boolean; windowId: string }>> {
  const { tenantId, regionId, role, windowId } = params;
  return requestJsonDetailed<{ deleted: boolean; windowId: string }>(
    `/api/v1/alert-maintenance-windows/${encodeURIComponent(windowId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "DELETE" },
  );
}

export async function listAlertSuppressionRules(
  context: PortalRequestContext,
): Promise<AlertSuppressionRulePage> {
  return requestJson<AlertSuppressionRulePage>(
    "/api/v1/alert-suppression-rules",
    undefined,
    context,
  );
}

export interface CreateAlertSuppressionRuleParams extends PortalRequestContext {
  name: string;
  deviceIdHash?: string;
  ruleId?: string;
  actionType?: string;
  startsAt?: string;
  endsAt?: string;
  note?: string;
  idempotencyKey?: string;
}

export async function createAlertSuppressionRule(
  params: CreateAlertSuppressionRuleParams,
): Promise<MutationOutcome<AlertSuppressionRule>> {
  const { tenantId, regionId, role, idempotencyKey, ...fields } = params;
  const body: Record<string, unknown> = {
    name: fields.name.trim(),
  };
  if (fields.deviceIdHash?.trim()) body.deviceIdHash = fields.deviceIdHash.trim().toLowerCase();
  if (fields.ruleId?.trim()) body.ruleId = fields.ruleId.trim();
  if (fields.actionType?.trim()) body.actionType = fields.actionType.trim().toUpperCase();
  if (fields.startsAt?.trim()) body.startsAt = fields.startsAt.trim();
  if (fields.endsAt?.trim()) body.endsAt = fields.endsAt.trim();
  if (fields.note?.trim()) body.note = fields.note.trim();
  return requestJsonDetailed<AlertSuppressionRule>(
    "/api/v1/alert-suppression-rules",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface DeleteAlertSuppressionRuleParams extends PortalRequestContext {
  suppressionId: string;
}

export async function deleteAlertSuppressionRule(
  params: DeleteAlertSuppressionRuleParams,
): Promise<MutationOutcome<{ deleted: boolean; suppressionId: string }>> {
  const { tenantId, regionId, role, suppressionId } = params;
  return requestJsonDetailed<{ deleted: boolean; suppressionId: string }>(
    `/api/v1/alert-suppression-rules/${encodeURIComponent(suppressionId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "DELETE" },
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
  sessionId?: string | null;
  changedFields?: string[];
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
  const changed = Array.isArray(record.changedFields) && record.changedFields.length > 0
    ? tr("变更字段：__p0__", { p0: record.changedFields.join("、") })
    : null;
  const session = record.sessionId ? tr("会话：__p0__", { p0: record.sessionId }) : null;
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
    detail: [record.reason, stateChange, changed, session].filter(Boolean).join(" · ") || "—",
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
  decision?: string;
  keyword?: string;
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
    decision,
    keyword,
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
  if (decision?.trim()) {
    query.set("decision", decision.trim());
  }
  if (keyword?.trim()) {
    query.set("keyword", keyword.trim());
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
    failureReason: valid ? null : problems.join("; ") || tr("审计链校验未通过"),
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
  decision?: string;
  keyword?: string;
}

export async function exportAuditRecords(
  params: ExportAuditRecordsParams,
): Promise<MutationOutcome<AuditExportResult>> {
  const {
    tenantId,
    regionId,
    role,
    approvalId,
    purpose,
    from,
    to,
    actor,
    action,
    resource,
    decision,
    keyword,
  } = params;
  const body: AuditExportRequest = {
    approvalId: approvalId.trim(),
    purpose: purpose.trim(),
    from: from ? `${from}T00:00:00Z` : null,
    to: to ? `${to}T23:59:59Z` : null,
    actor: actor?.trim() || null,
    action: action || null,
    resource: resource?.trim() || null,
    decision: decision?.trim() || null,
    keyword: keyword?.trim() || null,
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
export type RuleImpactReport = RuleComponents["schemas"]["ImpactReport"];
export interface RuleImpactSample {
  deviceId: string;
  event: unknown;
  history?: unknown[];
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

export async function impactRule(
  params: RuleContext & {
    rule: unknown;
    samples: RuleImpactSample[];
    totalDevices?: number;
  },
): Promise<RuleImpactReport | RuleValidationResponse> {
  const { rule, samples, totalDevices, ...context } = params;
  const body: Record<string, unknown> = { rule, samples };
  if (typeof totalDevices === "number" && Number.isFinite(totalDevices)) {
    body.totalDevices = totalDevices;
  }
  return requestJson<RuleImpactReport | RuleValidationResponse>(
    "/api/v1/rules:impact",
    undefined,
    context,
    { method: "POST", body, acceptStatuses: [422] },
  );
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

export async function disableRule(
  params: RuleContext & { ruleId: string },
): Promise<RuleRelease | RuleValidationResponse> {
  const { ruleId, ...context } = params;
  return requestJson<RuleRelease | RuleValidationResponse>(
    "/api/v1/rules:disable",
    undefined,
    context,
    { method: "POST", body: { ruleId }, acceptStatuses: [422] },
  );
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

export interface RevokeListEntriesParams extends PortalRequestContext {
  listId: string;
  all?: boolean;
  entryIds?: string[];
  reason: string;
  idempotencyKey?: string;
}

export async function revokeListEntries(
  params: RevokeListEntriesParams,
): Promise<MutationOutcome<ListRevokeResult>> {
  const { tenantId, regionId, role, listId, all, entryIds, reason, idempotencyKey } = params;
  const body: Record<string, unknown> = { reason: reason.trim() };
  if (all) {
    body.all = true;
  } else if (entryIds?.length) {
    body.entryIds = entryIds;
  }
  return requestJsonDetailed<ListRevokeResult>(
    `/api/v1/lists/${encodeURIComponent(listId)}/entries:revoke`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface RotateListDekParams extends PortalRequestContext {
  listId: string;
  idempotencyKey?: string;
}

export interface ExportListEntriesParams extends PortalRequestContext {
  listId: string;
  state?: ListEntryState;
}

export async function exportListEntries(params: ExportListEntriesParams): Promise<string> {
  const { tenantId, regionId, role, listId, state } = params;
  const query = new URLSearchParams();
  if (state) {
    query.set("state", state);
  }
  return requestText(
    `/api/v1/lists/${encodeURIComponent(listId)}/export`,
    query.toString() ? query : undefined,
    { tenantId, regionId, role },
  );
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

export interface FederationDevice {
  deviceIdHash: string;
  hostnameMasked?: string;
  ipMasked?: string;
  macMasked?: string;
  accountMasked?: string;
  deviceGroup?: string;
  status?: string;
  riskLevel?: string;
  lastSeenAt?: string;
  latestResultId?: string;
  latestVerdict?: Verdict;
  latestEvaluatedAt?: string;
}

export interface FederationDevicePage {
  items: FederationDevice[];
  page: number;
  pageSize: number;
  total: number;
  nextCursor?: string;
}

export interface QueryRegionFederationDevicesParams extends PortalRequestContext {
  targetRegionId: string;
  verdict?: Verdict;
  riskLevel?: RiskLevel;
  ruleId?: string;
  deviceGroup?: string;
  startTime?: string;
  endTime?: string;
  cursor?: string;
  pageSize?: number;
  fields?: string[];
  idempotencyKey?: string;
}

export async function queryRegionFederationDevices(
  params: QueryRegionFederationDevicesParams,
): Promise<FederationDevicePage> {
  const {
    tenantId,
    regionId,
    role,
    targetRegionId,
    verdict,
    riskLevel,
    ruleId,
    deviceGroup,
    startTime,
    endTime,
    cursor,
    pageSize,
    fields,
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
  if (deviceGroup?.trim()) {
    body.deviceGroup = deviceGroup.trim();
  }
  if (startTime?.trim()) {
    body.startTime = startTime.trim();
  }
  if (endTime?.trim()) {
    body.endTime = endTime.trim();
  }
  if (cursor?.trim()) {
    body.cursor = cursor.trim();
  }
  if (pageSize) {
    body.pageSize = pageSize;
  }
  if (fields && fields.length > 0) {
    body.fields = fields;
  }
  const outcome = await requestJsonDetailed<FederationDevicePage>(
    `/api/v1/regions/${encodeURIComponent(targetRegionId)}/devices`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
  return outcome.data;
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
// 策略治理（FR-POL-01/02、系统设计 §5.6/§6.2）
// ---------------------------------------------------------------------------

export interface ListPoliciesParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
  status?: "ACTIVE" | "DISABLED";
}

export async function listPolicies(params: ListPoliciesParams): Promise<PolicyPage> {
  const { tenantId, regionId, role, page = 1, pageSize = 20, status } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (status) {
    query.set("status", status);
  }
  return fetchPage<PolicyRecord>("/api/v1/policies", query, { tenantId, regionId, role });
}

export interface PolicyFieldsInput {
  name: string;
  description?: string;
  priority: number;
  actionType: PolicyActionType;
  actionTarget?: string;
  requireApproval?: boolean | null;
  matchRuleIds?: string[];
  matchRiskLevels?: RiskLevel[];
  status?: "ACTIVE" | "DISABLED";
  rolloutMode?: PolicyRolloutMode;
  canaryPercent?: number | null;
}

export interface CreatePolicyParams extends PortalRequestContext, PolicyFieldsInput {
  bindings?: Array<{
    deviceGroup?: string;
    effectiveFrom?: string;
    effectiveUntil?: string;
  }>;
  idempotencyKey?: string;
}

export async function createPolicy(
  params: CreatePolicyParams,
): Promise<MutationOutcome<PolicyRecord>> {
  const { tenantId, regionId, role, idempotencyKey, bindings, ...fields } = params;
  const body: Record<string, unknown> = {
    name: fields.name.trim(),
    priority: fields.priority,
    actionType: fields.actionType,
    status: fields.status ?? "ACTIVE",
  };
  if (fields.description?.trim()) body.description = fields.description.trim();
  if (fields.actionTarget?.trim()) body.actionTarget = fields.actionTarget.trim();
  if (fields.requireApproval !== undefined) body.requireApproval = fields.requireApproval;
  if (fields.matchRuleIds?.length) body.matchRuleIds = fields.matchRuleIds;
  if (fields.matchRiskLevels?.length) body.matchRiskLevels = fields.matchRiskLevels;
  if (fields.rolloutMode) body.rolloutMode = fields.rolloutMode;
  if (fields.canaryPercent !== undefined && fields.canaryPercent !== null) {
    body.canaryPercent = fields.canaryPercent;
  }
  if (bindings?.length) body.bindings = bindings;
  return requestJsonDetailed<PolicyRecord>(
    "/api/v1/policies",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface UpdatePolicyParams extends PortalRequestContext, PolicyFieldsInput {
  policyId: string;
  idempotencyKey?: string;
}

export async function updatePolicy(
  params: UpdatePolicyParams,
): Promise<MutationOutcome<PolicyRecord>> {
  const { tenantId, regionId, role, policyId, idempotencyKey, ...fields } = params;
  const body: Record<string, unknown> = {
    name: fields.name.trim(),
    priority: fields.priority,
    actionType: fields.actionType,
    status: fields.status ?? "ACTIVE",
  };
  if (fields.description !== undefined) body.description = fields.description.trim();
  if (fields.actionTarget !== undefined) body.actionTarget = fields.actionTarget.trim();
  if (fields.requireApproval !== undefined) body.requireApproval = fields.requireApproval;
  body.matchRuleIds = fields.matchRuleIds ?? [];
  body.matchRiskLevels = fields.matchRiskLevels ?? [];
  if (fields.rolloutMode) body.rolloutMode = fields.rolloutMode;
  if (fields.canaryPercent !== undefined) body.canaryPercent = fields.canaryPercent;
  return requestJsonDetailed<PolicyRecord>(
    `/api/v1/policies/${encodeURIComponent(policyId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "PUT", body, idempotencyKey },
  );
}

export interface AddPolicyBindingParams extends PortalRequestContext {
  policyId: string;
  deviceGroup?: string;
  effectiveFrom?: string;
  effectiveUntil?: string;
  idempotencyKey?: string;
}

export async function addPolicyBinding(
  params: AddPolicyBindingParams,
): Promise<MutationOutcome<PolicyRecord>> {
  const { tenantId, regionId, role, policyId, deviceGroup, effectiveFrom, effectiveUntil, idempotencyKey } =
    params;
  const body: Record<string, unknown> = { regionId };
  if (deviceGroup?.trim()) body.deviceGroup = deviceGroup.trim();
  if (effectiveFrom?.trim()) body.effectiveFrom = effectiveFrom.trim();
  if (effectiveUntil?.trim()) body.effectiveUntil = effectiveUntil.trim();
  return requestJsonDetailed<PolicyRecord>(
    `/api/v1/policies/${encodeURIComponent(policyId)}/bindings`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface ListPolicyVersionsParams extends PortalRequestContext {
  policyId: string;
}

export async function listPolicyVersions(
  params: ListPolicyVersionsParams,
): Promise<PolicyVersion[]> {
  const { tenantId, regionId, role, policyId } = params;
  return requestJson<PolicyVersion[]>(
    `/api/v1/policies/${encodeURIComponent(policyId)}/versions`,
    undefined,
    { tenantId, regionId, role },
  );
}

export interface RollbackPolicyParams extends PortalRequestContext {
  policyId: string;
  version: number;
  note?: string;
  idempotencyKey?: string;
}

export async function rollbackPolicy(
  params: RollbackPolicyParams,
): Promise<MutationOutcome<PolicyRecord>> {
  const { tenantId, regionId, role, policyId, version, note, idempotencyKey } = params;
  const body: Record<string, unknown> = { version };
  if (note?.trim()) body.note = note.trim();
  return requestJsonDetailed<PolicyRecord>(
    `/api/v1/policies/${encodeURIComponent(policyId)}/rollback`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function getPolicyDiff(params: PortalRequestContext): Promise<PolicyDiff[]> {
  const { tenantId, regionId, role } = params;
  return requestJson<PolicyDiff[]>("/api/v1/policies:diff", undefined, {
    tenantId,
    regionId,
    role,
  });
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
  channel: "LOG" | "WEBHOOK" | "EMAIL" | "IM";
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
  if (subscription.channel !== "LOG" && subscription.target?.trim()) {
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

// ---------------------------------------------------------------------------
// 急停开关（系统设计 §5.11/§6.2/§8.2/§11.4）
// ---------------------------------------------------------------------------

export async function getEmergencyStopStatus(
  context: RuleContext,
): Promise<EmergencyStopStatus> {
  return requestJson<EmergencyStopStatus>(
    "/api/v1/control/emergency-stop",
    undefined,
    context,
  );
}

export interface SwitchEmergencyStopParams extends RuleContext {
  scope: EmergencyStopScope;
  deviceGroup?: string;
  enabled: boolean;
  reason: string;
  approvalId: string;
  secondApprover: string;
}

export async function switchEmergencyStop(
  params: SwitchEmergencyStopParams,
): Promise<MutationOutcome<EmergencyStopStatus>> {
  const {
    tenantId,
    regionId,
    role,
    scope,
    deviceGroup,
    enabled,
    reason,
    approvalId,
    secondApprover,
  } = params;
  const body: Record<string, unknown> = {
    scope,
    enabled,
    reason: reason.trim(),
    approvalId: approvalId.trim(),
    secondApprover: secondApprover.trim(),
  };
  if (scope === "DEVICE_GROUP" && deviceGroup?.trim()) {
    body.deviceGroup = deviceGroup.trim();
  }
  return requestJsonDetailed<EmergencyStopStatus>(
    "/api/v1/control/emergency-stop",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body },
  );
}

export interface SwitchEmergencyModeParams extends RuleContext {
  mode: EmergencyMode;
  scope: "GLOBAL" | "REGION";
  enabled: boolean;
  reason: string;
  approvalId: string;
  secondApprover: string;
}

export async function switchEmergencyMode(
  params: SwitchEmergencyModeParams,
): Promise<MutationOutcome<EmergencyModeStatus>> {
  const { tenantId, regionId, role, mode, scope, enabled, reason, approvalId, secondApprover } =
    params;
  const path = mode === "READ_ONLY" ? "/api/v1/control/read-only" : "/api/v1/control/region-shed";
  return requestJsonDetailed<EmergencyModeStatus>(
    path,
    undefined,
    { tenantId, regionId, role },
    {
      method: "POST",
      body: {
        scope,
        enabled,
        reason: reason.trim(),
        approvalId: approvalId.trim(),
        secondApprover: secondApprover.trim(),
      },
    },
  );
}

// ---------------------------------------------------------------------------
// 租户与区域治理（FR-GOV-01、系统设计 §5.11/§6.2）
// ---------------------------------------------------------------------------

export interface CreatorContext extends PortalRequestContext {
  idempotencyKey?: string;
}

export async function getTenantGovernance(params: PortalRequestContext): Promise<TenantPage> {
  const query = new URLSearchParams({ page: "1", pageSize: "20" });
  return requestJson<TenantPage>("/api/v1/tenants", query, params);
}

export interface CreateTenantGovernanceParams extends CreatorContext {
  name: string;
  regionName?: string;
  timezone?: string;
  dataRetentionDays?: number;
  crossBorderPolicy?: CrossBorderPolicy;
}

export async function createTenantGovernance(
  params: CreateTenantGovernanceParams,
): Promise<MutationOutcome<TenantView>> {
  const {
    tenantId,
    regionId,
    role,
    idempotencyKey,
    name,
    regionName,
    timezone,
    dataRetentionDays,
    crossBorderPolicy,
  } = params;
  const body: Record<string, unknown> = { name: name.trim() };
  if (regionName?.trim()) body.regionName = regionName.trim();
  if (timezone?.trim()) body.timezone = timezone.trim();
  if (dataRetentionDays !== undefined) body.dataRetentionDays = dataRetentionDays;
  if (crossBorderPolicy) body.crossBorderPolicy = crossBorderPolicy;
  return requestJsonDetailed<TenantView>(
    "/api/v1/tenants",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function getRegionGovernance(
  params: PortalRequestContext & { targetRegionId?: string },
): Promise<RegionView> {
  const { tenantId, regionId, role, targetRegionId } = params;
  return requestJson<RegionView>(
    `/api/v1/regions/${encodeURIComponent(targetRegionId ?? regionId)}`,
    undefined,
    { tenantId, regionId, role },
  );
}

export interface UpdateRegionGovernanceParams extends CreatorContext {
  targetRegionId?: string;
  name?: string;
  timezone?: string;
  dataRetentionDays?: number;
  crossBorderPolicy?: CrossBorderPolicy;
  status?: GovernanceStatus;
}

export async function updateRegionGovernance(
  params: UpdateRegionGovernanceParams,
): Promise<MutationOutcome<RegionView>> {
  const {
    tenantId,
    regionId,
    role,
    targetRegionId,
    idempotencyKey,
    name,
    timezone,
    dataRetentionDays,
    crossBorderPolicy,
    status,
  } = params;
  const body: Record<string, unknown> = {};
  if (name !== undefined) body.name = name.trim();
  if (timezone !== undefined) body.timezone = timezone.trim();
  if (dataRetentionDays !== undefined) body.dataRetentionDays = dataRetentionDays;
  if (crossBorderPolicy !== undefined) body.crossBorderPolicy = crossBorderPolicy;
  if (status !== undefined) body.status = status;
  return requestJsonDetailed<RegionView>(
    `/api/v1/regions/${encodeURIComponent(targetRegionId ?? regionId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "PATCH", body, idempotencyKey },
  );
}

// ---------------------------------------------------------------------------
// 配置版本管理（FR-GOV-05、系统设计 §5.11/§6.2）
// ---------------------------------------------------------------------------

export interface ListConfigsParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
  type?: string;
  scope?: string;
  status?: ConfigVersionStatus;
}

export async function listConfigs(params: ListConfigsParams): Promise<ConfigVersionPage> {
  const { tenantId, regionId, role, page = 1, pageSize = 20, type, scope, status } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (type?.trim()) query.set("type", type.trim());
  if (scope?.trim()) query.set("scope", scope.trim());
  if (status) query.set("status", status);
  return requestJson<ConfigVersionPage>("/api/v1/configs", query, { tenantId, regionId, role });
}

export interface CreateConfigParams extends CreatorContext {
  type: string;
  scope?: string;
  content: Record<string, unknown>;
  rolloutMode?: ConfigRolloutMode;
  canaryPercent?: number;
  effectiveFrom?: string;
  effectiveUntil?: string;
}

export async function createConfig(
  params: CreateConfigParams,
): Promise<MutationOutcome<ConfigVersion>> {
  const {
    tenantId,
    regionId,
    role,
    idempotencyKey,
    type,
    scope,
    content,
    rolloutMode,
    canaryPercent,
    effectiveFrom,
    effectiveUntil,
  } = params;
  const body: Record<string, unknown> = { type: type.trim(), content };
  if (scope?.trim()) body.scope = scope.trim();
  if (rolloutMode) body.rolloutMode = rolloutMode;
  if (canaryPercent !== undefined) body.canaryPercent = canaryPercent;
  if (effectiveFrom) body.effectiveFrom = effectiveFrom;
  if (effectiveUntil) body.effectiveUntil = effectiveUntil;
  return requestJsonDetailed<ConfigVersion>(
    "/api/v1/configs",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface PublishConfigParams extends CreatorContext {
  configId: string;
}

export async function publishConfig(
  params: PublishConfigParams,
): Promise<MutationOutcome<ConfigVersion>> {
  const { tenantId, regionId, role, configId, idempotencyKey } = params;
  return requestJsonDetailed<ConfigVersion>(
    `/api/v1/configs/${encodeURIComponent(configId)}:publish`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export interface RollbackConfigParams extends CreatorContext {
  configId: string;
}

export async function rollbackConfig(
  params: RollbackConfigParams,
): Promise<MutationOutcome<ConfigVersion>> {
  const { tenantId, regionId, role, configId, idempotencyKey } = params;
  return requestJsonDetailed<ConfigVersion>(
    `/api/v1/configs/${encodeURIComponent(configId)}:rollback`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

// ---------------------------------------------------------------------------
// 数据源与采集任务管理（FR-ING-04/06/07、系统设计 §5.1/§6.2）
// ---------------------------------------------------------------------------

export interface ListDatasourcesParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
  protocol?: DatasourceProtocol;
  mode?: DatasourceMode;
  enabled?: boolean;
  name?: string;
}

export async function listDatasources(params: ListDatasourcesParams): Promise<DatasourcePage> {
  const { tenantId, regionId, role, page = 1, pageSize = 20, protocol, mode, enabled, name } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (protocol) query.set("protocol", protocol);
  if (mode) query.set("mode", mode);
  if (enabled !== undefined) query.set("enabled", String(enabled));
  if (name?.trim()) query.set("name", name.trim());
  return requestJson<DatasourcePage>("/api/v1/datasources", query, { tenantId, regionId, role });
}

export interface DatasourceInput {
  name: string;
  protocol: DatasourceProtocol;
  mode: DatasourceMode;
  endpoint?: string;
  sourceId?: string;
  description?: string;
  ratePerSecond?: number;
  burst?: number;
  maxInFlight?: number;
  config?: Record<string, unknown>;
  enabled?: boolean;
}

export interface CreateDatasourceParams extends PortalRequestContext {
  datasource: DatasourceInput;
  idempotencyKey?: string;
}

export async function createDatasource(
  params: CreateDatasourceParams,
): Promise<MutationOutcome<DatasourceModel>> {
  const { tenantId, regionId, role, datasource, idempotencyKey } = params;
  const body: Record<string, unknown> = {
    name: datasource.name.trim(),
    protocol: datasource.protocol,
    mode: datasource.mode,
  };
  if (datasource.endpoint?.trim()) body.endpoint = datasource.endpoint.trim();
  if (datasource.sourceId?.trim()) body.sourceId = datasource.sourceId.trim();
  if (datasource.description?.trim()) body.description = datasource.description.trim();
  if (datasource.ratePerSecond !== undefined) body.ratePerSecond = datasource.ratePerSecond;
  if (datasource.burst !== undefined) body.burst = datasource.burst;
  if (datasource.maxInFlight !== undefined) body.maxInFlight = datasource.maxInFlight;
  if (datasource.config !== undefined) body.config = datasource.config;
  if (datasource.enabled !== undefined) body.enabled = datasource.enabled;
  return requestJsonDetailed<DatasourceModel>(
    "/api/v1/datasources",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface UpdateDatasourceParams extends PortalRequestContext {
  datasourceId: string;
  fields: Partial<Omit<DatasourceInput, "name"> & { name: string }>;
  idempotencyKey?: string;
}

export async function updateDatasource(
  params: UpdateDatasourceParams,
): Promise<MutationOutcome<DatasourceModel>> {
  const { tenantId, regionId, role, datasourceId, fields, idempotencyKey } = params;
  const body: Record<string, unknown> = {};
  if (fields.name !== undefined) body.name = fields.name.trim();
  if (fields.protocol !== undefined) body.protocol = fields.protocol;
  if (fields.mode !== undefined) body.mode = fields.mode;
  if (fields.endpoint !== undefined) body.endpoint = fields.endpoint.trim();
  if (fields.sourceId !== undefined) body.sourceId = fields.sourceId.trim();
  if (fields.description !== undefined) body.description = fields.description.trim();
  if (fields.ratePerSecond !== undefined) body.ratePerSecond = fields.ratePerSecond;
  if (fields.burst !== undefined) body.burst = fields.burst;
  if (fields.maxInFlight !== undefined) body.maxInFlight = fields.maxInFlight;
  if (fields.config !== undefined) body.config = fields.config;
  if (fields.enabled !== undefined) body.enabled = fields.enabled;
  return requestJsonDetailed<DatasourceModel>(
    `/api/v1/datasources/${encodeURIComponent(datasourceId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "PATCH", body, idempotencyKey },
  );
}

export interface TestDatasourceParams extends PortalRequestContext {
  datasourceId: string;
  idempotencyKey?: string;
}

export async function testDatasource(
  params: TestDatasourceParams,
): Promise<MutationOutcome<DatasourceTestResult>> {
  const { tenantId, regionId, role, datasourceId, idempotencyKey } = params;
  return requestJsonDetailed<DatasourceTestResult>(
    `/api/v1/datasources/${encodeURIComponent(datasourceId)}/test`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export interface ListDatasourceTasksParams extends PortalRequestContext {
  datasourceId: string;
  page?: number;
  pageSize?: number;
}

export async function listDatasourceTasks(
  params: ListDatasourceTasksParams,
): Promise<TaskPage> {
  const { tenantId, regionId, role, datasourceId, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  return requestJson<TaskPage>(
    `/api/v1/datasources/${encodeURIComponent(datasourceId)}/tasks`,
    query,
    { tenantId, regionId, role },
  );
}

export interface TaskInput {
  name: string;
  enabled?: boolean;
  cron: string;
  timezone?: string;
  batchParams?: Record<string, string>;
}

export interface CreateTaskParams extends PortalRequestContext {
  datasourceId: string;
  task: TaskInput;
  idempotencyKey?: string;
}

export async function createTask(params: CreateTaskParams): Promise<MutationOutcome<CollectionTask>> {
  const { tenantId, regionId, role, datasourceId, task, idempotencyKey } = params;
  const body: Record<string, unknown> = {
    name: task.name.trim(),
    cron: task.cron.trim(),
  };
  if (task.enabled !== undefined) body.enabled = task.enabled;
  if (task.timezone?.trim()) body.timezone = task.timezone.trim();
  if (task.batchParams && Object.keys(task.batchParams).length > 0) {
    body.batchParams = task.batchParams;
  }
  return requestJsonDetailed<CollectionTask>(
    `/api/v1/datasources/${encodeURIComponent(datasourceId)}/tasks`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export interface UpdateTaskParams extends PortalRequestContext {
  taskId: string;
  fields: Partial<TaskInput>;
  idempotencyKey?: string;
}

export async function updateTask(params: UpdateTaskParams): Promise<MutationOutcome<CollectionTask>> {
  const { tenantId, regionId, role, taskId, fields, idempotencyKey } = params;
  const body: Record<string, unknown> = {};
  if (fields.name !== undefined) body.name = fields.name.trim();
  if (fields.enabled !== undefined) body.enabled = fields.enabled;
  if (fields.cron !== undefined) body.cron = fields.cron.trim();
  if (fields.timezone !== undefined) body.timezone = fields.timezone.trim();
  if (fields.batchParams !== undefined) body.batchParams = fields.batchParams;
  return requestJsonDetailed<CollectionTask>(
    `/api/v1/tasks/${encodeURIComponent(taskId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "PATCH", body, idempotencyKey },
  );
}

export interface RunTaskParams extends PortalRequestContext {
  taskId: string;
  idempotencyKey?: string;
}

export async function runTask(params: RunTaskParams): Promise<MutationOutcome<TaskRun>> {
  const { tenantId, regionId, role, taskId, idempotencyKey } = params;
  return requestJsonDetailed<TaskRun>(
    `/api/v1/tasks/${encodeURIComponent(taskId)}:run`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export interface ListTaskRunsParams extends PortalRequestContext {
  taskId: string;
  page?: number;
  pageSize?: number;
  status?: "SUCCEEDED" | "FAILED";
}

export async function listTaskRuns(params: ListTaskRunsParams): Promise<TaskRunPage> {
  const { tenantId, regionId, role, taskId, page = 1, pageSize = 20, status } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (status) query.set("status", status);
  return requestJson<TaskRunPage>(
    `/api/v1/tasks/${encodeURIComponent(taskId)}/runs`,
    query,
    { tenantId, regionId, role },
  );
}

export interface RetryTaskRunParams extends PortalRequestContext {
  taskId: string;
  runId: string;
  idempotencyKey?: string;
}

export async function retryTaskRun(params: RetryTaskRunParams): Promise<MutationOutcome<TaskRun>> {
  const { tenantId, regionId, role, taskId, runId, idempotencyKey } = params;
  return requestJsonDetailed<TaskRun>(
    `/api/v1/tasks/${encodeURIComponent(taskId)}/runs/${encodeURIComponent(runId)}:retry`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

// ---------------------------------------------------------------------------
// M4-05 门户品牌/主题/文案与实时事件流（FR-POR-02/03、NFR-I18N-01）
// ---------------------------------------------------------------------------

export type PortalConfig = PortalComponents["schemas"]["PortalConfig"];
export type PortalConfigUpdateInput = PortalComponents["schemas"]["PortalConfigUpdateRequest"];
export type PortalConfigVersion = PortalComponents["schemas"]["PortalConfigVersion"];
export type PortalConfigPreview = PortalComponents["schemas"]["PortalConfigPreview"];

export async function getPortalConfig(params: PortalRequestContext): Promise<PortalConfig> {
  return requestJson<PortalConfig>("/api/v1/portal/config", undefined, params);
}

export async function listPortalConfigVersions(
  params: PortalRequestContext,
): Promise<PortalConfigVersion[]> {
  return requestJson<PortalConfigVersion[]>("/api/v1/portal/config/versions", undefined, params);
}

export async function getPortalConfigVersion(
  params: PortalRequestContext & { version: number },
): Promise<PortalConfigVersion> {
  const { version, ...context } = params;
  return requestJson<PortalConfigVersion>(
    `/api/v1/portal/config/versions/${version}`,
    undefined,
    context,
  );
}

export interface SavePortalConfigParams extends PortalRequestContext {
  config: PortalConfigUpdateInput;
  idempotencyKey?: string;
}

export async function updatePortalConfig(params: SavePortalConfigParams): Promise<PortalConfig> {
  const { tenantId, regionId, role, config, idempotencyKey } = params;
  return requestJson<PortalConfig>(
    "/api/v1/portal/config",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: config, idempotencyKey },
  );
}

export async function savePortalConfigDraft(
  params: SavePortalConfigParams,
): Promise<PortalConfigVersion> {
  const { tenantId, regionId, role, config, idempotencyKey } = params;
  return requestJson<PortalConfigVersion>(
    "/api/v1/portal/config:draft",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: config, idempotencyKey },
  );
}

export async function previewPortalConfig(
  params: SavePortalConfigParams,
): Promise<PortalConfigPreview> {
  const { tenantId, regionId, role, config } = params;
  return requestJson<PortalConfigPreview>(
    "/api/v1/portal/config:preview",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: config },
  );
}

export async function publishPortalConfigDraft(
  params: PortalRequestContext & { version: number },
): Promise<PortalConfig> {
  const { version, ...context } = params;
  return requestJson<PortalConfig>(
    `/api/v1/portal/config/versions/${version}:publish`,
    undefined,
    context,
    { method: "POST" },
  );
}

export async function rollbackPortalConfig(
  params: PortalRequestContext & { targetVersion: number; reason?: string },
): Promise<PortalConfig> {
  const { targetVersion, reason, ...context } = params;
  return requestJson<PortalConfig>(
    "/api/v1/portal/config:rollback",
    undefined,
    context,
    { method: "POST", body: { targetVersion, reason } },
  );
}

export async function resetPortalConfig(params: PortalRequestContext): Promise<PortalConfig> {
  return requestJson<PortalConfig>(
    "/api/v1/portal/config:reset",
    undefined,
    params,
    { method: "POST" },
  );
}

/** 打开 BFF SSE 实时事件流；调用方负责 AbortController 与断线指数退避重连。 */
export async function openPortalEventStream(
  params: PortalRequestContext,
  signal: AbortSignal,
): Promise<Response> {
  const response = await fetch("/api/v1/bff/events", {
    method: "GET",
    credentials: "include",
    headers: {
      Accept: "text/event-stream",
      ...buildIdentityHeaders(params),
    },
    signal,
  });
  if (!response.ok) {
    throw await apiErrorFromResponse(response);
  }
  return response;
}

// ---------------------------------------------------------------------------
// M4-02 行为基线与模型治理（FR-AI-02/03/04、系统设计 §5.10/§6.2）
// ---------------------------------------------------------------------------

export interface ListGovernanceModelsParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
}

export async function listGovernanceModels(
  params: ListGovernanceModelsParams,
): Promise<ModelGovernancePage> {
  const { tenantId, regionId, role, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  return requestJson<ModelGovernancePage>("/api/v1/models", query, {
    tenantId,
    regionId,
    role,
  });
}

export interface GetGovernanceModelParams extends PortalRequestContext {
  name: string;
}

export async function getGovernanceModel(
  params: GetGovernanceModelParams,
): Promise<ModelGovernanceDetail> {
  const { tenantId, regionId, role, name } = params;
  return requestJson<ModelGovernanceDetail>(
    `/api/v1/models/${encodeURIComponent(name)}`,
    undefined,
    { tenantId, regionId, role },
  );
}

export interface RegisterGovernanceModelParams extends PortalRequestContext {
  input: ModelRegisterInput;
  idempotencyKey?: string;
}

export async function registerGovernanceModel(
  params: RegisterGovernanceModelParams,
): Promise<MutationOutcome<ModelGovernanceDetail>> {
  const { tenantId, regionId, role, input, idempotencyKey } = params;
  return requestJsonDetailed<ModelGovernanceDetail>(
    "/api/v1/models",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: input, idempotencyKey },
  );
}

export interface PublishGovernanceModelParams extends PortalRequestContext {
  name: string;
  input: ModelPublishInput;
  idempotencyKey?: string;
}

export async function publishGovernanceModel(
  params: PublishGovernanceModelParams,
): Promise<MutationOutcome<ModelGovernanceDetail>> {
  const { tenantId, regionId, role, name, input, idempotencyKey } = params;
  return requestJsonDetailed<ModelGovernanceDetail>(
    `/api/v1/models/${encodeURIComponent(name)}:publish`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: input, idempotencyKey },
  );
}

export interface RollbackGovernanceModelParams extends PortalRequestContext {
  name: string;
  input?: ModelRollbackInput;
  idempotencyKey?: string;
}

export async function rollbackGovernanceModel(
  params: RollbackGovernanceModelParams,
): Promise<MutationOutcome<ModelGovernanceDetail>> {
  const { tenantId, regionId, role, name, input, idempotencyKey } = params;
  return requestJsonDetailed<ModelGovernanceDetail>(
    `/api/v1/models/${encodeURIComponent(name)}:rollback`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: input ?? {}, idempotencyKey },
  );
}

export interface RecordGovernanceModelDriftParams extends PortalRequestContext {
  name: string;
  input: ModelDriftInput;
  idempotencyKey?: string;
}

export async function recordGovernanceModelDrift(
  params: RecordGovernanceModelDriftParams,
): Promise<MutationOutcome<ModelDriftResult>> {
  const { tenantId, regionId, role, name, input, idempotencyKey } = params;
  return requestJsonDetailed<ModelDriftResult>(
    `/api/v1/models/${encodeURIComponent(name)}:drift`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: input, idempotencyKey },
  );
}

export interface ResolveGovernanceModelRoutingParams extends PortalRequestContext {
  name: string;
  deviceGroup?: string;
}

export async function resolveGovernanceModelRouting(
  params: ResolveGovernanceModelRoutingParams,
): Promise<ModelRoutingView> {
  const { tenantId, regionId, role, name, deviceGroup } = params;
  const query = new URLSearchParams();
  if (deviceGroup?.trim()) {
    query.set("deviceGroup", deviceGroup.trim());
  }
  return requestJson<ModelRoutingView>(
    `/api/v1/models/${encodeURIComponent(name)}:routing`,
    query,
    { tenantId, regionId, role },
  );
}
