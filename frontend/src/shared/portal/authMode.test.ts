import { describe, expect, it } from "vitest";
import { devIdentityAllowed, devIdentityDirect } from "./authMode";

describe("门户认证构建期开关", () => {
  it("生产构建默认关闭测试身份选择器", () => {
    expect(devIdentityAllowed({ DEV: false })).toBe(false);
    expect(devIdentityDirect({ DEV: false })).toBe(false);
    expect(devIdentityAllowed({ DEV: false, VITE_AUTH_MODE: "oidc" })).toBe(false);
  });

  it("仅本地 Compose dev 显式构建开关可启用测试身份选择器", () => {
    expect(devIdentityAllowed({ DEV: false, VITE_AUTH_MODE: "dev-headers" })).toBe(true);
    expect(devIdentityDirect({ DEV: false, VITE_AUTH_MODE: "dev-headers" })).toBe(true);
  });

  it("本地开发服务保留测试身份回退，但 oidc 模式强制走服务端会话", () => {
    expect(devIdentityAllowed({ DEV: true })).toBe(true);
    expect(devIdentityDirect({ DEV: true })).toBe(false);
    expect(devIdentityAllowed({ DEV: true, VITE_AUTH_MODE: "dev-headers" })).toBe(true);
    expect(devIdentityDirect({ DEV: true, VITE_AUTH_MODE: "dev-headers" })).toBe(true);
    expect(devIdentityAllowed({ DEV: true, VITE_AUTH_MODE: "oidc" })).toBe(false);
  });
});
