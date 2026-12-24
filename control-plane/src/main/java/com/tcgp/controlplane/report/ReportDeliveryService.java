package com.tcgp.controlplane.report;

import com.tcgp.controlplane.bff.DataPlaneClient.ComplianceReport;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.Map;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.MediaType;
import org.springframework.http.client.SimpleClientHttpRequestFactory;
import org.springframework.stereotype.Service;
import org.springframework.web.client.ResourceAccessException;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientResponseException;

/**
 * 报表订阅投递适配器（M3-08）：开发态支持 LOG（仅输出聚合摘要日志）与 WEBHOOK
 * （POST 聚合 JSON，不发送设备/IP/MAC/主机名等明细）。目标生产通知渠道对接归 M4 专项。
 */
@Service
public class ReportDeliveryService {

    private static final Logger LOGGER = LoggerFactory.getLogger(ReportDeliveryService.class);

    private final RestClient restClient;

    public ReportDeliveryService(
            @Value("${tcgp.report.subscription.delivery-timeout-ms:2000}") int timeoutMillis) {
        SimpleClientHttpRequestFactory factory = new SimpleClientHttpRequestFactory();
        int timeout = timeoutMillis <= 0 ? 2000 : timeoutMillis;
        factory.setConnectTimeout(timeout);
        factory.setReadTimeout(timeout);
        this.restClient = RestClient.builder().requestFactory(factory).build();
    }

    public void deliver(
            ReportSubscription subscription, ReportSubscriptionRun run, ComplianceReport report) {
        if ("LOG".equals(subscription.channel())) {
            LOGGER.info(
                    "report subscription delivered subscriptionId={} runId={} tenantId={} regionId={} "
                            + "complianceRate={} coverageRate={} enforcementRate={} falsePositiveRate={}",
                    subscription.subscriptionId(),
                    run.runId(),
                    subscription.tenantId(),
                    subscription.regionId(),
                    report.summary().complianceRate(),
                    report.summary().coverageRate(),
                    report.summary().enforcementRate(),
                    report.summary().falsePositiveRate());
            return;
        }
        if ("WEBHOOK".equals(subscription.channel())) {
            if (subscription.target() == null || subscription.target().isBlank()) {
                throw new ReportDeliveryException("WEBHOOK 投递地址未配置");
            }
            deliverWebhook(subscription, run, report);
            return;
        }
        throw new ReportDeliveryException("不支持的投递通道");
    }

    private void deliverWebhook(
            ReportSubscription subscription, ReportSubscriptionRun run, ComplianceReport report) {
        Map<String, Object> payload = new LinkedHashMap<>();
        payload.put("event", "report.subscription.delivered");
        payload.put("subscriptionId", subscription.subscriptionId());
        payload.put("subscriptionName", subscription.name());
        payload.put("runId", run.runId());
        payload.put("tenantId", subscription.tenantId());
        payload.put("regionId", subscription.regionId());
        payload.put("from", report.from());
        payload.put("to", report.to());
        payload.put("fromLocal", report.fromLocal());
        payload.put("toLocal", report.toLocal());
        payload.put("timezone", report.timezone());
        payload.put("generatedAt", report.generatedAt());
        payload.put("metricDefinitions", report.metricDefinitions());
        payload.put("summary", report.summary());
        payload.put("byRule", report.byRule());
        payload.put("deliveredAt", Instant.now());
        try {
            restClient.post()
                    .uri(subscription.target())
                    .contentType(MediaType.APPLICATION_JSON)
                    .header("X-TCGP-Event", "report.subscription.delivered")
                    .header("Idempotency-Key", run.runId())
                    .body(payload)
                    .retrieve()
                    .toBodilessEntity();
        } catch (RestClientResponseException ex) {
            throw new ReportDeliveryException("webhook 返回 HTTP " + ex.getStatusCode().value());
        } catch (ResourceAccessException ex) {
            throw new ReportDeliveryException("webhook 不可达或超时");
        } catch (RuntimeException ex) {
            throw new ReportDeliveryException("webhook 投递失败");
        }
    }

    /** 投递失败异常：消息已脱敏，不包含完整投递地址或凭证。 */
    public static class ReportDeliveryException extends RuntimeException {

        public ReportDeliveryException(String message) {
            super(message);
        }
    }
}
