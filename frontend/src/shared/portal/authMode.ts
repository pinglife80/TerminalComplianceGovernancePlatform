/**
 * 门户认证模式的构建期开关判定。
 *
 * - 生产构建（DEV=false）默认不启用本地测试身份选择器；
 * - 仅当本地开发服务（DEV=true）或本地 dev 构建显式传入
 *   VITE_AUTH_MODE=dev-headers 时才启用测试身份请求头；
 * - VITE_AUTH_MODE=oidc 强制走 OIDC 会话。
 */
export interface AuthModeEnv {
  DEV: boolean;
  VITE_AUTH_MODE?: string;
}

export function devIdentityAllowed(env: AuthModeEnv): boolean {
  if (env.VITE_AUTH_MODE === "dev-headers") {
    return true;
  }
  return Boolean(env.DEV) && env.VITE_AUTH_MODE !== "oidc";
}

export function devIdentityDirect(env: AuthModeEnv): boolean {
  return devIdentityAllowed(env) && env.VITE_AUTH_MODE === "dev-headers";
}

export function currentAuthModeEnv(): AuthModeEnv {
  return {
    DEV: Boolean(import.meta.env.DEV),
    VITE_AUTH_MODE: import.meta.env.VITE_AUTH_MODE,
  };
}
