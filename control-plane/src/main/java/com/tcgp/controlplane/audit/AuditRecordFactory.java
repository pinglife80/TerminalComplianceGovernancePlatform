package com.tcgp.controlplane.audit;

import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.UUID;

final class AuditRecordFactory {

    private AuditRecordFactory() {
    }

    static AuditRecord create(UUID eventId, AuditEvent event, long seqNo, String prevHash) {
        // PostgreSQL timestamptz 仅保留微秒；哈希与落库必须使用同一精度，避免重启/回读校验误报篡改。
        Instant occurredAt = (event.at() == null ? Instant.now() : event.at())
                .truncatedTo(ChronoUnit.MICROS);
        AuditRecord draft = new AuditRecord(
                eventId,
                event.tenantId(),
                event.regionId(),
                event.chainScope(),
                seqNo,
                event.actor(),
                event.roles(),
                event.action(),
                event.resource(),
                event.beforeState(),
                event.afterState(),
                event.decision(),
                event.reason(),
                event.requestId(),
                event.userAgent(),
                event.sessionId(),
                event.changedFields(),
                occurredAt,
                prevHash,
                null);
        return new AuditRecord(
                draft.id(),
                draft.tenantId(),
                draft.regionId(),
                draft.chainScope(),
                draft.seqNo(),
                draft.actor(),
                draft.roles(),
                draft.action(),
                draft.resource(),
                draft.beforeState(),
                draft.afterState(),
                draft.decision(),
                draft.reason(),
                draft.requestId(),
                draft.userAgent(),
                draft.sessionId(),
                draft.changedFields(),
                draft.at(),
                draft.prevHash(),
                AuditHashChain.computeHash(draft));
    }
}
