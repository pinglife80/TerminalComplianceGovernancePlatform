package com.tcgp.controlplane.security.oidc;

import java.util.Set;
import java.util.UUID;

/**
 * 刷新令牌轮换结果。
 */
public sealed interface OidcRefreshResult
        permits OidcRefreshResult.Refreshed, OidcRefreshResult.Denied, OidcRefreshResult.Unavailable {

    record Refreshed(OidcSession session, Set<com.tcgp.controlplane.security.Role> previousRoles,
                     Set<UUID> previousRegions) implements OidcRefreshResult {
    }

    record Denied(String code, String message) implements OidcRefreshResult {
    }

    record Unavailable(String message) implements OidcRefreshResult {
    }
}
