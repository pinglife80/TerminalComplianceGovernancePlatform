package com.tcgp.controlplane.audit;

import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/**
 * 开发桩内存告警实现，供集成测试断言篡改与写入失败已告警。
 */
@Component
@ConditionalOnProperty(name = "tcgp.audit.store", havingValue = "memory")
public class InMemoryAuditAlertSink implements AuditAlertSink {

    private final CopyOnWriteArrayList<AuditAlert> alerts = new CopyOnWriteArrayList<>();

    @Override
    public void raise(AuditAlert alert) {
        alerts.add(alert);
    }

    public List<AuditAlert> alerts() {
        return List.copyOf(alerts);
    }

    public void clear() {
        alerts.clear();
    }
}
