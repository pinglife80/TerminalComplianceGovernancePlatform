export class PortalTimeoutError extends Error {
  constructor() {
    super("BFF 请求超时");
    this.name = "PortalTimeoutError";
  }
}

export class PortalForbiddenError extends Error {
  constructor() {
    super("无权限访问该数据域");
    this.name = "PortalForbiddenError";
  }
}
