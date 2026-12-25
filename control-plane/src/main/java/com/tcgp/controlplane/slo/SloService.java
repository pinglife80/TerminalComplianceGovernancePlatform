package com.tcgp.controlplane.slo;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.slo.SloExceptions.SloMetricsUnavailableException;
import com.tcgp.controlplane.slo.SloModels.ReleaseFreezeStatus;
import com.tcgp.controlplane.slo.SloModels.SloAlert;
import com.tcgp.controlplane.slo.SloModels.SloDashboard;
import com.tcgp.controlplane.slo.SloModels.SloDefinition;
import com.tcgp.controlplane.slo.SloModels.SloEvaluationResult;
import com.tcgp.controlplane.slo.SloModels.SloFreezeRequest;
import com.tcgp.controlplane.slo.SloModels.SloFreezeState;
import com.tcgp.controlplane.slo.SloModels.SloView;
import java.time.Clock;
import java.time.Instant;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.OptionalDouble;
import java.util.UUID;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

/**
 * M4-04 SLO 服务（FR-OBS-02、系统设计 §11.3/§12.4）：
 * 从 Prometheus 记录规则读取各 SLO 的 5m/30m/1h/6h/3d/30d 达标比例，
 * 计算错误预算剩余与多窗口燃烧率（1h/5m、6h/30m、3d/6h 联合判定），
 * 错误预算耗尽时自动冻结非紧急发布（规则/配置/模型发布），恢复需剩余额度回到 10% 以上或 ADMIN 解除；
 * 手动冻结/解除与自动冻结/恢复写审计，告警接入区域统一告警中心。
 */
@Service
public class SloService {

    private static final String SOURCE_SLO = "SLO_ERROR_BUDGET";
    private static final String SOURCE_MANUAL = "MANUAL";
    private static final String SYSTEM_ACTOR = "system:slo-evaluator";

    private final SloFreezeStore store;
    private final SloMetricsSource metricsSource;
    private final SloAlertPublisher alertPublisher;
    private final AuditSink auditSink;
    private final Clock clock;

    public SloService(
            SloFreezeStore store,
            SloMetricsSource metricsSource,
            SloAlertPublisher alertPublisher,
            AuditSink auditSink,
            Clock clock) {
        this.store = store;
        this.metricsSource = metricsSource;
        this.alertPublisher = alertPublisher;
        this.auditSink = auditSink;
        this.clock = clock;
    }

    @Transactional(readOnly = true)
    public SloDashboard dashboard(TenantContext context) {
        store.scope(context.tenantId(), context.regionId());
        Evaluation evaluation = evaluateMetrics();
        SloFreezeState state = store.find(context.tenantId(), context.regionId()).orElse(null);
        return new SloDashboard(
                context.tenantId(),
                context.regionId(),
                evaluation.evaluatedAt(),
                evaluation.prometheusAvailable(),
                overallStatus(evaluation, state),
                evaluation.views(),
                state == null ? defaultFreezeStatus(context.tenantId(), context.regionId()) : state.toStatus());
    }

    @Transactional(readOnly = true)
    public ReleaseFreezeStatus freezeStatus(TenantContext context) {
        store.scope(context.tenantId(), context.regionId());
        return store.find(context.tenantId(), context.regionId())
                .map(SloFreezeState::toStatus)
                .orElseGet(() -> defaultFreezeStatus(context.tenantId(), context.regionId()));
    }

