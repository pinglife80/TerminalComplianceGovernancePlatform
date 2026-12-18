import { createContext, useContext, useMemo, useState, type ReactNode } from "react";
import {
  REGIONS,
  ROLES,
  TENANTS,
  findRegion,
  findRole,
  findTenant,
  type PermissionId,
  type Region,
  type Role,
  type RoleId,
  type Tenant,
} from "./catalog";

interface PortalContextValue {
  tenant: Tenant;
  region: Region;
  role: Role;
  tenants: readonly Tenant[];
  regions: readonly Region[];
  roles: readonly Role[];
  setTenant: (tenantId: string) => void;
  setRegion: (regionId: string) => void;
  setRole: (roleId: RoleId) => void;
  can: (permission: PermissionId) => boolean;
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
  const [tenantId, setTenantId] = useState(initialTenantId);
  const [regionId, setRegionId] = useState(
    () => REGIONS.find((region) => region.tenantId === initialTenantId)?.id ?? REGIONS[0].id,
  );
  const [roleId, setRoleId] = useState<RoleId>(initialRole);

  const tenant = findTenant(tenantId);
  const region = findRegion(regionId);
  const role = findRole(roleId);
  const regions = useMemo(
    () => REGIONS.filter((item) => item.tenantId === tenantId),
    [tenantId],
  );

  const value = useMemo<PortalContextValue>(
    () => ({
      tenant,
      region,
      role,
      tenants: TENANTS,
      regions,
      roles: ROLES,
      setTenant: (nextTenantId) => {
        setTenantId(nextTenantId);
        const nextRegion = REGIONS.find((item) => item.tenantId === nextTenantId);
        if (nextRegion) {
          setRegionId(nextRegion.id);
        }
      },
      setRegion: setRegionId,
      setRole: setRoleId,
      can: (permission) => role.permissions.includes(permission),
    }),
    [tenant, region, role, regions],
  );

  return <PortalContext.Provider value={value}>{children}</PortalContext.Provider>;
}

export function usePortal(): PortalContextValue {
  const value = useContext(PortalContext);
  if (!value) {
    throw new Error("usePortal 必须在 PortalProvider 内使用");
  }
  return value;
}
