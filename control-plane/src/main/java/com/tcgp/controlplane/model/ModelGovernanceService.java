package com.tcgp.controlplane.model;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.model.ModelGovernanceExceptions.Conflict;
import com.tcgp.controlplane.model.ModelGovernanceExceptions.NotFound;
import com.tcgp.controlplane.model.ModelGovernanceExceptions.Validation;
import com.tcgp.controlplane.model.ModelGovernanceModels.DriftRecord;
import com.tcgp.controlplane.model.ModelGovernanceModels.DriftRequest;
import com.tcgp.controlplane.model.ModelGovernanceModels.DriftResult;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelDetail;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelPage;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelRouting;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelSummary;
import com.tcgp.controlplane.model.ModelGovernanceModels.ModelVersion;
import com.tcgp.controlplane.model.ModelGovernanceModels.PublishRequest;
import com.tcgp.controlplane.model.ModelGovernanceModels.RegisterRequest;
import com.tcgp.controlplane.model.ModelGovernanceModels.RollbackRequest;
import com.tcgp.controlplane.model.ModelGovernanceModels.RoutingView;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.slo.ReleaseFreezeGuard;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Clock;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import java.util.function.Function;
import java.util.stream.Collectors;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/**
 * 行为基线与模型治理服务（FR-AI-02/03/04、系统设计 §5.10/§6.2）：
 * 模型版本不可覆盖注册、按设备组/比例灰度、生产晋升、回滚、PSI/KL 漂移记录与越界自动回滚；
 * 全量写操作审计，仅保存元数据与脱敏指标，异常默认只告警不触发阻断。
 */
@Service
@Transactional(readOnly = true)
public class ModelGovernanceService {

    private static final int MAX_PAGE_SIZE = 200;
    private static final double DEFAULT_PSI_THRESHOLD = 0.25;
    private static final double DEFAULT_KL_THRESHOLD = 0.2;
    private static final java.util.regex.Pattern NAME_PATTERN =
            java.util.regex.Pattern.compile("^[a-z][a-z0-9._-]{1,127}$");
    private static final java.util.regex.Pattern CHECKSUM_PATTERN =
            java.util.regex.Pattern.compile("^[0-9a-f]{64}$");

    private final ModelStore store;
    private final AuditSink auditSink;
    private final ObjectMapper objectMapper;
    private final Clock clock;
    private ReleaseFreezeGuard releaseFreezeGuard;

    @Autowired(required = false)
    public void setReleaseFreezeGuard(ReleaseFreezeGuard releaseFreezeGuard) {
        this.releaseFreezeGuard = releaseFreezeGuard;
    }

    public ModelGovernanceService(
            ModelStore store, AuditSink auditSink, ObjectMapper objectMapper, Clock clock) {
        this.store = store;
        this.auditSink = auditSink;
        this.objectMapper = objectMapper;
        this.clock = clock;
    }

    public ModelPage listModels(TenantContext context, int page, int pageSize) {
        if (page < 1 || pageSize < 1 || pageSize > MAX_PAGE_SIZE) {
            throw new IllegalArgumentException("分页参数非法");
        }
        store.scope(context.tenantId(), context.regionId());
        Map<String, List<ModelVersion>> versionsByName = store.listVersions(
                        context.tenantId(), context.regionId(), null).stream()
                .collect(Collectors.groupingBy(ModelVersion::name, LinkedHashMap::new, Collectors.toList()));
        Map<String, ModelRouting> routingByName = store.listRoutings(
                        context.tenantId(), context.regionId()).stream()
                .collect(Collectors.toMap(ModelRouting::name, Function.identity(), (left, right) -> left));
        java.util.Set<String> names = new java.util.TreeSet<>();
        names.addAll(versionsByName.keySet());
        names.addAll(routingByName.keySet());
        List<ModelSummary> summaries = new ArrayList<>();
        for (String name : names) {
            List<ModelVersion> versions = versionsByName.getOrDefault(name, List.of());
            ModelRouting routing = routingByName.get(name);
            Instant updated = versions.stream()
                    .map(ModelVersion::updatedAt)
                    .max(Comparator.naturalOrder())
                    .orElse(null);
            if (routing != null && routing.updatedAt() != null
                    && (updated == null || routing.updatedAt().isAfter(updated))) {
                updated = routing.updatedAt();
            }
            summaries.add(new ModelSummary(
                    name,
                    routing == null ? null : routing.productionVersion(),
                    routing == null ? null : routing.previousProductionVersion(),
                    routing == null ? null : routing.canaryVersion(),
                    routing == null ? List.of() : routing.canaryDeviceGroups(),
                    routing == null ? null : routing.canaryPercent(),
                    versions.size(),
                    updated));
        }
        long total = summaries.size();
        int from = Math.min((page - 1) * pageSize, summaries.size());
        int to = Math.min(from + pageSize, summaries.size());
        return new ModelPage(List.copyOf(summaries.subList(from, to)), page, pageSize, total);
    }

