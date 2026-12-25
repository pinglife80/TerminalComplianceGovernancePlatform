package com.tcgp.controlplane.report;

import com.tcgp.controlplane.audit.AuditAlert;
import com.tcgp.controlplane.audit.AuditAlertSink;
import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient.ComplianceReport;
import com.tcgp.controlplane.bff.DataPlaneClient.ReportMetrics;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.net.URI;
import java.time.DateTimeException;
import java.time.DayOfWeek;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneId;
import java.time.ZonedDateTime;
import java.time.temporal.ChronoUnit;
import java.time.temporal.TemporalAdjusters;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Set;
import java.util.UUID;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

/**
 * 报表订阅服务（M3-08、FR-RPT-02）：创建/更新订阅、按计划与手动触发投递、
 * 失败指数退避重试、耗尽后告警，并将订阅生命周期与投递结果写入控制面审计。
 */
@Service
public class ReportSubscriptionService {

    private static final Logger LOGGER = LoggerFactory.getLogger(ReportSubscriptionService.class);
    private static final String DEFAULT_TIMEZONE = "Asia/Shanghai";
    private static final int MAX_PAGE_SIZE = 200;
    private static final int MAX_ERROR_LENGTH = 480;

    private final ReportSubscriptionStore store;
    private final ReportService reportService;
    private final ReportDeliveryService deliveryService;
    private final AuditSink auditSink;
    private final AuditAlertSink alertSink;
    private final int maxAttempts;
    private final long retryBaseBackoffMs;
    private final long retryMaxBackoffMs;

    public ReportSubscriptionService(
            ReportSubscriptionStore store,
            ReportService reportService,
            ReportDeliveryService deliveryService,
            AuditSink auditSink,
            AuditAlertSink alertSink,
            @Value("${tcgp.report.subscription.max-attempts:3}") int maxAttempts,
            @Value("${tcgp.report.subscription.retry-base-backoff-ms:30000}") long retryBaseBackoffMs,
            @Value("${tcgp.report.subscription.retry-max-backoff-ms:300000}") long retryMaxBackoffMs) {
        this.store = store;
        this.reportService = reportService;
        this.deliveryService = deliveryService;
        this.auditSink = auditSink;
        this.alertSink = alertSink;
        this.maxAttempts = maxAttempts <= 0 ? 3 : maxAttempts;
        this.retryBaseBackoffMs = retryBaseBackoffMs <= 0 ? 30000 : retryBaseBackoffMs;
        this.retryMaxBackoffMs = retryMaxBackoffMs <= 0 ? 300000 : retryMaxBackoffMs;
    }

    public ReportSubscription create(
            TenantContext context, ReportSubscriptionRequest request) {
        SubscriptionSpec spec = validate(request);
        Instant now = Instant.now();
        String subscriptionId = UUID.randomUUID().toString();
        ReportSubscription subscription = new ReportSubscription(
                subscriptionId,
                context.tenantId(),
                context.regionId(),
                spec.name(),
                spec.schedule(),
                spec.timezone(),
                spec.ruleId(),
                spec.channel(),
                spec.target(),
                spec.enabled(),
                context.userId(),
                context.userId(),
                now,
                now,
                spec.enabled() ? nextRunAt(now, spec.schedule(), spec.timezone()) : null,
                null,
                null,
                1);
        store.saveSubscription(subscription);
        audit(context, "report.subscription.create", "report:subscription:" + subscriptionId,
                subscriptionSummary(subscription));
        return subscription;
    }

