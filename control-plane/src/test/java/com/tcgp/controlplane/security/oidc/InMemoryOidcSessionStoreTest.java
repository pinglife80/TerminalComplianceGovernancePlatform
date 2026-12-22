package com.tcgp.controlplane.security.oidc;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.security.Role;
import java.time.Duration;
import java.time.Instant;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.Test;

/** 会话空闲/绝对过期与刷新令牌单次使用轮换单元测试（ADR-0006 第 4 条）。 */
class InMemoryOidcSessionStoreTest {

    private static final Instant T0 = Instant.parse("2026-12-22T10:00:00Z");
    private static final Duration IDLE = Duration.ofMinutes(30);
    private static final Duration ABSOLUTE = Duration.ofHours(8);

    @Test
    void idleExpiryExtendsOnActivityButNeverBeyondAbsoluteTtl() {
        InMemoryOidcSessionStore store = new InMemoryOidcSessionStore();
        OidcSession session = session(store, T0);
        assertThat(store.resolve(session.sessionId(), T0.plus(Duration.ofMinutes(29)), IDLE)).isPresent();
        // 活跃后空闲窗口滑动至 10:59，可在 10:50 继续访问。
        assertThat(store.resolve(session.sessionId(), T0.plus(Duration.ofMinutes(50)), IDLE)).isPresent();
        // 超过 30 分钟无访问 → 过期失效。
        assertThat(store.resolve(session.sessionId(), T0.plus(Duration.ofMinutes(81)), IDLE)).isEmpty();

        OidcSession second = session(store, T0);
        for (int minutes = 20; minutes <= 460; minutes += 20) {
            assertThat(store.resolve(second.sessionId(), T0.plus(Duration.ofMinutes(minutes)), IDLE))
                    .isPresent();
        }
        assertThat(store.resolve(second.sessionId(), T0.plus(ABSOLUTE).minusSeconds(1), IDLE))
                .isPresent();
        // 每次滑动均被绝对 8h 上限截断。
        assertThat(store.resolve(second.sessionId(), T0.plus(ABSOLUTE), IDLE)).isEmpty();
    }

    @Test
    void rotateReplacesTokensOnlyForMatchingRefreshTokenAndRevokesOnReuse() {
        InMemoryOidcSessionStore store = new InMemoryOidcSessionStore();
        OidcSession session = session(store, T0);
        OidcTokenResponse rotatedTokens = new OidcTokenResponse(
                "id-token-2", "access-token-2", "refresh-token-2", 300L);
        AuthenticatedIdentity identity = session.identity();

        Optional<OidcSession> rotated = store.rotate(
                session.sessionId(), "refresh-token-1", rotatedTokens, identity, T0.plusSeconds(10), IDLE);
        assertThat(rotated).isPresent();
        assertThat(rotated.get().refreshToken()).isEqualTo("refresh-token-2");
        assertThat(rotated.get().accessToken()).isEqualTo("access-token-2");
        assertThat(rotated.get().idToken()).isEqualTo("id-token-2");

        // 重放旧 refresh_token 触发撤销，不能继续使用会话。
        Optional<OidcSession> replayed = store.rotate(
                session.sessionId(), "refresh-token-1", rotatedTokens, identity, T0.plusSeconds(20), IDLE);
        assertThat(replayed).isEmpty();
        assertThat(store.resolve(session.sessionId(), T0.plusSeconds(21), IDLE)).isEmpty();
    }

    @Test
    void resolveNoLongerReturnsUsageAfterExplicitRemove() {
        InMemoryOidcSessionStore store = new InMemoryOidcSessionStore();
        OidcSession session = session(store, T0);
        assertThat(store.remove(session.sessionId())).isPresent();
        assertThat(store.resolve(session.sessionId(), T0.plusSeconds(1), IDLE)).isEmpty();
        assertThat(store.size()).isZero();
    }

    @Test
    void expiredSessionsArePurgedOnNewLogin() {
        InMemoryOidcSessionStore store = new InMemoryOidcSessionStore();
        OidcSession expired = session(store, T0);
        Instant later = T0.plus(ABSOLUTE).plusSeconds(1);
        OidcSession fresh = session(store, later);
        assertThat(store.size()).isEqualTo(1);
        assertThat(store.resolve(expired.sessionId(), later, IDLE)).isEmpty();
        assertThat(store.resolve(fresh.sessionId(), later, IDLE)).isPresent();
    }

    private static OidcSession session(InMemoryOidcSessionStore store, Instant now) {
        AuthenticatedIdentity identity = new AuthenticatedIdentity(
                "user-1",
                UUID.fromString("11111111-1111-4111-8111-111111111111"),
                Set.of(UUID.fromString("22222222-2222-4222-8222-222222222222")),
                Set.of(Role.OPERATOR),
                true);
        OidcSession session = new OidcSession(
                OidcTokens.randomToken(32),
                identity,
                OidcTokens.randomToken(32),
                "access-token-1",
                "refresh-token-1",
                "id-token-1",
                "nonce-1",
                now,
                now,
                now.plus(IDLE),
                now.plus(ABSOLUTE));
        store.save(session, now);
        return session;
    }
}