    public ModelDetail getModel(TenantContext context, String name) {
        store.scope(context.tenantId(), context.regionId());
        return detail(context.tenantId(), context.regionId(), name);
    }

    @Transactional
    public synchronized ModelDetail register(
            TenantContext context, RegisterRequest request, String idempotencyKey) {
        if (request == null) {
            throw new Validation("$", "REQUEST_REQUIRED", "请求正文不能为空");
        }
        String name = requireText(request.name(), "$.name", "模型名称");
        if (!NAME_PATTERN.matcher(name).matches()) {
            throw new Validation(
                    "$.name", "NAME_INVALID", "模型名称必须匹配 ^[a-z][a-z0-9._-]{1,127}$");
        }
        if (request.version() == null || request.version() <= 0) {
            throw new Validation("$.version", "VERSION_INVALID", "模型版本必须为正整数");
        }
        String groupKey = requireText(request.groupKey(), "$.groupKey", "分组键");
        if (groupKey.length() > 200) {
            throw new Validation("$.groupKey", "GROUP_KEY_TOO_LONG", "分组键不得超过 200 字符");
        }
        String featureVersion = requireText(request.featureVersion(), "$.featureVersion", "特征版本");
        if (featureVersion.length() > 64) {
            throw new Validation("$.featureVersion", "FEATURE_VERSION_TOO_LONG", "特征版本不得超过 64 字符");
        }
        JsonNode trainingRange = request.trainingRange() == null
                ? objectMapper.createObjectNode()
                : request.trainingRange();
        if (!trainingRange.isObject()) {
            throw new Validation("$.trainingRange", "TRAINING_RANGE_INVALID", "训练范围必须为 JSON 对象");
        }
        JsonNode metrics = request.metrics() == null ? objectMapper.createObjectNode() : request.metrics();
        if (!metrics.isObject()) {
            throw new Validation("$.metrics", "METRICS_INVALID", "评估指标必须为 JSON 对象");
        }
        String checksum = requireText(request.checksum(), "$.checksum", "模型产物校验和")
                .toLowerCase(Locale.ROOT);
        if (!CHECKSUM_PATTERN.matcher(checksum).matches()) {
            throw new Validation("$.checksum", "CHECKSUM_INVALID", "模型产物校验和必须为 64 位十六进制");
        }
        String signature = requireText(request.signature(), "$.signature", "模型签名");
        if (signature.length() > 512) {
            throw new Validation("$.signature", "SIGNATURE_TOO_LONG", "模型签名不得超过 512 字符");
        }
        String owner = requireText(request.owner(), "$.owner", "负责人");
        if (owner.length() > 128) {
            throw new Validation("$.owner", "OWNER_TOO_LONG", "负责人不得超过 128 字符");
        }
        JsonNode modelCard = request.modelCard() == null
                ? objectMapper.createObjectNode()
                : request.modelCard();
        if (!modelCard.isObject()) {
            throw new Validation("$.modelCard", "MODEL_CARD_INVALID", "模型卡必须为 JSON 对象");
        }

        store.scope(context.tenantId(), context.regionId());
        store.lockModel(context.tenantId(), context.regionId(), name);
        if (store.findVersion(context.tenantId(), context.regionId(), name, request.version()).isPresent()) {
            throw new Conflict("模型版本已存在且不可覆盖: " + name + "@v" + request.version());
        }
        Instant now = clock.instant();
        ModelVersion version = new ModelVersion(
                UUID.randomUUID(),
                context.tenantId(),
                context.regionId(),
                name,
                request.version(),
                groupKey,
                featureVersion,
                trainingRange,
                metrics,
                checksum,
                signature,
                owner,
                "CANDIDATE",
                modelCard,
                context.userId(),
                now,
                now);
        store.insertVersion(version);
        audit(context, "model.register", "model:" + name + ":v" + version.version(),
                "absent",
                "status=CANDIDATE,featureVersion=" + featureVersion + ",groupKey=" + groupKey
                        + ",checksum=" + checksum,
                "REGISTER",
                "name=" + name + ",version=" + version.version() + ",owner=" + owner
                        + ",idempotencyKey=" + safeKey(idempotencyKey));
        return detail(context.tenantId(), context.regionId(), name);
    }

