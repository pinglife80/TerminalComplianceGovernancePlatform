import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}
const fetchImpl = defaultFetch;

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(fetchImpl);
});

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

interface CapturedRequest {
  path: string;
  search: string;
  method: string;
  headers: Record<string, string>;
  body?: Record<string, unknown>;
}

function captureRequests(): CapturedRequest[] {
  const captured: CapturedRequest[] = [];
  vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
    const url = new URL(String(input), "http://localhost");
    const method = (init?.method ?? "GET").toUpperCase();
    if (url.pathname.startsWith("/api/v1/models")) {
      captured.push({
        path: url.pathname,
        search: url.search,
        method,
        headers: (init?.headers ?? {}) as Record<string, string>,
        body: init?.body ? (JSON.parse(String(init.body)) as Record<string, unknown>) : undefined,
      });
    }
    return fetchImpl(input, init);
  });
  return captured;
}

describe("模型治理页", () => {
  it("展示模型列表、版本、路由与漂移记录，发布/回滚/漂移/路由均携带幂等键", async () => {
    const captured = captureRequests();
    renderPortal(["/models"], "admin");

    expect(
      await screen.findByRole("heading", { level: 2, name: /模型治理/ }),
    ).toBeInTheDocument();
    const listTable = await screen.findByRole("table", { name: "模型治理列表" });
    expect(within(listTable).getByText("behavior-baseline")).toBeInTheDocument();
    expect(within(listTable).getByText("v2")).toBeInTheDocument();

    const versionsTable = await screen.findByRole("table", { name: "模型版本列表" });
    expect(within(versionsTable).getByText("v1")).toBeInTheDocument();
    expect(within(versionsTable).getAllByText("features-v1").length).toBeGreaterThan(0);
    expect(await screen.findByRole("table", { name: "模型漂移记录" })).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("发布版本"), { target: { value: "4" } });
    fireEvent.change(screen.getByLabelText("灰度设备组"), {
      target: { value: "group-a,group-b" },
    });
    fireEvent.change(screen.getByLabelText("灰度比例"), { target: { value: "20" } });
    fireEvent.click(screen.getByRole("button", { name: "发布模型" }));
    expect(await screen.findByText(/模型发布已完成/)).toBeInTheDocument();

    const publishRequest = captured.find((item) => item.path.endsWith(":publish"));
    expect(publishRequest?.method).toBe("POST");
    expect(publishRequest?.headers["Idempotency-Key"]).toBeTruthy();
    expect(publishRequest?.headers["X-Roles"]).toBe("ADMIN");
    expect(publishRequest?.body).toMatchObject({
      version: 4,
      mode: "CANARY",
      deviceGroups: ["group-a", "group-b"],
      canaryPercent: 20,
    });

    fireEvent.change(screen.getByLabelText("回滚目标版本"), { target: { value: "1" } });
    fireEvent.change(screen.getByLabelText("回滚原因"), {
      target: { value: "误报率升高" },
    });
    fireEvent.click(screen.getByRole("button", { name: "回滚模型" }));
    expect(await screen.findByText(/模型回滚已完成/)).toBeInTheDocument();
    const rollbackRequest = captured.find((item) => item.path.endsWith(":rollback"));
    expect(rollbackRequest?.headers["Idempotency-Key"]).toBeTruthy();
    expect(rollbackRequest?.body).toMatchObject({ targetVersion: 1, reason: "误报率升高" });

    fireEvent.change(screen.getByLabelText("漂移版本"), { target: { value: "2" } });
    fireEvent.change(screen.getByLabelText("PSI"), { target: { value: "0.3" } });
    fireEvent.change(screen.getByLabelText("KL"), { target: { value: "0.1" } });
    fireEvent.click(screen.getByRole("button", { name: "记录漂移" }));
    expect(await screen.findByText(/漂移记录已写入/)).toBeInTheDocument();
    const driftRequest = captured.find((item) => item.path.endsWith(":drift"));
    expect(driftRequest?.headers["Idempotency-Key"]).toBeTruthy();
    expect(driftRequest?.body).toMatchObject({ version: 2, psi: 0.3, kl: 0.1 });

    fireEvent.change(screen.getByLabelText("路由设备组"), { target: { value: "group-a" } });
    fireEvent.click(screen.getByRole("button", { name: "解析路由" }));
    await waitFor(() =>
      expect(
        captured.some(
          (item) =>
            item.path.endsWith(":routing") &&
            item.method === "GET" &&
            item.search.includes("deviceGroup=group-a"),
        ),
      ).toBe(true),
    );
    expect((await screen.findAllByText(/生效版本/)).length).toBeGreaterThan(0);
    expect(screen.getByText("CANARY")).toBeInTheDocument();
  });

  it("管理员可注册模型版本，校验和与必填字段在前端校验", async () => {
    const captured = captureRequests();
    renderPortal(["/models"], "admin");
    await screen.findByRole("table", { name: "模型治理列表" });

    fireEvent.change(screen.getByLabelText("模型名称"), {
      target: { value: "baseline-new" },
    });
    fireEvent.change(screen.getByLabelText("注册版本"), { target: { value: "1" } });
    fireEvent.change(screen.getByLabelText("分组键"), { target: { value: "group-b" } });
    fireEvent.change(screen.getByLabelText("特征版本"), { target: { value: "features-v2" } });
    fireEvent.change(screen.getByLabelText("校验和"), { target: { value: "short" } });
    fireEvent.click(screen.getByRole("button", { name: "注册模型版本" }));
    expect(await screen.findByText(/校验和必须为 64 位十六进制/)).toBeInTheDocument();
    expect(captured.some((item) => item.path === "/api/v1/models" && item.method === "POST")).toBe(
      false,
    );

    fireEvent.change(screen.getByLabelText("校验和"), { target: { value: "a".repeat(64) } });
    fireEvent.change(screen.getByLabelText("模型签名"), { target: { value: "sig-model" } });
    fireEvent.change(screen.getByLabelText("负责人"), { target: { value: "team-ml" } });
    fireEvent.change(screen.getByLabelText("评估指标"), {
      target: { value: '{"precision":0.9}' },
    });
    fireEvent.click(screen.getByRole("button", { name: "注册模型版本" }));
    expect(await screen.findByText(/模型版本已注册/)).toBeInTheDocument();
    const registerRequest = captured.find(
      (item) => item.path === "/api/v1/models" && item.method === "POST",
    );
    expect(registerRequest?.headers["Idempotency-Key"]).toBeTruthy();
    expect(registerRequest?.body).toMatchObject({
      name: "baseline-new",
      version: 1,
      groupKey: "group-b",
      featureVersion: "features-v2",
      checksum: "a".repeat(64),
      signature: "sig-model",
      owner: "team-ml",
      metrics: { precision: 0.9 },
    });
  });

  it("只读角色展示只读提示且写操作按钮禁用", async () => {
    renderPortal(["/models"], "observer");
    expect(
      await screen.findByRole("heading", { level: 2, name: /模型治理/ }),
    ).toBeInTheDocument();
    expect(await screen.findByText("当前角色只读")).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "模型治理列表" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "注册模型版本" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "发布模型" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "回滚模型" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "记录漂移" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "解析路由" })).toBeEnabled();
  });

  it("接口返回 403 时展示无权限状态", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/models") {
        return json(
          {
            code: "AUTHZ_403",
            message: "无权限访问模型治理",
            details: [],
            traceId: "trace-model-forbidden",
            retryable: false,
          },
          403,
        );
      }
      return fetchImpl(input, init);
    });
    renderPortal(["/models"], "observer");
    expect(await screen.findByText("无权限访问模型治理")).toBeInTheDocument();
    expect(screen.queryByRole("table", { name: "模型治理列表" })).not.toBeInTheDocument();
  });
});
