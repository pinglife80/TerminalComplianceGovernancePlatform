import { tr } from "./text";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import {
  configurePortalAuth,
  getAuthSession,
  logoutAuthSession,
  refreshAuthSession,
  type PortalSession,
} from "../api/bffClient";
import {
  PortalUnauthorizedError,
  PortalUnavailableError,
  PortalValidationError,
  hasApiDetail,
} from "../api/errors";
import { currentAuthModeEnv, devIdentityAllowed, devIdentityDirect } from "./authMode";
import {
  REGIONS,
  ROLES,
  TENANTS,
  findRegion,
  findRole,
  findTenant,
  regionForId,
  roleFromServerRoles,
  tenantForId,
  type PermissionId,
  type Region,
  type Role,
  type RoleId,
  type Tenant,
} from "./catalog";

export type PortalAuthStatus =
  | "checking"
  | "dev-headers"
  | "authenticated"
  | "unauthenticated"
  | "disabled"
  | "unavailable"
  | "error";

export interface PermissionScope {
  tenantId?: string;
  regionId?: string;
  resource?: string;
}

interface PortalContextValue {
  authStatus: PortalAuthStatus;
  authMessage?: string;
  authError?: unknown;
  session: PortalSession | null;
  isDevIdentity: boolean;
  tenant: Tenant;
  region: Region;
  role: Role;
  tenants: readonly Tenant[];
  regions: readonly Region[];
  roles: readonly Role[];
  setTenant: (tenantId: string) => void;
  setRegion: (regionId: string) => Promise<void>;
  setRole: (roleId: RoleId) => void;
  can: (permission: PermissionId, scope?: PermissionScope) => boolean;
  refreshSession: () => Promise<void>;
  refreshPending: boolean;
  logout: () => Promise<void>;
  logoutPending: boolean;
  retryAuth: () => void;
}

const PortalContext = createContext<PortalContextValue | null>(null);

interface PortalProviderProps {
  children: ReactNode;
  initialTenantId?: string;
  initialRole?: RoleId;
}

