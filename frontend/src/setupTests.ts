import "@testing-library/jest-dom/vitest";
import { vi } from "vitest";
import { REGIONS } from "./shared/portal/catalog";

document.documentElement.lang = "zh-CN";
document.title = "终端合规治理平台";

// Ant Design 组件依赖 matchMedia，jsdom 未实现，需要注入最小桩实现。
Object.defineProperty(window, "matchMedia", {
  writable: true,
  value: (query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => false,
  }),
});

if (typeof globalThis.ResizeObserver === "undefined") {
  class ResizeObserverStub {
    observe() {
      return undefined;
    }
    unobserve() {
      return undefined;
    }
    disconnect() {
      return undefined;
    }
  }
  vi.stubGlobal("ResizeObserver", ResizeObserverStub);
}

// 单元测试不启动真实后端，按 BFF 契约返回最小数据集。
const DEVICE_TEMPLATES = [
  { hostname: "FIN-WS-014-01", ip: "192.0.2.23", status: "ONLINE", riskLevel: "LOW" },
  { hostname: "FIN-WS-027-02", ip: "192.0.2.57", status: "QUARANTINED", riskLevel: "HIGH" },
  { hostname: "OPS-SRV-003-01", ip: "192.0.2.11", status: "ONLINE", riskLevel: "MEDIUM" },
  { hostname: "LAB-DB-009-02", ip: "192.0.2.9", status: "BLOCKED", riskLevel: "CRITICAL" },
  { hostname: "EDGE-NODE-002-01", ip: "192.0.2.8", status: "OFFLINE", riskLevel: "LOW" },
  { hostname: "DEV-BOX-118-03", ip: "192.0.2.118", status: "ONLINE", riskLevel: "MEDIUM" },
] as const;

function hashToken(seed: string): string {
  let hash = 2166136261;
  for (let index = 0; index < seed.length; index += 1) {
    hash ^= seed.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0).toString(16).padStart(8, "0");
}

function hex64(seed: string): string {
  return hashToken(seed).repeat(8);
}

function maskHostname(hostname: string): string {
  const parts = hostname.split("-");
  if (parts.length < 2) {
    return "***";
  }
  return [parts[0], "***", parts[parts.length - 1]].join("-");
}

function maskIp(ip: string): string {
  const parts = ip.split(".");
  if (parts.length !== 4) {
    return "***";
  }
  return [parts[0], parts[1], "***", parts[3]].join(".");
}

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function pagingOf(url: URL): { page: number; pageSize: number } {
  return {
    page: Number(url.searchParams.get("page") ?? "1") || 1,
    pageSize: Number(url.searchParams.get("pageSize") ?? "20") || 20,
  };
}

function slicePage<T>(items: T[], page: number, pageSize: number): T[] {
  return items.slice((page - 1) * pageSize, page * pageSize);
}

function headerValue(init: RequestInit | undefined, name: string): string | undefined {
  const headers = init?.headers;
  if (!headers || Array.isArray(headers)) {
    return undefined;
  }
  return (headers as Record<string, string>)[name];
}

function regionOf(init: RequestInit | undefined, url: URL): string {
  return (
    headerValue(init, "X-Region-Id") ??
    url.searchParams.get("regionId") ??
    REGIONS[0].id
  );
}

function tenantOf(regionId: string): string {
  return REGIONS.find((region) => region.id === regionId)?.tenantId ?? REGIONS[0].tenantId;
}

function auditRecords(regionId: string) {
  const tenantId = tenantOf(regionId);
  return Array.from({ length: 24 }, (_, index) => {
    const aliceAuditQuery = index < 4;
    const seqNo = 24 - index;
    return {
      id: `audit-${String(seqNo).padStart(4, "0")}`,
      tenantId,
      regionId,
      chainScope: `region:${regionId}`,
      seqNo,
      actor: aliceAuditQuery ? "alice" : index % 2 === 0 ? "bob" : "carol",
      roles: ["AUDITOR"],
      action: aliceAuditQuery ? "audit.query" : "rule.release.publish",
      resource: aliceAuditQuery ? "audit:chain" : "rule:R-DEMO-001",
      beforeState: "absent",
      afterState: "ruleVersion=1",
      decision: "ALLOW",
      reason: "mock",
      requestId: `req-${seqNo}`,
      userAgent: "vitest",
      at: new Date(Date.now() - index * 60_000).toISOString(),
      prevHash: hex64(`prev-${seqNo}`),
      hash: hex64(`hash-${seqNo}`),
    };
  });
}