    @Transactional
    public SloEvaluationResult evaluate(TenantContext context) {
        store.scope(context.tenantId(), context.regionId());
        Instant now = clock.instant();
        Evaluation evaluation = evaluateMetrics();
        SloFreezeState existing = store.find(context.tenantId(), context.regionId()).orElse(null);
        SloFreezeState state = existing;
        if (evaluation.prometheusAvailable()) {
            Optional<SloView> worst = evaluation.views().stream()
                    .filter(SloView::available)
                    .min((left, right) -> Double.compare(
                            left.errorBudgetRemaining() == null ? 1.0 : left.errorBudgetRemaining(),
                            right.errorBudgetRemaining() == null ? 1.0 : right.errorBudgetRemaining()));
            Optional<SloView> exhausted = evaluation.views().stream()
                    .filter(item -> item.available() && item.errorBudgetRemaining() != null
                            && item.errorBudgetRemaining() <= 0.0)
                    .findFirst();
            if (exhausted.isPresent()) {
                SloView trigger = exhausted.get();
                if (existing == null || !existing.frozen()) {
                    int version = existing == null ? 1 : existing.version() + 1;
                    state = new SloFreezeState(
                            context.tenantId(),
                            context.regionId(),
                            true,
                            SOURCE_SLO,
                            trigger.id(),
                            "SLO 错误预算耗尽，自动冻结非紧急发布：" + trigger.id()
                                    + " sli=" + format(trigger.sli())
                                    + " target=" + format(trigger.target()),
                            0.0,
                            null,
                            SYSTEM_ACTOR,
                            now,
                            version);
                    store.save(state);
                    audit(context, "slo.freeze.activate", existing, state,
                            "source=" + SOURCE_SLO + ";triggerSlo=" + trigger.id());
                } else if (SOURCE_SLO.equals(existing.source())) {
                    // 已处于自动冻结：保留原冻结起点，审计不重复写入，仅确保触发 SLO 记录最新。
                    if (StringUtils.hasText(existing.triggerSlo())
                            && !existing.triggerSlo().equals(trigger.id())) {
                        state = new SloFreezeState(
                                existing.tenantId(),
                                existing.regionId(),
                                true,
                                SOURCE_SLO,
                                trigger.id(),
                                "SLO 错误预算耗尽，自动冻结非紧急发布：" + trigger.id()
                                        + " sli=" + format(trigger.sli())
                                        + " target=" + format(trigger.target()),
                                0.0,
                                existing.changeTicket(),
                                SYSTEM_ACTOR,
                                existing.updatedAt(),
                                existing.version());
                        store.save(state);
                    }
                }
            } else if (existing != null
                    && existing.frozen()
                    && SOURCE_SLO.equals(existing.source())
                    && evaluation.views().stream().anyMatch(SloView::available)) {
                double remaining = worst.map(SloView::errorBudgetRemaining)
                        .orElse(0.0);
                if (remaining >= SloCatalog.RECOVERY_HYSTERESIS) {
                    state = new SloFreezeState(
                            context.tenantId(),
                            context.regionId(),
                            false,
                            SOURCE_SLO,
                            null,
                            "SLO 错误预算恢复（剩余额度不低于 10%），自动解除发布冻结",
                            remaining,
                            null,
                            SYSTEM_ACTOR,
                            now,
                            existing.version() + 1);
                    store.save(state);
                    audit(context, "slo.freeze.release", existing, state,
                            "source=" + SOURCE_SLO + ";recovered=true");
                }
            }
        }
        AlertOutcome outcome = new AlertOutcome();
        if (evaluation.prometheusAvailable()) {
            publishAlerts(context, evaluation.views(), outcome);
        }
        ReleaseFreezeStatus freeze = state == null
                ? defaultFreezeStatus(context.tenantId(), context.regionId())
                : state.toStatus();
        return new SloEvaluationResult(
                context.tenantId(),
                context.regionId(),
                evaluation.evaluatedAt(),
                evaluation.prometheusAvailable(),
                overallStatus(evaluation, state),
                freeze,
                evaluation.views(),
                outcome.published,
                outcome.resolved);
    }

    @Transactional
    public ReleaseFreezeStatus switchFreeze(TenantContext context, SloFreezeRequest request) {
        if (request == null || request.frozen() == null) {
            throw new IllegalArgumentException("frozen 必填");
        }
        String reason = requiredText(request.reason(), "reason", 500);
        String changeTicket = requiredText(request.changeTicket(), "changeTicket", 128);
        store.scope(context.tenantId(), context.regionId());
        SloFreezeState existing = store.find(context.tenantId(), context.regionId()).orElse(null);
        if (existing == null && !request.frozen()) {
            return defaultFreezeStatus(context.tenantId(), context.regionId());
        }
        if (existing != null && existing.frozen() == request.frozen()) {
            return existing.toStatus();
        }
        Instant now = clock.instant();
        SloFreezeState updated = new SloFreezeState(
                context.tenantId(),
                context.regionId(),
                request.frozen(),
                SOURCE_MANUAL,
                null,
                reason,
                existing == null ? null : existing.errorBudgetRemaining(),
                changeTicket,
                context.userId(),
                now,
                existing == null ? 1 : existing.version() + 1);
        store.save(updated);
        audit(context,
                request.frozen() ? "slo.freeze.manual_activate" : "slo.freeze.manual_release",
                existing,
                updated,
                "source=" + SOURCE_MANUAL + ";changeTicket=" + changeTicket);
        return updated.toStatus();
    }

