package com.tcgp.controlplane.security.apikey;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneOffset;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicReference;
import org.junit.jupiter.api.Test;

class ApiKeyServiceTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION = UUID.fromString("22222222-2222-4222-8222-222222222222");

    @Test
    void issuedKeyExpiresAfterTtlAndCannotBeRotatedOnceExpired() {
        MutableClock clock = new MutableClock(Instant.parse("2026-12-24T00:00:00Z"));
        InMemoryApiKeyStore store = new InMemoryApiKeyStore();
        ApiKeyProperties properties = new ApiKeyProperties();
        properties.setEnabled(true);
        properties.setRequireMtls(false);
        properties.setTtl(Duration.ofDays(181));
        ApiKeyService service = new ApiKeyService(store, properties, new InMemoryAuditSink(), clock);
        TenantContext admin = new TenantContext(
                TENANT, REGION, "sec-admin", Set.of(Role.ADMIN), "req-1", "junit");

        ApiKeyIssued issued = service.create(
                admin, new ApiKeyCreateRequest("batch-worker", List.of("OPERATOR")));
        assertThat(properties.effectiveTtl()).isEqualTo(Duration.ofDays(180));
        assertThat(issued.plaintextKey()).startsWith("tcgp_ak_");
        assertThat(issued.apiKey().status()).isEqualTo("ACTIVE");
        assertThat(issued.apiKey().expiresAt())
                .isEqualTo(Instant.parse("2026-12-24T00:00:00Z").plus(Duration.ofDays(180)));

        ApiKeyRecord stored = service.lookup(issued.plaintextKey()).orElseThrow();
        assertThat(stored.keyHash()).isEqualTo(ApiKeyService.hash(issued.plaintextKey()));
        assertThat(stored.roles()).containsExactly(Role.OPERATOR);
        assertThat(service.activeAt(stored, clock.instant())).isTrue();

        clock.set(Instant.parse("2026-12-24T00:00:00Z").plus(Duration.ofDays(180)));
        assertThat(service.activeAt(stored, clock.instant())).isFalse();
        assertThat(service.list(admin)).singleElement().satisfies(view -> {
            assertThat(view.status()).isEqualTo("EXPIRED");
            assertThat(view.roles()).containsExactly("OPERATOR");
        });
        assertThatThrownBy(() -> service.rotate(
                        admin,
                        issued.apiKey().apiKeyId().toString(),
                        new ApiKeyReasonRequest(null)))
                .isInstanceOf(ApiKeyConflictException.class);
    }

    @Test
    void lookupRejectsMalformedOrDisabledKeys() {
        MutableClock clock = new MutableClock(Instant.parse("2026-12-24T00:00:00Z"));
        InMemoryApiKeyStore store = new InMemoryApiKeyStore();
        ApiKeyProperties properties = new ApiKeyProperties();
        properties.setEnabled(false);
        ApiKeyService service = new ApiKeyService(store, properties, new InMemoryAuditSink(), clock);
        assertThat(service.lookup("tcgp_ak_not-a-real-key")).isEmpty();
        properties.setEnabled(true);
        assertThat(service.lookup("not-prefixed")).isEmpty();
        assertThat(service.lookup("x".repeat(300))).isEmpty();
    }

    private static final class MutableClock extends Clock {
        private final AtomicReference<Instant> current;

        MutableClock(Instant initial) {
            this.current = new AtomicReference<>(initial);
        }

        void set(Instant instant) {
            current.set(instant);
        }

        @Override
        public ZoneOffset getZone() {
            return ZoneOffset.UTC;
        }

        @Override
        public Clock withZone(java.time.ZoneId zone) {
            return this;
        }

        @Override
        public Instant instant() {
            return current.get();
        }
    }
}