    @Transactional
    public synchronized ModelDetail publish(
            TenantContext context, String name, PublishRequest request, String idempotencyKey) {
        if (releaseFreezeGuard != null) {
            releaseFreezeGuard.ensureReleaseAllowed(context, "model.publish");
        }
        if (request == null || request.version() == null || request.version() <= 0) {
            throw new Validation("$.version", "VERSION_REQUIRED", "发布必须提供正整数版本");
        }
        String mode = request.mode() == null ? "" : request.mode().trim().toUpperCase(Locale.ROOT);
        if (!mode.equals("CANARY") && !mode.equals("PRODUCTION")) {
            throw new Validation("$.mode", "MODE_INVALID", "发布模式必须为 CANARY 或 PRODUCTION");
        }
        store.scope(context.tenantId(), context.regionId());
        store.lockModel(context.tenantId(), context.regionId(), name);
        ModelVersion target = store.findVersion(context.tenantId(), context.regionId(), name, request.version())
                .orElseThrow(() -> new NotFound("模型版本不存在: " + name + "@v" + request.version()));
        ModelRouting current = store.findRouting(context.tenantId(), context.regionId(), name)
                .orElseGet(() -> emptyRouting(context, name));
        Instant now = clock.instant();
        if (mode.equals("CANARY")) {
            List<String> groups = normalizeGroups(request.deviceGroups());
            Integer percent = request.canaryPercent();
            if (groups.isEmpty() && percent == null) {
                throw new Validation(
                        "$.deviceGroups", "CANARY_SCOPE_REQUIRED", "灰度发布必须提供设备组列表或 canaryPercent");
            }
            if (percent != null && (percent < 1 || percent > 100)) {
                throw new Validation("$.canaryPercent", "CANARY_PERCENT_OUT_OF_RANGE", "canaryPercent 必须在 1-100 之间");
            }
            if (current.productionVersion() != null && current.productionVersion().equals(target.version())) {
                throw new Conflict("当前生产版本无需重复灰度: " + name + "@v" + target.version());
            }
            store.updateVersionStatus(
                    context.tenantId(), context.regionId(), name, target.version(), "CANARY", now);
            ModelRouting updated = new ModelRouting(
                    context.tenantId(),
                    context.regionId(),
                    name,
                    current.productionVersion(),
                    current.previousProductionVersion(),
                    target.version(),
                    groups,
                    percent,
                    context.userId(),
                    now);
            store.saveRouting(updated);
            audit(context, "model.publish", "model:" + name + ":v" + target.version(),
                    routingState(current),
                    routingState(updated),
                    "CANARY",
                    "name=" + name + ",version=" + target.version()
                            + ",deviceGroups=" + String.join("|", groups)
                            + ",canaryPercent=" + (percent == null ? "" : percent)
                            + ",idempotencyKey=" + safeKey(idempotencyKey));
            return detail(context.tenantId(), context.regionId(), name);
        }
        Integer previousProduction = current.productionVersion();
        if (previousProduction != null && !previousProduction.equals(target.version())) {
            store.updateVersionStatus(
                    context.tenantId(), context.regionId(), name, previousProduction, "RETIRED", now);
        }
        if (current.canaryVersion() != null && !current.canaryVersion().equals(target.version())) {
            store.updateVersionStatus(
                    context.tenantId(), context.regionId(), name, current.canaryVersion(), "CANDIDATE", now);
        }
        store.updateVersionStatus(
                context.tenantId(), context.regionId(), name, target.version(), "PRODUCTION", now);
        ModelRouting updated = new ModelRouting(
                context.tenantId(),
                context.regionId(),
                name,
                target.version(),
                previousProduction != null && !previousProduction.equals(target.version())
                        ? previousProduction
                        : current.previousProductionVersion(),
                null,
                List.of(),
                null,
                context.userId(),
                now);
        store.saveRouting(updated);
        audit(context, "model.publish", "model:" + name + ":v" + target.version(),
                routingState(current),
                routingState(updated),
                "PROMOTE",
                "name=" + name + ",version=" + target.version()
                        + ",previousProductionVersion=" + updated.previousProductionVersion()
                        + ",idempotencyKey=" + safeKey(idempotencyKey));
        return detail(context.tenantId(), context.regionId(), name);
    }

