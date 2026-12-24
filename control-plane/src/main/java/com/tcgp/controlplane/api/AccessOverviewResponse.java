package com.tcgp.controlplane.api;

import java.util.List;
import java.util.UUID;

/**
 * 用户与权限管理只读概览（M3-12）：仅返回当前租户/区域上下文内的身份、
 * 角色-权限矩阵与 OIDC 组映射，不返回口令、令牌、跨租户用户或 L3 明细。
 */
public record AccessOverviewResponse(
        UUID tenantId,
        UUID regionId,
        String userId,
        List<String> roles,
        List<String> effectivePermissions,
        List<RoleView> roleMatrix,
        boolean oidcEnabled,
        String managementMode,
        String identitySource,
        String groupClaim,
        String tenantClaim,
        String regionClaim,
        List<String> mfaRequiredRoles,
        List<GroupMappingView> groupMappings,
        String boundary) {

    public record RoleView(String role, List<String> permissions) {
    }

    public record GroupMappingView(String group, String role) {
    }
}
