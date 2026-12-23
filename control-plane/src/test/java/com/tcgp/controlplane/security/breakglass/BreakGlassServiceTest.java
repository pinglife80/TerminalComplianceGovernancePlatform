package com.tcgp.controlplane.security.breakglass;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditAlert;
import com.tcgp.controlplane.audit.InMemoryAuditAlertSink;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.security.oidc.OidcSession;
import com.tcgp.controlplane.security.oidc.OidcSessionService;
import java.security.SecureRandom;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import javax.crypto.SecretKeyFactory;
import javax.crypto.spec.PBEKeySpec;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

/** break-glass 状态机单元测试：双人审批、24h TTL、过期、吊销与强制审计/P1 告警。 */
class BreakGlassServiceTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final Instant T0 = Instant.parse("2026-12-23T10:00:00Z");
    private static String testPassword() {
        return String.join("-", "local", "test", "credential");
    }

    private TestClock clock;
    private InMemoryAuditSink auditSink;
    private InMemoryAuditAlertSink alertSink;
    private OidcSessionService sessionService;
    private BreakGlassService service;
    private final OidcSession[] createdSession = new OidcSession[1];

    @BeforeEach
    void setUp() throws Exception {
        clock = new TestClock(T0);
        auditSink = new InMemoryAuditSink();
        alertSink = new InMemoryAuditAlertSink();
        sessionService = mock(OidcSessionService.class);
        when(sessionService.createBreakGlass(any(), any())).thenAnswer(invocation -> {
            var identity = invocation.getArgument(0, com.tcgp.controlplane.security.oidc.AuthenticatedIdentity.class);
            Instant expiresAt = invocation.getArgument(1, Instant.class);
            OidcSession session = new OidcSession(
                    "break-glass-session-1",
                    identity,
                    "break-glass-csrf-1",
                    null,
                    null,
                    null,
                    null,
                    clock.instant(),
                    clock.instant(),
                    expiresAt,
                    expiresAt);
            createdSession[0] = session;
            return session;
        });
        when(sessionService.revoke(anyString())).thenAnswer(invocation ->
                createdSession[0] == null ? Optional.empty() : Optional.of(createdSession[0]));
        BreakGlassCredential credential = credential();
        BreakGlassProperties properties = properties();
        service = new BreakGlassService(
                properties,
                () -> Optional.of(credential),
                sessionService,
                new BreakGlassAuditLogger(auditSink, alertSink, clock),
                clock);
    }

    @Test
    void dualApprovalActivatesAndRequesterCannotSelfApprove() {
        TenantContext requester = context("admin-requester");
        BreakGlassActivationView requested = service.request(requester, "IdP outage drill", "CHG-BG-1");
        assertThat(requested.status()).isEqualTo(BreakGlassService.STATUS_PENDING);
        assertThat(requested.requiredApprovers()).isEqualTo(2);
        assertThat(requested.approvers()).isEmpty();

        assertThatThrownBy(() -> service.approve(requester, requested.activationId(), "self"))
                .isInstanceOf(BreakGlassException.class)
                .hasMessageContaining("被拒绝");
        assertThat(service.status(requester).current().approvers()).isEmpty();

        BreakGlassActivationView first = service.approve(context("approver-1"), requested.activationId(), "ok");
        assertThat(first.status()).isEqualTo(BreakGlassService.STATUS_PENDING);
        assertThat(first.approvers()).containsExactly("approver-1");
        assertThat(service.approve(context("approver-1"), requested.activationId(), "repeat").approvers())
                .containsExactly("approver-1");

        BreakGlassActivationView active = service.approve(context("approver-2"), requested.activationId(), "ok");
        assertThat(active.status()).isEqualTo(BreakGlassService.STATUS_ACTIVE);
        assertThat(active.approvers()).containsExactly("approver-1", "approver-2");
        assertThat(active.activatedAt()).isEqualTo(T0);
        assertThat(active.expiresAt()).isEqualTo(T0.plus(Duration.ofHours(24)));
        assertThat(alertCodes()).contains("BREAK_GLASS_REQUESTED", "BREAK_GLASS_APPROVED", "BREAK_GLASS_ACTIVATED");
        assertThat(auditSink.events()).anyMatch(event ->
                event.action().equals(BreakGlassAuditLogger.ACTION_APPROVE)
                        && "DENY".equals(event.decision()));
    }

    @Test
    void loginWithinWindowSucceedsAndExpiresAfterTtl() {
        BreakGlassActivationView active = activate();
        assertThatThrownBy(() -> service.login("break-glass", "wrong-password", null, "req-1", "ua"))
                .isInstanceOf(BreakGlassException.class);

        BreakGlassService.LoginResult result = service.login(
                "break-glass", testPassword(), REGION, "req-2", "ua");
        assertThat(result.session().sessionId()).isEqualTo("break-glass-session-1");
        assertThat(result.identity().breakGlass()).isTrue();
        assertThat(result.identity().roles()).containsExactly(Role.ADMIN);
        assertThat(result.expiresAt()).isEqualTo(active.expiresAt());
        assertThat(service.isSessionActive(result.session().sessionId())).isTrue();
        assertThat(alertCodes()).contains(
                "BREAK_GLASS_LOGIN_DENIED", "BREAK_GLASS_LOGIN");

        clock.set(T0.plus(Duration.ofHours(24)).plusSeconds(1));
        assertThat(service.isSessionActive("break-glass-session-1")).isFalse();
        assertThatThrownBy(() -> service.login("break-glass", testPassword(), null, "req-3", "ua"))
                .isInstanceOf(BreakGlassException.class)
                .hasMessageContaining("登录被拒绝");
        BreakGlassService.BreakGlassStatus status = service.status(context("approver-1"));
        assertThat(status.current()).isNull();
        assertThat(status.latest().status()).isEqualTo(BreakGlassService.STATUS_EXPIRED);
        assertThat(alertCodes()).contains("BREAK_GLASS_EXPIRED");

        BreakGlassActivationView renewed = service.request(context("admin-requester"), "new outage", null);
        assertThat(renewed.status()).isEqualTo(BreakGlassService.STATUS_PENDING);
    }

    @Test
    void pendingApprovalExpiresAndRevocationRevokesSessions() {
        BreakGlassActivationView requested = service.request(context("admin-requester"), "outage", null);
        clock.set(T0.plus(Duration.ofHours(1)).plusSeconds(1));
        assertThatThrownBy(() -> service.approve(context("approver-1"), requested.activationId(), "late"))
                .isInstanceOf(BreakGlassException.class);

        clock.set(T0);
        service = new BreakGlassService(
                properties(),
                () -> Optional.of(credentialSafe()),
                sessionService,
                new BreakGlassAuditLogger(auditSink, alertSink, clock),
                clock);
        BreakGlassActivationView active = activate();
        BreakGlassService.LoginResult login = service.login(
                "break-glass", testPassword(), null, "req-login", "ua");
        assertThat(service.isSessionActive(login.session().sessionId())).isTrue();

        BreakGlassActivationView revoked = service.revoke(
                context("approver-1"), active.activationId(), "compromise");
        assertThat(revoked.status()).isEqualTo(BreakGlassService.STATUS_REVOKED);
        assertThat(revoked.revokedBy()).isEqualTo("approver-1");
        assertThat(service.isSessionActive(login.session().sessionId())).isFalse();
        assertThatThrownBy(() -> service.login("break-glass", testPassword(), null, "req-after-revoke", "ua"))
                .isInstanceOf(BreakGlassException.class);
        assertThat(alertCodes()).contains("BREAK_GLASS_REVOKED");
    }

    @Test
    void rejectsConcurrentActivationAndScopeMismatch() {
        service.request(context("admin-requester"), "outage", null);
        assertThatThrownBy(() -> service.request(context("approver-1"), "second", null))
                .isInstanceOf(BreakGlassException.class)
                .hasMessageContaining("冲突");
        TenantContext wrongRegion = new TenantContext(
                TENANT,
                UUID.fromString("33333333-3333-4333-8333-333333333333"),
                "approver-1",
                Set.of(Role.ADMIN),
                "req-wrong");
        assertThatThrownBy(() -> service.status(wrongRegion))
                .isInstanceOf(com.tcgp.controlplane.security.AccessDeniedException.class);
    }

    private BreakGlassActivationView activate() {
        BreakGlassActivationView requested = service.request(context("admin-requester"), "outage", null);
        service.approve(context("approver-1"), requested.activationId(), "ok");
        return service.approve(context("approver-2"), requested.activationId(), "ok");
    }

    private List<String> alertCodes() {
        return alertSink.alerts().stream().map(AuditAlert::code).toList();
    }

    private static TenantContext context(String userId) {
        return new TenantContext(TENANT, REGION, userId, Set.of(Role.ADMIN), "req-" + userId, "test-agent");
    }

    private static BreakGlassProperties properties() {
        BreakGlassProperties properties = new BreakGlassProperties();
        properties.setEnabled(true);
        properties.setAccountId("break-glass");
        properties.setTenantId(TENANT);
        properties.setRegionIds(List.of(REGION));
        properties.setCredentialFile("/run/secrets/break-glass.json");
        properties.setSessionTtl(Duration.ofHours(24));
        properties.setApprovalTtl(Duration.ofHours(1));
        return properties;
    }

    private static BreakGlassCredential credential() throws Exception {
        byte[] salt = new byte[16];
        new SecureRandom().nextBytes(salt);
        PBEKeySpec spec = new PBEKeySpec(testPassword().toCharArray(), salt, 10000, 256);
        byte[] verifier = SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256")
                .generateSecret(spec)
                .getEncoded();
        spec.clearPassword();
        return new BreakGlassCredential("break-glass", salt, verifier, 10000);
    }

    private static BreakGlassCredential credentialSafe() {
        try {
            return credential();
        } catch (Exception ex) {
            throw new IllegalStateException(ex);
        }
    }

    private static final class TestClock extends Clock {

        private Instant instant;

        TestClock(Instant instant) {
            this.instant = instant;
        }

        void set(Instant next) {
            this.instant = next;
        }

        @Override
        public ZoneId getZone() {
            return ZoneOffset.UTC;
        }

        @Override
        public Clock withZone(ZoneId zone) {
            return this;
        }

        @Override
        public Instant instant() {
            return instant;
        }
    }
}
