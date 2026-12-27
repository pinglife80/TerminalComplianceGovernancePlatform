/**
 * 轻量前端 RUM 与链路追踪适配器（STD-FE-001 §11）。
 *
 * 约束：
 * - 只采集脱敏后的页面路径、租户/区域 ID、API 路径模板、耗时、状态码与错误名称；
 * - 不采集 L3 明文、完整 URL 查询参数、请求/响应体或堆栈；
 * - 通过 VITE_RUM_ENDPOINT 配置上报地址；未配置时仅保留有界内存缓冲供诊断/测试。
 */

export type RumEventKind = "page_view" | "web_vital" | "api" | "error";

export interface RumEvent {
  kind: RumEventKind;
  name: string;
  route: string;
  traceId: string;
  timestamp: string;
  tenantId?: string;
  regionId?: string;
  release?: string;
  durationMs?: number;
  status?: number;
  method?: string;
  value?: number;
  code?: string;
  message?: string;
}

export interface TraceHeaders {
  "X-Trace-Id": string;
  traceparent: string;
}

interface RumContext {
  tenantId?: string;
  regionId?: string;
}

const MAX_EVENTS = 200;
const UUID_SEGMENT = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gi;
const LONG_HEX = /\b[0-9a-f]{16,}\b/gi;
const IPV4 = /\b(?:\d{1,3}\.){3}\d{1,3}\b/g;
const MAC = /\b(?:[0-9a-f]{2}:){5}[0-9a-f]{2}\b/gi;
const URL_PATTERN = /https?:\/\/[^\s"'<>]+/gi;
const EMAIL = /[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}/gi;
const FILE_PATH = /(?:[A-Za-z]:)?(?:\/[\w.@-]+){2,}/g;

let activeTraceId = createTraceId();
let currentRoute = "/";
let rumContext: RumContext = {};
let release = "unknown";
let endpoint = "";
let initialized = false;
let listenersAttached = false;
const events: RumEvent[] = [];

function randomHex(byteLength: number): string {
  const bytes = new Uint8Array(byteLength);
  if (typeof crypto !== "undefined" && typeof crypto.getRandomValues === "function") {
    crypto.getRandomValues(bytes);
  } else {
    for (let index = 0; index < byteLength; index += 1) {
      bytes[index] = Math.floor(Math.random() * 256);
    }
  }
  return Array.from(bytes, (value) => value.toString(16).padStart(2, "0")).join("");
}

export function createTraceId(): string {
  return randomHex(16);
}

export function createSpanId(): string {
  return randomHex(8);
}

export function currentTraceId(): string {
  return activeTraceId;
}

export function resetTraceId(): string {
  activeTraceId = createTraceId();
  return activeTraceId;
}

/** 生成 W3C traceparent 与 X-Trace-Id 透传头（同一 trace 下每次请求独立 span）。 */
export function buildTraceHeaders(): TraceHeaders {
  return {
    "X-Trace-Id": activeTraceId,
    traceparent: `00-${activeTraceId}-${createSpanId()}-01`,
  };
}

/** 将路径规范化为低基数模板，避免把资源 ID 或查询参数发送到 RUM。 */
export function normalizeRoute(raw: string): string {
  const pathOnly = raw.split("?")[0]?.split("#")[0] ?? "/";
  return pathOnly.replace(UUID_SEGMENT, ":id").replace(/\/+$/, "") || "/";
}

/** 去除可能出现在错误信息中的 URL、IP、MAC、邮箱、长哈希与超长文本。 */
export function sanitizeForRum(raw: string, maxLength = 200): string {
  const firstLine = raw.split(/\r?\n/)[0] ?? "";
  const cleaned = firstLine
    .replace(URL_PATTERN, "[url]")
    .replace(EMAIL, "[email]")
    .replace(FILE_PATH, "[path]")
    .replace(MAC, "[mac]")
    .replace(IPV4, "[ip]")
    .replace(UUID_SEGMENT, "[id]")
    .replace(LONG_HEX, "[hash]")
    .replace(/\s+/g, " ")
    .trim();
  return cleaned.length > maxLength ? `${cleaned.slice(0, maxLength)}…` : cleaned;
}

export interface RumInitOptions {
  endpoint?: string;
  release?: string;
}

export function configureRumContext(context: RumContext): void {
  rumContext = {
    tenantId: context.tenantId,
    regionId: context.regionId,
  };
}

export function configureRum(options: RumInitOptions): void {
  if (options.endpoint !== undefined) {
    endpoint = options.endpoint.trim();
  }
  if (options.release) {
    release = options.release;
  }
}

function emit(event: RumEvent): void {
  events.push(event);
  if (events.length > MAX_EVENTS) {
    events.shift();
  }
  if (!endpoint || typeof navigator === "undefined" || typeof navigator.sendBeacon !== "function") {
    return;
  }
  try {
    const payload = JSON.stringify({ events: [event] });
    navigator.sendBeacon(endpoint, new Blob([payload], { type: "application/json" }));
  } catch {
    // 上报失败不得影响业务交互。
  }
}

type RumPartial = Partial<
  Omit<RumEvent, "kind" | "route" | "timestamp" | "tenantId" | "regionId" | "release">
> & { name: string };

function push(kind: RumEventKind, partial: RumPartial): RumEvent {
  const { traceId: overrideTraceId, ...rest } = partial;
  const event: RumEvent = {
    kind,
    route: currentRoute,
    traceId: overrideTraceId ?? activeTraceId,
    timestamp: new Date().toISOString(),
    tenantId: rumContext.tenantId,
    regionId: rumContext.regionId,
    release,
    ...rest,
  };
  emit(event);
  return event;
}

export function trackPageView(rawRoute: string): void {
  const previousRoute = currentRoute;
  currentRoute = normalizeRoute(rawRoute);
  if (previousRoute !== currentRoute) {
    resetTraceId();
  }
  push("page_view", { name: currentRoute });
}

export interface ApiMetricInput {
  route: string;
  method: string;
  status: number;
  durationMs: number;
  traceId?: string;
  errorCode?: string;
}

export function recordApiEvent(metric: ApiMetricInput): void {
  push("api", {
    name: normalizeRoute(metric.route),
    method: metric.method.toUpperCase(),
    status: metric.status,
    durationMs: Math.round(metric.durationMs),
    traceId: metric.traceId ?? activeTraceId,
    code: metric.errorCode,
  });
}

export function recordWebVital(name: string, value: number): void {
  push("web_vital", { name, value: Number.isFinite(value) ? Number(value.toFixed(4)) : 0 });
}

export function reportFrontendError(error: unknown, source = "runtime"): string {
  const name =
    error instanceof Error
      ? sanitizeForRum(error.name || "Error", 64)
      : typeof error === "string"
        ? "Error"
        : "UnknownError";
  const message =
    error instanceof Error
      ? sanitizeForRum(error.message || "")
      : typeof error === "string"
        ? sanitizeForRum(error)
        : "";
  push("error", {
    name: `${source}:${name}`,
    message,
    code: error instanceof Error && "status" in error ? String((error as { status?: unknown }).status ?? "") : undefined,
  });
  return activeTraceId;
}

function observePerformance(): void {
  if (typeof performance === "undefined") {
    return;
  }
  try {
    const navigation = performance.getEntriesByType("navigation")[0] as
      | PerformanceNavigationTiming
      | undefined;
    if (navigation) {
      recordWebVital("ttfb", Math.max(0, navigation.responseStart - navigation.startTime));
      recordWebVital(
        "dom_content_loaded",
        Math.max(0, navigation.domContentLoadedEventEnd - navigation.startTime),
      );
    }
  } catch {
    // 旧浏览器不支持 Navigation Timing。
  }
  if (typeof PerformanceObserver === "undefined") {
    return;
  }
  const observe = (type: string, callback: (entries: PerformanceEntryList) => void) => {
    try {
      const observer = new PerformanceObserver((list) => callback(list.getEntries()));
      observer.observe({ type, buffered: true } as PerformanceObserverInit);
    } catch {
      // 忽略不支持的条目类型（Safari/Firefox 部分版本）。
    }
  };
  let cls = 0;
  observe("largest-contentful-paint", (entries) => {
    const last = entries[entries.length - 1] as PerformanceEntry & { startTime?: number };
    if (last) {
      recordWebVital("lcp", Number(last.startTime ?? 0));
    }
  });
  observe("layout-shift", (entries) => {
    for (const entry of entries as (PerformanceEntry & { value?: number; hadRecentInput?: boolean })[]) {
      if (!entry.hadRecentInput) {
        cls += entry.value ?? 0;
      }
    }
    recordWebVital("cls", cls);
  });
  observe("event", (entries) => {
    for (const entry of entries as (PerformanceEntry & { duration?: number })[]) {
      recordWebVital("inp", Number(entry.duration ?? 0));
    }
  });
}

/** 初始化全局 JS 异常/未处理 Promise 拒绝采集与 Web Vitals 观察；重复调用幂等。 */
export function initRum(options: RumInitOptions = {}): void {
  configureRum(options);
  if (initialized || typeof window === "undefined") {
    return;
  }
  initialized = true;
  if (!listenersAttached) {
    listenersAttached = true;
    window.addEventListener("error", (event) => {
      reportFrontendError(event.error ?? event.message ?? "脚本错误", "window.error");
    });
    window.addEventListener("unhandledrejection", (event) => {
      reportFrontendError(event.reason ?? "未处理的 Promise 拒绝", "unhandledrejection");
    });
    observePerformance();
  }
}

export function getRumEvents(): readonly RumEvent[] {
  return events;
}

/** 仅用于测试隔离。 */
export function resetRum(): void {
  events.length = 0;
  activeTraceId = createTraceId();
  currentRoute = "/";
  rumContext = {};
  release = "unknown";
  endpoint = "";
  initialized = false;
}
