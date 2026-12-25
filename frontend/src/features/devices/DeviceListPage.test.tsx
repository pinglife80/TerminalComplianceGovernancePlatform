import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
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

const TARGET_HASH = "a".repeat(64);
const SOURCE_HASH = "b".repeat(64);
const MERGE_ID = "44444444-4444-4444-8444-444444444444";
const TARGET_DEVICE = {
  deviceIdHash: TARGET_HASH,
  hostnameMasked: "FIN-***-01",
  ipMasked: "192.0.***.23",
  status: "ONLINE",
  riskLevel: "LOW",
  lastSeenAt: new Date().toISOString(),
  deviceType: "WORKSTATION",
  vendor: "Acme",
  model: "Model-X",
  osType: "linux",
  osVersion: "6.1",
  openPorts: [22, 443],
};

function makeMerge(overrides: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  return {
    mergeId: MERGE_ID,
    targetDeviceIdHash: TARGET_HASH,
    sourceDeviceIdHash: SOURCE_HASH,
    status: "MERGED",
    movedHistoryCount: 2,
    movedResultCount: 3,
    reason: "重复资产合并",
    createdBy: "portal-demo",
    createdAt: now,
    ...overrides,
  };
}

describe("设备资产页画像属性展示", () => {
  it("设备列表展示厂商型号、操作系统与开放端口画像", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/devices") {
        return json({
          items: [TARGET_DEVICE],
          page: 1,
          pageSize: 20,
          total: 1,
          partial: false,
          failedRegions: [],
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"], "observer");
    expect(await screen.findByRole("table", { name: "设备资产列表" })).toBeInTheDocument();
    expect(await screen.findByText("WORKSTATION · Acme Model-X · linux 6.1")).toBeInTheDocument();
    expect(screen.getByText("开放端口：22, 443")).toBeInTheDocument();
  });
});

describe("设备资产页身份合并与拆分", () => {
  it("运营角色合并重复设备并按合并记录拆分，携带幂等键", async () => {
    const captured: {
      url: string;
      method: string;
      headers: Record<string, string>;
      body: Record<string, unknown>;
    }[] = [];
    let activeMerges: Array<Record<string, unknown>> = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname === "/api/v1/devices" && method === "GET") {
        return json({
          items: [TARGET_DEVICE],
          page: 1,
          pageSize: 20,
          total: 1,
          partial: false,
          failedRegions: [],
        });
      }
      if (url.pathname === `/api/v1/devices/${TARGET_HASH}/merges` && method === "GET") {
        return json({ items: activeMerges });
      }
      if (url.pathname === `/api/v1/devices/${TARGET_HASH}/merge` && method === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        const merged = makeMerge({
          sourceDeviceIdHash: String(body.sourceDeviceIdHash),
          reason: String(body.reason ?? ""),
        });
        activeMerges = [merged];
        return json(merged);
      }
      if (url.pathname === `/api/v1/devices/${TARGET_HASH}/split` && method === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        activeMerges = [];
        return json(
          makeMerge({
            mergeId: String(body.mergeId),
            status: "SPLIT",
            splitBy: "portal-demo",
            splitReason: String(body.reason ?? ""),
            splitAt: new Date().toISOString(),
          }),
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"], "operator");
    expect(await screen.findByRole("table", { name: "设备资产列表" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "合并/拆分" }));
    const mergeButton = await screen.findByRole("button", { name: "合并到当前设备" });
    const dialog = mergeButton.closest(".ant-modal") as HTMLElement;
    await within(dialog).findByText("暂无生效的合并记录。");
    fireEvent.change(within(dialog).getByLabelText("来源设备摘要（sourceDeviceIdHash）"), {
      target: { value: SOURCE_HASH },
    });
    fireEvent.change(within(dialog).getByLabelText("合并原因"), {
      target: { value: "同一终端重复资产" },
    });
    fireEvent.click(mergeButton);

    await waitFor(() =>
      expect(captured.some((item) => item.url.endsWith("/merge"))).toBe(true),
    );
    const mergeCall = captured.find((item) => item.url.endsWith("/merge"));
    expect(mergeCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(mergeCall?.headers["X-Roles"]).toBe("OPERATOR");
    expect(mergeCall?.body).toEqual({
      sourceDeviceIdHash: SOURCE_HASH,
      reason: "同一终端重复资产",
    });
    expect(await screen.findByText(/已写入 device\.merge 审计/)).toBeInTheDocument();

    await within(dialog).findByText(new RegExp(MERGE_ID));
    fireEvent.change(within(dialog).getByLabelText("拆分原因"), {
      target: { value: "确认不是同一终端" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: /拆\s*分/ }));

    await waitFor(() =>
      expect(captured.some((item) => item.url.endsWith("/split"))).toBe(true),
    );
    const splitCall = captured.find((item) => item.url.endsWith("/split"));
    expect(splitCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(splitCall?.body).toEqual({
      mergeId: MERGE_ID,
      reason: "确认不是同一终端",
    });
    expect(await screen.findByText(/已写入 device\.split 审计/)).toBeInTheDocument();
  });

  it("只读角色不可执行合并或拆分", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/devices" && method === "GET") {
        return json({
          items: [TARGET_DEVICE],
          page: 1,
          pageSize: 20,
          total: 1,
          partial: false,
          failedRegions: [],
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"], "observer");
    expect(await screen.findByRole("table", { name: "设备资产列表" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "合并/拆分" })).toBeDisabled();
  });
});

describe("设备资产页配置快照、差异比对与一键恢复", () => {
  const SNAPSHOT_ID = "snap-0123456789abcdef";
  const CHECKSUM = "d".repeat(64);

  it("运营角色抓取快照、比对当前并一键恢复，携带幂等键并提示审计", async () => {
    const captured: {
      url: string;
      method: string;
      headers: Record<string, string>;
      body: Record<string, unknown>;
    }[] = [];
    let snapshots: Array<Record<string, unknown>> = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname === "/api/v1/devices" && method === "GET") {
        return json({
          items: [TARGET_DEVICE],
          page: 1,
          pageSize: 20,
          total: 1,
          partial: false,
          failedRegions: [],
        });
      }
      if (url.pathname === `/api/v1/devices/${TARGET_HASH}/config-snapshots` && method === "GET") {
        return json({ items: snapshots });
      }
      if (url.pathname === `/api/v1/devices/${TARGET_HASH}/config-snapshots` && method === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        const snapshot = {
          snapshotId: SNAPSHOT_ID,
          tenantId: "11111111-1111-4111-8111-111111111111",
          regionId: "22222222-2222-4222-8222-222222222222",
          deviceIdHash: TARGET_HASH,
          label: String(body.label ?? ""),
          reason: String(body.reason ?? ""),
          source: "MANUAL",
          entries: [{ action: "DENY", value: "192.0.2.0/24" }],
          entryCount: 1,
          checksum: CHECKSUM,
          capturedBy: "operator",
          capturedAt: new Date().toISOString(),
        };
        snapshots = [snapshot];
        return json(snapshot, 201);
      }
      if (
        url.pathname ===
          `/api/v1/devices/${TARGET_HASH}/config-snapshots/${SNAPSHOT_ID}/diff` &&
        method === "GET"
      ) {
        captured.push({ url: url.pathname, method, headers, body: {} });
        return json({
          snapshotId: SNAPSHOT_ID,
          deviceIdHash: TARGET_HASH,
          against: url.searchParams.get("against") ?? "current",
          baseChecksum: CHECKSUM,
          targetChecksum: "e".repeat(64),
          identical: false,
          added: [{ action: "VLAN", value: "999" }],
          removed: [{ action: "DENY", value: "192.0.2.0/24" }],
        });
      }
      if (
        url.pathname ===
          `/api/v1/devices/${TARGET_HASH}/config-snapshots/${SNAPSHOT_ID}/restore` &&
        method === "POST"
      ) {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        return json({
          snapshotId: SNAPSHOT_ID,
          deviceIdHash: TARGET_HASH,
          preRestoreSnapshotId: "snap-fedcba9876543210",
          checksum: CHECKSUM,
          entryCount: 1,
          verified: true,
          reason: String(body.reason ?? ""),
          restoredBy: "operator",
          restoredAt: new Date().toISOString(),
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"], "operator");
    expect(await screen.findByRole("table", { name: "设备资产列表" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "快照/恢复" }));
    const captureButton = await screen.findByRole("button", { name: "抓取当前配置快照" });
    const dialog = captureButton.closest(".ant-modal") as HTMLElement;
    await within(dialog).findByText("暂无配置快照。");
    fireEvent.change(within(dialog).getByLabelText("快照标签（可选）"), {
      target: { value: "变更前基线" },
    });
    fireEvent.change(within(dialog).getByLabelText("快照原因（可选）"), {
      target: { value: "变更前留档" },
    });
    fireEvent.click(captureButton);

    await waitFor(() =>
      expect(
        captured.some(
          (item) => item.method === "POST" && item.url.endsWith("/config-snapshots"),
        ),
      ).toBe(true),
    );
    const captureCall = captured.find(
      (item) => item.method === "POST" && item.url.endsWith("/config-snapshots"),
    );
    expect(captureCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(captureCall?.headers["X-Roles"]).toBe("OPERATOR");
    expect(captureCall?.body).toEqual({ label: "变更前基线", reason: "变更前留档" });
    expect(
      await screen.findByText(/已写入 device\.config_snapshot\.create 审计/),
    ).toBeInTheDocument();

    await within(dialog).findByText(SNAPSHOT_ID);
    fireEvent.click(within(dialog).getByRole("button", { name: "比对当前" }));
    await waitFor(() =>
      expect(captured.some((item) => item.method === "GET" && item.url.endsWith("/diff"))).toBe(
        true,
      ),
    );
    expect(await within(dialog).findByText(/新增 1 项、移除 1 项/)).toBeInTheDocument();
    expect(await within(dialog).findByText("+ VLAN 999")).toBeInTheDocument();

    fireEvent.change(within(dialog).getByLabelText("恢复原因（可选）"), {
      target: { value: "回退误配置" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "一键恢复" }));
    await waitFor(() =>
      expect(
        captured.some((item) => item.method === "POST" && item.url.endsWith("/restore")),
      ).toBe(true),
    );
    const restoreCall = captured.find(
      (item) => item.method === "POST" && item.url.endsWith("/restore"),
    );
    expect(restoreCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(restoreCall?.body).toEqual({ reason: "回退误配置" });
    expect(
      await screen.findByText(/已写入 device\.config_snapshot\.restore 审计/),
    ).toBeInTheDocument();
  });

  it("只读角色可查看快照但不可抓取或恢复", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/devices" && method === "GET") {
        return json({
          items: [TARGET_DEVICE],
          page: 1,
          pageSize: 20,
          total: 1,
          partial: false,
          failedRegions: [],
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"], "observer");
    expect(await screen.findByRole("table", { name: "设备资产列表" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "快照/恢复" }));
    expect(await screen.findByRole("button", { name: "抓取当前配置快照" })).toBeDisabled();
    expect(await screen.findByRole("button", { name: "一键恢复" })).toBeDisabled();
  });
});

describe("设备资产页绑定历史与 IP 池", () => {
  const POOL_ID = "pool-0123456789abcdef";

  it("运营角色查看脱敏绑定历史并创建 IP 池，携带幂等键并提示审计", async () => {
    const captured: {
      url: string;
      method: string;
      headers: Record<string, string>;
      body: Record<string, unknown>;
    }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname === "/api/v1/devices" && method === "GET") {
        return json({
          items: [TARGET_DEVICE],
          page: 1,
          pageSize: 20,
          total: 1,
          partial: false,
          failedRegions: [],
        });
      }
      if (url.pathname === `/api/v1/devices/${TARGET_HASH}/identities` && method === "GET") {
        return json({
          items: [
            {
              field: "ip",
              valueMasked: "192.0.**.*",
              source: "syslog-e2e",
              weight: 0.9,
              observedAt: new Date().toISOString(),
            },
            {
              field: "mac",
              valueMasked: "00:00:5E:**:**:**",
              source: "dhcp-snoop",
              weight: 0.8,
              observedAt: new Date().toISOString(),
            },
          ],
        });
      }
      if (url.pathname === "/api/v1/ip-pools" && method === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        return json(
          {
            poolId: POOL_ID,
            tenantId: "11111111-1111-4111-8111-111111111111",
            regionId: "22222222-2222-4222-8222-222222222222",
            name: String(body.name),
            cidr: String(body.cidr),
            vlan: String(body.vlan ?? ""),
            description: String(body.description ?? ""),
            totalAddresses: 254,
            usedAddresses: 0,
            utilization: 0,
            createdBy: "operator",
            createdAt: new Date().toISOString(),
            updatedBy: "operator",
            updatedAt: new Date().toISOString(),
          },
          201,
        );
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"], "operator");
    expect(await screen.findByRole("table", { name: "设备资产列表" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "绑定历史" }));
    const historyDialog = (
      await screen.findByText(/设备绑定历史：/)
    ).closest(".ant-modal") as HTMLElement;
    expect(await within(historyDialog).findByText("192.0.**.*")).toBeInTheDocument();
    expect(within(historyDialog).getByText("00:00:5E:**:**:**")).toBeInTheDocument();
    expect(within(historyDialog).getByText(/来源 syslog-e2e/)).toBeInTheDocument();
    expect(within(historyDialog).queryByText("192.0.2.23")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "IP 池" }));
    const poolDialog = (
      await screen.findByText("区域 IP 池与利用率")
    ).closest(".ant-modal") as HTMLElement;
    expect(await within(poolDialog).findByText(POOL_ID)).toBeInTheDocument();
    expect(within(poolDialog).getByText("192.0.2.0/24")).toBeInTheDocument();
    fireEvent.change(within(poolDialog).getByLabelText("名称"), {
      target: { value: "访客网段" },
    });
    fireEvent.change(within(poolDialog).getByLabelText("IPv4 CIDR"), {
      target: { value: "198.51.100.0/24" },
    });
    fireEvent.change(within(poolDialog).getByLabelText("VLAN（可选）"), {
      target: { value: "30" },
    });
    fireEvent.change(within(poolDialog).getByLabelText("描述（可选）"), {
      target: { value: "访客终端地址池" },
    });
    fireEvent.click(within(poolDialog).getByRole("button", { name: /创\s*建\s*IP\s*池/ }));
    await waitFor(() =>
      expect(captured.some((item) => item.method === "POST" && item.url === "/api/v1/ip-pools")).toBe(
        true,
      ),
    );
    const createCall = captured.find(
      (item) => item.method === "POST" && item.url === "/api/v1/ip-pools",
    );
    expect(createCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(createCall?.headers["X-Roles"]).toBe("OPERATOR");
    expect(createCall?.body).toEqual({
      name: "访客网段",
      cidr: "198.51.100.0/24",
      vlan: "30",
      description: "访客终端地址池",
    });
    expect(await screen.findByText(/已写入 ip_pool\.create 审计/)).toBeInTheDocument();
  });

  it("只读角色可查看绑定历史与 IP 池但不可创建", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/devices" && method === "GET") {
        return json({
          items: [TARGET_DEVICE],
          page: 1,
          pageSize: 20,
          total: 1,
          partial: false,
          failedRegions: [],
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"], "observer");
    expect(await screen.findByRole("table", { name: "设备资产列表" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "绑定历史" })).toBeEnabled();
    fireEvent.click(screen.getByRole("button", { name: "IP 池" }));
    const poolDialog = (
      await screen.findByText("区域 IP 池与利用率")
    ).closest(".ant-modal") as HTMLElement;
    expect(await within(poolDialog).findByText(POOL_ID)).toBeInTheDocument();
    expect(within(poolDialog).getByLabelText("名称")).toBeDisabled();
    expect(within(poolDialog).getByLabelText("IPv4 CIDR")).toBeDisabled();
    expect(within(poolDialog).getByRole("button", { name: /创\s*建\s*IP\s*池/ })).toBeDisabled();
  });
});

describe("设备资产页身份冲突队列", () => {
  const CONFLICT_ID = "77777777-7777-4777-8777-777777777777";

  it("运营角色查看冲突并确认新归属，携带幂等键并提示审计", async () => {
    const captured: {
      url: string;
      method: string;
      headers: Record<string, string>;
      body: Record<string, unknown>;
    }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname === "/api/v1/devices" && method === "GET") {
        return json({
          items: [TARGET_DEVICE],
          page: 1,
          pageSize: 20,
          total: 1,
          partial: false,
          failedRegions: [],
        });
      }
      if (url.pathname === `/api/v1/identity-conflicts/${CONFLICT_ID}/resolve` && method === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        return json({
          conflictId: CONFLICT_ID,
          tenantId: "11111111-1111-4111-8111-111111111111",
          regionId: "22222222-2222-4222-8222-222222222222",
          deviceIdHash: TARGET_HASH,
          conflictingDeviceIdHash: SOURCE_HASH,
          field: "hostname",
          valueMasked: "sha***ost",
          source: "controller-1",
          weight: 1,
          observedAt: new Date().toISOString(),
          status: String(body.decision),
          note: String(body.note ?? ""),
          resolvedBy: "operator",
          resolvedAt: new Date().toISOString(),
          createdAt: new Date().toISOString(),
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"], "operator");
    expect(await screen.findByRole("table", { name: "设备资产列表" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "身份冲突" }));
    const dialog = (
      await screen.findByText("跨设备身份冲突待确认队列")
    ).closest(".ant-modal") as HTMLElement;
    expect(await within(dialog).findByText("sha***ost")).toBeInTheDocument();
    expect(within(dialog).getByText(/来源 controller-1 · 权重 1/)).toBeInTheDocument();
    expect(within(dialog).queryByText("shared-host")).toBeNull();
    fireEvent.change(within(dialog).getByLabelText("处理备注"), {
      target: { value: "确认归属新设备" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "确认新归属" }));
    await waitFor(() =>
      expect(
        captured.some(
          (item) => item.method === "POST" && item.url === `/api/v1/identity-conflicts/${CONFLICT_ID}/resolve`,
        ),
      ).toBe(true),
    );
    const resolveCall = captured.find(
      (item) => item.method === "POST" && item.url === `/api/v1/identity-conflicts/${CONFLICT_ID}/resolve`,
    );
    expect(resolveCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(resolveCall?.headers["X-Roles"]).toBe("OPERATOR");
    expect(resolveCall?.body).toEqual({
      decision: "CONFIRMED",
      note: "确认归属新设备",
    });
    expect(await screen.findByText(/已写入 identity\.conflict\.resolve 审计/)).toBeInTheDocument();
  });

  it("只读角色可查看身份冲突但不可确认或忽略", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/devices" && method === "GET") {
        return json({
          items: [TARGET_DEVICE],
          page: 1,
          pageSize: 20,
          total: 1,
          partial: false,
          failedRegions: [],
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"], "observer");
    expect(await screen.findByRole("table", { name: "设备资产列表" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "身份冲突" }));
    const dialog = (
      await screen.findByText("跨设备身份冲突待确认队列")
    ).closest(".ant-modal") as HTMLElement;
    expect(await within(dialog).findByText("sha***ost")).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "确认新归属" })).toBeDisabled();
    expect(within(dialog).getByRole("button", { name: /忽\s*略/ })).toBeDisabled();
  });
});

describe("设备资产页指纹库运营", () => {
  const FINGERPRINT_ID = "fp-0123456789abcdef";
  const REVIEW_ID = "66666666-6666-4666-8666-666666666666";

  it("运营角色新增指纹规则并处理误识别复核，携带幂等键并提示审计", async () => {
    const captured: {
      url: string;
      method: string;
      headers: Record<string, string>;
      body: Record<string, unknown>;
    }[] = [];
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (url.pathname === "/api/v1/devices" && method === "GET") {
        return json({
          items: [TARGET_DEVICE],
          page: 1,
          pageSize: 20,
          total: 1,
          partial: false,
          failedRegions: [],
        });
      }
      if (url.pathname === "/api/v1/fingerprints" && method === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        return json({
          fingerprintId: FINGERPRINT_ID,
          tenantId: "11111111-1111-4111-8111-111111111111",
          regionId: "22222222-2222-4222-8222-222222222222",
          name: String(body.name),
          signalType: String(body.signalType),
          matchType: String(body.matchType),
          pattern: String(body.pattern),
          deviceType: String(body.deviceType),
          vendor: String(body.vendor ?? ""),
          confidence: Number(body.confidence),
          priority: Number(body.priority),
          enabled: true,
          version: 1,
          createdBy: "operator",
          createdAt: new Date().toISOString(),
          updatedBy: "operator",
          updatedAt: new Date().toISOString(),
        });
      }
      if (url.pathname === `/api/v1/fingerprint-reviews/${REVIEW_ID}/resolve` && method === "POST") {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        captured.push({ url: url.pathname, method, headers, body });
        return json({
          reviewId: REVIEW_ID,
          tenantId: "11111111-1111-4111-8111-111111111111",
          regionId: "22222222-2222-4222-8222-222222222222",
          deviceId: "55555555-5555-4555-8555-555555555555",
          deviceIdHash: TARGET_HASH,
          observedType: "WORKSTATION",
          observedConfidence: 0.55,
          status: String(body.decision),
          reviewedType: String(body.deviceType ?? ""),
          reviewedBy: "operator",
          reviewNote: String(body.note ?? ""),
          reviewedAt: new Date().toISOString(),
          createdAt: new Date().toISOString(),
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"], "operator");
    expect(await screen.findByRole("table", { name: "设备资产列表" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "指纹库" }));
    const dialog = (await screen.findByText("设备指纹库运营")).closest(".ant-modal") as HTMLElement;
    expect(await within(dialog).findByText(/Windows 10 工作站/)).toBeInTheDocument();
    expect(await within(dialog).findByText("复核准确率 100.0%")).toBeInTheDocument();

    fireEvent.change(within(dialog).getByLabelText("规则名称"), {
      target: { value: "JA3 摄像头" },
    });
    fireEvent.change(within(dialog).getByLabelText("信号类型"), {
      target: { value: "JA3" },
    });
    fireEvent.change(within(dialog).getByLabelText("匹配模式"), {
      target: { value: "PREFIX" },
    });
    fireEvent.change(within(dialog).getByLabelText("匹配模式值"), {
      target: { value: "771,4865" },
    });
    fireEvent.change(within(dialog).getByLabelText("设备类型"), {
      target: { value: "IOT_CAMERA" },
    });
    fireEvent.change(within(dialog).getByLabelText("厂商（可选）"), {
      target: { value: "Hikvision" },
    });
    fireEvent.change(within(dialog).getByLabelText("置信度"), {
      target: { value: "0.95" },
    });
    fireEvent.change(within(dialog).getByLabelText("优先级"), {
      target: { value: "20" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "新增指纹规则" }));
    await waitFor(() =>
      expect(
        captured.some((item) => item.method === "POST" && item.url === "/api/v1/fingerprints"),
      ).toBe(true),
    );
    const ruleCall = captured.find(
      (item) => item.method === "POST" && item.url === "/api/v1/fingerprints",
    );
    expect(ruleCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(ruleCall?.headers["X-Roles"]).toBe("OPERATOR");
    expect(ruleCall?.body).toEqual({
      name: "JA3 摄像头",
      signalType: "JA3",
      matchType: "PREFIX",
      pattern: "771,4865",
      deviceType: "IOT_CAMERA",
      vendor: "Hikvision",
      confidence: 0.95,
      priority: 20,
    });
    expect(
      await screen.findByText(/已写入 fingerprint\.upsert 审计/),
    ).toBeInTheDocument();

    fireEvent.change(await within(dialog).findByLabelText("纠正设备类型"), {
      target: { value: "LAPTOP" },
    });
    fireEvent.change(within(dialog).getByLabelText("复核备注"), {
      target: { value: "实为笔记本" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: /纠\s*正/ }));
    await waitFor(() =>
      expect(
        captured.some(
          (item) => item.method === "POST" && item.url === `/api/v1/fingerprint-reviews/${REVIEW_ID}/resolve`,
        ),
      ).toBe(true),
    );
    const reviewCall = captured.find(
      (item) => item.method === "POST" && item.url === `/api/v1/fingerprint-reviews/${REVIEW_ID}/resolve`,
    );
    expect(reviewCall?.headers["Idempotency-Key"]).toBeTruthy();
    expect(reviewCall?.body).toEqual({
      decision: "CORRECTED",
      deviceType: "LAPTOP",
      note: "实为笔记本",
    });
    expect(
      await screen.findByText(/已写入 fingerprint\.review\.resolve 审计/),
    ).toBeInTheDocument();
  });

  it("只读角色可查看指纹库但不可新增规则或处理复核", async () => {
    vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/v1/devices" && method === "GET") {
        return json({
          items: [TARGET_DEVICE],
          page: 1,
          pageSize: 20,
          total: 1,
          partial: false,
          failedRegions: [],
        });
      }
      return defaultFetch(input, init);
    });

    renderPortal(["/devices"], "observer");
    expect(await screen.findByRole("table", { name: "设备资产列表" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "指纹库" }));
    const dialog = (await screen.findByText("设备指纹库运营")).closest(".ant-modal") as HTMLElement;
    expect(await within(dialog).findByRole("button", { name: "新增指纹规则" })).toBeDisabled();
    expect(await within(dialog).findByRole("button", { name: /确\s*认/ })).toBeDisabled();
    expect(await within(dialog).findByRole("button", { name: /纠\s*正/ })).toBeDisabled();
    expect(await within(dialog).findByRole("button", { name: /忽\s*略/ })).toBeDisabled();
  });
});
