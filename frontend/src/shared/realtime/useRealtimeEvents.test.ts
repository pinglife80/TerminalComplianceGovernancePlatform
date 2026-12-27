import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  backoffDelay,
  parseSseBlock,
  useRealtimeEvents,
  type RealtimeEvent,
} from "./useRealtimeEvents";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}

afterEach(() => {
  vi.useRealTimers();
  vi.mocked(globalThis.fetch).mockImplementation(defaultFetch);
});

function sseResponse(chunks: string[]) {
  return vi.mocked(globalThis.fetch).mockImplementation(async (_input, init) => {
    const encoder = new TextEncoder();
    const signal = init?.signal;
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        for (const chunk of chunks) {
          controller.enqueue(encoder.encode(chunk));
        }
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
  });
}

const CONTEXT = {
  tenantId: "11111111-1111-4111-8111-111111111111",
  regionId: "22222222-2222-4222-8222-222222222222",
  role: "operator" as const,
};

describe("门户实时事件流（FR-POR-03）", () => {
  it("SSE 事件块解析支持 event/id/data 与多行 data，非法数据返回 null", () => {
    expect(parseSseBlock("event: alert\ndata: {\"type\":\"alert\",\"eventId\":\"e1\"}")).toMatchObject({
      type: "alert",
      eventId: "e1",
    });
    expect(parseSseBlock("id: s-2\ndata: {\"type\":\"node\"}")).toMatchObject({
      type: "node",
      eventId: "s-2",
    });
    expect(parseSseBlock("data: {\"type\":\"action\",\ndata: \"tenantId\":\"t1\"}")).toMatchObject({
      type: "action",
      tenantId: "t1",
    });
    expect(parseSseBlock(": keepalive\n\nevent: heartbeat")).toBeNull();
    expect(parseSseBlock("data: not-json")).toBeNull();
    expect(parseSseBlock("data: []")).toBeNull();
  });

  it("断线退避序列为 1s、2s、4s、8s、16s 并封顶 30s", () => {
    expect([0, 1, 2, 3, 4, 5, 6].map(backoffDelay)).toEqual([
      1000, 2000, 4000, 8000, 16000, 30000, 30000,
    ]);
  });

  it("连接后按 eventId 去重并按租户/区域过滤陈旧事件", async () => {
    const tenantId = CONTEXT.tenantId;
    const regionId = CONTEXT.regionId;
    sseResponse([
      `event: ready\ndata: ${JSON.stringify({ eventId: "e0", type: "ready", tenantId, regionId })}\n\n`,
      `event: alert\ndata: ${JSON.stringify({ eventId: "e1", type: "alert", tenantId, regionId, alertId: "alert-1", level: "HIGH" })}\n\n`,
      `event: alert\ndata: ${JSON.stringify({ eventId: "e1", type: "alert", tenantId, regionId, alertId: "alert-1", level: "HIGH" })}\n\n`,
      `event: alert\ndata: ${JSON.stringify({ eventId: "e2", type: "alert", tenantId: "other", regionId, alertId: "alert-cross-tenant" })}\n\n`,
      `event: alert\ndata: ${JSON.stringify({ eventId: "e3", type: "alert", tenantId, regionId: "other", alertId: "alert-cross-region" })}\n\n`,
      `event: heartbeat\ndata: ${JSON.stringify({ eventId: "h1", type: "heartbeat", tenantId, regionId })}\n\n`,
      `id: e4\nevent: action\ndata: ${JSON.stringify({ type: "action", tenantId, regionId, actionId: "action-1" })}\n\n`,
    ]);
    const onEvent = vi.fn<(event: RealtimeEvent) => void>();
    const onFallback = vi.fn();

    const { result, unmount } = renderHook(() =>
      useRealtimeEvents({
        context: CONTEXT,
        enabled: true,
        onEvent,
        onFallback,
      }),
    );

    await waitFor(() => expect(result.current.status).toBe("connected"));
    await waitFor(() => expect(result.current.eventCount).toBe(2));

    expect(onEvent).toHaveBeenCalledTimes(2);
    expect(onEvent.mock.calls.map(([event]) => event.eventId)).toEqual(["e1", "e4"]);
    expect(onEvent.mock.calls.map(([event]) => event.type)).toEqual(["alert", "action"]);
    expect(onFallback).not.toHaveBeenCalled();
    expect(result.current.lastEventAt).not.toBeNull();
    expect(result.current.lastEventId).toBe("e4");
    expect(result.current.lastEventId).toBe("e4");

    const [url, init] = vi.mocked(globalThis.fetch).mock.calls[0];
    expect(url).toBe("/api/v1/bff/events");
    expect(init?.method).toBe("GET");
    expect((init?.headers as Record<string, string>).Accept).toBe("text/event-stream");
    expect((init?.headers as Record<string, string>)["X-Region-Id"]).toBe(CONTEXT.regionId);

    unmount();
  });

  it("断线三次后进入轮询降级并持续重连，恢复后回到 connected", async () => {
    vi.useFakeTimers();
    const failOnceThenRecover = vi
      .fn()
      .mockRejectedValueOnce(new Error("network down"))
      .mockImplementation(async (_input: RequestInfo | URL, init?: RequestInit) => {
        const encoder = new TextEncoder();
        const signal = init?.signal;
        const stream = new ReadableStream<Uint8Array>({
          start(controller) {
            controller.enqueue(
              encoder.encode(
                'event: ready\ndata: {"eventId":"e0","type":"ready","tenantId":"t1","regionId":"r1"}\n\n',
              ),
            );
            signal?.addEventListener(
              "abort",
              () => {
                try {
                  controller.error(new DOMException("Aborted", "AbortError"));
                } catch {
                  // 流已关闭
                }
              },
              { once: true },
            );
          },
        });
        return new Response(stream, {
          status: 200,
          headers: { "Content-Type": "text/event-stream" },
        });
      });
    vi.mocked(globalThis.fetch).mockImplementation(
      failOnceThenRecover as unknown as typeof fetch,
    );
    const onEvent = vi.fn();
    const onFallback = vi.fn();

    const { result, unmount } = renderHook(() =>
      useRealtimeEvents({
        context: CONTEXT,
        enabled: true,
        onEvent,
        onFallback,
      }),
    );
    expect(result.current.status).toBe("connecting");

    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(result.current.status).toBe("reconnecting");
    expect(onFallback).not.toHaveBeenCalled();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(result.current.status).toBe("connected");
    expect(failOnceThenRecover).toHaveBeenCalledTimes(2);
    expect(onFallback).not.toHaveBeenCalled();
    unmount();

    // 重连仍失败时：连续三次失败进入轮询降级，并在 15 秒周期触发回退刷新。
    vi.mocked(globalThis.fetch).mockImplementation(async () => {
      throw new Error("still down");
    });
    const fallback = vi.fn();
    const failing = renderHook(() =>
      useRealtimeEvents({
        context: CONTEXT,
        enabled: true,
        onEvent,
        onFallback: fallback,
      }),
    );
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    expect(failing.result.current.status).toBe("polling");
    expect(fallback).toHaveBeenCalledTimes(1);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(15_000);
    });
    expect(fallback.mock.calls.length).toBeGreaterThanOrEqual(2);
    expect(vi.mocked(globalThis.fetch).mock.calls.length).toBeGreaterThanOrEqual(5);
    failing.unmount();
  });

  it("重连时携带 Last-Event-ID 续传并保留最近事件 ID", async () => {
    vi.useFakeTimers();
    let call = 0;
    vi.mocked(globalThis.fetch).mockImplementation(async (_input, init) => {
      call += 1;
      const encoder = new TextEncoder();
      const signal = init?.signal;
      if (call === 1) {
        const stream = new ReadableStream<Uint8Array>({
          start(controller) {
            controller.enqueue(
              encoder.encode(
                'event: alert\nid: evt-42\ndata: {"type":"alert","tenantId":"11111111-1111-4111-8111-111111111111","regionId":"22222222-2222-4222-8222-222222222222"}\n\n',
              ),
            );
            controller.close();
          },
        });
        return new Response(stream, {
          status: 200,
          headers: { "Content-Type": "text/event-stream" },
        });
      }
      const stream = new ReadableStream<Uint8Array>({
        start(controller) {
          controller.enqueue(
            encoder.encode(
              'event: ready\ndata: {"eventId":"evt-43","type":"ready","tenantId":"11111111-1111-4111-8111-111111111111","regionId":"22222222-2222-4222-8222-222222222222"}\n\n',
            ),
          );
          signal?.addEventListener("abort", () => {
            try {
              controller.error(new DOMException("Aborted", "AbortError"));
            } catch {
              // 流已关闭
            }
          });
        },
      });
      return new Response(stream, {
        status: 200,
        headers: { "Content-Type": "text/event-stream" },
      });
    });
    const { result, unmount } = renderHook(() =>
      useRealtimeEvents({
        context: CONTEXT,
        enabled: true,
        onEvent: vi.fn(),
        onFallback: vi.fn(),
      }),
    );
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(result.current.lastEventId).toBe("evt-42");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    const calls = vi.mocked(globalThis.fetch).mock.calls;
    expect(calls.length).toBeGreaterThanOrEqual(2);
    const reconnectHeaders = (calls[1][1]?.headers ?? {}) as Record<string, string>;
    expect(reconnectHeaders["Last-Event-ID"]).toBe("evt-42");
    unmount();
  });

  it("重连时携带 Last-Event-ID 续传并保留最近事件 ID", async () => {
    vi.useFakeTimers();
    let call = 0;
    vi.mocked(globalThis.fetch).mockImplementation(async (_input, init) => {
      call += 1;
      const encoder = new TextEncoder();
      const signal = init?.signal;
      if (call === 1) {
        const stream = new ReadableStream<Uint8Array>({
          start(controller) {
            controller.enqueue(
              encoder.encode(
                'event: alert\nid: evt-42\ndata: {"type":"alert","tenantId":"11111111-1111-4111-8111-111111111111","regionId":"22222222-2222-4222-8222-222222222222"}\n\n',
              ),
            );
            controller.close();
          },
        });
        return new Response(stream, {
          status: 200,
          headers: { "Content-Type": "text/event-stream" },
        });
      }
      const stream = new ReadableStream<Uint8Array>({
        start(controller) {
          controller.enqueue(
            encoder.encode(
              'event: ready\ndata: {"eventId":"evt-43","type":"ready","tenantId":"11111111-1111-4111-8111-111111111111","regionId":"22222222-2222-4222-8222-222222222222"}\n\n',
            ),
          );
          signal?.addEventListener("abort", () => {
            try {
              controller.error(new DOMException("Aborted", "AbortError"));
            } catch {
              // 流已关闭
            }
          });
        },
      });
      return new Response(stream, {
        status: 200,
        headers: { "Content-Type": "text/event-stream" },
      });
    });
    const { result, unmount } = renderHook(() =>
      useRealtimeEvents({
        context: CONTEXT,
        enabled: true,
        onEvent: vi.fn(),
        onFallback: vi.fn(),
      }),
    );
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(result.current.lastEventId).toBe("evt-42");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    const calls = vi.mocked(globalThis.fetch).mock.calls;
    expect(calls.length).toBeGreaterThanOrEqual(2);
    const reconnectHeaders = (calls[1][1]?.headers ?? {}) as Record<string, string>;
    expect(reconnectHeaders["Last-Event-ID"]).toBe("evt-42");
    unmount();
  });

  it("未启用时不建立连接并返回 disabled", () => {
    const onEvent = vi.fn();
    const onFallback = vi.fn();
    const { result, unmount } = renderHook(() =>
      useRealtimeEvents({
        context: CONTEXT,
        enabled: false,
        onEvent,
        onFallback,
      }),
    );
    expect(result.current.status).toBe("disabled");
    expect(result.current.eventCount).toBe(0);
    expect(onEvent).not.toHaveBeenCalled();
    unmount();
  });
});
