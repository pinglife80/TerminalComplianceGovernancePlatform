package com.tcgp.controlplane.audit;

import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 仅供测试和 demo 使用的待写事件仓储。 */
@Component("auditRetryStore")
@ConditionalOnProperty(name = "tcgp.audit.store", havingValue = "memory")
public class InMemoryAuditRetryStore implements AuditRetryStore {

    private final Map<UUID, MutablePending> pending = new LinkedHashMap<>();

    @Override
    public synchronized boolean enqueue(
            UUID eventId, AuditEvent event, Instant nextAttemptAt, int maxPending) {
        if (pending.containsKey(eventId)) {
            return true;
        }
        if (pendingCount() >= maxPending) {
            return false;
        }
        pending.put(eventId, new MutablePending(eventId, event, nextAttemptAt));
        return true;
    }

    @Override
    public synchronized int pendingCount() {
        return (int) pending.values().stream()
                .filter(item -> !item.deadLetter)
                .count();
    }

    @Override
    public synchronized List<PendingAuditEvent> claimDue(
            Instant now, int batchSize, Duration lease, String owner) {
        return pending.values().stream()
                .filter(item -> !item.deadLetter)
                .filter(item -> !item.nextAttemptAt.isAfter(now))
                .filter(item -> item.leaseUntil == null || !item.leaseUntil.isAfter(now))
                .sorted(Comparator.comparing(item -> item.nextAttemptAt))
                .limit(batchSize)
                .peek(item -> {
                    item.leaseOwner = owner;
                    item.leaseUntil = now.plus(lease);
                })
                .map(MutablePending::snapshot)
                .toList();
    }

    @Override
    public synchronized void complete(UUID eventId) {
        pending.remove(eventId);
    }

    @Override
    public synchronized void reschedule(
            UUID eventId, int attempts, Instant nextAttemptAt, String failureType) {
        MutablePending item = pending.get(eventId);
        if (item != null) {
            item.attempts = attempts;
            item.nextAttemptAt = nextAttemptAt;
            item.leaseOwner = null;
            item.leaseUntil = null;
        }
    }

    @Override
    public synchronized void markDeadLetter(UUID eventId, String failureType) {
        MutablePending item = pending.get(eventId);
        if (item != null) {
            item.deadLetter = true;
            item.leaseOwner = null;
            item.leaseUntil = null;
        }
    }

    public synchronized void clear() {
        pending.clear();
    }

    private static final class MutablePending {
        private final UUID eventId;
        private final AuditEvent event;
        private int attempts;
        private Instant nextAttemptAt;
        private Instant leaseUntil;
        private String leaseOwner;
        private boolean deadLetter;

        private MutablePending(UUID eventId, AuditEvent event, Instant nextAttemptAt) {
            this.eventId = eventId;
            this.event = event;
            this.nextAttemptAt = nextAttemptAt;
        }

        private PendingAuditEvent snapshot() {
            return new PendingAuditEvent(eventId, event, attempts);
        }
    }
}
