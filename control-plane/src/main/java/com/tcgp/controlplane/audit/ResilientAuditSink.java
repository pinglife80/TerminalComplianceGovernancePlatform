package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.audit.AuditRetryStore.PendingAuditEvent;
import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.Objects;
import java.util.UUID;
import java.util.concurrent.ThreadLocalRandom;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Primary;
import org.springframework.stereotype.Component;

/**
 * 先持久化待写事件再尝试落链；失败由独立调度补写，溢出不丢弃旧事件并明确告警。
 */
@Component
@Primary
public class ResilientAuditSink implements AuditSink {

    static final int MAX_PENDING = 1000;

    private final AuditSink delegate;
    private final AuditRetryStore retryStore;
    private final AuditAlertSink alertSink;
    private final int maxPending;
    private final int batchSize;
    private final long initialBackoffMs;
    private final long maxBackoffMs;
    private final int maxAttempts;
    private final Duration lease;
    private final String owner;

    @Autowired
    public ResilientAuditSink(
            @Qualifier("auditChainSink") AuditSink delegate,
            @Qualifier("auditRetryStore") AuditRetryStore retryStore,
            AuditAlertSink alertSink,
            @Value("${tcgp.audit.retry.max-pending:1000}") int maxPending,
            @Value("${tcgp.audit.retry.batch-size:100}") int batchSize,
            @Value("${tcgp.audit.retry.initial-backoff-ms:1000}") long initialBackoffMs,
            @Value("${tcgp.audit.retry.max-backoff-ms:60000}") long maxBackoffMs,
            @Value("${tcgp.audit.retry.max-attempts:20}") int maxAttempts,
            @Value("${tcgp.audit.retry.lease-ms:30000}") long leaseMs) {
        this(
                delegate,
                retryStore,
                alertSink,
                maxPending,
                batchSize,
                initialBackoffMs,
                maxBackoffMs,
                maxAttempts,
                Duration.ofMillis(leaseMs),
                UUID.randomUUID().toString());
    }

    ResilientAuditSink(AuditSink delegate, AuditRetryStore retryStore, AuditAlertSink alertSink) {
        this(delegate, retryStore, alertSink, MAX_PENDING, 100, 1, 4, 3, Duration.ofSeconds(1), "test");
    }

    ResilientAuditSink(
            AuditSink delegate,
            AuditRetryStore retryStore,
            AuditAlertSink alertSink,
            int maxPending,
            int batchSize,
            long initialBackoffMs,
            long maxBackoffMs,
            int maxAttempts,
            Duration lease,
            String owner) {
        this.delegate = delegate;
        this.retryStore = retryStore;
        this.alertSink = alertSink;
        this.maxPending = maxPending;
        this.batchSize = batchSize;
        this.initialBackoffMs = initialBackoffMs;
        this.maxBackoffMs = maxBackoffMs;
        this.maxAttempts = maxAttempts;
        this.lease = lease;
        this.owner = owner;
    }

    @Override
    public AuditWriteResult record(UUID eventId, AuditEvent event) {
        Objects.requireNonNull(eventId, "eventId");
        Objects.requireNonNull(event, "event");
        final boolean enqueued;
        try {
            enqueued = retryStore.enqueue(eventId, event, Instant.now(), maxPending);
        } catch (RuntimeException ex) {
            alertSink.raise(failureAlert("AUDIT_RETRY_STORE_FAILED", event, ex));
            return new AuditWriteResult(eventId, AuditWriteResult.Status.UNAVAILABLE);
        }
        if (!enqueued) {
            alertSink.raise(failureAlert("AUDIT_RETRY_BUFFER_OVERFLOW", event, null));
            return new AuditWriteResult(eventId, AuditWriteResult.Status.BUFFER_OVERFLOW);
        }

        try {
            AuditWriteResult result = delegate.record(eventId, event);
            retryStore.complete(eventId);
            return result;
        } catch (RuntimeException ex) {
            alertSink.raise(failureAlert("AUDIT_WRITE_FAILED", event, ex));
            return new AuditWriteResult(eventId, AuditWriteResult.Status.QUEUED);
        }
    }

    /** 由调度任务调用，不依赖后续业务写入。 */
    public void retryPending() {
        List<PendingAuditEvent> claimed;
        try {
            claimed = retryStore.claimDue(Instant.now(), batchSize, lease, owner);
        } catch (RuntimeException ex) {
            alertSink.raise(new AuditAlert(
                    "AUDIT_RETRY_STORE_FAILED",
                    "HIGH",
                    null,
                    null,
                    null,
                    "待写审计读取失败: " + failureType(ex),
                    Instant.now()));
            return;
        }
        for (PendingAuditEvent pending : claimed) {
            retryOne(pending);
        }
    }

    public int pendingCount() {
        return retryStore.pendingCount();
    }

    private void retryOne(PendingAuditEvent pending) {
        AuditEvent event = pending.event();
        try {
            delegate.record(pending.eventId(), event);
            retryStore.complete(pending.eventId());
        } catch (RuntimeException ex) {
            int attempts = pending.attempts() + 1;
            if (attempts >= maxAttempts) {
                retryStore.markDeadLetter(pending.eventId(), failureType(ex));
                alertSink.raise(failureAlert("AUDIT_RETRY_EXHAUSTED", event, ex));
                return;
            }
            Instant nextAttempt = Instant.now().plus(backoff(attempts));
            retryStore.reschedule(pending.eventId(), attempts, nextAttempt, failureType(ex));
            alertSink.raise(failureAlert("AUDIT_RETRY_FAILED", event, ex));
        }
    }

    private Duration backoff(int attempts) {
        double exponential = initialBackoffMs * Math.pow(2, Math.min(attempts - 1, 30));
        long bounded = (long) Math.min(maxBackoffMs, exponential);
        long jitter = bounded <= 1 ? 0 : ThreadLocalRandom.current().nextLong((bounded / 5) + 1);
        return Duration.ofMillis(Math.max(1, bounded - jitter));
    }

    private static AuditAlert failureAlert(String code, AuditEvent event, RuntimeException failure) {
        String detail = failure == null ? "持久待写队列已满，新事件未接收" : failureType(failure);
        return new AuditAlert(
                code,
                "CRITICAL",
                event.tenantId(),
                event.regionId(),
                event.chainScope(),
                "审计写入未落盘: " + detail,
                Instant.now());
    }

    private static String failureType(RuntimeException failure) {
        return failure.getClass().getSimpleName();
    }
}
