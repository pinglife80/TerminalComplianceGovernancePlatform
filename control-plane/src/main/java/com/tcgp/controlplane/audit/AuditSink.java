package com.tcgp.controlplane.audit;

import java.util.UUID;

/**
 * 审计写入出口。事件 ID 在待写队列与链记录间保持一致，用于恢复后的幂等补写。
 */
public interface AuditSink {

    default AuditWriteResult record(AuditEvent event) {
        return record(UUID.randomUUID(), event);
    }

    AuditWriteResult record(UUID eventId, AuditEvent event);
}
