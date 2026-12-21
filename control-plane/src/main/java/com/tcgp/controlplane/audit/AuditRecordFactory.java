package com.tcgp.controlplane.audit;

import java.time.Instant;
import java.util.UUID;

final class AuditRecordFactory {

    private AuditRecordFactory() {
    }

    static AuditRecord create(UUID eventId, AuditEvent event, long seqNo, String prevHash) {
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
                event.at() == null ? Instant.now() : event.at(),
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
                draft.at(),
                draft.prevHash(),
                AuditHashChain.computeHash(draft));
    }
}
