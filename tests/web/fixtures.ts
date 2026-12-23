import type { Page, Route } from "@playwright/test";

export const TENANT_ID = "11111111-1111-4111-8111-111111111111";
export const REGION_ID = "22222222-2222-4222-8222-222222222222";
export const DEVICE_ID_HASH = "a".repeat(64);
export const RESULT_ID = "result-e2e-001";
export const ACTION_ID = "action-e2e-001";
export const PENDING_ACTION_ID = "action-e2e-pending";
export const ALERT_ID = "alert-e2e-001";
export const COMMAND_ID = "command-e2e-001";
export const CSRF_TOKEN = "csrf-e2e-token";
export const RULE_ID = "R-DEMO-001";
export const AUDIT_ID = "audit-e2e-001";
export const NOW = "2026-12-21T12:00:00Z";
const HASH = "b".repeat(64);

export interface PageFixture {
  path: string;
  title: string;
  loading: string;
  empty: string;
  forbidden: string;
  partial: string;
  tables: readonly string[];
  retainedTables: readonly string[];
}

export const PAGE_FIXTURES: readonly PageFixture[] = [
  {
    path: "/devices",
    title: "设备资产",
    loading: "正在加载设备资产…",
    empty: "当前数据范围暂无设备",
    forbidden: "无权限访问设备资产",
    partial: "部分区域数据加载失败",
    tables: ["设备资产列表"],
    retainedTables: ["设备资产列表"],
  },
  {
    path: "/compliance-results",
    title: "检测结果",
    loading: "正在加载检测结果…",
    empty: "当前数据范围暂无检测结果",
    forbidden: "无权限访问检测结果",
    partial: "部分区域数据加载失败",
    tables: ["检测结果列表"],
    retainedTables: ["检测结果列表"],
  },
  {
    path: "/actions",
    title: "处置状态",
    loading: "正在加载处置状态…",
    empty: "当前数据范围暂无处置指令",
    forbidden: "无权限访问处置状态",
    partial: "部分区域数据加载失败",
    tables: ["处置状态列表"],
    retainedTables: ["处置状态列表"],
  },
  {
    path: "/alerts",
    title: "告警中心",
    loading: "正在加载告警…",
    empty: "当前数据范围暂无告警",
    forbidden: "无权限访问告警中心",
    partial: "部分区域数据加载失败",
    tables: ["告警列表"],
    retainedTables: ["告警列表"],
  },
  {
    path: "/rules",
    title: "规则治理",
    loading: "正在加载规则发布、期望状态与差异…",
    empty: "当前数据范围暂无规则发布",
    forbidden: "无权限访问规则治理",
    partial: "部分规则模块加载失败",
    tables: ["规则发布记录", "规则发布差异", "规则期望状态"],
    retainedTables: ["规则发布记录", "规则期望状态"],
  },
  {
    path: "/audit",
    title: "审计查询",
    loading: "正在加载审计事件…",
    empty: "当前数据范围暂无审计事件",
    forbidden: "无权限访问审计查询",
    partial: "部分审计模块加载失败",
    tables: ["审计事件列表"],
    retainedTables: ["审计事件列表"],
  },
  {
    path: "/runtime",
    title: "M1 运行验证",
    loading: "正在聚合控制面与数据面运行状态…",
    empty: "暂无运行数据",
    forbidden: "无权限访问运行验证",
    partial: "部分区域数据加载失败",
    tables: [],
    retainedTables: [],
  },
];

type MockMode = "success" | "empty" | "forbidden" | "partial" | "timeout" | "loading";
type AuthMode =
  | "dev"
  | "oidc"
  | "unauthorized"
  | "disabled"
  | "unavailable"
  | "timeout"
  | "error";
type MutationMode = "success" | "conflict" | "forbidden" | "validation";

interface MockOptions {
  mode?: MockMode;
  auditRecorded?: boolean;
  onRequest?: (
    path: string,
    role: string | undefined,
    headers: Record<string, string>,
    method: string,
  ) => void;
  authMode?: AuthMode;
  mutationMode?: MutationMode;
  replayed?: boolean;
  oidcRoles?: string[];
}

function pageBody(items: unknown[], partial = false) {
  return {
    items,
    page: 1,
    pageSize: 20,
    total: items.length,
    partial,
    failedRegions: partial ? ["edge-region-2"] : [],
  };
}

