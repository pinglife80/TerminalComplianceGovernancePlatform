package com.tcgp.controlplane.security.oidc;

import com.tcgp.controlplane.security.Role;
import java.util.Set;
import java.util.UUID;

/**
 * ID Token 映射后的平台身份：租户、授权区域集合与最小权限角色集合。
 */
public record AuthenticatedIdentity(
        String userId,
        UUID tenantId,
        Set<UUID> regionIds,
        Set<Role> roles,
        boolean mfaVerified,
        boolean breakGlass) {

    public AuthenticatedIdentity {
        regionIds = regionIds == null ? Set.of() : Set.copyOf(regionIds);
        roles = roles == null ? Set.of() : Set.copyOf(roles);
    }

    public AuthenticatedIdentity(
            String userId,
            UUID tenantId,
            Set<UUID> regionIds,
            Set<Role> roles,
            boolean mfaVerified) {
        this(userId, tenantId, regionIds, roles, mfaVerified, false);
    }
}