    @Transactional
    public synchronized ModelDetail rollback(
            TenantContext context, String name, RollbackRequest request, String idempotencyKey) {
        store.scope(context.tenantId(), context.regionId());
        store.lockModel(context.tenantId(), context.regionId(), name);
        ModelRouting current = store.findRouting(context.tenantId(), context.regionId(), name)
                .orElseThrow(() -> new NotFound("模型尚未发布: " + name));
        String reason = request == null || request.reason() == null ? "" : request.reason().trim();
        if (reason.length() > 500) {
            throw new Validation("$.reason", "REASON_TOO_LONG", "回滚原因不得超过 500 字符");
        }
        ModelRouting updated = performRollback(
                context, name, current, request == null ? null : request.targetVersion(), reason, clock.instant());
        audit(context, "model.rollback", "model:" + name,
                routingState(current),
                routingState(updated),
                "ROLLBACK",
                "name=" + name + ",targetVersion=" + updated.productionVersion()
                        + ",reason=" + reason + ",idempotencyKey=" + safeKey(idempotencyKey));
        return detail(context.tenantId(), context.regionId(), name);
    }

    @Transactional
    public synchronized DriftResult recordDrift(
            TenantContext context, String name, DriftRequest request, String idempotencyKey) {
        if (request == null || request.version() == null || request.version() <= 0) {
            throw new Validation("$.version", "VERSION_REQUIRED", "漂移记录必须提供正整数版本");
        }
        if (request.psi() == null || request.kl() == null) {
            throw new Validation("$.psi", "DRIFT_METRIC_REQUIRED", "必须提供 psi 与 kl");
        }
        double psi = request.psi();
        double kl = request.kl();
        if (!Double.isFinite(psi) || !Double.isFinite(kl) || psi < 0 || kl < 0) {
            throw new Validation("$.psi", "DRIFT_METRIC_INVALID", "psi/kl 必须为非负有限数值");
        }
        double thresholdPsi = request.thresholdPsi() == null ? DEFAULT_PSI_THRESHOLD : request.thresholdPsi();
        double thresholdKl = request.thresholdKl() == null ? DEFAULT_KL_THRESHOLD : request.thresholdKl();
        if (!Double.isFinite(thresholdPsi) || !Double.isFinite(thresholdKl)
                || thresholdPsi < 0 || thresholdKl < 0) {
            throw new Validation("$.thresholdPsi", "THRESHOLD_INVALID", "漂移阈值必须为非负有限数值");
        }
        store.scope(context.tenantId(), context.regionId());
        store.lockModel(context.tenantId(), context.regionId(), name);
        ModelVersion version = store.findVersion(context.tenantId(), context.regionId(), name, request.version())
                .orElseThrow(() -> new NotFound("模型版本不存在: " + name + "@v" + request.version()));
        String featureVersion = StringUtils.hasText(request.featureVersion())
                ? request.featureVersion().trim()
                : version.featureVersion();
        ModelRouting routing = store.findRouting(context.tenantId(), context.regionId(), name).orElse(null);
        Instant now = clock.instant();
        boolean breached = psi > thresholdPsi || kl > thresholdKl;
        boolean rolledBack = false;
        String action = "NONE";
        Integer activeVersion = routing == null ? null : routing.productionVersion();
        if (breached) {
            if (routing != null && routing.canaryVersion() != null
                    && routing.canaryVersion().equals(version.version())) {
                store.updateVersionStatus(
                        context.tenantId(), context.regionId(), name, version.version(), "CANDIDATE", now);
                ModelRouting updated = new ModelRouting(
                        routing.tenantId(),
                        routing.regionId(),
                        name,
                        routing.productionVersion(),
                        routing.previousProductionVersion(),
                        null,
                        List.of(),
                        null,
                        context.userId(),
                        now);
                store.saveRouting(updated);
                action = "ROLLBACK_CANARY";
                rolledBack = true;
                activeVersion = updated.productionVersion();
                audit(context, "model.rollback", "model:" + name,
                        routingState(routing),
                        routingState(updated),
                        "ROLLBACK_CANARY",
                        "name=" + name + ",version=" + version.version()
                                + ",reason=drift psi=" + psi + ",kl=" + kl);
            } else if (routing != null && routing.productionVersion() != null
                    && routing.productionVersion().equals(version.version())
                    && routing.previousProductionVersion() != null) {
                ModelRouting updated = performRollback(
                        context,
                        name,
                        routing,
                        routing.previousProductionVersion(),
                        "drift psi=" + psi + ",kl=" + kl,
                        now);
                action = "ROLLBACK";
                rolledBack = true;
                activeVersion = updated.productionVersion();
                audit(context, "model.rollback", "model:" + name,
                        routingState(routing),
                        routingState(updated),
                        "ROLLBACK",
                        "name=" + name + ",version=" + version.version()
                                + ",targetVersion=" + updated.productionVersion()
                                + ",reason=drift psi=" + psi + ",kl=" + kl);
            } else {
                action = "ALERT";
            }
        }
        DriftRecord record = new DriftRecord(
                UUID.randomUUID(),
                context.tenantId(),
                context.regionId(),
                name,
                version.version(),
                psi,
                kl,
                thresholdPsi,
                thresholdKl,
                featureVersion,
                breached,
                action,
                rolledBack,
                activeVersion,
                context.userId(),
                now,
                now);
        store.insertDrift(record);
        audit(context, "model.drift.record", "model:" + name + ":v" + version.version(),
                "absent",
                "psi=" + psi + ",kl=" + kl + ",breached=" + breached
                        + ",action=" + action + ",rolledBack=" + rolledBack
                        + ",activeVersion=" + activeVersion,
                action,
                "name=" + name + ",version=" + version.version()
                        + ",thresholdPsi=" + thresholdPsi + ",thresholdKl=" + thresholdKl
                        + ",idempotencyKey=" + safeKey(idempotencyKey));
        return new DriftResult(record, activeVersion, rolledBack, breached);
    }