    public ReportSubscription update(
            TenantContext context, String subscriptionId, ReportSubscriptionRequest request) {
        String id = requireSubscriptionId(subscriptionId);
        ReportSubscription existing = store
                .findSubscription(context.tenantId(), context.regionId(), id)
                .orElseThrow(() -> new ReportNotFoundException("报表订阅不存在"));
        SubscriptionSpec spec = validate(request);
        Instant now = Instant.now();
        Instant nextRunAt = existing.nextRunAt();
        if (!spec.enabled()) {
            nextRunAt = null;
        } else if (!existing.enabled()
                || nextRunAt == null
                || !existing.schedule().equals(spec.schedule())
                || !existing.timezone().equals(spec.timezone())) {
            nextRunAt = nextRunAt(now, spec.schedule(), spec.timezone());
        }
        ReportSubscription updated = new ReportSubscription(
                id,
                existing.tenantId(),
                existing.regionId(),
                spec.name(),
                spec.schedule(),
                spec.timezone(),
                spec.ruleId(),
                spec.channel(),
                spec.target(),
                spec.enabled(),
                existing.createdBy(),
                context.userId(),
                existing.createdAt(),
                now,
                nextRunAt,
                existing.lastRunAt(),
                existing.lastRunStatus(),
                existing.version() + 1);
        store.saveSubscription(updated);
        audit(context, "report.subscription.update", "report:subscription:" + id,
                subscriptionSummary(updated));
        return updated;
    }

    public ReportSubscriptionPage list(TenantContext context, int page, int pageSize) {
        int normalizedPage = Math.max(page, 1);
        int normalizedPageSize = pageSize < 1 ? 20 : Math.min(pageSize, MAX_PAGE_SIZE);
        List<ReportSubscription> items =
                store.listSubscriptions(context.tenantId(), context.regionId());
        return new ReportSubscriptionPage(
                slice(items, normalizedPage, normalizedPageSize),
                normalizedPage,
                normalizedPageSize,
                items.size());
    }

    public ReportSubscriptionRunPage listRuns(
            TenantContext context, String subscriptionId, int page, int pageSize) {
        String id = requireSubscriptionId(subscriptionId);
        store.findSubscription(context.tenantId(), context.regionId(), id)
                .orElseThrow(() -> new ReportNotFoundException("报表订阅不存在"));
        int normalizedPage = Math.max(page, 1);
        int normalizedPageSize = pageSize < 1 ? 20 : Math.min(pageSize, MAX_PAGE_SIZE);
        List<ReportSubscriptionRun> items =
                store.listRuns(context.tenantId(), context.regionId(), id);
        return new ReportSubscriptionRunPage(
                slice(items, normalizedPage, normalizedPageSize),
                normalizedPage,
                normalizedPageSize,
                items.size());
    }

    /** 手动触发一次投递；失败时进入与定时任务相同的重试与告警流程。 */
    public ReportSubscriptionRun runNow(TenantContext context, String subscriptionId) {
        String id = requireSubscriptionId(subscriptionId);
        ReportSubscription subscription = store
                .findSubscription(context.tenantId(), context.regionId(), id)
                .orElseThrow(() -> new ReportNotFoundException("报表订阅不存在"));
        Instant now = Instant.now();
        Instant from = now.minus(period(subscription.schedule()));
        String runId = UUID.randomUUID().toString();
        ReportSubscriptionRun initial = new ReportSubscriptionRun(
                runId,
                subscription.subscriptionId(),
                subscription.tenantId(),
                subscription.regionId(),
                "MANUAL",
                "RUNNING",
                1,
                maxAttempts,
                null,
                from,
                now,
                subscription.timezone(),
                now,
                null,
                null,
                null,
                context.userId(),
                now,
                now);
        store.saveRun(initial);
        audit(context, "report.subscription.run", "report:subscription:" + id,
                "runId=" + runId + ";trigger=MANUAL;from=" + from + ";to=" + now);
        ReportSubscriptionRun result = executeAttempt(subscription, initial, now, context);
        updateSubscriptionRunState(subscription, subscription.nextRunAt(), now, result.status(),
                "report-subscription-worker", now);
        return result;
    }

    /**
     * 执行一次调度周期：先处理到期的启用订阅，再处理到期重试。每个订阅/重试失败互相隔离。
     */
    public List<ReportSubscriptionRun> runDue(Instant now) {
        List<ReportSubscriptionRun> processed = new ArrayList<>();
        for (ReportSubscription subscription : store.listDueSubscriptions(now)) {
            try {
                processed.add(startScheduledRun(subscription, now));
            } catch (RuntimeException ex) {
                LOGGER.warn("report subscription schedule failed subscriptionId={} error={}",
                        subscription.subscriptionId(), ex.getClass().getSimpleName());
            }
        }
        for (ReportSubscriptionRun due : store.listDueRetries(now)) {
            try {
                processed.add(retryRun(due, now));
            } catch (RuntimeException ex) {
                LOGGER.warn("report subscription retry failed runId={} error={}",
                        due.runId(), ex.getClass().getSimpleName());
            }
        }
        return processed;
    }

