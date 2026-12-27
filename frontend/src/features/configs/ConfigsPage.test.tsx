import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { REGIONS } from "../../shared/portal/catalog";
import { renderPortal } from "../../test/renderPortal";

const defaultFetch = vi.mocked(globalThis.fetch).getMockImplementation();
if (!defaultFetch) {
  throw new Error("缺少默认 BFF 测试桩");
}

afterEach(() => {
  vi.mocked(globalThis.fetch).mockImplementation(defaultFetch);
});

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const REGION_ID = REGIONS[0].id;
const TENANT_ID = REGIONS[0].tenantId;
const CONFIG_ID = "cfg-initial-001";

function makeConfig(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    configId: CONFIG_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    type: "INGESTION",
    scope: `region:${REGION_ID}`,
    version: 1,
    checksum: "a".repeat(64),
    contentRef: `config://${CONFIG_ID}/v1`,
    content: { batchSize: 100, format: "json" },
    rolloutMode: "FULL",
    canaryPercent: null,
    effectiveFrom: null,
    effectiveUntil: null,
    status: "DRAFT",
    createdBy: "portal-demo",
    publishedBy: null,
    publishedAt: null,
    createdAt: now,
    updatedAt: now,
    ...overrides,
  };
}

describe("配置版本管理页", () => {
  it("管理员创建配置草稿并发布，带幂等键与审计提示", async () => {
    const captured: {
      url: string;
      method: string;
      headers: Record<string, string>;
      body: Record<string, unknown>;
    }[] = [];
    let configs = [makeConfig()];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname === "/api/v1/configs" && method === "GET") {
        return json({ items: configs, page: 1, pageSize: 100, total: configs.length });
      }
      if (url.pathname === "/api/v1/configs" && method === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        const created = makeConfig({
          configId: "cfg-created-001",
          type: String(body.type).toUpperCase(),
          scope: String(body.scope),
          version: 2,
          checksum: "b".repeat(64),
          contentRef: "config://cfg-created-001/v2",
          content: body.content,
          rolloutMode: String(body.rolloutMode ?? "FULL"),
          status: "DRAFT",
        });
        configs = [created, ...configs];
        return json(created, 201);
      }
      const publishMatch = url.pathname.match(/^\/api\/v1\/configs\/([^/]+):publish$/);
      if (publishMatch && method === "POST") {
        captured.push({ url: url.pathname, method, headers, body: {} });
        const configId = decodeURIComponent(publishMatch[1]);
        const published = makeConfig({
          configId,
          type: "DETECTION",
          scope: "device-group:office",
          version: 2,
          checksum: "b".repeat(64),
          contentRef: `config://${configId}/v2`,
          status: "PUBLISHED",
          publishedBy: "portal-demo",
          publishedAt: new Date().toISOString(),
        });
        configs = configs.map((item) =>
          item.configId === configId ? { ...item, ...published } : item,
        );
        return json(published);
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/configs"], "admin");

    expect(
      await screen.findByRole("heading", { level: 2, name: /配置版本管理/ }),
    ).toBeInTheDocument();
    expect(await screen.findByRole("table", { name: "配置版本列表" })).toBeInTheDocument();
    expect(screen.getByText("INGESTION")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "新建配置草稿" }));
    const createButton = await screen.findByRole("button", { name: "创建配置草稿" });
    const dialog = createButton.closest(".ant-modal") as HTMLElement;
    fireEvent.change(within(dialog).getByLabelText("配置类型"), {
      target: { value: "detection" },
    });
    fireEvent.change(within(dialog).getByLabelText("作用范围（可选）"), {
      target: { value: "device-group:office" },
    });
    fireEvent.change(within(dialog).getByLabelText("配置正文（JSON 对象，禁止内嵌凭据）"), {
      target: { value: '{"batchSize":200,"format":"json"}' },
    });
    fireEvent.click(createButton);

    await waitFor(() =>
      expect(
        captured.some((item) => item.method === "POST" && item.url === "/api/v1/configs"),
      ).toBe(true),
    );
    const createCall = captured.find(
      (item) => item.method === "POST" && item.url === "/api/v1/configs",
    );
    expect(createCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(createCall?.headers["X-Roles"]).toBe("ADMIN");
    expect(createCall?.body).toMatchObject({
      type: "detection",
      scope: "device-group:office",
      content: { batchSize: 200, format: "json" },
      rolloutMode: "FULL",
    });
    expect(await screen.findByText(/v2 草稿已创建/)).toBeInTheDocument();

    const publishButtons = screen.getAllByRole("button", { name: /发\s*布/ });
    fireEvent.click(publishButtons[0]);
    fireEvent.change(await screen.findByLabelText("操作原因"), {
      target: { value: "E2E 配置发布" },
    });
    fireEvent.click(await screen.findByRole("button", { name: /确认发布/ }));
    await waitFor(() =>
      expect(captured.some((item) => item.url.endsWith(":publish"))).toBe(true),
    );
    const publishCall = captured.find((item) => item.url.endsWith(":publish"));
    expect(publishCall?.url).toBe("/api/v1/configs/cfg-created-001:publish");
    expect(publishCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(await screen.findByText(/已写入 config\.publish 审计/)).toBeInTheDocument();
  });

  it("管理员可将历史已发布版本回滚为新的生效版本，带幂等键与审计提示", async () => {
    const captured: {
      url: string;
      method: string;
      headers: Record<string, string>;
    }[] = [];
    const publishedV1 = makeConfig({
      status: "PUBLISHED",
      publishedBy: "admin-1",
      publishedAt: new Date().toISOString(),
      checksum: "a".repeat(64),
    });
    const publishedV2 = makeConfig({
      configId: "cfg-v2-001",
      version: 2,
      checksum: "c".repeat(64),
      contentRef: "config://cfg-v2-001/v2",
      content: { batchSize: 300, format: "json" },
      status: "PUBLISHED",
      publishedBy: "admin-1",
      publishedAt: new Date().toISOString(),
    });
    let configs = [publishedV2, publishedV1];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname === "/api/v1/configs" && method === "GET") {
        return json({ items: configs, page: 1, pageSize: 100, total: configs.length });
      }
      const rollbackMatch = url.pathname.match(/^\/api\/v1\/configs\/([^/]+):rollback$/);
      if (rollbackMatch && method === "POST") {
        captured.push({ url: url.pathname, method, headers });
        const configId = decodeURIComponent(rollbackMatch[1]);
        const target = configs.find((item) => item.configId === configId) ?? publishedV1;
        const rolledBack = makeConfig({
          configId: "cfg-v3-rollback",
          version: 3,
          checksum: target.checksum,
          contentRef: "config://cfg-v3-rollback/v3",
          content: target.content,
          status: "PUBLISHED",
          publishedBy: "portal-demo",
          publishedAt: new Date().toISOString(),
        });
        configs = [rolledBack, ...configs];
        return json(rolledBack);
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/configs"], "admin");
    expect(await screen.findByRole("table", { name: "配置版本列表" })).toBeInTheDocument();
    const rollbackButtons = await screen.findAllByRole("button", { name: "回滚到此版本" });
    expect(rollbackButtons.every((button) => !button.getAttribute("disabled"))).toBe(true);
    fireEvent.click(rollbackButtons[rollbackButtons.length - 1]);
    fireEvent.change(await screen.findByLabelText("操作原因"), {
      target: { value: "E2E 配置回滚" },
    });
    fireEvent.click(await screen.findByRole("button", { name: /确认回滚/ }));
    await waitFor(() =>
      expect(captured.some((item) => item.url.endsWith(":rollback"))).toBe(true),
    );
    const rollbackCall = captured.find((item) => item.url.endsWith(":rollback"));
    expect(rollbackCall?.url).toBe("/api/v1/configs/cfg-initial-001:rollback");
    expect(rollbackCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(rollbackCall?.headers["X-Roles"]).toBe("ADMIN");
    expect(await screen.findByText(/已写入 config\.rollback 审计/)).toBeInTheDocument();
  });

  it("拒绝内嵌凭据的配置正文且不发起写请求", async () => {
    const postCalls: string[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/configs" && method === "GET") {
        return json({ items: [makeConfig()], page: 1, pageSize: 100, total: 1 });
      }
      if (url.pathname === "/api/v1/configs" && method === "POST") {
        postCalls.push(url.pathname);
        return json(makeConfig(), 201);
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/configs"], "admin");
    await screen.findByRole("table", { name: "配置版本列表" });
    fireEvent.click(screen.getByRole("button", { name: "新建配置草稿" }));
    const createButton = await screen.findByRole("button", { name: "创建配置草稿" });
    const dialog = createButton.closest(".ant-modal") as HTMLElement;
    fireEvent.change(within(dialog).getByLabelText("配置正文（JSON 对象，禁止内嵌凭据）"), {
      target: { value: '{"nested":{"apiKey":"plain"}}' },
    });
    fireEvent.click(createButton);
    expect(await screen.findByText(/禁止包含凭据字段/)).toBeInTheDocument();
    expect(postCalls).toHaveLength(0);
  });

  it("只读角色禁用发布与新建操作", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/configs" && method === "GET") {
        return json({ items: [makeConfig()], page: 1, pageSize: 100, total: 1 });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/configs"], "observer");
    expect(await screen.findByRole("table", { name: "配置版本列表" })).toBeInTheDocument();
    expect(screen.getByText(/当前角色只读/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "新建配置草稿" })).toBeDisabled();
    expect(screen.getByRole("button", { name: /发\s*布/ })).toBeDisabled();
    expect(screen.getByRole("button", { name: "回滚到此版本" })).toBeDisabled();
  });
});