    public RoutingView routing(TenantContext context, String name, String deviceGroup) {
        store.scope(context.tenantId(), context.regionId());
        ModelRouting routing = store.findRouting(context.tenantId(), context.regionId(), name)
                .orElseThrow(() -> new NotFound("模型尚未发布: " + name));
        Integer resolved = resolveVersion(routing, deviceGroup);
        String status = null;
        if (resolved != null) {
            status = store.findVersion(context.tenantId(), context.regionId(), name, resolved)
                    .map(ModelVersion::status)
                    .orElse(null);
        }
        return new RoutingView(
                name,
                deviceGroup,
                resolved,
                status,
                routing.productionVersion(),
                routing.previousProductionVersion(),
                routing.canaryVersion(),
                routing.canaryDeviceGroups(),
                routing.canaryPercent(),
                routing.updatedAt());
    }

    private ModelDetail detail(UUID tenantId, UUID regionId, String name) {
        List<ModelVersion> versions = store.listVersions(tenantId, regionId, name);
        if (versions.isEmpty()) {
            throw new NotFound("模型不存在: " + name);
        }
        ModelRouting routing = store.findRouting(tenantId, regionId, name).orElse(null);
        List<DriftRecord> drift = store.listDrift(tenantId, regionId, name);
        return new ModelDetail(name, routing, versions, drift);
    }

