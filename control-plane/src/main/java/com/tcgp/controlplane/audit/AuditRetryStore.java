package com.tcgp.controlplane.audit;

import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.UUID;

/** 持久待写事件仓储；租约避免多副本重复执行同一批补写。 */
public interface AuditRetryStore {

    boolean enqueue(UUID eventId, AuditEvent event, Instant nextAttemptAt, int maxPending);

    int pendingCount();

    List<PendingAuditEvent> claimDue(
            Instant now, int batchSize, Duration lease, String owner);

    void complete(UUID eventId);

    void reschedule(UUID eventId, int attempts, Instant nextAttemptAt, String failureType);

    void markDeadLetter(UUID eventId, String failureType);

    record PendingAuditEvent(UUID eventId, AuditEvent event, int attempts) {
    }
}
