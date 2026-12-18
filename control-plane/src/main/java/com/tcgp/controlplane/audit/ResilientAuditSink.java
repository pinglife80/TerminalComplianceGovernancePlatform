package com.tcgp.controlplane.audit;

import java.time.Instant;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.List;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.context.annotation.Primary;
import org.springframework.stereotype.Component;

/**
 * 审计写入装饰器：写入失败不向业务主事务抛出异常，而是进入有界重试队列并告警。
 * 后续审计写入会顺带重试积压事件，保证短暂故障后自动补写。
 */
@Component
@Primary
public class ResilientAuditSink implements AuditSink {

    static final int MAX_PENDING = 1000;

    private final AuditSink delegate;
    private final AuditAlertSink alertSink;
    private final Deque<AuditEvent> pending = new ArrayDeque<>();

    public ResilientAuditSink(
            @Qualifier("inMemoryAuditSink") AuditSink delegate, AuditAlertSink alertSink) {
        this.delegate = delegate;
        this.alertSink = alertSink;
    }

    @Override
    public void record(AuditEvent event) {
        retryPending();
        try {
            delegate.record(event);
        } catch (RuntimeException ex) {
            enqueue(event);
            alertSink.raise(failureAlert("AUDIT_WRITE_FAILED", event, ex.getMessage()));
        }
    }

    /**
     * 重试积压事件。成功写出后移出队列，失败保留并告警。
     */
    public void retryPending() {
        List<AuditEvent> snapshot = snapshot();
        for (AuditEvent event : snapshot) {
            try {
                delegate.record(event);
                synchronized (pending) {
                    pending.remove(event);
                }
            } catch (RuntimeException ex) {
                alertSink.raise(failureAlert("AUDIT_RETRY_FAILED", event, ex.getMessage()));
            }
        }
    }

    public int pendingCount() {
        synchronized (pending) {
            return pending.size();
        }
    }

    private void enqueue(AuditEvent event) {
        boolean overflow = false;
        synchronized (pending) {
            if (pending.size() >= MAX_PENDING) {
                pending.removeFirst();
                overflow = true;
            }
            pending.addLast(event);
        }
        if (overflow) {
            alertSink.raise(failureAlert(
                    "AUDIT_RETRY_BUFFER_OVERFLOW", event, "重试队列已满，丢弃最旧审计事件"));
        }
    }

    private List<AuditEvent> snapshot() {
        synchronized (pending) {
            return new ArrayList<>(pending);
        }
    }

    private static AuditAlert failureAlert(String code, AuditEvent event, String detail) {
        return new AuditAlert(
                code,
                "HIGH",
                event.tenantId(),
                event.regionId(),
                event.chainScope(),
                "审计写入失败: " + detail,
                Instant.now());
    }
}
