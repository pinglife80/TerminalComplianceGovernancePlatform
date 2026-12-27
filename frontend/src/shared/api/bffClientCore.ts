import { tr } from "../portal/text";
import { buildTraceHeaders, currentTraceId, recordApiEvent } from "../observability/rum";
import type { RoleId } from "../portal/catalog";
import { PortalApiError, PortalConflictError, PortalForbiddenError, PortalTimeoutError, PortalUnauthorizedError, PortalUnavailableError, PortalValidationError, PortalApiDetail } from "./errors";
import type { PortalSession, AccessOverview, PortalLogoutResponse, AuthRuntimeConfig, PortalRequestContext, BffPage, ApiErrorBody, ObservedFetchMeta, RequestOptions, ReportSubscriptionInput } from "./bffClientTypes";

export const REQUEST_TIMEOUT_MS = 8000;

export const ROLE_HEADERS: Record<RoleId, string> = {
  operator: "OPERATOR",
  auditor: "AUDITOR",
  observer: "VIEWER",
  admin: "ADMIN",
};

export let authRuntime: AuthRuntimeConfig = { mode: "dev-headers" };

export function configurePortalAuth(config: AuthRuntimeConfig): void {
  authRuntime = config;
}

export function buildIdentityHeaders(context: PortalRequestContext): Record<string, string> {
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

export async function observedFetch(
  input: RequestInfo | URL,
  init: RequestInit,
  meta: ObservedFetchMeta,
): Promise<Response> {
  const traceHeaders = buildTraceHeaders();
  const traceId = traceHeaders["X-Trace-Id"];
  const method = (meta.method ?? init.method ?? "GET").toUpperCase();
  const headers = {
    ...((init.headers as Record<string, string> | undefined) ?? {}),
    ...traceHeaders,
  };
  const started = typeof performance !== "undefined" ? performance.now() : Date.now();
  const elapsed = () => (typeof performance !== "undefined" ? performance.now() : Date.now()) - started;
  try {
    const response = await fetch(input, { ...init, headers });
    recordApiEvent({
      route: meta.route,
      method,
      status: response.status,
      durationMs: elapsed(),
      traceId,
    });
    return response;
  } catch (error) {
    const aborted = error instanceof DOMException && error.name === "AbortError";
    if (!aborted || meta.recordAbort !== false) {
      recordApiEvent({
        route: meta.route,
        method,
        status: 0,
        durationMs: elapsed(),
        traceId,
        errorCode: aborted ? "ABORTED" : "NETWORK",
      });
    }
    throw error;
  }
}

export function generateIdempotencyKey(): string {
  const randomBytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(randomBytes, (value) => value.toString(16).padStart(2, "0")).join("");
}

export function detailText(details: PortalApiDetail[] | undefined): string {
  if (!details?.length) {
    return "";
  }
  return details
    .map((detail) => detail.reason || detail.field || "")
    .filter(Boolean)
    .join("；");
}

export async function apiErrorFromResponse(response: Response): Promise<PortalApiError> {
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
    traceId: body.traceId ?? response.headers?.get("X-Trace-Id") ?? currentTraceId(),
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

export async function fetchPage<T>(
  path: string,
  params: URLSearchParams,
  options: PortalRequestContext,
): Promise<Required<BffPage<T>>> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  try {
    const response = await observedFetch(
      `${path}?${params.toString()}`,
      {
        credentials: "include",
        headers: {
          Accept: "application/json",
          ...buildIdentityHeaders(options),
        },
        signal: controller.signal,
      },
      { route: path, method: "GET" },
    );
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

export async function requestJsonDetailed<T>(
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
    const response = await observedFetch(
      `${path}${query}`,
      {
        method: options.method ?? "GET",
        credentials: "include",
        headers,
        body: options.body === undefined ? undefined : JSON.stringify(options.body),
        signal: controller.signal,
      },
      { route: path, method: options.method ?? "GET" },
    );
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

export async function requestJson<T>(
  path: string,
  params: URLSearchParams | undefined,
  context: PortalRequestContext,
  options: RequestOptions = {},
): Promise<T> {
  const result = await requestJsonDetailed<T>(path, params, context, options);
  return result.data;
}

export async function requestText(
  path: string,
  params: URLSearchParams | undefined,
  context: PortalRequestContext,
  accept = "text/csv",
): Promise<string> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  try {
    const query = params && params.toString() ? `?${params.toString()}` : "";
    const response = await observedFetch(
      `${path}${query}`,
      {
        method: "GET",
        credentials: "include",
        headers: { Accept: accept, ...buildIdentityHeaders(context) },
        signal: controller.signal,
      },
      { route: path, method: "GET" },
    );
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

export async function requestAuth<T>(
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
    const response = await observedFetch(
      path,
      {
        method: options.method ?? "GET",
        credentials: "include",
        headers,
        signal: controller.signal,
      },
      { route: path, method: options.method ?? "GET" },
    );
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

export async function startOidcLogin(): Promise<void> {
  let response: Response;
  try {
    response = await observedFetch(
      OIDC_LOGIN_PATH,
      {
        method: "GET",
        credentials: "include",
        redirect: "manual",
      },
      { route: OIDC_LOGIN_PATH, method: "GET" },
    );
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

export function subscriptionBody(subscription: ReportSubscriptionInput): Record<string, unknown> {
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
