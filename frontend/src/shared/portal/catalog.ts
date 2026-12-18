/**
 * M1 演示用的租户、区域、角色目录。
 * 接入真实登录与权限服务后，由 BFF 返回并替换本文件。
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

export type RoleId = "operator" | "auditor" | "observer";

export type PermissionId =
  | "device:read"
  | "device:sensitive:read"
  | "enforcement:read"
  | "audit:read";

export interface Role {
  id: RoleId;
  name: string;
  description: string;
  permissions: readonly PermissionId[];
}

export const TENANTS: readonly Tenant[] = [
  { id: "tenant-east", name: "华东制造集团" },
  { id: "tenant-south", name: "华南金融集团" },
];

export const REGIONS: readonly Region[] = [
  { id: "region-shanghai", name: "上海园区", tenantId: "tenant-east" },
  { id: "region-suzhou", name: "苏州园区", tenantId: "tenant-east" },
  { id: "region-shenzhen", name: "深圳数据中心", tenantId: "tenant-south" },
  { id: "region-guangzhou", name: "广州分部", tenantId: "tenant-south" },
];

export const ROLES: readonly Role[] = [
  {
    id: "operator",
    name: "区域运营",
    description: "可查看设备与处置状态，并可查看 L3 明文（触发审计）。",
    permissions: [
      "device:read",
      "device:sensitive:read",
      "enforcement:read",
      "audit:read",
    ],
  },
  {
    id: "auditor",
    name: "审计员",
    description: "可查看设备与处置状态，但不可查看 L3 明文。",
    permissions: ["device:read", "enforcement:read", "audit:read"],
  },
  {
    id: "observer",
    name: "只读观察员",
    description: "仅可查看审计，设备与处置页面显示无权限解释。",
    permissions: ["audit:read"],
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
