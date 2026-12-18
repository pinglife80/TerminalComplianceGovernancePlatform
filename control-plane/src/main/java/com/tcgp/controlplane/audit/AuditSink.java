package com.tcgp.controlplane.audit;

/**
 * 审计写入出口。当前为内存实现，后续替换为异步落库与链式哈希存储。
 */
public interface AuditSink {

    void record(AuditEvent event);
}
