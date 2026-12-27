import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { lazy, Suspense } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getRumEvents, resetRum } from "../observability/rum";
import { PageErrorBoundary } from "./PageErrorBoundary";

beforeEach(() => {
  vi.spyOn(console, "error").mockImplementation(() => undefined);
});

afterEach(() => {
  vi.restoreAllMocks();
  resetRum();
});

describe("页面级错误边界（STD-FE-001 §6）", () => {
  it("捕获渲染异常，展示 traceId 复制/重试/返回首页且不暴露堆栈", () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
    let shouldThrow = true;
    function Bomb(): import("react").ReactElement {
      if (shouldThrow) {
        throw new Error("render failed at /internal/secret.ts");
      }
      return <div>页面已恢复</div>;
    }

    render(
      <PageErrorBoundary resetKey="/devices">
        <Bomb />
      </PageErrorBoundary>,
    );

    expect(screen.getByRole("heading", { name: "页面加载失败" })).toBeInTheDocument();
    expect(screen.getByText(/traceId:/)).toBeInTheDocument();
    expect(screen.queryByText(/secret\.ts|at Bomb/)).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "返回首页" })).toHaveAttribute("href", "/devices");

    expect(getRumEvents().some((event) => event.kind === "error")).toBe(true);

    fireEvent.click(screen.getByRole("button", { name: "复制 traceId" }));
    expect(writeText).toHaveBeenCalledWith(expect.stringMatching(/^[0-9a-f]{32}$/));

    shouldThrow = false;
    fireEvent.click(screen.getByRole("button", { name: "重试" }));
    expect(screen.getByText("页面已恢复")).toBeInTheDocument();
  });

  it("捕获懒加载模块失败并上报错误事件", async () => {
    const BrokenChunk = lazy(() =>
      Promise.reject(new Error("Failed to fetch dynamically imported module https://internal/chunk.js")),
    );
    render(
      <PageErrorBoundary resetKey="/models">
        <Suspense fallback={<div>模块加载中</div>}>
          <BrokenChunk />
        </Suspense>
      </PageErrorBoundary>,
    );
    await waitFor(() =>
      expect(screen.getByRole("heading", { name: "页面加载失败" })).toBeInTheDocument(),
    );
    expect(screen.getAllByText(/资源加载失败|渲染|模块/).length).toBeGreaterThan(0);
    const errorEvent = getRumEvents().find((event) => event.kind === "error");
    expect(errorEvent?.name).toContain("error-boundary");
    expect(JSON.stringify(errorEvent)).not.toContain("internal/chunk.js");
  });

  it("路由 resetKey 变化后自动复位错误状态", () => {
    function Bomb(): import("react").ReactElement {
      throw new Error("boom");
    }
    const { rerender } = render(
      <PageErrorBoundary resetKey="/devices">
        <Bomb />
      </PageErrorBoundary>,
    );
    expect(screen.getByRole("heading", { name: "页面加载失败" })).toBeInTheDocument();

    rerender(
      <PageErrorBoundary resetKey="/alerts">
        <div>告警正常渲染</div>
      </PageErrorBoundary>,
    );
    expect(screen.getByText("告警正常渲染")).toBeInTheDocument();
  });
});
