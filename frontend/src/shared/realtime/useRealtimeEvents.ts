import { useEffect, useRef, useState } from "react";
import { openPortalEventStream } from "../api/bffClient";
import type { RoleId } from "../portal/catalog";

export type RealtimeStatus = "disabled" | "connecting" | "connected" | "reconnecting" | "polling";

export interface RealtimeEvent {
  eventId?: string;
  id?: string;
  type: string;
  tenantId?: string;
  regionId?: string;
  [key: string]: unknown;
}

export interface RealtimeContext {
  tenantId: string;
  regionId: string;
  role: RoleId;
}

export interface RealtimeOptions {
  context: RealtimeContext;
  enabled: boolean;
  onEvent: (event: RealtimeEvent) => void;
  onFallback: () => void;
}

export interface RealtimeState {
  status: RealtimeStatus;
  eventCount: number;
  lastEventAt: string | null;
  lastEventId: string | null;
}

const MAX_SEEN_EVENTS = 500;
const POLLING_INTERVAL_MS = 15_000;

/** 断线重连退避：1s、2s、4s、8s、16s，最大 30s。 */
export function backoffDelay(attempt: number): number {
  const exponent = Math.max(0, Math.min(5, attempt));
  return Math.min(30_000, 1_000 * 2 ** exponent);
}

/** 解析单个 SSE 事件块；返回 null 表示无 data 或非法 JSON。 */
export function parseSseBlock(block: string): RealtimeEvent | null {
  let eventName = "";
  let eventId = "";
  const dataLines: string[] = [];
  for (const rawLine of block.replace(/\r\n/g, "\n").split("\n")) {
    if (!rawLine || rawLine.startsWith(":")) {
      continue;
    }
    const separator = rawLine.indexOf(":");
    const field = separator < 0 ? rawLine : rawLine.slice(0, separator);
    let value = separator < 0 ? "" : rawLine.slice(separator + 1);
    if (value.startsWith(" ")) {
      value = value.slice(1);
    }
    if (field === "event") {
      eventName = value;
    } else if (field === "id") {
      eventId = value;
    } else if (field === "data") {
      dataLines.push(value);
    }
  }
  if (dataLines.length === 0) {
    return null;
  }
  try {
    const parsed = JSON.parse(dataLines.join("\n")) as Record<string, unknown>;
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
      return null;
    }
    const type =
      typeof parsed.type === "string" && parsed.type
        ? parsed.type
        : eventName || "message";
    return {
      ...parsed,
      type,
      eventId:
        typeof parsed.eventId === "string" && parsed.eventId
          ? parsed.eventId
          : eventId || undefined,
    };
  } catch {
    return null;
  }
}

/**
 * 门户实时事件流：连接 BFF SSE，按 eventId 去重、按当前租户/区域过滤陈旧事件；
 * 断线按 1s–30s 指数退避重连，连续失败 3 次后进入轮询降级并周期性刷新查询，
 * 同时继续尝试恢复 SSE 连接。
 */
export function useRealtimeEvents(options: RealtimeOptions): RealtimeState {
  const { context, enabled } = options;
  const onEventRef = useRef(options.onEvent);
  const onFallbackRef = useRef(options.onFallback);

  useEffect(() => {
    onEventRef.current = options.onEvent;
    onFallbackRef.current = options.onFallback;
  });

  const [status, setStatus] = useState<RealtimeStatus>("connecting");
  const [eventCount, setEventCount] = useState(0);
  const [lastEventAt, setLastEventAt] = useState<string | null>(null);
  const [lastEventId, setLastEventId] = useState<string | null>(null);

  useEffect(() => {
    if (!enabled) {
      return;
    }
    let cancelled = false;
    let controller: AbortController | null = null;
    let retryTimer: number | undefined;
    let pollingTimer: number | undefined;
    let attempt = 0;
    let lastEventIdValue: string | null = null;
    const seen = new Set<string>();

    const stopPolling = () => {
      if (pollingTimer !== undefined) {
        window.clearInterval(pollingTimer);
        pollingTimer = undefined;
      }
    };

    const startPolling = () => {
      if (pollingTimer !== undefined) {
        return;
      }
      setStatus("polling");
      onFallbackRef.current();
      pollingTimer = window.setInterval(() => {
        if (!cancelled) {
          onFallbackRef.current();
        }
      }, POLLING_INTERVAL_MS);
    };

    const remember = (eventId: string): boolean => {
      if (seen.has(eventId)) {
        return false;
      }
      seen.add(eventId);
      if (seen.size > MAX_SEEN_EVENTS) {
        const oldest = seen.values().next().value;
        if (oldest !== undefined) {
          seen.delete(oldest);
        }
      }
      return true;
    };

    const connect = async () => {
      if (cancelled) {
        return;
      }
      setStatus(attempt === 0 ? "connecting" : "reconnecting");
      controller = new AbortController();
      try {
        const response = await openPortalEventStream(
          {
            tenantId: context.tenantId,
            regionId: context.regionId,
            role: context.role,
          },
          controller.signal,
          lastEventIdValue ?? undefined,
        );
        const reader = response.body?.getReader();
        if (!reader) {
          throw new Error("实时事件流不可用");
        }
        const decoder = new TextDecoder();
        let buffer = "";
        let opened = false;
        while (!cancelled) {
          const { done, value } = await reader.read();
          if (done) {
            break;
          }
          buffer += decoder.decode(value, { stream: true });
          let boundary = buffer.indexOf("\n\n");
          while (boundary >= 0) {
            const block = buffer.slice(0, boundary);
            buffer = buffer.slice(boundary + 2);
            const event = parseSseBlock(block);
            if (event) {
              if (event.eventId) {
                lastEventIdValue = event.eventId;
                setLastEventId(event.eventId);
              }
              if (!opened) {
                opened = true;
                attempt = 0;
                stopPolling();
                setStatus("connected");
              }
              if (event.type === "heartbeat" || event.type === "ready") {
                continue;
              }
              if (event.tenantId && event.tenantId !== context.tenantId) {
                continue;
              }
              if (event.regionId && event.regionId !== context.regionId) {
                continue;
              }
              const eventId = event.eventId;
              if (eventId && !remember(eventId)) {
                continue;
              }
              onEventRef.current(event);
              setEventCount((count) => count + 1);
              setLastEventAt(new Date().toISOString());
            }
            boundary = buffer.indexOf("\n\n");
          }
        }
        throw new Error("实时事件流已关闭");
      } catch (error) {
        if (cancelled) {
          return;
        }
        if (error instanceof DOMException && error.name === "AbortError") {
          return;
        }
        attempt += 1;
        if (attempt >= 3) {
          startPolling();
        } else {
          setStatus("reconnecting");
        }
        const delay = backoffDelay(attempt - 1);
        retryTimer = window.setTimeout(() => {
          void connect();
        }, delay);
      }
    };

    void connect();

    return () => {
      cancelled = true;
      if (retryTimer !== undefined) {
        window.clearTimeout(retryTimer);
      }
      stopPolling();
      controller?.abort();
    };
  }, [context.tenantId, context.regionId, context.role, enabled]);

  return { status: enabled ? status : "disabled", eventCount, lastEventAt, lastEventId };
}