function device() {
  return {
    deviceIdHash: DEVICE_ID_HASH,
    hostnameMasked: "FIN-***-01",
    ipMasked: "192.0.***.23",
    status: "BLOCKED",
    riskLevel: "CRITICAL",
    lastSeenAt: NOW,
  };
}

function complianceResult() {
  return {
    resultId: RESULT_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceIdHash: DEVICE_ID_HASH,
    verdict: "FAIL",
    riskLevel: "HIGH",
    ruleId: RULE_ID,
    ruleVersion: "1",
    matchedEvidence: ["未授权 USB 存储接入"],
    evaluatedAt: NOW,
  };
}

function action() {
  return {
    actionId: ACTION_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceIdHash: DEVICE_ID_HASH,
    actionType: "BLOCK",
    target: "device",
    state: "EFFECTIVE",
    commandId: COMMAND_ID,
    ruleVersion: "1",
    rollbackState: null,
    requireApproval: true,
    approvalState: "APPROVED",
    requiredApprovals: 2,
    approvedBy: "reviewer-a,reviewer-b",
    approvalNote: "已完成双人复核",
    effectiveFrom: NOW,
    effectiveUntil: "2026-12-21T13:00:00Z",
    approvals: [
      {
        approver: "reviewer-a",
        decision: "APPROVED",
        note: "同意阻断",
        singleOperator: false,
        decidedAt: NOW,
      },
    ],
    createdAt: NOW,
    updatedAt: NOW,
  };
}

function pendingAction() {
  return {
    actionId: PENDING_ACTION_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    deviceIdHash: DEVICE_ID_HASH,
    actionType: "QUARANTINE",
    target: "device",
    state: "CREATED",
    commandId: COMMAND_ID,
    ruleVersion: "1",
    rollbackState: null,
    requireApproval: true,
    approvalState: "PENDING",
    requiredApprovals: 2,
    approvalExpiresAt: "2026-12-21T12:30:00Z",
    approvals: [
      {
        approver: "reviewer-a",
        decision: "APPROVED",
        note: "等待第二人复核",
        singleOperator: false,
        decidedAt: NOW,
      },
    ],
    createdAt: NOW,
    updatedAt: NOW,
  };
}

function alert() {
  return {
    alertId: ALERT_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    source: "DELIVERY",
    kind: "NOTIFICATION_FAILED",
    level: "HIGH",
    state: "NEW",
    title: "通知渠道投递失败",
    message: "Webhook 投递连续失败 3 次后降级到本地日志通道",
    deviceIdHash: DEVICE_ID_HASH,
    ruleId: RULE_ID,
    commandId: COMMAND_ID,
    occurrences: 3,
    escalationCount: 0,
    firstSeenAt: NOW,
    lastSeenAt: NOW,
    createdAt: NOW,
    updatedAt: NOW,
    version: 1,
    events: [
      {
        eventId: "event-created-001",
        type: "CREATED",
        toState: "NEW",
        actor: "system",
        note: "通知投递失败降级",
        occurredAt: NOW,
        traceId: "trace-alert-001",
      },
      {
        eventId: "event-notification-001",
        type: "NOTIFICATION_FAILED",
        fromState: "NEW",
        toState: "NEW",
        actor: "system",
        note: "webhook 连续失败 3 次",
        occurredAt: NOW,
        traceId: "trace-alert-001",
      },
    ],
  };
}

function oidcSession(roles: string[] = ["OPERATOR"]) {
  return {
    userId: "oidc-operator-001",
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    regions: [REGION_ID, "33333333-3333-4333-8333-333333333333"],
    roles,
    csrfToken: CSRF_TOKEN,
    mfaVerified: true,
    absoluteExpiresAt: "2026-12-21T20:00:00Z",
    idleExpiresAt: "2026-12-21T12:30:00Z",
  };
}

function auditRecord() {
  return {
    id: AUDIT_ID,
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    chainScope: `region:${REGION_ID}`,
    seqNo: 1,
    actor: "operator-e2e",
    roles: ["OPERATOR"],
    action: "enforcement.execute",
    resource: COMMAND_ID,
    beforeState: "PENDING",
    afterState: "EFFECTIVE",
    decision: "ALLOW",
    reason: "real HTTP fixture",
    requestId: "request-e2e-001",
    userAgent: "playwright",
    at: NOW,
    prevHash: HASH,
    hash: HASH,
  };
}