    private void publishAlerts(TenantContext context, List<SloView> views, AlertOutcome outcome) {
        for (SloView view : views) {
            if (!view.available()) {
                resolve(context, view.id(), "budget", outcome);
                resolve(context, view.id(), "burn-fast", outcome);
                resolve(context, view.id(), "burn-slow", outcome);
                continue;
            }
            String activeKind = activeAlertKind(view);
            if (activeKind == null) {
                resolve(context, view.id(), "budget", outcome);
                resolve(context, view.id(), "burn-fast", outcome);
                resolve(context, view.id(), "burn-slow", outcome);
                continue;
            }
            String key = keyForKind(activeKind);
            resolveOtherKinds(context, view.id(), key, outcome);
            SloAlert alert = new SloAlert(
                    activeKind,
                    alertLevel(activeKind),
                    alertTitle(view, activeKind),
                    alertMessage(view, activeKind),
                    "SLO:" + view.id(),
                    "slo:" + view.id() + ":" + key,
                    SYSTEM_ACTOR,
                    clock.instant());
            if (alertPublisher.publish(context, alert)) {
                outcome.published++;
            }
        }
    }

    private void resolveOtherKinds(
            TenantContext context, String sloId, String activeKey, AlertOutcome outcome) {
        for (String key : List.of("budget", "burn-fast", "burn-slow")) {
            if (!key.equals(activeKey)) {
                resolve(context, sloId, key, outcome);
            }
        }
    }

    private void resolve(TenantContext context, String sloId, String key, AlertOutcome outcome) {
        if (alertPublisher.resolve(context, "slo:" + sloId + ":" + key, "slo condition recovered")) {
            outcome.resolved++;
        }
    }

    private static String activeAlertKind(SloView view) {
        if (view.available() && view.errorBudgetRemaining() != null
                && view.errorBudgetRemaining() <= 0.0) {
            return "SLO_BUDGET_EXHAUSTED";
        }
        if ("CRITICAL".equals(view.status()) && view.burnRates() != null) {
            return "SLO_BURN_RATE_FAST";
        }
        if ("WARNING".equals(view.status()) && view.burnRates() != null) {
            return "SLO_BURN_RATE_SLOW";
        }
        return null;
    }

    private static String keyForKind(String kind) {
        return switch (kind) {
            case "SLO_BUDGET_EXHAUSTED" -> "budget";
            case "SLO_BURN_RATE_FAST" -> "burn-fast";
            default -> "burn-slow";
        };
    }

    private static String alertLevel(String kind) {
        return "SLO_BURN_RATE_SLOW".equals(kind) ? "HIGH" : "CRITICAL";
    }

    private static String alertTitle(SloView view, String kind) {
        return switch (kind) {
            case "SLO_BUDGET_EXHAUSTED" -> "SLO 错误预算耗尽：" + view.name();
            case "SLO_BURN_RATE_FAST" -> "SLO 快速燃烧率越界：" + view.name();
            default -> "SLO 慢速燃烧率越界：" + view.name();
        };
    }

    private static String alertMessage(SloView view, String kind) {
        return "kind=" + kind
                + " slo=" + view.id()
                + " sli=" + format(view.sli())
                + " target=" + format(view.target())
                + " budgetRemaining=" + format(view.errorBudgetRemaining())
                + " burn1h=" + format(view.burnRates().get("1h"))
                + " burn6h=" + format(view.burnRates().get("6h"))
                + " burn3d=" + format(view.burnRates().get("3d"))
                + " window=" + view.window()
                + " action=ALERT_ONLY";
    }

    private Evaluation evaluateMetrics() {
        Instant now = clock.instant();
        try {
            List<SloView> views = new ArrayList<>();
            for (SloDefinition definition : SloCatalog.DEFINITIONS) {
                Map<String, Double> ratios = new LinkedHashMap<>();
                for (String window : SloCatalog.WINDOWS) {
                    OptionalDouble value = metricsSource.query(
                            SloCatalog.ratioRule(definition.id(), window));
                    if (value.isPresent() && Double.isFinite(value.getAsDouble())) {
                        ratios.put(window, clampRatio(value.getAsDouble()));
                    }
                }
                views.add(buildView(definition, ratios));
            }
            return new Evaluation(true, now, views);
        } catch (SloMetricsUnavailableException ex) {
            List<SloView> views = new ArrayList<>();
            for (SloDefinition definition : SloCatalog.DEFINITIONS) {
                views.add(buildView(definition, Map.of()));
            }
            return new Evaluation(false, now, views);
        }
    }