    private ReportSubscriptionRun startScheduledRun(
            ReportSubscription subscription, Instant now) {
        Instant from = now.minus(period(subscription.schedule()));
        String runId = UUID.randomUUID().toString();
        ReportSubscriptionRun initial = new ReportSubscriptionRun(
                runId,
                subscription.subscriptionId(),
                subscription.tenantId(),
                subscription.regionId(),
                "SCHEDULE",
                "RUNNING",
                1,
                maxAttempts,
                null,
                from,
                now,
                subscription.timezone(),
                now,
                null,
                null,
                null,
                "report-subscription-worker",
                now,
                now);
        store.saveRun(initial);
        TenantContext worker = workerContext(subscription, "report-subscription-worker-" + runId);
        ReportSubscriptionRun result = executeAttempt(subscription, initial, now, worker);
        Instant nextRun = subscription.enabled()
                ? nextRunAt(now, subscription.schedule(), subscription.timezone())
                : null;
        updateSubscriptionRunState(
                subscription, nextRun, now, result.status(), worker.userId(), now);
        return result;
    }

    private ReportSubscriptionRun retryRun(ReportSubscriptionRun due, Instant now) {
        ReportSubscription subscription = store
                .findSubscription(due.tenantId(), due.regionId(), due.subscriptionId())
                .orElse(null);
        if (subscription == null) {
            String error = "订阅不存在，重试终止";
            ReportSubscriptionRun failed = new ReportSubscriptionRun(
                    due.runId(),
                    due.subscriptionId(),
                    due.tenantId(),
                    due.regionId(),
                    due.trigger(),
                    "FAILED",
                    due.attempt(),
                    due.maxAttempts(),
                    null,
                    due.from(),
                    due.to(),
                    due.timezone(),
                    due.capturedAt(),
                    now,
                    error,
                    null,
                    due.createdBy(),
                    due.createdAt(),
                    now);
            store.saveRun(failed);
            TenantContext worker = new TenantContext(
                    due.tenantId(),
                    due.regionId(),
                    "report-subscription-worker",
                    Set.of(Role.ADMIN),
                    "report-subscription-worker-" + due.runId(),
                    "control-plane-worker");
            audit(worker, "report.subscription.failed",
                    "report:subscription:" + due.subscriptionId(),
                    "runId=" + due.runId()
                            + ";attempt=" + due.attempt()
                            + ";error=" + error);
            raiseAlert(due.tenantId(), due.regionId(), due.subscriptionId(), due.runId(),
                    due.attempt(), now);
            return failed;
        }
        int nextAttempt = due.attempt() + 1;
        ReportSubscriptionRun running = new ReportSubscriptionRun(
                due.runId(),
                due.subscriptionId(),
                due.tenantId(),
                due.regionId(),
                due.trigger(),
                "RUNNING",
                nextAttempt,
                due.maxAttempts(),
                null,
                due.from(),
                due.to(),
                due.timezone(),
                now,
                null,
                null,
                null,
                due.createdBy(),
                due.createdAt(),
                now);
        store.saveRun(running);
        TenantContext worker =
                workerContext(subscription, "report-subscription-worker-" + due.runId());
        ReportSubscriptionRun result = executeAttempt(subscription, running, now, worker);
        updateSubscriptionRunState(
                subscription, subscription.nextRunAt(), now, result.status(),
                worker.userId(), now);
        return result;
    }

