package com.tcgp.controlplane.security;

import java.util.UUID;
import org.springframework.stereotype.Service;

/**
 * 服务端强制授权：先校验 RBAC 权限点，再校验租户与区域数据域，默认拒绝。
 */
@Service
public class AuthorizationService {

    /**
     * @param requestedTenantId 请求访问的租户，为空时取上下文租户
     * @param requestedRegionId 请求访问的区域，为空时取上下文区域
     */
    public void require(
            TenantContext context, Permission permission, UUID requestedTenantId, UUID requestedRegionId) {
        UUID targetTenantId = requestedTenantId != null ? requestedTenantId : context.tenantId();
        UUID targetRegionId = requestedRegionId != null ? requestedRegionId : context.regionId();

        boolean allowed = context.roles().stream().anyMatch(role -> role.allows(permission));
        if (!allowed) {
            throw new AccessDeniedException(
                    permission, targetTenantId, targetRegionId, AccessDeniedException.PERMISSION_DENIED);
        }
        if (!context.tenantId().equals(targetTenantId)) {
            throw new AccessDeniedException(
                    permission, targetTenantId, targetRegionId, AccessDeniedException.DATA_SCOPE_MISMATCH);
        }
        if (!context.regionId().equals(targetRegionId)) {
            throw new AccessDeniedException(
                    permission, targetTenantId, targetRegionId, AccessDeniedException.DATA_SCOPE_MISMATCH);
        }
    }
}
