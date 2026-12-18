package com.tcgp.controlplane.audit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatCode;

import com.tcgp.controlplane.security.Role;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.Test;

class ResilientAuditSinkTest {

    @Test
    void failedWriteIsQueuedRetriedAndAlerted() {
        FlakyAuditSink delegate = new FlakyAuditSink(1);
        InMemoryAuditAlertSink alerts = new InMemoryAuditAlertSink();
        ResilientAuditSink sink = new ResilientAuditSink(delegate, alerts);

        assertThatCode(() -> sink.record(event())).doesNotThrowAnyException();
        assertThat(sink.pendingCount()).isEqualTo(1);
        assertThat(alerts.alerts())
                .extracting(AuditAlert::code)
                .containsExactly("AUDIT_WRITE_FAILED");

        sink.retryPending();

        assertThat(sink.pendingCount()).isZero();
        assertThat(delegate.recorded()).hasSize(1);
    }

    @Test
    void persistentFailureKeepsEventPendingAndKeepsAlerting() {
        FlakyAuditSink delegate = new FlakyAuditSink(Integer.MAX_VALUE);
        InMemoryAuditAlertSink alerts = new InMemoryAuditAlertSink();
        ResilientAuditSink sink = new ResilientAuditSink(delegate, alerts);

        sink.record(event());
        sink.retryPending();

        assertThat(sink.pendingCount()).isEqualTo(1);
        assertThat(alerts.alerts())
                .extracting(AuditAlert::code)
                .contains("AUDIT_WRITE_FAILED", "AUDIT_RETRY_FAILED");
    }

    private static AuditEvent event() {
        return new AuditEvent(
                UUID.fromString("11111111-1111-1111-1111-111111111111"),
                UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
                "alice",
                Set.of(Role.AUDITOR),
                "access",
                "device:read",
                null,
                null,
                "DENY",
                "PERMISSION_DENIED",
                "req-1",
                "test-agent",
                Instant.parse("2026-01-01T00:00:00Z"));
    }

    private static final class FlakyAuditSink implements AuditSink {

        private int remainingFailures;
        private final List<AuditEvent> events = new ArrayList<>();

        private FlakyAuditSink(int remainingFailures) {
            this.remainingFailures = remainingFailures;
        }

        @Override
        public void record(AuditEvent event) {
            if (remainingFailures > 0) {
                remainingFailures--;
                throw new IllegalStateException("audit store unavailable");
            }
            events.add(event);
        }

        private List<AuditEvent> recorded() {
            return List.copyOf(events);
        }
    }
}
