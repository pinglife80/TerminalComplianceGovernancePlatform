package com.tcgp.controlplane.security.oidc;

import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.OidcUnavailableException;
import java.time.Instant;
import java.util.concurrent.ConcurrentHashMap;
import org.springframework.stereotype.Component;

/**
 * 一次性授权请求暂存：state 单次消费、绑定浏览器事务 Cookie 并限制有效期。
 */
@Component
public class OidcStateStore {

    private static final int MAX_PENDING = 10_000;

    private final ConcurrentHashMap<String, PendingAuthorization> pending = new ConcurrentHashMap<>();

    public void put(PendingAuthorization authorization, Instant now) {
        if (authorization == null || authorization.state() == null || authorization.state().isBlank()) {
            throw new IllegalArgumentException("state 不能为空");
        }
        cleanup(now);
        if (pending.size() >= MAX_PENDING) {
            throw new OidcUnavailableException("待完成登录请求过多");
        }
        pending.put(authorization.state(), authorization);
    }

    public void remove(String state) {
        if (state != null && !state.isBlank()) {
            pending.remove(state);
        }
    }

    public ConsumeResult consume(String state, String txToken, Instant now) {
        if (state == null || state.isBlank()) {
            return new ConsumeResult(ConsumeStatus.UNKNOWN_OR_EXPIRED, null);
        }
        PendingAuthorization authorization = pending.remove(state);
        if (authorization == null || !now.isBefore(authorization.expiresAt())) {
            return new ConsumeResult(ConsumeStatus.UNKNOWN_OR_EXPIRED, null);
        }
        if (!OidcTokens.constantTimeEquals(authorization.txToken(), txToken)) {
            return new ConsumeResult(ConsumeStatus.TX_MISMATCH, null);
        }
        return new ConsumeResult(ConsumeStatus.OK, authorization);
    }

    private void cleanup(Instant now) {
        pending.entrySet().removeIf(entry -> !now.isBefore(entry.getValue().expiresAt()));
    }

    public enum ConsumeStatus {
        OK,
        UNKNOWN_OR_EXPIRED,
        TX_MISMATCH
    }

    public record ConsumeResult(ConsumeStatus status, PendingAuthorization authorization) {
    }

    public record PendingAuthorization(
            String state,
            String txToken,
            String nonce,
            String codeVerifier,
            Instant expiresAt) {
    }
}
