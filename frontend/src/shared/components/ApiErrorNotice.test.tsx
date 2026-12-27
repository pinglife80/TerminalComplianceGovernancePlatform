import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PortalApiError, PortalConflictError } from "../api/errors";
import { resetRum } from "../observability/rum";
import { ApiErrorNotice, describeApiError } from "./ApiErrorNotice";

afterEach(() => {
  vi.restoreAllMocks();
  resetRum();
});

describe("统一错误提示（STD-FE-001 §5.5）", () => {
  it("展示错误码、原因、下一步与 traceId 复制入口并支持复制", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
    const onRetry = vi.fn();
    const error = new PortalConflictError("审批状态已被其他操作修改", {
      traceId: "trace-conflict-409",
    });
    render(<ApiErrorNotice error={error} title="状态冲突（409）" onRetry={onRetry} />);

    expect(screen.getByRole("alert")).toHaveAttribute("aria-live", "assertive");
    expect(screen.getByText("状态冲突（409）")).toBeInTheDocument();
    expect(screen.getByText("审批状态已被其他操作修改")).toBeInTheDocument();
    expect(screen.getByText("错误码：CONFLICT_409")).toBeInTheDocument();
    expect(screen.getByText("traceId: trace-conflict-409")).toBeInTheDocument();
    expect(screen.getByText(/下一步：/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "复制 traceId" }));
    expect(writeText).toHaveBeenCalledWith("trace-conflict-409");
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "复制 traceId" })).toHaveTextContent("已复制 traceId"),
    );

    fireEvent.click(screen.getByRole("button", { name: /重\s*试/ }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it("通用异常脱敏且不展示堆栈或内部地址，自动补全 traceId", () => {
    const info = describeApiError(new Error("上游 https://internal.example/x 失败\n    at secret.ts:10"));
    expect(info.traceId).toMatch(/^[0-9a-f]{32}$/);
    expect(info.message).not.toContain("internal.example");
    expect(info.message).not.toContain("secret.ts");
    expect(info.code).toBe("PORTAL_ERROR");
  });

  it("404 错误给出功能未启用/资源不存在指引", () => {
    const info = describeApiError(
      new PortalApiError("未找到", { status: 404, code: "NOT_FOUND_404", traceId: "trace-404" }),
    );
    expect(info.code).toBe("NOT_FOUND_404");
    expect(info.status).toBe(404);
    expect(info.nextStep).toContain("功能未启用");
  });
});
