package com.tcgp.controlplane.audit;

import java.util.UUID;

/** 审计写入结果；只有 PERSISTED 表示记录已经落入审计链。 */
public record AuditWriteResult(UUID eventId, Status status) {

    public enum Status {
        PERSISTED,
        QUEUED,
        RETRY_EXHAUSTED,
        BUFFER_OVERFLOW,
        UNAVAILABLE
    }

    public boolean persisted() {
        return status == Status.PERSISTED;
    }

    static AuditWriteResult of(UUID eventId, Status status) {
        return new AuditWriteResult(eventId, status);
    }
}