function ruleRelease(regionId: string) {
  return {
    releaseId: "33333333-3333-4333-8333-333333333333",
    tenantId: tenantOf(regionId),
    ruleId: "R-DEMO-001",
    ruleVersion: 1,
    desiredVersion: 1,
    checksum: hex64("rule-checksum"),
    contentFingerprint: hex64("rule-fingerprint"),
    status: "ACTIVE",
    requiresApproval: true,
    approvedBy: "admin",
    createdAt: new Date().toISOString(),
    updatedAt: new Date().toISOString(),
    dsl: { id: "R-DEMO-001" },
  };
}

const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
  const url = new URL(String(input), "http://localhost");
  const regionId = regionOf(init, url);
  const { page, pageSize } = pagingOf(url);
  const method = (init?.method ?? "GET").toUpperCase();

  const sensitiveMatch = url.pathname.match(/^\/api\/v1\/devices\/([^/]+)\/sensitive$/);
  if (sensitiveMatch) {
    const field = url.searchParams.get("field");
    return json({
      deviceIdHash: sensitiveMatch[1],
      field,
      value: field === "ip" ? "192.0.2.23" : "FIN-WS-014-01",
      auditRecorded: true,
      revealedAt: new Date().toISOString(),
    });
  }

  if (url.pathname === "/api/v1/devices") {
    const status = url.searchParams.get("status");
    const keyword = url.searchParams.get("keyword")?.toLowerCase();
    const items = DEVICE_TEMPLATES.map((template, index) => ({
      deviceIdHash: hex64(`${regionId}:${index}`),
      hostnameMasked: maskHostname(template.hostname),
      ipMasked: maskIp(template.ip),
      status: template.status,
      riskLevel: template.riskLevel,
      lastSeenAt: new Date(Date.now() - index * 7 * 60 * 1000).toISOString(),
    })).filter((item) => {
      const matchesStatus = status ? item.status === status : true;
      const matchesKeyword = keyword
        ? item.hostnameMasked.toLowerCase().includes(keyword) ||
          item.deviceIdHash.toLowerCase().includes(keyword)
        : true;
      return matchesStatus && matchesKeyword;
    });
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
      partial: false,
      failedRegions: [],
    });
  }

  if (url.pathname === "/api/v1/compliance-results") {
    const items = [
      {
        resultId: `${regionId}-res-001`,
        tenantId: tenantOf(regionId),
        regionId,
        deviceIdHash: hex64(`${regionId}:0`),
        verdict: "FAIL",
        riskLevel: "HIGH",
        ruleId: "RULE-DISK-ENCRYPT-001",
        ruleVersion: "v3",
        matchedEvidence: ["磁盘加密未启用（证据已脱敏）"],
        evaluatedAt: new Date().toISOString(),
      },
    ];
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
      partial: false,
      failedRegions: [],
    });
  }

  if (url.pathname === "/api/v1/actions") {
    const items = [
      {
        actionId: `${regionId}-act-001`,
        tenantId: tenantOf(regionId),
        regionId,
        deviceIdHash: hex64(`${regionId}:0`),
        actionType: "QUARANTINE",
        state: "EFFECTIVE",
        commandId: `cmd-${hashToken(`${regionId}:0:command`)}`,
        ruleVersion: "v3",
        rollbackState: null,
        createdAt: new Date().toISOString(),
        updatedAt: new Date().toISOString(),
      },
    ];
    return json({
      items: slicePage(items, page, pageSize),
      page,
      pageSize,
      total: items.length,
      partial: false,
      failedRegions: [],
    });
  }

  if (url.pathname === "/api/v1/audit") {
    const actor = url.searchParams.get("actor")?.toLowerCase();
    const action = url.searchParams.get("action");
    const resource = url.searchParams.get("resource")?.toLowerCase();
    const items = auditRecords(regionId).filter((record) => {
      const matchesActor = actor ? record.actor.toLowerCase().includes(actor) : true;
      const matchesAction = action ? record.action === action : true;
      const matchesResource = resource
        ? record.resource.toLowerCase().includes(resource)
        : true;
      return matchesActor && matchesAction && matchesResource;
    });
    return json({
      records: slicePage(items, page, pageSize),
      total: items.length,
      page,
      pageSize,
    });
  }

  if (url.pathname === "/api/v1/audit:verify") {
    return json({
      valid: true,
      chains: [
        {
          tenantId: tenantOf(regionId),
          chainScope: `region:${regionId}`,
          length: 24,
          rootHash: hex64("root-hash"),
          valid: true,
          problems: [],
        },
      ],
    });
  }

  if (url.pathname === "/api/v1/rules:releases" && method === "GET") {
    return json([ruleRelease(regionId)]);
  }
  if (url.pathname === "/api/v1/rules:desired-state" && method === "GET") {
    const release = ruleRelease(regionId);
    return json({
      tenantId: release.tenantId,
      regionId,
      releases: [
        {
          ruleId: release.ruleId,
          ruleVersion: release.ruleVersion,
          desiredVersion: release.desiredVersion,
          checksum: release.checksum,
          status: release.status,
          rule: release.dsl,
        },
      ],
    });
  }
  if (url.pathname === "/api/v1/rules:diff" && method === "GET") {
    const release = ruleRelease(regionId);
    return json([
      {
        regionId,
        ruleId: release.ruleId,
        desiredVersion: release.desiredVersion,
        desiredRuleVersion: release.ruleVersion,
        actualVersion: release.ruleVersion,
        actualDesiredVersion: release.desiredVersion,
        inSync: true,
        status: release.status,
      },
    ]);
  }
  if (url.pathname === "/api/v1/rules:validate" && method === "POST") {
    return json({ valid: true, errors: [] });
  }
  if (
    url.pathname.startsWith("/api/v1/rules:") &&
    ["release", "approve", "ack", "rollback"].some((name) =>
      url.pathname.endsWith(`:${name}`),
    ) &&
    method === "POST"
  ) {
    return json({ ...ruleRelease(regionId), status: "DISTRIBUTING" });
  }

  if (url.pathname === "/api/v1/bff/runtime") {
    return json({
      tenantId: tenantOf(regionId),
      regionId,
      partial: false,
      dataPlaneReachable: true,
      demoEnabled: true,
      controlPlane: { status: "UP", metrics: { rulesTotal: 1, reconciliationDiff: 0 } },
      dataPlane: {
        health: { status: "UP", region: regionId },
        ingest: { received: 12, normalized: 10, deadLetters: 2 },
        detection: { evaluated: 10, results: 3 },
        enforcement: { commands: 2, succeeded: 2, failed: 0 },
        metrics: { service: "data-plane", region: regionId },
      },
      collectedAt: new Date().toISOString(),
    });
  }

  if (url.pathname === "/api/v1/demo/journey" && method === "POST") {
    return json({
      status: "PASS",
      case: url.searchParams.get("failure") ?? "happy_path",
      event_id: "evt-mock-001",
      result_id: "res-mock-001",
      rule_id: "R-DEMO-001",
      risk_level: "HIGH",
      device_id_hash: hex64("demo-device"),
      command_id: "cmd-mock-001",
      action_state: "succeeded",
      attempts: 1,
      readback: "matched",
      audit_visible: true,
      steps: [
        { name: "ingest", status: "PASS", detail: "normalized" },
        { name: "evaluate", status: "PASS", detail: "matched R-DEMO-001" },
        { name: "enforce", status: "PASS", detail: "succeeded" },
      ],
      duration_ms: 12,
    });
  }

  return json({ code: "NOT_FOUND", message: "未找到测试桩响应" }, 404);
});

vi.stubGlobal("fetch", fetchMock);