    private static SloView buildView(SloDefinition definition, Map<String, Double> ratios) {
        Double sli = ratios.get(definition.window());
        if (sli == null) {
            return new SloView(
                    definition.id(),
                    definition.name(),
                    definition.description(),
                    definition.target(),
                    definition.window(),
                    false,
                    null,
                    null,
                    Map.of(),
                    Map.of(),
                    "NO_DATA",
                    "insufficient_data",
                    false);
        }
        double budgetFraction = 1.0 - definition.target();
        double remaining = budgetFraction <= 0
                ? (sli >= definition.target() ? 1.0 : 0.0)
                : clamp((sli - definition.target()) / budgetFraction, 0.0, 1.0);
        boolean exhausted = sli < definition.target();

        Map<String, Double> burnRates = new LinkedHashMap<>();
        for (String window : SloCatalog.BURN_WINDOWS) {
            Double ratio = ratios.get(window);
            if (ratio != null && budgetFraction > 0) {
                burnRates.put(window, Math.max(0.0, (1.0 - ratio) / budgetFraction));
            }
        }
        boolean fast = exceeds(burnRates, "1h", SloCatalog.FAST_BURN_THRESHOLD)
                && exceeds(burnRates, "5m", SloCatalog.FAST_BURN_THRESHOLD);
        boolean slow = (exceeds(burnRates, "6h", SloCatalog.SLOW_BURN_THRESHOLD)
                && exceeds(burnRates, "30m", SloCatalog.SLOW_BURN_THRESHOLD))
                || (exceeds(burnRates, "3d", SloCatalog.TICKET_BURN_THRESHOLD)
                && exceeds(burnRates, "6h", SloCatalog.TICKET_BURN_THRESHOLD));
        String status;
        String reason;
        if (exhausted || fast) {
            status = "CRITICAL";
            reason = exhausted ? "error_budget_exhausted" : "fast_burn";
        } else if (slow) {
            status = "WARNING";
            reason = "slow_burn";
        } else {
            status = "HEALTHY";
            reason = "ok";
        }
        return new SloView(
                definition.id(),
                definition.name(),
                definition.description(),
                definition.target(),
                definition.window(),
                true,
                round(sli),
                round(remaining),
                Map.copyOf(ratios),
                Map.copyOf(burnRates),
                status,
                reason,
                exhausted || fast || slow);
    }

    private static String overallStatus(Evaluation evaluation, SloFreezeState state) {
        if (state != null && state.frozen()) {
            return "FROZEN";
        }
        if (!evaluation.prometheusAvailable()) {
            return "NO_DATA";
        }
        boolean anyData = evaluation.views().stream().anyMatch(SloView::available);
        if (!anyData) {
            return "NO_DATA";
        }
        boolean degraded = evaluation.views().stream()
                .anyMatch(view -> "CRITICAL".equals(view.status()) || "WARNING".equals(view.status()));
        return degraded ? "DEGRADED" : "HEALTHY";
    }

    private static boolean exceeds(Map<String, Double> burnRates, String window, double threshold) {
        Double value = burnRates.get(window);
        return value != null && value > threshold;
    }

    private static double clampRatio(double value) {
        return clamp(value, 0.0, 1.0);
    }

    private static double clamp(double value, double min, double max) {
        return Math.max(min, Math.min(max, value));
    }

    private static double round(double value) {
        return Math.round(value * 1_000_000d) / 1_000_000d;
    }

    private static String format(Double value) {
        return value == null ? "n/a" : String.format(java.util.Locale.ROOT, "%.6f", value);
    }

    private static String requiredText(String raw, String field, int maxLength) {
        String value = raw == null ? "" : raw.trim();
        if (value.isEmpty() || value.length() > maxLength) {
            throw new IllegalArgumentException(field + " 长度必须在 1 到 " + maxLength + " 之间");
        }
        return value;
    }

    private static ReleaseFreezeStatus defaultFreezeStatus(UUID tenantId, UUID regionId) {
        return new ReleaseFreezeStatus(
                tenantId,
                regionId,
                false,
                null,
                null,
                "当前无发布冻结",
                null,
                null,
                null,
                null,
                0);
    }

    private void audit(
            TenantContext context,
            String action,
            SloFreezeState before,
            SloFreezeState after,
            String reason) {
        if (auditSink == null) {
            return;
        }
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                "release-freeze:" + context.regionId(),
                before == null ? null : summary(before),
                summary(after),
                "ALLOW",
                reason,
                context.requestId(),
                context.userAgent(),
                clock.instant()));
    }

    private static String summary(SloFreezeState state) {
        return "frozen=" + state.frozen()
                + ";source=" + state.source()
                + ";triggerSlo=" + (state.triggerSlo() == null ? "" : state.triggerSlo())
                + ";errorBudgetRemaining=" + format(state.errorBudgetRemaining())
                + ";changeTicket=" + (state.changeTicket() == null ? "" : state.changeTicket())
                + ";version=" + state.version();
    }

    private record Evaluation(boolean prometheusAvailable, Instant evaluatedAt, List<SloView> views) {
    }

    private static final class AlertOutcome {
        private int published;
        private int resolved;
    }
}
