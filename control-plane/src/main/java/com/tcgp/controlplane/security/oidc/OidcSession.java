package com.tcgp.controlplane.security.oidc;

import java.time.Duration;
import java.time.Instant;

/**
 * BFF 服务端会话：Cookie 只保存不透明会话 ID，令牌与身份仅存服务端。
 */
public record OidcSession(
        String sessionId,
        AuthenticatedIdentity identity,
        String csrfToken,
        String accessToken,
        String refreshToken,
        String idToken,
        String nonce,
        Instant createdAt,
        Instant lastAccessedAt,
        Instant idleExpiresAt,
        Instant absoluteExpiresAt) {

    public boolean isExpired(Instant now) {
        return !now.isBefore(idleExpiresAt) || !now.isBefore(absoluteExpiresAt);
    }

    public OidcSession touch(Instant now, Duration idleTtl) {
        Instant candidateIdle = now.plus(idleTtl);
        Instant nextIdle = identity.breakGlass()
                ? absoluteExpiresAt
                : (candidateIdle.isAfter(absoluteExpiresAt) ? absoluteExpiresAt : candidateIdle);
        return new OidcSession(
                sessionId,
                identity,
                csrfToken,
                accessToken,
                refreshToken,
                idToken,
                nonce,
                createdAt,
                now,
                nextIdle,
                absoluteExpiresAt);
    }

    public OidcSession withTokens(
            String nextIdToken,
            String nextAccessToken,
            String nextRefreshToken,
            AuthenticatedIdentity nextIdentity,
            Instant now,
            Duration idleTtl) {
        OidcSession base = new OidcSession(
                sessionId,
                nextIdentity,
                csrfToken,
                nextAccessToken,
                nextRefreshToken,
                nextIdToken,
                nonce,
                createdAt,
                lastAccessedAt,
                idleExpiresAt,
                absoluteExpiresAt);
        return base.touch(now, idleTtl);
    }
}
