package com.tcgp.controlplane.audit;

import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

/**
 * 定时校验各租户审计链，发现篡改后经 {@link AuditAlertSink} 告警。
 */
@Component
public class AuditChainVerificationTask {

    private final AuditService auditService;

    public AuditChainVerificationTask(AuditService auditService) {
        this.auditService = auditService;
    }

    @Scheduled(
            initialDelayString = "${tcgp.audit.verification-initial-delay-ms:60000}",
            fixedDelayString = "${tcgp.audit.verification-interval-ms:3600000}")
    public void verifyChains() {
        auditService.verifyAll();
    }
}
