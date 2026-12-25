/**
 * M1 演示用的租户、区域、角色目录。
 * 租户与区域使用 UUID，与控制面请求头及区域数据面 RLS 数据域保持一致；
 * 首个租户/区域为本地演示数据域，其余区域当前无数据但保留多区域导航。
 */
export interface Tenant {
  id: string;
  name: string;
}

export interface Region {
  id: string;
  name: string;
  tenantId: string;
}

export type RoleId = "operator" | "auditor" | "observer" | "admin";

export type PermissionId =
  | "device:read"
  | "device:write"
  | "device:sensitive:read"
  | "rule:read"
  | "rule:write"
  | "policy:read"
  | "policy:write"
  | "list:read"
  | "list:write"
  | "enforcement:read"
  | "enforcement:execute"
  | "alert:read"
  | "alert:write"
  | "audit:read"
  | "audit:export"
  | "audit:archive"
  | "audit:archive:delete"
  | "false_positive:read"
  | "false_positive:write"
  | "report:read"
  | "report:write"
  | "report:export"
  | "model:read"
  | "model:write"
  | "node:read"
  | "node:write"
  | "tenant:read"
  | "tenant:write"
  | "region:read"
  | "region:write"
  | "config:read"
  | "config:write"
  | "datasource:read"
  | "datasource:write"
  | "task:read"
  | "task:write"
  | "control:emergency_stop"
  | "access:read";

export interface Role {
  id: RoleId;
  name: string;
  description: string;
  permissions: readonly PermissionId[];
}

export const TENANTS: readonly Tenant[] = [
  { id: "11111111-1111-4111-8111-111111111111", name: "华东制造集团" },
  { id: "44444444-4444-4444-8444-444444444444", name: "华南金融集团" },
];

export const REGIONS: readonly Region[] = [
  {
    id: "22222222-2222-4222-8222-222222222222",
    name: "上海园区",
    tenantId: "11111111-1111-4111-8111-111111111111",
  },
  {
    id: "33333333-3333-4333-8333-333333333333",
    name: "苏州园区",
    tenantId: "11111111-1111-4111-8111-111111111111",
  },
  {
    id: "55555555-5555-4555-8555-555555555555",
    name: "深圳数据中心",
    tenantId: "44444444-4444-4444-8444-444444444444",
  },
  {
    id: "66666666-6666-4666-8666-666666666666",
    name: "广州分部",
    tenantId: "44444444-4444-4444-8444-444444444444",
  },
];

