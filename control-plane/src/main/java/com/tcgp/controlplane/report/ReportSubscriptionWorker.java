package com.tcgp.controlplane.report;

import java.time.Instant;
import java.util.List;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

/**
 * 报表订阅定时投递与失败重试调度器（M3-08、FR-RPT-02）。
 * 每个订阅/重试互相隔离，投递结果写入审计；耗尽重试后发出 HIGH 告警。
 */
@Component
@ConditionalOnProperty(
        name = "tcgp.report.subscription.worker-enabled",
        havingValue = "true",
        matchIfMissing = true)
public class ReportSubscriptionWorker {

    private static final Logger LOGGER = LoggerFactory.getLogger(ReportSubscriptionWorker.class);

    private final ReportSubscriptionService subscriptionService;

    public ReportSubscriptionWorker(ReportSubscriptionService subscriptionService) {
        this.subscriptionService = subscriptionService;
    }

    @Scheduled(
            initialDelayString = "${tcgp.report.subscription.initial-delay-ms:30000}",
            fixedDelayString = "${tcgp.report.subscription.interval-ms:60000}")
    public void runDue() {
        List<ReportSubscriptionRun> processed = subscriptionService.runDue(Instant.now());
        if (!processed.isEmpty()) {
            LOGGER.info("report subscription worker processed runs={}", processed.size());
        }
    }
}
