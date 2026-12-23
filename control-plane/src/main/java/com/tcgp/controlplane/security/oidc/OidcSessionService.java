package com.tcgp.controlplane.security.oidc;

import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.InvalidIdTokenException;
import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.OidcTokenExchangeException;
import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.OidcUnavailableException;
import com.tcgp.controlplane.security.oidc.OidcStateStore.PendingAuthorization;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.util.Optional;
import org.springframework.stereotype.Service;

/**
 * 会话生命周期服务：创建、滑动续期、撤销与刷新令牌单次使用轮换。
 */
@Service
public class OidcSessionService {

    private final OidcAuthProperties properties;
    private final InMemoryOidcSessionStore store;
    private final OidcClient oidcClient;
    private final JwtVerifier jwtVerifier;
    private final GroupRoleMapper groupRoleMapper;
    private final Clock clock;

    public OidcSessionService(
            OidcAuthProperties properties,
            InMemoryOidcSessionStore store,
            OidcClient oidcClient,
            JwtVerifier jwtVerifier,
            GroupRoleMapper groupRoleMapper,
            Clock clock) {
        this.properties = properties;
        this.store = store;
        this.oidcClient = oidcClient;
        this.jwtVerifier = jwtVerifier;
        this.groupRoleMapper = groupRoleMapper;
        this.clock = clock;
    }

    public PendingAuthorization newPendingAuthorization() {
        Instant now = clock.instant();
        String state = OidcTokens.randomToken(32);
        String nonce = OidcTokens.randomToken(32);
        String verifier = OidcTokens.randomToken(48);
        return new PendingAuthorization(
                state,
                OidcTokens.randomToken(32),
                nonce,
                verifier,
                now.plus(properties.getAuthRequestTtl()));
    }

    public OidcSession create(
            AuthenticatedIdentity identity, OidcTokenResponse tokens, String nonce) {
        Instant now = clock.instant();
        Duration idleTtl = properties.getSessionIdleTtl();
        Instant absolute = now.plus(properties.getSessionAbsoluteTtl());
        Instant idle = now.plus(idleTtl);
        if (idle.isAfter(absolute)) {
            idle = absolute;
        }
        OidcSession session = new OidcSession(
                OidcTokens.randomToken(32),
                identity,
                OidcTokens.randomToken(32),
                tokens.accessToken(),
                tokens.refreshToken(),
                tokens.idToken(),
                nonce,
                now,
                now,
                idle,
                absolute);
        store.save(session, now);
        return session;
    }

    /**
     * 创建 break-glass 应急会话：无刷新令牌，有效期严格受激活窗口绝对截止时间约束。
     */
    public OidcSession createBreakGlass(AuthenticatedIdentity identity, Instant expiresAt) {
        Instant now = clock.instant();
        OidcSession session = new OidcSession(
                OidcTokens.randomToken(32),
                identity,
                OidcTokens.randomToken(32),
                null,
                null,
                null,
                null,
                now,
                now,
                expiresAt,
                expiresAt);
        store.save(session, now);
        return session;
    }

    public Optional<OidcSession> resolve(String sessionId) {
        return store.resolve(sessionId, clock.instant(), properties.getSessionIdleTtl());
    }

    public Optional<OidcSession> revoke(String sessionId) {
        return store.remove(sessionId);
    }

    public OidcRefreshResult refresh(String sessionId) {
        Optional<OidcSession> currentMaybe = store.resolve(
                sessionId, clock.instant(), properties.getSessionIdleTtl());
        if (currentMaybe.isEmpty()) {
            return new OidcRefreshResult.Denied("OIDC_SESSION_INVALID", "会话不存在或已过期");
        }
        OidcSession current = currentMaybe.get();
        if (current.refreshToken() == null || current.refreshToken().isBlank()) {
            store.remove(sessionId);
            return new OidcRefreshResult.Denied("OIDC_REFRESH_TOKEN_MISSING", "会话缺少刷新令牌");
        }
        OidcTokenResponse tokens;
        try {
            tokens = oidcClient.refresh(current.refreshToken());
        } catch (OidcUnavailableException ex) {
            return new OidcRefreshResult.Unavailable(ex.getMessage());
        } catch (OidcTokenExchangeException ex) {
            store.remove(sessionId);
            return new OidcRefreshResult.Denied(
                    "OIDC_REFRESH_DENIED", "刷新令牌被 IdP 拒绝: " + ex.error());
        }
        if (tokens.refreshToken() == null || tokens.refreshToken().isBlank()) {
            store.remove(sessionId);
            return new OidcRefreshResult.Denied(
                    "OIDC_REFRESH_ROTATION_REQUIRED", "刷新响应缺少新 refresh_token，拒绝继续使用");
        }
        AuthenticatedIdentity nextIdentity = current.identity();
        if (tokens.idToken() != null) {
            VerifiedIdToken verified;
            try {
                verified = jwtVerifier.verify(tokens.idToken(), current.nonce(), false);
            } catch (OidcUnavailableException ex) {
                return new OidcRefreshResult.Unavailable(ex.getMessage());
            } catch (InvalidIdTokenException ex) {
                store.remove(sessionId);
                return new OidcRefreshResult.Denied("OIDC_ID_TOKEN_INVALID", ex.getMessage());
            }
            OidcAuthenticationResult mapped =
                    groupRoleMapper.map(verified.subject(), verified.claims());
            if (mapped instanceof OidcAuthenticationResult.Denied denied) {
                store.remove(sessionId);
                return new OidcRefreshResult.Denied(denied.code(), denied.message());
            }
            nextIdentity = ((OidcAuthenticationResult.Allowed) mapped).identity();
            if (!nextIdentity.userId().equals(current.identity().userId())
                    || !nextIdentity.tenantId().equals(current.identity().tenantId())) {
                store.remove(sessionId);
                return new OidcRefreshResult.Denied(
                        "OIDC_IDENTITY_MISMATCH", "刷新后的用户或租户与原会话不一致");
            }
        }
        Instant now = clock.instant();
        Optional<OidcSession> rotated = store.rotate(
                sessionId,
                current.refreshToken(),
                tokens,
                nextIdentity,
                now,
                properties.getSessionIdleTtl());
        if (rotated.isEmpty()) {
            return new OidcRefreshResult.Denied("OIDC_REFRESH_REUSE", "检测到刷新令牌重放或会话已失效");
        }
        return new OidcRefreshResult.Refreshed(
                rotated.get(), current.identity().roles(), current.identity().regionIds());
    }
}