    private ModelRouting performRollback(
            TenantContext context,
            String name,
            ModelRouting current,
            Integer requestedTarget,
            String reason,
            Instant now) {
        Integer currentProduction = current.productionVersion();
        Integer targetVersion = requestedTarget != null ? requestedTarget : current.previousProductionVersion();
        if (targetVersion == null) {
            throw new Validation("$.targetVersion", "NO_ROLLBACK_TARGET", "不存在可回滚的上一稳定版本");
        }
        if (currentProduction != null && targetVersion.equals(currentProduction)) {
            throw new Validation("$.targetVersion", "TARGET_NOT_PREVIOUS", "回滚目标必须是当前生产版本之前的版本");
        }
        if (store.findVersion(context.tenantId(), context.regionId(), name, targetVersion).isEmpty()) {
            throw new Validation("$.targetVersion", "TARGET_NOT_FOUND", "回滚目标版本不存在: v" + targetVersion);
        }
        if (currentProduction != null) {
            store.updateVersionStatus(
                    context.tenantId(), context.regionId(), name, currentProduction, "RETIRED", now);
        }
        store.updateVersionStatus(
                context.tenantId(), context.regionId(), name, targetVersion, "PRODUCTION", now);
        if (current.canaryVersion() != null && !current.canaryVersion().equals(targetVersion)) {
            store.updateVersionStatus(
                    context.tenantId(), context.regionId(), name, current.canaryVersion(), "CANDIDATE", now);
        }
        ModelRouting updated = new ModelRouting(
                context.tenantId(),
                context.regionId(),
                name,
                targetVersion,
                currentProduction,
                null,
                List.of(),
                null,
                context.userId(),
                now);
        store.saveRouting(updated);
        return updated;
    }

    private static Integer resolveVersion(ModelRouting routing, String deviceGroup) {
        Integer production = routing.productionVersion();
        Integer canary = routing.canaryVersion();
        if (canary != null) {
            List<String> groups = routing.canaryDeviceGroups() == null ? List.of() : routing.canaryDeviceGroups();
            if (!groups.isEmpty()) {
                if (deviceGroup != null && groups.contains(deviceGroup)) {
                    return canary;
                }
            } else if (routing.canaryPercent() != null && deviceGroup != null) {
                int bucket = bucketOf(routing.name(), deviceGroup);
                if (bucket < routing.canaryPercent()) {
                    return canary;
                }
            }
        }
        return production;
    }

    private static int bucketOf(String name, String deviceGroup) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            byte[] hash = digest.digest((name + ":" + deviceGroup).getBytes(StandardCharsets.UTF_8));
            String prefix = HexFormat.of().formatHex(hash, 0, 4);
            return Integer.parseUnsignedInt(prefix, 16) % 100;
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("JVM 不支持 SHA-256", ex);
        }
    }

    private ModelRouting emptyRouting(TenantContext context, String name) {
        return new ModelRouting(
                context.tenantId(),
                context.regionId(),
                name,
                null,
                null,
                null,
                List.of(),
                null,
                context.userId(),
                clock.instant());
    }

    private static List<String> normalizeGroups(List<String> groups) {
        if (groups == null) {
            return List.of();
        }
        if (groups.size() > 100) {
            throw new Validation("$.deviceGroups", "DEVICE_GROUPS_TOO_MANY", "灰度设备组最多 100 个");
        }
        List<String> normalized = new ArrayList<>();
        for (String group : groups) {
            if (!StringUtils.hasText(group) || group.trim().length() > 200) {
                throw new Validation("$.deviceGroups", "DEVICE_GROUP_INVALID", "设备组不能为空且不超过 200 字符");
            }
            normalized.add(group.trim());
        }
        return List.copyOf(normalized);
    }

    private static String requireText(String value, String path, String label) {
        if (!StringUtils.hasText(value)) {
            throw new Validation(path, "FIELD_REQUIRED", label + "不能为空");
        }
        return value.trim();
    }

    private static String routingState(ModelRouting routing) {
        if (routing == null) {
            return "routing=absent";
        }
        return "production=" + routing.productionVersion()
                + ",previous=" + routing.previousProductionVersion()
                + ",canary=" + routing.canaryVersion()
                + ",groups=" + (routing.canaryDeviceGroups() == null
                        ? ""
                        : String.join("|", routing.canaryDeviceGroups()))
                + ",percent=" + routing.canaryPercent();
    }

    private static String safeKey(String key) {
        return key == null || key.isBlank() ? "" : key.trim();
    }

    private void audit(
            TenantContext context,
            String action,
            String resource,
            String beforeState,
            String afterState,
            String decision,
            String reason) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                resource,
                beforeState,
                afterState,
                decision,
                reason,
                context.requestId(),
                context.userAgent(),
                clock.instant()));
    }
}
