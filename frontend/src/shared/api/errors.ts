import { tr } from "../portal/text";
export interface PortalApiDetail {
  field?: string;
  reason?: string;
}

export interface PortalApiErrorInit {
  status: number;
  code?: string;
  traceId?: string;
  details?: PortalApiDetail[];
  retryable?: boolean;
}

/**
 * 门户 API 统一错误：保留 HTTP 状态、业务码、traceId 与字段明细，
 * 页面据此区分 401/403/409/422/503 并给出可解释提示。
 */
export class PortalApiError extends Error {
  readonly status: number;
  readonly code?: string;
  readonly traceId?: string;
  readonly details: PortalApiDetail[];
  readonly retryable: boolean;

  constructor(message: string, init: PortalApiErrorInit) {
    super(message);
    this.name = "PortalApiError";
    this.status = init.status;
    this.code = init.code;
    this.traceId = init.traceId;
    this.details = init.details ?? [];
    this.retryable = Boolean(init.retryable);
  }
}

export class PortalTimeoutError extends Error {
  constructor() {
    super(tr("BFF 请求超时"));
    this.name = "PortalTimeoutError";
  }
}

export class PortalUnauthorizedError extends PortalApiError {
  constructor(message = tr("未通过认证或会话已过期"), init: Partial<PortalApiErrorInit> = {}) {
    super(message, { status: 401, code: "AUTH_401", ...init });
    this.name = "PortalUnauthorizedError";
  }
}

export class PortalForbiddenError extends PortalApiError {
  constructor(message = tr("无权限访问该数据域"), init: Partial<PortalApiErrorInit> = {}) {
    super(message, { status: 403, code: "AUTHZ_403", ...init });
    this.name = "PortalForbiddenError";
  }
}

export class PortalConflictError extends PortalApiError {
  constructor(message = tr("状态冲突或非法迁移"), init: Partial<PortalApiErrorInit> = {}) {
    super(message, { status: 409, code: "CONFLICT_409", ...init });
    this.name = "PortalConflictError";
  }
}

export class PortalValidationError extends PortalApiError {
  constructor(message = tr("请求参数校验失败"), init: Partial<PortalApiErrorInit> = {}) {
    super(message, { status: 422, code: "VAL_422", ...init });
    this.name = "PortalValidationError";
  }
}

export class PortalUnavailableError extends PortalApiError {
  constructor(message = tr("依赖服务暂时不可用"), init: Partial<PortalApiErrorInit> = {}) {
    super(message, { status: 503, code: "DEP_503", ...init });
    this.name = "PortalUnavailableError";
  }
}

export function hasApiDetail(error: PortalApiError, reason: string): boolean {
  return error.details.some((detail) => detail.reason === reason);
}

export function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}