export function PortalProvider({
  children,
  initialTenantId = TENANTS[0].id,
  initialRole = "operator",
}: PortalProviderProps) {
  const [authStatus, setAuthStatus] = useState<PortalAuthStatus>(() =>
    devIdentityDirect(currentAuthModeEnv()) ? "dev-headers" : "checking",
  );
  const [authMessage, setAuthMessage] = useState<string | undefined>();
  const [authError, setAuthError] = useState<unknown>();
  const [session, setSession] = useState<PortalSession | null>(null);
  const [authAttempt, setAuthAttempt] = useState(0);
  const [refreshPending, setRefreshPending] = useState(false);
  const [logoutPending, setLogoutPending] = useState(false);

  const [tenantId, setTenantId] = useState(initialTenantId);
  const [regionId, setRegionId] = useState(
    () => REGIONS.find((region) => region.tenantId === initialTenantId)?.id ?? REGIONS[0].id,
  );
  const [roleId, setRoleId] = useState<RoleId>(initialRole);
  const [selectedRegionId, setSelectedRegionId] = useState<string | null>(null);

  const resolveAuth = useCallback(async () => {
    if (devIdentityDirect(currentAuthModeEnv())) {
      setAuthStatus("dev-headers");
      return;
    }
    try {
      const next = await getAuthSession();
      if (!roleFromServerRoles(next.roles)) {
        setAuthError(new Error(tr("服务端会话未返回有效角色，拒绝进入门户。")));
        setAuthStatus("error");
        return;
      }
      setSession(next);
      setSelectedRegionId(next.regionId);
      setAuthStatus("authenticated");
    } catch (error) {
      if (error instanceof PortalUnauthorizedError) {
        setAuthStatus("unauthenticated");
        setAuthMessage(error.message);
        return;
      }
      if (error instanceof PortalUnavailableError) {
        if (
          devIdentityAllowed(currentAuthModeEnv()) &&
          (hasApiDetail(error, "oidc_disabled") || error.code === "DEP_503")
        ) {
          setAuthStatus("dev-headers");
          return;
        }
        setAuthStatus(hasApiDetail(error, "oidc_disabled") ? "disabled" : "unavailable");
        setAuthMessage(error.message);
        return;
      }
      if (
        devIdentityAllowed(currentAuthModeEnv()) &&
        error instanceof PortalValidationError
      ) {
        // 本地 dev 后端启用 trusted-headers 时，无测试身份头的会话查询返回 422，
        // 此时回退到本地测试身份选择器；生产构建不会进入该分支。
        setAuthStatus("dev-headers");
        return;
      }
      setAuthStatus("error");
      setAuthError(error);
    }
  }, []);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void resolveAuth();
    }, 0);
    return () => window.clearTimeout(timer);
  }, [resolveAuth, authAttempt]);

  const isOidc = authStatus === "authenticated" && session !== null;
  const isDevIdentity = authStatus === "dev-headers";

  // 在渲染子页面前同步认证运行时，避免首屏请求误带开发身份头或缺少 CSRF。
  if (isDevIdentity) {
    configurePortalAuth({ mode: "dev-headers" });
  } else if (session) {
    configurePortalAuth({ mode: "oidc", csrfToken: session.csrfToken });
  } else {
    configurePortalAuth({ mode: "oidc" });
  }

  const sessionRegions = useMemo(() => {
    if (!session) {
      return [];
    }
    const ids = new Set<string>([session.regionId, ...session.regions]);
    return [...ids].map((id) => regionForId(id, session.tenantId));
  }, [session]);

  const sessionRole = session ? roleFromServerRoles(session.roles) : null;
  const devRegions = useMemo(
    () => REGIONS.filter((item) => item.tenantId === tenantId),
    [tenantId],
  );

  const tenant =
    isOidc && session ? tenantForId(session.tenantId) : findTenant(tenantId);
  const regions = isOidc ? sessionRegions : devRegions;
  const effectiveRegionId = isOidc
    ? selectedRegionId && sessionRegions.some((item) => item.id === selectedRegionId)
      ? selectedRegionId
      : (session?.regionId ?? "")
    : regionId;
  const region = isOidc
    ? (regions.find((item) => item.id === effectiveRegionId) ??
      regionForId(effectiveRegionId, session?.tenantId))
    : findRegion(regionId);
  const role = isOidc && sessionRole ? sessionRole : findRole(roleId);

  const refreshSession = async () => {
    if (!session) {
      setAuthAttempt((attempt) => attempt + 1);
      return;
    }
    setRefreshPending(true);
    try {
      const next = await refreshAuthSession(session.csrfToken);
      if (!roleFromServerRoles(next.roles)) {
        throw new Error(tr("服务端会话未返回有效角色。"));
      }
      setSession(next);
      setSelectedRegionId(next.regionId);
      setAuthMessage(undefined);
    } catch (error) {
      if (error instanceof PortalUnauthorizedError) {
        setSession(null);
        setAuthStatus("unauthenticated");
        setAuthMessage(error.message);
        throw error;
      }
      throw error;
    } finally {
      setRefreshPending(false);
    }
  };

  const logout = async () => {
    if (!session) {
      setSession(null);
      setAuthStatus("unauthenticated");
      return;
    }
    setLogoutPending(true);
    try {
      const result = await logoutAuthSession(session.csrfToken);
      setSession(null);
      setAuthStatus("unauthenticated");
      setAuthMessage(tr("已退出登录"));
      if (result.logoutUrl && typeof window !== "undefined") {
        window.location.assign(result.logoutUrl);
      }
    } catch (error) {
      if (error instanceof PortalUnauthorizedError) {
        setSession(null);
        setAuthStatus("unauthenticated");
        return;
      }
      throw error;
    } finally {
      setLogoutPending(false);
    }
  };

  const retryAuth = () => {
    setAuthStatus("checking");
    setAuthMessage(undefined);
    setAuthError(undefined);
    setAuthAttempt((attempt) => attempt + 1);
  };

  const value: PortalContextValue = {
    authStatus,
    authMessage,
    authError,
    session,
    isDevIdentity,
    tenant,
    region,
    role,
    tenants: TENANTS,
    regions,
    roles: ROLES,
    setTenant: (nextTenantId) => {
      if (isOidc) {
        return;
      }
      setTenantId(nextTenantId);
      const nextRegion = REGIONS.find((item) => item.tenantId === nextTenantId);
      if (nextRegion) {
        setRegionId(nextRegion.id);
      }
    },
    setRegion: async (nextRegionId) => {
      if (isOidc && session) {
        if (!sessionRegions.some((item) => item.id === nextRegionId)) {
          throw new Error(tr("请求区域不在服务端会话授权范围内。"));
        }
        setSelectedRegionId(nextRegionId);
        try {
          const refreshed = await getAuthSession({ regionId: nextRegionId });
          setSession(refreshed);
          setSelectedRegionId(refreshed.regionId);
        } catch (error) {
          if (error instanceof PortalUnauthorizedError) {
            setSession(null);
            setAuthStatus("unauthenticated");
            setAuthMessage(error.message);
            return;
          }
          setSelectedRegionId(session.regionId);
          throw error;
        }
        return;
      }
      setRegionId(nextRegionId);
    },
    setRole: (nextRoleId) => {
      if (isOidc) {
        return;
      }
      setRoleId(nextRoleId);
    },
    can: (permission, scope) => {
      if (!role.permissions.includes(permission)) {
        return false;
      }
      // 前端权限仅改善体验：可选 scope 用于防止跨租户/跨区域 UI 误用；
      // 资源实例级与最终授权仍由服务端强制校验（STD-FE-001 §6、§7）。
      if (scope?.tenantId && scope.tenantId !== tenant.id) {
        return false;
      }
      if (scope?.regionId && scope.regionId !== region.id) {
        return false;
      }
      return true;
    },
    refreshSession,
    refreshPending,
    logout,
    logoutPending,
    retryAuth,
  };

  return <PortalContext.Provider value={value}>{children}</PortalContext.Provider>;
}

export function usePortal(): PortalContextValue {
  const value = useContext(PortalContext);
  if (!value) {
    throw new Error(tr("usePortal 必须在 PortalProvider 内使用"));
  }
  return value;
}
