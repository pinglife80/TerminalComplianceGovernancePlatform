package com.tcgp.controlplane.security.oidc;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.security.oidc.OidcStateStore.ConsumeResult;
import com.tcgp.controlplane.security.oidc.OidcStateStore.ConsumeStatus;
import com.tcgp.controlplane.security.oidc.OidcStateStore.PendingAuthorization;
import java.time.Instant;
import org.junit.jupiter.api.Test;

/** 登录事务一次性 state 与浏览器绑定 Cookie 校验单元测试（PKCE 登录 CSRF 防护）。 */
class OidcStateStoreTest {

    private static final Instant NOW = Instant.parse("2026-12-22T10:00:00Z");

    @Test
    void stateIsSingleUseAndBoundToBrowserTransactionCookie() {
        OidcStateStore store = new OidcStateStore();
        PendingAuthorization pending = pending("state-1", "tx-1", NOW.plusSeconds(300));
        store.put(pending, NOW);

        ConsumeResult mismatch = store.consume("state-1", "tx-other", NOW);
        assertThat(mismatch.status()).isEqualTo(ConsumeStatus.TX_MISMATCH);
        // 校验失败后 state 已消费，不可重试。
        assertThat(store.consume("state-1", "tx-1", NOW).status())
                .isEqualTo(ConsumeStatus.UNKNOWN_OR_EXPIRED);

        PendingAuthorization second = pending("state-2", "tx-2", NOW.plusSeconds(300));
        store.put(second, NOW);
        ConsumeResult ok = store.consume("state-2", "tx-2", NOW);
        assertThat(ok.status()).isEqualTo(ConsumeStatus.OK);
        assertThat(ok.authorization().nonce()).isEqualTo("nonce-state-2");
        assertThat(store.consume("state-2", "tx-2", NOW).status())
                .isEqualTo(ConsumeStatus.UNKNOWN_OR_EXPIRED);
    }

    @Test
    void expiredOrUnknownStateIsRejected() {
        OidcStateStore store = new OidcStateStore();
        store.put(pending("state-expired", "tx", NOW), NOW);
        assertThat(store.consume("state-expired", "tx", NOW.plusSeconds(1)).status())
                .isEqualTo(ConsumeStatus.UNKNOWN_OR_EXPIRED);
        assertThat(store.consume("state-unknown", "tx", NOW).status())
                .isEqualTo(ConsumeStatus.UNKNOWN_OR_EXPIRED);
        assertThat(store.consume(null, "tx", NOW).status())
                .isEqualTo(ConsumeStatus.UNKNOWN_OR_EXPIRED);
    }

    @Test
    void pendingStateCanBeRemovedWhenAuthorizationUrlBuildFails() {
        OidcStateStore store = new OidcStateStore();
        store.put(pending("state-remove", "tx", NOW.plusSeconds(300)), NOW);
        store.remove("state-remove");
        assertThat(store.consume("state-remove", "tx", NOW).status())
                .isEqualTo(ConsumeStatus.UNKNOWN_OR_EXPIRED);
    }

    private static PendingAuthorization pending(String state, String tx, Instant expiresAt) {
        return new PendingAuthorization(state, tx, "nonce-" + state, "verifier-" + state, expiresAt);
    }
}