    private ReportSubscriptionRun executeAttempt(
            ReportSubscription subscription,
            ReportSubscriptionRun run,
            Instant now,
            TenantContext actorContext) {
        TenantContext worker = workerContext(subscription, actorContext.requestId());
        ComplianceReport report;
        try {
            report = reportService.fetchReport(
                    worker,
                    subscription.tenantId(),
                    subscription.regionId(),
                    run.from(),
                    run.to(),
                    subscription.timezone(),
                    subscription.ruleId());
            reportService.captureSnapshot(
                    subscription.tenantId(), subscription.regionId(), report, now);
            deliveryService.deliver(subscription, run, report);
        } catch (RuntimeException ex) {
            return handleFailure(subscription, run, now, actorContext, ex);
        }
        ReportMetrics summary = report.summary();
        ReportSubscriptionRun succeeded = new ReportSubscriptionRun(
                run.runId(),
                run.subscriptionId(),
                run.tenantId(),
                run.regionId(),
                run.trigger(),
                "SUCCEEDED",
                run.attempt(),
                run.maxAttempts(),
                null,
                run.from(),
                run.to(),
                run.timezone(),
                report.generatedAt() == null ? now : report.generatedAt(),
                now,
                null,
                summary,
                run.createdBy(),
                run.createdAt(),
                now);
        store.saveRun(succeeded);
        audit(actorContext, "report.subscription.delivered",
                "report:subscription:" + subscription.subscriptionId(),
                "runId=" + run.runId()
                        + ";attempt=" + run.attempt()
                        + ";channel=" + subscription.channel()
                        + ";complianceRate=" + summary.complianceRate()
                        + ";coverageRate=" + summary.coverageRate()
                        + ";enforcementRate=" + summary.enforcementRate()
                        + ";falsePositiveRate=" + summary.falsePositiveRate());
        return succeeded;
    }

    private ReportSubscriptionRun handleFailure(
            ReportSubscription subscription,
            ReportSubscriptionRun run,
            Instant now,
            TenantContext actorContext,
            RuntimeException ex) {
        String error = sanitizeError(ex);
        if (run.attempt() < run.maxAttempts()) {
            Instant nextAttemptAt = now.plusMillis(backoffMillis(run.attempt()));
            ReportSubscriptionRun retrying = new ReportSubscriptionRun(
                    run.runId(),
                    run.subscriptionId(),
                    run.tenantId(),
                    run.regionId(),
                    run.trigger(),
                    "RETRYING",
                    run.attempt(),
                    run.maxAttempts(),
                    nextAttemptAt,
                    run.from(),
                    run.to(),
                    run.timezone(),
                    run.capturedAt(),
                    null,
                    error,
                    null,
                    run.createdBy(),
                    run.createdAt(),
                    now);
            store.saveRun(retrying);
            audit(actorContext, "report.subscription.delivery_failed",
                    "report:subscription:" + subscription.subscriptionId(),
                    "runId=" + run.runId()
                            + ";attempt=" + run.attempt()
                            + ";nextAttemptAt=" + nextAttemptAt
                            + ";error=" + error);
            return retrying;
        }
        ReportSubscriptionRun failed = new ReportSubscriptionRun(
                run.runId(),
                run.subscriptionId(),
                run.tenantId(),
                run.regionId(),
                run.trigger(),
                "FAILED",
                run.attempt(),
                run.maxAttempts(),
                null,
                run.from(),
                run.to(),
                run.timezone(),
                run.capturedAt(),
                now,
                error,
                null,
                run.createdBy(),
                run.createdAt(),
                now);
        store.saveRun(failed);
        audit(actorContext, "report.subscription.failed",
                "report:subscription:" + subscription.subscriptionId(),
                "runId=" + run.runId()
                        + ";attempt=" + run.attempt()
                        + ";error=" + error);
        raiseAlert(subscription.tenantId(), subscription.regionId(),
                subscription.subscriptionId(), run.runId(), run.attempt(), now);
        return failed;
    }

    private void updateSubscriptionRunState(
            ReportSubscription subscription,
            Instant nextRunAt,
            Instant runAt,
            String status,
            String updatedBy,
            Instant updatedAt) {
        ReportSubscription updated = new ReportSubscription(
                subscription.subscriptionId(),
                subscription.tenantId(),
                subscription.regionId(),
                subscription.name(),
                subscription.schedule(),
                subscription.timezone(),
                subscription.ruleId(),
                subscription.channel(),
                subscription.target(),
                subscription.enabled(),
                subscription.createdBy(),
                updatedBy,
                subscription.createdAt(),
                updatedAt,
                nextRunAt,
                runAt,
                status,
                subscription.version());
        store.saveSubscription(updated);
    }

