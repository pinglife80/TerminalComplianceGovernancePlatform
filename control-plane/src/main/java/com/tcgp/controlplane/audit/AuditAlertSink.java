package com.tcgp.controlplane.audit;

/**
 * 审计告警出口。后续可对接告警服务与 Issue 自动创建，当前为内存实现。
 */
public interface AuditAlertSink {

    void raise(AuditAlert alert);
}
