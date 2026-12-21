package com.tcgp.controlplane.audit;

import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

/** 独立补写调度，不依赖新的业务审计事件触发。 */
@Component
public class AuditRetryTask {

    private final ResilientAuditSink auditSink;

    public AuditRetryTask(ResilientAuditSink auditSink) {
        this.auditSink = auditSink;
    }

    @Scheduled(
            initialDelayString = "${tcgp.audit.retry.initial-delay-ms:1000}",
            fixedDelayString = "${tcgp.audit.retry.interval-ms:1000}")
    public void retryPending() {
        auditSink.retryPending();
    }
}
