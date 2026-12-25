package com.tcgp.controlplane.security;

import java.util.Set;
import java.util.UUID;

/**
 * 请求级租户与区域上下文，由 {@link TenantContextFilter} 从受信任请求头解析后放入请求属性。
 */
public record TenantContext(
        UUID tenantId,
        UUID regionId,
        String userId,
        Set<Role> roles,
        String requestId,
        String userAgent,
        String sessionId) {

    public static final String ATTRIBUTE = "tenantContext";

    public TenantContext {
        roles = roles == null ? Set.of() : Set.copyOf(roles);
    }

    public TenantContext(
            UUID tenantId, UUID regionId, String userId, Set<Role> roles, String requestId) {
        this(tenantId, regionId, userId, roles, requestId, null, null);
    }

    public TenantContext(
            UUID tenantId,
            UUID regionId,
            String userId,
            Set<Role> roles,
            String requestId,
            String userAgent) {
        this(tenantId, regionId, userId, roles, requestId, userAgent, null);
    }
}