    private void raiseAlert(
            UUID tenantId,
            UUID regionId,
            String subscriptionId,
            String runId,
            int attempt,
            Instant now) {
        alertSink.raise(new AuditAlert(
                "REPORT_SUBSCRIPTION_FAILED",
                "HIGH",
                tenantId,
                regionId,
                "region:" + regionId,
                "报表订阅投递失败: subscription=" + subscriptionId
                        + ";run=" + runId + ";attempt=" + attempt,
                now));
    }

    private TenantContext workerContext(ReportSubscription subscription, String requestId) {
        return new TenantContext(
                subscription.tenantId(),
                subscription.regionId(),
                "report-subscription-worker",
                Set.of(Role.ADMIN),
                StringUtils.hasText(requestId) ? requestId : "report-subscription-worker",
                "control-plane-worker");
    }

    private void audit(
            TenantContext context, String action, String resource, String afterState) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                resource,
                null,
                afterState,
                decisionFor(action),
                "",
                context.requestId(),
                context.userAgent(),
                Instant.now()));
    }

    private static String decisionFor(String action) {
        if ("report.subscription.delivery_failed".equals(action)
                || "report.subscription.failed".equals(action)) {
            return "FAILURE";
        }
        return "ALLOW";
    }

    private static String subscriptionSummary(ReportSubscription subscription) {
        return "name=" + subscription.name()
                + ";schedule=" + subscription.schedule()
                + ";timezone=" + subscription.timezone()
                + ";channel=" + subscription.channel()
                + ";ruleId=" + (subscription.ruleId() == null ? "" : subscription.ruleId())
                + ";enabled=" + subscription.enabled()
                + ";nextRunAt=" + (subscription.nextRunAt() == null ? "" : subscription.nextRunAt());
    }

    private SubscriptionSpec validate(ReportSubscriptionRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("订阅请求体不能为空");
        }
        String name = normalize(request.name());
        if (name.isEmpty() || name.length() > 128) {
            throw new IllegalArgumentException("name 长度必须在 1 到 128 之间");
        }
        String schedule = normalize(request.schedule()).toUpperCase(Locale.ROOT);
        if (!Set.of("HOURLY", "DAILY", "WEEKLY").contains(schedule)) {
            throw new IllegalArgumentException("schedule 必须为 HOURLY/DAILY/WEEKLY");
        }
        String timezone = normalize(request.timezone());
        if (timezone.isEmpty()) {
            timezone = DEFAULT_TIMEZONE;
        }
        if (timezone.length() > 64) {
            throw new IllegalArgumentException("timezone 长度不能超过 64");
        }
        try {
            ZoneId.of(timezone);
        } catch (DateTimeException ex) {
            throw new IllegalArgumentException("timezone 必须为合法 IANA 时区");
        }
        String ruleId = normalize(request.ruleId());
        if (ruleId.length() > 128) {
            throw new IllegalArgumentException("ruleId 长度不能超过 128");
        }
        String channel = normalize(request.channel()).toUpperCase(Locale.ROOT);
        if (!Set.of("LOG", "WEBHOOK", "EMAIL", "IM").contains(channel)) {
            throw new IllegalArgumentException("channel 必须为 LOG/WEBHOOK/EMAIL/IM");
        }
        String target = null;
        switch (channel) {
            case "WEBHOOK", "IM" -> {
                target = normalize(request.target());
                validateWebhookTarget(target);
            }
            case "EMAIL" -> {
                target = normalize(request.target());
                validateEmailTarget(target);
            }
            default -> {
                // LOG 仅输出摘要日志，不保存目标。
            }
        }
        boolean enabled = request.enabled() == null || request.enabled();
        return new SubscriptionSpec(
                name, schedule, timezone, ruleId.isEmpty() ? null : ruleId,
                channel, target, enabled);
    }

    private static void validateEmailTarget(String target) {
        if (target.isEmpty() || target.length() > 512) {
            throw new IllegalArgumentException("EMAIL target 长度必须在 1 到 512 之间");
        }
        String[] parts = target.split(",", -1);
        if (parts.length == 0 || parts.length > 10) {
            throw new IllegalArgumentException("EMAIL target 最多支持 10 个收件人");
        }
        for (String part : parts) {
            if (!SmtpSettings.validAddress(part.trim())) {
                throw new IllegalArgumentException("EMAIL target 必须为合法收件人地址列表");
            }
        }
    }

    private static void validateWebhookTarget(String target) {
        if (target.isEmpty() || target.length() > 512) {
            throw new IllegalArgumentException("WEBHOOK target 长度必须在 1 到 512 之间");
        }
        URI uri;
        try {
            uri = URI.create(target);
        } catch (IllegalArgumentException ex) {
            throw new IllegalArgumentException("WEBHOOK target 必须为合法 URL");
        }
        String scheme = uri.getScheme();
        if (scheme == null
                || (!"http".equalsIgnoreCase(scheme) && !"https".equalsIgnoreCase(scheme))) {
            throw new IllegalArgumentException("WEBHOOK target 仅支持 http/https");
        }
        if (!StringUtils.hasText(uri.getHost())) {
            throw new IllegalArgumentException("WEBHOOK target 缺少主机名");
        }
        if (uri.getUserInfo() != null) {
            throw new IllegalArgumentException("WEBHOOK target 禁止包含凭证");
        }
        String host = uri.getHost().toLowerCase(Locale.ROOT);
        if ("169.254.169.254".equals(host) || "metadata.google.internal".equals(host)) {
            throw new IllegalArgumentException("WEBHOOK target 禁止指向云元数据地址");
        }
    }

    private static String requireSubscriptionId(String subscriptionId) {
        String id = normalize(subscriptionId);
        if (id.isEmpty() || id.length() > 64 || id.contains("/") || id.contains(" ")) {
            throw new IllegalArgumentException("subscriptionId 必须为 1 到 64 位非空白标识");
        }
        return id;
    }

    private static Instant nextRunAt(Instant now, String schedule, String timezone) {
        ZoneId zone = ZoneId.of(timezone);
        ZonedDateTime local = now.atZone(zone);
        return switch (schedule) {
            case "HOURLY" -> local.truncatedTo(ChronoUnit.HOURS).plusHours(1).toInstant();
            case "DAILY" -> local.toLocalDate().plusDays(1).atStartOfDay(zone).toInstant();
            case "WEEKLY" -> local.toLocalDate()
                    .with(TemporalAdjusters.next(DayOfWeek.MONDAY))
                    .atStartOfDay(zone)
                    .toInstant();
            default -> throw new IllegalArgumentException("不支持的订阅周期");
        };
    }

    private static Duration period(String schedule) {
        return switch (schedule) {
            case "HOURLY" -> Duration.ofHours(1);
            case "DAILY" -> Duration.ofDays(1);
            case "WEEKLY" -> Duration.ofDays(7);
            default -> throw new IllegalArgumentException("不支持的订阅周期");
        };
    }

    private long backoffMillis(int attempt) {
        int exponent = Math.max(0, Math.min(attempt - 1, 10));
        long delay;
        try {
            delay = Math.multiplyExact(retryBaseBackoffMs, 1L << exponent);
        } catch (ArithmeticException ex) {
            delay = retryMaxBackoffMs;
        }
        return Math.max(1, Math.min(delay, retryMaxBackoffMs));
    }

    private static String sanitizeError(Throwable error) {
        String message = error.getMessage();
        if (!StringUtils.hasText(message)) {
            message = error.getClass().getSimpleName();
        }
        String singleLine = message.replaceAll("[\\r\\n]+", " ").trim();
        return singleLine.length() > MAX_ERROR_LENGTH
                ? singleLine.substring(0, MAX_ERROR_LENGTH)
                : singleLine;
    }

    private static <T> List<T> slice(List<T> items, int page, int pageSize) {
        int total = items.size();
        long offset = (long) (page - 1) * pageSize;
        int fromIndex = (int) Math.min(offset, total);
        int toIndex = (int) Math.min((long) fromIndex + pageSize, total);
        return List.copyOf(items.subList(fromIndex, toIndex));
    }

    private static String normalize(String value) {
        return value == null ? "" : value.trim();
    }

    private record SubscriptionSpec(
            String name,
            String schedule,
            String timezone,
            String ruleId,
            String channel,
            String target,
            boolean enabled) {}
}