function ruleRelease() {
  return {
    releaseId: "release-e2e-001",
    tenantId: TENANT_ID,
    ruleId: RULE_ID,
    ruleVersion: 1,
    desiredVersion: 1,
    checksum: HASH,
    contentFingerprint: HASH,
    status: "ACTIVE",
    requiresApproval: true,
    approvedBy: "admin-e2e",
    createdAt: NOW,
    updatedAt: NOW,
    dsl: { id: RULE_ID, version: 1 },
  };
}

function runtime(empty = false, partial = false) {
  return {
    tenantId: TENANT_ID,
    regionId: REGION_ID,
    partial,
    dataPlaneReachable: !empty && !partial,
    demoEnabled: true,
    controlPlane: {
      status: empty ? "UNKNOWN" : "UP",
      metrics: {
        tenantId: TENANT_ID,
        regionId: REGION_ID,
        rulesTotal: empty ? 0 : 1,
        reconciliationDiff: 0,
      },
    },
    dataPlane: empty
      ? {}
      : {
          health: partial ? { error: "edge health timeout" } : { status: "UP", region: REGION_ID },
          ingest: { received: 12, normalized: 12, deadLetters: 0 },
          detection: { evaluated: 12, results: 1 },
          enforcement: { commands: 1, succeeded: 1, failed: 0 },
          metrics: { service: "data-plane", region: REGION_ID },
        },
    collectedAt: NOW,
  };
}

function successBody(path: string, url: URL, empty: boolean, auditRecorded: boolean): unknown {
  if (path === "/api/v1/devices") return pageBody(empty ? [] : [device()]);
  if (path === "/api/v1/compliance-results") {
    return pageBody(empty ? [] : [complianceResult()]);
  }
  if (path === "/api/v1/actions") return pageBody(empty ? [] : [action(), pendingAction()]);
  if (path === "/api/v1/alerts") return pageBody(empty ? [] : [alert()]);
  if (path === "/api/v1/audit") {
    return {
      records: empty ? [] : [auditRecord()],
      total: empty ? 0 : 1,
      page: 1,
      pageSize: 10,
    };
  }
  if (path === "/api/v1/audit:verify") {
    return {
      valid: true,
      chains: [
        {
          tenantId: TENANT_ID,
          chainScope: `region:${REGION_ID}`,
          length: empty ? 0 : 1,
          rootHash: HASH,
          valid: true,
          problems: [],
        },
      ],
    };
  }
  if (path === "/api/v1/rules:releases") return empty ? [] : [ruleRelease()];
  if (path === "/api/v1/rules:desired-state") {
    return {
      tenantId: TENANT_ID,
      regionId: REGION_ID,
      releases: empty
        ? []
        : [
            {
              ruleId: RULE_ID,
              ruleVersion: 1,
              desiredVersion: 1,
              checksum: HASH,
              status: "ACTIVE",
              rule: { id: RULE_ID, version: 1 },
            },
          ],
    };
  }
  if (path === "/api/v1/rules:diff") {
    return empty
      ? []
      : [
          {
            regionId: REGION_ID,
            ruleId: RULE_ID,
            desiredVersion: 1,
            desiredRuleVersion: 1,
            actualVersion: 1,
            actualDesiredVersion: 1,
            inSync: true,
            status: "ACTIVE",
          },
        ];
  }
  if (path === "/api/v1/rules:validate") return { valid: true, errors: [] };
  if (path === "/api/v1/bff/runtime") return runtime(empty);
  if (path.endsWith("/sensitive")) {
    return {
      deviceIdHash: DEVICE_ID_HASH,
      field: url.searchParams.get("field") ?? "hostname",
      value: url.searchParams.get("field") === "ip" ? "192.0.2.23" : "FIN-WS-014-01",
      auditRecorded,
      revealedAt: NOW,
    };
  }
  return { message: `未登记的测试接口：${path}` };
}

async function fulfill(
  route: Route,
  status: number,
  body: unknown,
  headers: Record<string, string> = {},
) {
  await route.fulfill({
    status,
    contentType: "application/json",
    headers,
    body: JSON.stringify(body),
  });
}

