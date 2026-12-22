package com.tcgp.controlplane.security.oidc;

import java.util.UUID;

/**
 * 组映射与上下文声明校验结果；拒绝时携带可用于审计的租户与区域。
 */
public sealed interface OidcAuthenticationResult
        permits OidcAuthenticationResult.Allowed, OidcAuthenticationResult.Denied {

    record Allowed(AuthenticatedIdentity identity) implements OidcAuthenticationResult {
    }

    record Denied(
            String code,
            String message,
            UUID auditTenantId,
            UUID auditRegionId,
            String actor) implements OidcAuthenticationResult {
    }
}
