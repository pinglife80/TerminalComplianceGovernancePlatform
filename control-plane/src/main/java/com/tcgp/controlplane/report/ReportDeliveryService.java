package com.tcgp.controlplane.report;

import com.tcgp.controlplane.bff.DataPlaneClient.ComplianceReport;
import com.tcgp.controlplane.bff.DataPlaneClient.RuleReport;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.time.Instant;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.MediaType;
import org.springframework.http.client.SimpleClientHttpRequestFactory;
import org.springframework.stereotype.Service;
import org.springframework.web.client.ResourceAccessException;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientResponseException;
import tools.jackson.databind.ObjectMapper;

/**
 * 报表订阅投递适配器（M3-08）：支持 LOG（仅输出聚合摘要日志）、WEBHOOK/IM
 * （POST 聚合 JSON，不发送设备/IP/MAC/主机名等明细）与 EMAIL（SMTP 发送聚合摘要邮件）。
 * WEBHOOK/IM 按系统设计 §6.5 使用 HMAC-SHA256 签名与时间戳防重放
 * （X-TCGP-Timestamp + X-TCGP-Signature，签名原文为 timestamp + "." + 原始请求体），
 * 签名密钥缺失时 fail-closed；EMAIL 未配置 SMTP 时 fail-closed。
 */
@Service
public class ReportDeliveryService {

    private static final Logger LOGGER = LoggerFactory.getLogger(ReportDeliveryService.class);
    private static final String HMAC_ALGORITHM = "HmacSHA256";
    private static final int MAX_EMAIL_RECIPIENTS = 10;

    private final RestClient restClient;
    private final ObjectMapper objectMapper;
    private final byte[] webhookSecret;
    private final SmtpMailSender smtpSender;

    @Autowired
    public ReportDeliveryService(
            @Value("${tcgp.report.subscription.delivery-timeout-ms:2000}") int timeoutMillis,
            @Value("${tcgp.report.subscription.webhook-secret:}") String webhookSecret,
            ObjectMapper objectMapper,
            @Value("${tcgp.report.subscription.email.smtp-host:}") String smtpHost,
            @Value("${tcgp.report.subscription.email.smtp-port:587}") int smtpPort,
            @Value("${tcgp.report.subscription.email.smtp-username:}") String smtpUsername,
            @Value("${tcgp.report.subscription.email.smtp-password:}") String smtpPassword,
            @Value("${tcgp.report.subscription.email.from:tcgp@localhost}") String smtpFrom,
            @Value("${tcgp.report.subscription.email.tls-mode:STARTTLS}") String smtpTlsMode,
            @Value("${tcgp.report.subscription.email.timeout-ms:3000}") int smtpTimeoutMillis) {
        this(timeoutMillis, webhookSecret, objectMapper, new SmtpSettings(
                smtpHost, smtpPort, smtpUsername, smtpPassword, smtpFrom, smtpTlsMode, smtpTimeoutMillis));
    }

    ReportDeliveryService(int timeoutMillis) {
        this(timeoutMillis, "", new ObjectMapper(), SmtpSettings.disabled());
    }

    ReportDeliveryService(int timeoutMillis, String webhookSecret) {
        this(timeoutMillis, webhookSecret, new ObjectMapper(), SmtpSettings.disabled());
    }

    ReportDeliveryService(int timeoutMillis, String webhookSecret, SmtpSettings smtpSettings) {
        this(timeoutMillis, webhookSecret, new ObjectMapper(), smtpSettings);
    }

    // Spring 使用本类唯一的 public 构造器注入配置与 ObjectMapper；测试可通过同包构造器。
    private ReportDeliveryService(
            int timeoutMillis, String webhookSecret, ObjectMapper objectMapper, SmtpSettings smtpSettings) {
        this.restClient = buildRestClient(timeoutMillis);
        this.webhookSecret = webhookSecret == null
                ? new byte[0]
                : webhookSecret.getBytes(StandardCharsets.UTF_8);
        this.objectMapper = objectMapper;
        this.smtpSender = new SmtpMailSender(smtpSettings);
    }

    private static RestClient buildRestClient(int timeoutMillis) {
        SimpleClientHttpRequestFactory factory = new SimpleClientHttpRequestFactory();
        int timeout = timeoutMillis <= 0 ? 2000 : timeoutMillis;
        factory.setConnectTimeout(timeout);
        factory.setReadTimeout(timeout);
        return RestClient.builder().requestFactory(factory).build();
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
        if ("WEBHOOK".equals(subscription.channel()) || "IM".equals(subscription.channel())) {
            if (subscription.target() == null || subscription.target().isBlank()) {
                throw new ReportDeliveryException(subscription.channel() + " 投递地址未配置");
            }
            deliverHttp(subscription, run, report);
            return;
        }
        if ("EMAIL".equals(subscription.channel())) {
            deliverEmail(subscription, run, report);
            return;
        }
        throw new ReportDeliveryException("不支持的投递通道");
    }