export const ROLES: readonly Role[] = [
  {
    id: "operator",
    name: "区域运营",
    description:
      "对应 OPERATOR：可查看设备、检测、处置、规则、审计与报表，可管理报表订阅并执行演示链路、查看 L3 明文（触发审计）；不可发布规则或导出报表。",
    permissions: [
      "device:read",
      "device:write",
      "device:sensitive:read",
      "rule:read",
      "policy:read",
      "node:read",
      "tenant:read",
      "region:read",
      "config:read",
      "datasource:read",
      "datasource:write",
      "task:read",
      "task:write",
      "list:read",
      "list:write",
      "enforcement:read",
      "enforcement:execute",
      "alert:read",
      "alert:write",
      "audit:read",
      "false_positive:read",
      "false_positive:write",
      "report:read",
      "report:write",
      "model:read",
      "control:emergency_stop",
    ],
  },
  {
    id: "auditor",
    name: "审计员",
    description:
      "对应 AUDITOR：可查看设备、检测、处置、规则、审计与报表，可导出审计与报表；不可查看 L3 明文、不可发布规则或管理订阅。",
    permissions: [
      "device:read",
      "rule:read",
      "policy:read",
      "node:read",
      "tenant:read",
      "region:read",
      "config:read",
      "datasource:read",
      "task:read",
      "list:read",
      "enforcement:read",
      "alert:read",
      "audit:read",
      "audit:export",
      "false_positive:read",
      "report:read",
      "report:export",
      "model:read",
    ],
  },
  {
    id: "observer",
    name: "只读观察员",
    description:
      "对应 VIEWER：可查看设备、检测、处置、规则、审计与报表；不可查看 L3 明文、不可执行处置、管理订阅或导出报表。",
    permissions: [
      "device:read",
      "rule:read",
      "policy:read",
      "node:read",
      "tenant:read",
      "region:read",
      "config:read",
      "datasource:read",
      "task:read",
      "list:read",
      "enforcement:read",
      "alert:read",
      "audit:read",
      "false_positive:read",
      "report:read",
      "model:read",
    ],
  },
  {
    id: "admin",
    name: "中心管理员",
    description:
      "对应 ADMIN：拥有全部权限，可执行规则校验、发布、审批、上报、回滚、报表导出与订阅管理、用户与权限只读概览以及演示链路。",
    permissions: [
      "access:read",
      "device:read",
      "device:write",
      "device:sensitive:read",
      "rule:read",
      "rule:write",
      "policy:read",
      "policy:write",
      "node:read",
      "node:write",
      "tenant:read",
      "tenant:write",
      "region:read",
      "region:write",
      "config:read",
      "config:write",
      "datasource:read",
      "datasource:write",
      "task:read",
      "task:write",
      "list:read",
      "list:write",
      "enforcement:read",
      "enforcement:execute",
      "alert:read",
      "alert:write",
      "audit:read",
      "audit:export",
      "audit:archive",
      "audit:archive:delete",
      "false_positive:read",
      "false_positive:write",
      "report:read",
      "report:write",
      "report:export",
      "model:read",
      "model:write",
      "control:emergency_stop",
    ],
  },
];

export function findTenant(id: string): Tenant {
  return TENANTS.find((tenant) => tenant.id === id) ?? TENANTS[0];
}

export function findRegion(id: string): Region {
  return REGIONS.find((region) => region.id === id) ?? REGIONS[0];
}

export function findRole(id: RoleId): Role {
  return ROLES.find((role) => role.id === id) ?? ROLES[0];
}

const SERVER_ROLE_TO_ID: Record<string, RoleId> = {
  VIEWER: "observer",
  OPERATOR: "operator",
  AUDITOR: "auditor",
  ADMIN: "admin",
};

const PRIVILEGE_ORDER: readonly RoleId[] = ["admin", "operator", "auditor", "observer"];

/**
 * 将服务端会话返回的组映射角色（VIEWER/OPERATOR/AUDITOR/ADMIN）转换为门户角色。
 * 多角色时权限取并集，主角色取权限最高者，前端展示始终以服务端会话为准。
 */
export function roleFromServerRoles(serverRoles: readonly string[]): Role | null {
  const mapped = new Set<RoleId>();
  for (const raw of serverRoles) {
    const id = SERVER_ROLE_TO_ID[raw.trim().toUpperCase()];
    if (id) {
      mapped.add(id);
    }
  }
  if (mapped.size === 0) {
    return null;
  }
  const ordered = PRIVILEGE_ORDER.filter((id) => mapped.has(id));
  const definitions = ordered.map(findRole);
  const permissions = new Set<PermissionId>();
  for (const definition of definitions) {
    for (const permission of definition.permissions) {
      permissions.add(permission);
    }
  }
  return {
    id: ordered[0],
    name: definitions.map((item) => item.name).join(" / "),
    description:
      ordered.length === 1
        ? definitions[0].description
        : `服务端会话角色：${serverRoles.join("、")}；权限取并集。`,
    permissions: [...permissions],
  };
}

export function tenantForId(id: string): Tenant {
  return TENANTS.find((tenant) => tenant.id === id) ?? { id, name: id };
}

export function regionForId(id: string, tenantId?: string): Region {
  return (
    REGIONS.find((region) => region.id === id) ?? {
      id,
      name: id,
      tenantId: tenantId ?? TENANTS[0].id,
    }
  );
}
