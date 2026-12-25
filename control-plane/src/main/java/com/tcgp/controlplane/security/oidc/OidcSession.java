package com.tcgp.controlplane.security.oidc;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Duration;
import java.time.Instant;
import java.util.HexFormat;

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

    /**
     * 审计用会话指纹（FR-AUD-01）：不落原始 Cookie 会话令牌，仅记录 SHA-256 前 16 位十六进制。
     */
    public String auditSessionId() {
        return auditSessionId(sessionId);
    }

    public static String auditSessionId(String rawSessionId) {
        if (rawSessionId == null || rawSessionId.isBlank()) {
            return null;
        }
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            byte[] hashed = digest.digest(rawSessionId.trim().getBytes(StandardCharsets.UTF_8));
            return "sess-" + HexFormat.of().formatHex(hashed).substring(0, 16);
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("SHA-256 不可用", ex);
        }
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