    private void deliverHttp(
            ReportSubscription subscription, ReportSubscriptionRun run, ComplianceReport report) {
        Map<String, Object> payload = new LinkedHashMap<>();
        payload.put("event", "report.subscription.delivered");
        payload.put("channel", subscription.channel());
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
        if (webhookSecret.length == 0) {
            throw new ReportDeliveryException("WEBHOOK 签名密钥未配置");
        }
        byte[] body;
        try {
            body = objectMapper.writeValueAsBytes(payload);
        } catch (RuntimeException ex) {
            throw new ReportDeliveryException("webhook 负载序列化失败");
        }
        String timestamp = Long.toString(Instant.now().getEpochSecond());
        String signature = signWebhook(timestamp, body);
        try {
            restClient.post()
                    .uri(subscription.target())
                    .contentType(MediaType.APPLICATION_JSON)
                    .header("X-TCGP-Event", "report.subscription.delivered")
                    .header("Idempotency-Key", run.runId())
                    .header("X-TCGP-Timestamp", timestamp)
                    .header("X-TCGP-Signature", signature)
                    .body(body)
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

    private void deliverEmail(
            ReportSubscription subscription, ReportSubscriptionRun run, ComplianceReport report) {
        if (subscription.target() == null || subscription.target().isBlank()) {
            throw new ReportDeliveryException("EMAIL 收件人未配置");
        }
        List<String> recipients = parseRecipients(subscription.target());
        String subject = "[TCGP] 报表订阅 " + subscription.name()
                + "（" + report.fromLocal() + " ~ " + report.toLocal() + "）";
        String body = buildEmailBody(subscription, run, report);
        smtpSender.send(recipients, subject, body);
    }

    private static List<String> parseRecipients(String target) {
        List<String> recipients = new ArrayList<>();
        for (String part : target.split(",", -1)) {
            String address = part.trim();
            if (address.isEmpty() || !SmtpSettings.validAddress(address)) {
                throw new ReportDeliveryException("EMAIL 收件人无效");
            }
            recipients.add(address);
        }
        if (recipients.isEmpty() || recipients.size() > MAX_EMAIL_RECIPIENTS) {
            throw new ReportDeliveryException("EMAIL 收件人无效");
        }
        return recipients;
    }

    private static String buildEmailBody(
            ReportSubscription subscription, ReportSubscriptionRun run, ComplianceReport report) {
        var summary = report.summary();
        StringBuilder builder = new StringBuilder();
        builder.append("TCGP 合规运营报表订阅（仅聚合指标，不含设备/IP/MAC/主机名等明细）\n");
        builder.append("订阅: ").append(subscription.name())
                .append(" (").append(subscription.subscriptionId()).append(")\n");
        builder.append("运行: ").append(run.runId()).append('\n');
        builder.append("租户/区域: ").append(subscription.tenantId())
                .append(" / ").append(subscription.regionId()).append('\n');
        builder.append("时间范围: ").append(report.fromLocal())
                .append(" ~ ").append(report.toLocal())
                .append(" (").append(report.timezone()).append(")\n");
        builder.append(String.format(Locale.ROOT,
                "合规率: %.4f; 覆盖率: %.4f; 处置率: %.4f; 误报率: %.4f\n",
                summary.complianceRate(), summary.coverageRate(),
                summary.enforcementRate(), summary.falsePositiveRate()));
        builder.append(String.format(Locale.ROOT,
                "检测结果: PASS=%d FAIL=%d UNKNOWN=%d; 处置: EFFECTIVE=%d FAILED=%d ROLLED_BACK=%d\n",
                summary.pass(), summary.fail(), summary.unknown(),
                summary.effective(), summary.failed(), summary.rolledBack()));
        builder.append("规则维度:\n");
        for (RuleReport rule : report.byRule()) {
            builder.append(String.format(Locale.ROOT,
                    "- %s %s: total=%d pass=%d fail=%d unknown=%d complianceRate=%.4f "
                            + "enforcementRate=%.4f falsePositiveRate=%.4f\n",
                    rule.ruleId(), rule.ruleVersion(), rule.total(), rule.pass(), rule.fail(),
                    rule.unknown(), rule.complianceRate(), rule.enforcementRate(),
                    rule.falsePositiveRate()));
        }
        builder.append("生成时间: ").append(report.generatedAt()).append('\n');
        return builder.toString();
    }

    private String signWebhook(String timestamp, byte[] body) {
        try {
            Mac mac = Mac.getInstance(HMAC_ALGORITHM);
            mac.init(new SecretKeySpec(webhookSecret, HMAC_ALGORITHM));
            mac.update(timestamp.getBytes(StandardCharsets.UTF_8));
            mac.update((byte) '.');
            return "sha256=" + HexFormat.of().formatHex(mac.doFinal(body));
        } catch (GeneralSecurityException ex) {
            throw new ReportDeliveryException("webhook 签名失败");
        }
    }

    /** 投递失败异常：消息已脱敏，不包含完整投递地址或凭证。 */
    public static class ReportDeliveryException extends RuntimeException {

        public ReportDeliveryException(String message) {
            super(message);
        }
    }
}
