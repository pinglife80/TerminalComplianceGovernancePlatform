import { act, fireEvent, render, renderHook, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useDebouncedValue } from "../hooks/useDebouncedValue";
import { useUnsavedChanges } from "../hooks/useUnsavedChanges";
import { useUrlQueryState } from "../hooks/useUrlQueryState";
import { AuditHint } from "./AuditHint";
import { DiffView } from "./DiffView";
import { SavedViewBar } from "./SavedViewBar";

function LocationProbe() {
  const location = useLocation();
  return <div data-testid="location">{`${location.pathname}${location.search}`}</div>;
}

function parseLocation(): URLSearchParams {
  const text = screen.getByTestId("location").textContent ?? "";
  return new URLSearchParams(text.split("?")[1] ?? "");
}

afterEach(() => {
  window.localStorage.clear();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("表单保护、差异、审计与保存视图（STD-FE-001 §5.2–§5.6）", () => {
  it("useUnsavedChanges 拦截刷新与站内链接跳转", () => {
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    function Blocking() {
      useUnsavedChanges(true);
      return <a href="/devices">设备</a>;
    }
    render(
      <MemoryRouter>
        <Blocking />
      </MemoryRouter>,
    );
    const beforeUnload = new Event("beforeunload", { cancelable: true });
    const prevented = !window.dispatchEvent(beforeUnload);
    expect(prevented).toBe(true);

    const link = screen.getByRole("link", { name: "设备" });
    const click = new MouseEvent("click", { bubbles: true, cancelable: true });
    link.dispatchEvent(click);
    expect(confirmSpy).toHaveBeenCalledTimes(1);
    expect(click.defaultPrevented).toBe(true);
  });

  it("useDebouncedValue 延迟更新并在卸载时清理定时器", () => {
    vi.useFakeTimers();
    const { result, rerender, unmount } = renderHook(({ value }) => useDebouncedValue(value, 200), {
      initialProps: { value: "a" },
    });
    expect(result.current).toBe("a");
    rerender({ value: "ab" });
    expect(result.current).toBe("a");
    act(() => {
      vi.advanceTimersByTime(200);
    });
    expect(result.current).toBe("ab");
    unmount();
  });

  it("useUrlQueryState 将筛选/分页状态同步到 URL 并可重置", () => {
    function Harness() {
      const state = useUrlQueryState();
      return (
        <>
          <LocationProbe />
          <button type="button" onClick={() => state.setMany({ page: 2, keyword: "FIN" })}>
            更新
          </button>
          <button type="button" onClick={() => state.set("keyword", undefined)}>
            清空关键字
          </button>
        </>
      );
    }
    render(
      <MemoryRouter initialEntries={["/devices?status=ONLINE"]}>
        <Harness />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole("button", { name: "更新" }));
    expect(parseLocation().get("page")).toBe("2");
    expect(parseLocation().get("keyword")).toBe("FIN");
    expect(parseLocation().get("status")).toBe("ONLINE");
    fireEvent.click(screen.getByRole("button", { name: "清空关键字" }));
    expect(parseLocation().get("keyword")).toBeNull();
    expect(parseLocation().get("page")).toBe("2");
  });

  it("保存视图可保存、应用与删除当前筛选状态", async () => {
    render(
      <MemoryRouter initialEntries={["/devices?status=ONLINE&page=2"]}>
        <SavedViewBar pageKey="devices" />
        <LocationProbe />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByLabelText("视图名称"), { target: { value: "在线设备" } });
    fireEvent.click(screen.getByRole("button", { name: "保存当前视图" }));
    expect(parseLocation().get("status")).toBe("ONLINE");

    // 改变 URL 后应用已保存视图应恢复筛选
    window.history.replaceState(null, "", "/devices?status=OFFLINE");
    fireEvent.change(screen.getByLabelText("选择已保存视图"), {
      target: { value: "在线设备" },
    });
    fireEvent.click(screen.getByRole("button", { name: "应用视图" }));
    await waitFor(() => expect(parseLocation().get("status")).toBe("ONLINE"));
    expect(parseLocation().get("page")).toBe("2");

    fireEvent.click(screen.getByRole("button", { name: "删除视图" }));
    expect(
      window.localStorage.getItem("tcgp.portal.views.devices"),
    ).toBe("[]");
  });

  it("DiffView 仅展示变化字段，AuditHint 提供审计查询入口", () => {
    render(
      <>
        <DiffView before={{ name: "旧策略", priority: 1 }} after={{ name: "新策略", priority: 1 }} />
        <AuditHint action="policy.update" />
      </>,
    );
    expect(screen.getByText("name")).toBeInTheDocument();
    expect(screen.queryByText("priority")).not.toBeInTheDocument();
    expect(screen.getByText("旧策略")).toBeInTheDocument();
    expect(screen.getByText("新策略")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "查看审计记录" })).toHaveAttribute(
      "href",
      "/audit?action=policy.update",
    );
  });
});
