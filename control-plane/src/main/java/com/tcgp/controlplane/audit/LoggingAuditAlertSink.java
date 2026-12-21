package com.tcgp.controlplane.audit;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 生产告警出口；外部告警通道仍按 M2 边界接入。 */
@Component
@ConditionalOnProperty(name = "tcgp.audit.store", havingValue = "postgres", matchIfMissing = true)
public class LoggingAuditAlertSink implements AuditAlertSink {

    private static final Logger LOGGER = LoggerFactory.getLogger(LoggingAuditAlertSink.class);

    @Override
    public void raise(AuditAlert alert) {
        LOGGER.error(
                "audit_alert code={} severity={} tenant_id={} region_id={} chain_scope={} message={}",
                alert.code(),
                alert.severity(),
                alert.tenantId(),
                alert.regionId(),
                alert.chainScope(),
                alert.message());
    }
}
