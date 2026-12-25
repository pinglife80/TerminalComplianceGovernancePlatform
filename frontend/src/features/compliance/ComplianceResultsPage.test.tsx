import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(defaultFetch);
});

describe("检测结果误报复核闭环", () => {
  it("展示误报复核记录、样例库反馈与改进项", async () => {
    renderPortal(["/compliance-results"], "operator");

    expect(await screen.findByRole("heading", { level: 2, name: /检测结果/ })).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "检测结果列表" })).toBeInTheDocument();
    expect(await screen.findByText("风险分 6.50")).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "误报复核记录列表" })).toBeInTheDocument();
    expect(screen.getAllByText("fp-demo-001").length).toBeGreaterThan(0);
    expect(await screen.findByRole("table", { name: "规则样例库反馈列表" })).toBeInTheDocument();
    expect(screen.getAllByText("smp-demo-001").length).toBeGreaterThan(0);
    expect(await screen.findByRole("table", { name: "误报改进项列表" })).toBeInTheDocument();
    expect(screen.getAllByText("imp-demo-001").length).toBeGreaterThan(0);
  });

  it("运营角色标记误报并联动名单误命中解封", async () => {
    const captured: { headers: Record<string, string>; body: Record<string, unknown> }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/false-positives" && method === "POST") {
        const headers = (init?.headers ?? {}) as Record<string, string>;
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ headers, body });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/compliance-results"], "operator");
    await screen.findByRole("table", { name: "检测结果列表" });

    fireEvent.click(screen.getByRole("button", { name: "标记误报" }));
    await screen.findByRole("dialog");
    fireEvent.change(screen.getByLabelText("误报原因"), {
      target: { value: "名单误命中供应商设备" },
    });
    fireEvent.change(screen.getByLabelText("待解封名单 ID"), {
      target: { value: "lst-demo-001" },
    });
    fireEvent.change(screen.getByLabelText("待解封条目 ID"), {
      target: { value: "ent-demo-001" },
    });
    fireEvent.click(screen.getByRole("button", { name: "提交标记" }));

    await waitFor(() => expect(captured).toHaveLength(1));
    expect(captured[0].body).toMatchObject({
      resultId: expect.stringContaining("res-001"),
      reason: "名单误命中供应商设备",
      category: "RULE",
      listId: "lst-demo-001",
      entryId: "ent-demo-001",
    });
    expect(captured[0].headers["Idempotency-Key"]).toBeTruthy();
    expect(captured[0].headers["X-Roles"]).toBe("OPERATOR");
    expect(await screen.findByText(/已标记误报，名单误命中条目已动态解封（1 条）/)).toBeInTheDocument();
  });
});
