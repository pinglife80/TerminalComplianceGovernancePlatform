package com.tcgp.controlplane.security.oidc;

import java.time.Duration;
import java.time.Instant;
import java.util.Optional;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicReference;
import org.springframework.stereotype.Component;

/**
 * 本地技术准备阶段的内存会话仓储：绝对 8h/空闲 30m、滑动续期与刷新令牌单次使用轮换。
 *
 * <p>多副本部署需替换为共享会话存储；接口语义保持一致。
 */
@Component
public class InMemoryOidcSessionStore {

    private final ConcurrentHashMap<String, OidcSession> sessions = new ConcurrentHashMap<>();

    public void save(OidcSession session, Instant now) {
        sessions.entrySet().removeIf(entry -> entry.getValue().isExpired(now));
        sessions.put(session.sessionId(), session);
    }

    public Optional<OidcSession> resolve(String sessionId, Instant now, Duration idleTtl) {
        if (sessionId == null || sessionId.isBlank()) {
            return Optional.empty();
        }
        AtomicReference<OidcSession> resolved = new AtomicReference<>();
        sessions.computeIfPresent(sessionId, (key, current) -> {
            if (current.isExpired(now)) {
                return null;
            }
            OidcSession touched = current.touch(now, idleTtl);
            resolved.set(touched);
            return touched;
        });
        return Optional.ofNullable(resolved.get());
    }

    public Optional<OidcSession> remove(String sessionId) {
        if (sessionId == null || sessionId.isBlank()) {
            return Optional.empty();
        }
        return Optional.ofNullable(sessions.remove(sessionId));
    }

    /**
     * 仅当当前会话的 refresh_token 与预期一致时原子替换；不一致视为重放并撤销会话。
     */
    public Optional<OidcSession> rotate(
            String sessionId,
            String expectedRefreshToken,
            OidcTokenResponse tokens,
            AuthenticatedIdentity identity,
            Instant now,
            Duration idleTtl) {
        if (sessionId == null || sessionId.isBlank() || expectedRefreshToken == null) {
            return Optional.empty();
        }
        AtomicReference<OidcSession> rotated = new AtomicReference<>();
        sessions.computeIfPresent(sessionId, (key, current) -> {
            if (current.isExpired(now)) {
                return null;
            }
            if (!OidcTokens.constantTimeEquals(expectedRefreshToken, current.refreshToken())) {
                return null;
            }
            String nextIdToken = tokens.idToken() == null ? current.idToken() : tokens.idToken();
            OidcSession updated = current.withTokens(
                    nextIdToken,
                    tokens.accessToken(),
                    tokens.refreshToken(),
                    identity,
                    now,
                    idleTtl);
            rotated.set(updated);
            return updated;
        });
        return Optional.ofNullable(rotated.get());
    }

    public int size() {
        return sessions.size();
    }
}