function apiErrorBody(code: string, message: string, reason: string) {
  return {
    code,
    message,
    details: [{ field: "reason", reason }],
    traceId: `trace-${code.toLowerCase()}`,
    retryable: false,
  };
}

function mutationError(mode: MutationMode) {
  if (mode === "conflict") {
    return {
      status: 409,
      body: {
        code: "CONFLICT_409",
        message: "状态冲突或非法迁移",
        details: [{ field: "state", reason: "非法迁移或已被其他操作人处理" }],
        traceId: "trace-conflict-409",
        retryable: false,
      },
    };
  }
  if (mode === "forbidden") {
    return {
      status: 403,
      body: apiErrorBody("AUTHZ_403", "无权限或越域", "缺少写权限或 CSRF 校验失败"),
    };
  }
  if (mode === "validation") {
    return {
      status: 422,
      body: {
        code: "VAL_422",
        message: "请求参数或正文校验失败",
        details: [{ field: "note", reason: "note 不能为空" }],
        traceId: "trace-val-422",
        retryable: false,
      },
    };
  }
  return null;
}

export async function mockPortalApi(page: Page, options: MockOptions = {}) {
  const mode = options.mode ?? "success";
  const authMode = options.authMode ?? "dev";
  const mutationMode = options.mutationMode ?? "success";
  let openGate: () => void = () => undefined;
  const gate = new Promise<void>((resolve) => {
    openGate = () => resolve();
  });

  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname;
    const method = request.method();
    const headers = request.headers();
    options.onRequest?.(path, headers["x-roles"], headers, method);

    if (path.startsWith("/api/v1/auth/")) {
      if (path === "/api/v1/auth/session" && method === "GET") {
        if (authMode === "oidc") {
          await fulfill(route, 200, oidcSession(options.oidcRoles));
          return;
        }
        if (authMode === "unauthorized") {
          await fulfill(route, 401, apiErrorBody("AUTH_401", "未通过认证", "session_expired"));
          return;
        }
        if (authMode === "disabled") {
          await fulfill(route, 503, apiErrorBody("DEP_503", "OIDC 认证未启用", "oidc_disabled"));
          return;
        }
        if (authMode === "unavailable") {
          await fulfill(route, 503, apiErrorBody("DEP_503", "IdP 暂时不可用", "idp_unavailable"));
          return;
        }
        if (authMode === "timeout") {
          await fulfill(route, 504, { code: "TIMEOUT_504", message: "会话查询超时", details: [] });
          return;
        }
        if (authMode === "error") {
          await fulfill(route, 500, apiErrorBody("INTERNAL_500", "服务内部错误", "internal_error"));
          return;
        }
        await fulfill(route, 503, apiErrorBody("DEP_503", "OIDC 认证未启用", "oidc_disabled"));
        return;
      }
      if (path === "/api/v1/auth/refresh" && method === "POST") {
        await fulfill(route, 200, oidcSession(options.oidcRoles));
        return;
      }
      if (path === "/api/v1/auth/logout" && method === "POST") {
        await fulfill(route, 200, { logoutUrl: null, postLogoutRedirect: "/" });
        return;
      }
      if (path === "/api/v1/auth/login" && method === "GET") {
        await route.fulfill({
          status: 302,
          headers: {
            Location: "https://idp.example.test/authorize?state=state-e2e",
            "Set-Cookie": "TCGP_AUTH_TX=tx-e2e; Path=/api/v1/auth; HttpOnly",
          },
          body: "",
        });
        return;
      }
      await fulfill(route, 404, apiErrorBody("RES_404", "认证端点不存在", "not_found"));
      return;
    }

    if (mode === "loading") await gate;

    const approveMatch = path.match(/^\/api\/v1\/actions\/([^/]+):approve$/);
    if (approveMatch && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as {
        approved?: boolean;
        note?: string;
        changeTicket?: string;
        validUntil?: string;
      };
      const base = decodeURIComponent(approveMatch[1]) === PENDING_ACTION_ID ? pendingAction() : action();
      const approvals = [
        ...base.approvals,
        {
          approver: "oidc-operator-001",
          decision: body.approved ? "APPROVED" : "REJECTED",
          note: body.note ?? "",
          changeTicket: body.changeTicket,
          singleOperator: Boolean(body.changeTicket),
          decidedAt: NOW,
        },
      ];
      const extraHeaders = options.replayed ? { "Idempotency-Replayed": "true" } : {};
      await fulfill(
        route,
        200,
        {
          ...base,
          state: body.approved ? "APPROVED" : "REJECTED",
          approvalState: body.approved ? "APPROVED" : "REJECTED",
          approvedBy: approvals
            .filter((item) => item.decision === "APPROVED")
            .map((item) => item.approver)
            .join(","),
          approvalNote: body.note ?? "",
          approvals,
          effectiveFrom: body.approved ? NOW : undefined,
          effectiveUntil: body.approved ? (body.validUntil ?? "2026-12-21T13:00:00Z") : undefined,
          updatedAt: NOW,
        },
        extraHeaders,
      );
      return;
    }

    const alertDetailMatch = path.match(/^\/api\/v1\/alerts\/([^/:]+)$/);
    if (alertDetailMatch && method === "GET") {
      if (decodeURIComponent(alertDetailMatch[1]) !== ALERT_ID) {
        await fulfill(route, 404, apiErrorBody("RES_404", "告警不存在", "not_found"));
        return;
      }
      await fulfill(route, 200, alert());
      return;
    }

    const alertActionMatch = path.match(/^\/api\/v1\/alerts\/([^/]+):(ack|escalate|resolve|close)$/);
    if (alertActionMatch && method === "POST") {
      const failure = mutationError(mutationMode);
      if (failure) {
        await fulfill(route, failure.status, failure.body);
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}") as { note?: string };
      const action = alertActionMatch[2];
      const base = alert();
      const nextState: Record<string, string> = {
        ack: "ACKNOWLEDGED",
        escalate: "ESCALATED",
        resolve: "RESOLVED",
        close: "CLOSED",
      };
      const extraHeaders = options.replayed ? { "Idempotency-Replayed": "true" } : {};
      await fulfill(
        route,
        200,
        {
          ...base,
          state: nextState[action],
          version: base.version + 1,
          acknowledgedBy: action === "ack" ? "oidc-operator-001" : undefined,
          escalatedBy: action === "escalate" ? "oidc-operator-001" : undefined,
          escalationCount: action === "escalate" ? 1 : 0,
          resolvedBy: action === "resolve" ? "oidc-operator-001" : undefined,
          closedBy: action === "close" ? "oidc-operator-001" : undefined,
          events: [
            ...base.events,
            {
              eventId: `event-${action}-001`,
              type: action === "ack" ? "ACKNOWLEDGED" : action.toUpperCase(),
              fromState: base.state,
              toState: nextState[action],
              actor: "oidc-operator-001",
              note: body.note ?? "",
              occurredAt: NOW,
              traceId: "trace-alert-001",
            },
          ],
        },
        extraHeaders,
      );
      return;
    }

    if (mode === "forbidden") {
      await fulfill(route, 403, { message: "forbidden by HTTP fixture" });
      return;
    }
    if (mode === "timeout") {
      await fulfill(route, 504, { message: "timeout by HTTP fixture" });
      return;
    }
    if (mode === "partial" && path === "/api/v1/rules:diff") {
      await fulfill(route, 503, { message: "rule diff unavailable" });
      return;
    }
    if (mode === "partial" && path === "/api/v1/audit:verify") {
      await fulfill(route, 503, { message: "audit verification unavailable" });
      return;
    }
    if (
      ["/api/v1/devices", "/api/v1/compliance-results", "/api/v1/actions", "/api/v1/alerts"].includes(
        path,
      )
    ) {
      const items =
        mode === "empty"
          ? []
          : path === "/api/v1/devices"
            ? [device()]
            : path === "/api/v1/actions"
              ? [action(), pendingAction()]
              : path === "/api/v1/alerts"
                ? [alert()]
                : [complianceResult()];
      await fulfill(route, 200, pageBody(items, mode === "partial"));
      return;
    }
    if (mode === "partial" && path === "/api/v1/bff/runtime") {
      await fulfill(route, 200, runtime(false, true));
      return;
    }
    await fulfill(
      route,
      200,
      successBody(path, url, mode === "empty", options.auditRecorded ?? true),
    );
  });

  return { release: () => openGate() };
}

export async function openMockedPage(
  page: Page,
  path: string,
  options: MockOptions = {},
) {
  const mock = await mockPortalApi(page, options);
  await page.goto(path);
  return mock;
}
