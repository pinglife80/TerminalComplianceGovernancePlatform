package com.tcgp.controlplane.security;

import java.util.UUID;

/**
 * 授权失败：缺少权限点或请求的数据域超出上下文范围。
 */
public class AccessDeniedException extends RuntimeException {

    public static final String PERMISSION_DENIED = "PERMISSION_DENIED";
    public static final String DATA_SCOPE_MISMATCH = "DATA_SCOPE_MISMATCH";

    private final Permission permission;
    private final UUID requestedTenantId;
    private final UUID requestedRegionId;
    private final String reason;

    public AccessDeniedException(
            Permission permission, UUID requestedTenantId, UUID requestedRegionId, String reason) {
        super("授权失败: permission=" + permission.id()
                + ", tenantId=" + requestedTenantId
                + ", regionId=" + requestedRegionId
                + ", reason=" + reason);
        this.permission = permission;
        this.requestedTenantId = requestedTenantId;
        this.requestedRegionId = requestedRegionId;
        this.reason = reason;
    }

    public Permission permission() {
        return permission;
    }

    public UUID requestedTenantId() {
        return requestedTenantId;
    }

    public UUID requestedRegionId() {
        return requestedRegionId;
    }

    public String reason() {
        return reason;
    }
}
