package com.tcgp.controlplane.configversion;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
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
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.regex.Pattern;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ArrayNode;
import tools.jackson.databind.node.ObjectNode;

/**
 * 配置版本管理服务（FR-GOV-05、系统设计 §5.11/§6.2）：
 * 配置按类型+范围版本化（版本号单调递增）、规范化 checksum 与内容引用、全量/增量/灰度/定时下发元数据，
 * 发布记录（创建人/发布人/时间/前后状态）写入审计；配置正文禁止内嵌明文凭据。
 */
@Service
public class ConfigVersionService {

    private static final Pattern TYPE_PATTERN = Pattern.compile("^[A-Za-z][A-Za-z0-9_.-]{0,63}$");
    private static final Pattern SCOPE_PATTERN = Pattern.compile("^[A-Za-z][A-Za-z0-9_.:-]{0,127}$");
    private static final Pattern CHECKSUM_PATTERN = Pattern.compile("^[0-9a-f]{64}$");
    private static final Set<String> ROLLOUT_MODES =
            Set.of("FULL", "INCREMENTAL", "CANARY", "SCHEDULED");
    private static final Set<String> STATUSES = Set.of("DRAFT", "PUBLISHED", "ARCHIVED");
    private static final Set<String> FORBIDDEN_KEY_TOKENS = Set.of(
            "password", "passwd", "secret", "token", "credential", "api_key", "apikey",
            "private_key", "privatekey");
    private static final int MAX_CONTENT_BYTES = 64 * 1024;
    private static final int MAX_PAGE_SIZE = 200;

    private final ConfigVersionStore store;
    private final AuditSink auditSink;
    private final ObjectMapper objectMapper;
    private final Clock clock;
    private ReleaseFreezeGuard releaseFreezeGuard;

    @Autowired(required = false)
    public void setReleaseFreezeGuard(ReleaseFreezeGuard releaseFreezeGuard) {
        this.releaseFreezeGuard = releaseFreezeGuard;
    }

    public ConfigVersionService(
            ConfigVersionStore store, AuditSink auditSink, ObjectMapper objectMapper, Clock clock) {
        this.store = store;
        this.auditSink = auditSink;
        this.objectMapper = objectMapper;
        this.clock = clock;
    }

    public ConfigVersionPage list(
            TenantContext context,
            int page,
            int pageSize,
            String type,
            String scope,
            String status) {
        if (page < 1 || pageSize < 1 || pageSize > MAX_PAGE_SIZE) {
            throw new IllegalArgumentException("分页参数非法");
        }
        String normalizedType = StringUtils.hasText(type) ? normalizeType(type) : null;
        String normalizedScope = StringUtils.hasText(scope) ? normalizeScope(scope) : null;
        String normalizedStatus = StringUtils.hasText(status) ? normalizeStatus(status) : null;
        long total = store.count(
                context.tenantId(), context.regionId(),
                normalizedType, normalizedScope, normalizedStatus);
        List<ConfigVersion> items = store.list(
                context.tenantId(), context.regionId(),
                normalizedType, normalizedScope, normalizedStatus,
                pageSize, (page - 1) * pageSize);
        return new ConfigVersionPage(items, page, pageSize, total);
    }

    public ConfigVersion create(TenantContext context, ConfigVersionCreateRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("请求正文不能为空");
        }
        String type = normalizeType(request.type());
        String scope = request.scope() == null || request.scope().isBlank()
                ? "region:" + context.regionId()
                : normalizeScope(request.scope());
        JsonNode content = validateContent(request.content());
        String rolloutMode = request.rolloutMode() == null || request.rolloutMode().isBlank()
                ? "FULL"
                : normalizeRolloutMode(request.rolloutMode());
        Integer canaryPercent = normalizeCanaryPercent(rolloutMode, request.canaryPercent());
        validateWindow(rolloutMode, request.effectiveFrom(), request.effectiveUntil());
        String checksum = checksum(content);
        Instant now = clock.instant();
        int version = store.maxVersion(context.tenantId(), type, scope) + 1;
        UUID configId = UUID.randomUUID();
        ConfigVersion draft = new ConfigVersion(
                configId,
                context.tenantId(),
                context.regionId(),
                type,
                scope,
                version,
                checksum,
                "config://" + configId + "/v" + version,
                content,
                rolloutMode,
                canaryPercent,
                request.effectiveFrom(),
                request.effectiveUntil(),
                "DRAFT",
                context.userId(),
                null,
                null,
                now,
                now);
        ConfigVersion saved = store.save(draft);
        audit(context, "config.create", "config:" + configId, null, summary(saved));
        return saved;
    }

    public ConfigVersion publish(TenantContext context, UUID configId) {
        if (releaseFreezeGuard != null) {
            releaseFreezeGuard.ensureReleaseAllowed(context, "config.publish");
        }
        ConfigVersion existing = store.find(context.tenantId(), context.regionId(), configId)
                .orElseThrow(() -> new ConfigVersionNotFoundException("配置版本不存在"));
        if (!"DRAFT".equals(existing.status())) {
            throw new ConfigVersionConflictException(
                    "仅 DRAFT 配置版本可发布，当前状态：" + existing.status());
        }
        Instant now = clock.instant();
        ConfigVersion published = new ConfigVersion(
                existing.configId(),
                existing.tenantId(),
                existing.regionId(),
                existing.type(),
                existing.scope(),
                existing.version(),
                existing.checksum(),
                existing.contentRef(),
                existing.content(),
                existing.rolloutMode(),
                existing.canaryPercent(),
                existing.effectiveFrom(),
                existing.effectiveUntil(),
                "PUBLISHED",
                existing.createdBy(),
                context.userId(),
                now,
                existing.createdAt(),
                now);
        ConfigVersion saved = store.save(published);
        audit(context, "config.publish", "config:" + configId, summary(existing), summary(saved));
        return saved;
    }

    /**
     * 回滚到指定已发布/归档版本：以目标版本内容创建新的 PUBLISHED 版本（版本号单调递增，立即全量生效），
     * 写 config.rollback 审计并保留回滚来源；目标为草稿或内容已在当前生效时返回 409。
     */
    public ConfigVersion rollback(TenantContext context, UUID configId) {
        ConfigVersion target = store.find(context.tenantId(), context.regionId(), configId)
                .orElseThrow(() -> new ConfigVersionNotFoundException("配置版本不存在"));
        if ("DRAFT".equals(target.status())) {
            throw new ConfigVersionConflictException("仅已发布或归档配置版本支持回滚");
        }
        ConfigVersion current = store.latestPublished(context.tenantId(), context.regionId())
                .stream()
                .filter(item -> item.type().equals(target.type()) && item.scope().equals(target.scope()))
                .findFirst()
                .orElse(null);
        if (current != null && current.checksum().equals(target.checksum())
                && current.contentRef().equals(target.contentRef())) {
            throw new ConfigVersionConflictException("当前生效版本已是目标版本，无需回滚");
        }
        if (current != null && current.checksum().equals(target.checksum())) {
            throw new ConfigVersionConflictException("当前生效版本内容与目标版本一致，无需回滚");
        }
        Instant now = clock.instant();
        int version = store.maxVersion(context.tenantId(), target.type(), target.scope()) + 1;
        UUID newConfigId = UUID.randomUUID();
        JsonNode content = validateContent(target.content());
        String checksum = checksum(content);
        ConfigVersion rollback = new ConfigVersion(
                newConfigId,
                context.tenantId(),
                context.regionId(),
                target.type(),
                target.scope(),
                version,
                checksum,
                "config://" + newConfigId + "/v" + version,
                content,
                "FULL",
                null,
                null,
                null,
                "PUBLISHED",
                context.userId(),
                context.userId(),
                now,
                now,
                now);
        ConfigVersion saved = store.save(rollback);
        audit(context, "config.rollback", "config:" + newConfigId,
                current != null ? summary(current) : summary(target),
                summary(saved) + ";rollbackOf=" + target.configId() + "/v" + target.version());
        return saved;
    }

    /** 当前区域生效（PUBLISHED）配置：按 type+scope 取最新版本，供期望状态下发与对账。 */
    public List<ConfigVersion> latestPublished(UUID tenantId, UUID regionId) {
        return store.latestPublished(tenantId, regionId);
    }

    /**
     * 区域数据面上报实际生效配置版本与灰度摘要（FR-GOV-05 对账），写 config.ack 审计。
     */
    public int ack(TenantContext context, ConfigAckRequest request) {
        if (request == null || request.items() == null || request.items().isEmpty()) {
            throw new IllegalArgumentException("items 不能为空");
        }
        if (request.items().size() > 200) {
            throw new IllegalArgumentException("items 不能超过 200 项");
        }
        Instant now = clock.instant();
        int accepted = 0;
        for (ConfigAckRequest.Item item : request.items()) {
            if (item == null || item.configId() == null || item.version() == null || item.version() < 1) {
                throw new IllegalArgumentException("ack 项必须包含 configId 与正数 version");
            }
            ConfigVersion config = store.find(context.tenantId(), context.regionId(), item.configId())
                    .orElseThrow(() -> new ConfigVersionNotFoundException("配置版本不存在"));
            String type = normalizeType(item.type() == null || item.type().isBlank()
                    ? config.type()
                    : item.type());
            String scope = normalizeScope(item.scope() == null || item.scope().isBlank()
                    ? config.scope()
                    : item.scope());
            String checksum = item.checksum() == null
                    ? ""
                    : item.checksum().trim().toLowerCase(Locale.ROOT);
            if (!config.type().equals(type)
                    || !config.scope().equals(scope)
                    || config.version() != item.version()
                    || !CHECKSUM_PATTERN.matcher(checksum).matches()
                    || !config.checksum().equalsIgnoreCase(checksum)) {
                throw new IllegalArgumentException("ack 与配置版本的类型/范围/版本/校验和不一致");
            }
            String rolloutMode = item.rolloutMode() == null || item.rolloutMode().isBlank()
                    ? config.rolloutMode()
                    : normalizeRolloutMode(item.rolloutMode());
            Integer requestedPercent = item.canaryPercent() != null
                    ? item.canaryPercent()
                    : config.canaryPercent();
            Integer canaryPercent = normalizeCanaryPercent(rolloutMode, requestedPercent);
            String summary = item.rolloutSummary() == null ? "" : item.rolloutSummary().trim();
            if (summary.length() > 256) {
                summary = summary.substring(0, 256);
            }
            store.saveRegionState(new ConfigRegionState(
                    context.tenantId(),
                    context.regionId(),
                    config.configId(),
                    type,
                    scope,
                    config.version(),
                    config.checksum(),
                    rolloutMode,
                    canaryPercent,
                    summary,
                    now));
            accepted++;
        }
        audit(context, "config.ack", "config:region-state", null,
                "items=" + accepted + ";region=" + context.regionId());
        return accepted;
    }

    /** 配置期望版本与区域实际版本/灰度摘要对账（FR-GOV-05）。 */
    public List<ConfigDiff> diff(TenantContext context) {
        Map<String, ConfigRegionState> actual = new LinkedHashMap<>();
        for (ConfigRegionState state : store.listRegionStates(context.tenantId(), context.regionId())) {
            actual.put(state.type() + "|" + state.scope(), state);
        }
        List<ConfigDiff> diffs = new ArrayList<>();
        for (ConfigVersion desired : store.latestPublished(context.tenantId(), context.regionId())) {
            ConfigRegionState state = actual.get(desired.type() + "|" + desired.scope());
            Integer actualVersion = state == null ? null : state.version();
            boolean inSync = state != null
                    && state.configId().equals(desired.configId())
                    && actualVersion != null
                    && actualVersion == desired.version()
                    && desired.checksum().equalsIgnoreCase(state.checksum());
            diffs.add(new ConfigDiff(
                    desired.configId(),
                    desired.type(),
                    desired.scope(),
                    desired.version(),
                    actualVersion,
                    desired.checksum(),
                    state == null ? null : state.checksum(),
                    inSync,
                    desired.rolloutMode(),
                    desired.canaryPercent(),
                    state == null ? null : state.rolloutSummary(),
                    state == null ? null : state.reportedAt()));
        }
        diffs.sort(Comparator.comparing(ConfigDiff::type).thenComparing(ConfigDiff::scope));
        return List.copyOf(diffs);
    }

    private JsonNode validateContent(JsonNode content) {
        if (content == null || content.isNull()) {
            throw new IllegalArgumentException("content 不能为空");
        }
        if (!content.isObject()) {
            throw new IllegalArgumentException("content 必须为 JSON 对象");
        }
        rejectCredentials(content, "content");
        String canonical = canonicalForm(content);
        if (canonical.getBytes(StandardCharsets.UTF_8).length > MAX_CONTENT_BYTES) {
            throw new IllegalArgumentException("content 不能超过 " + MAX_CONTENT_BYTES + " 字节");
        }
        return content;
    }

    private static void rejectCredentials(JsonNode node, String path) {
        if (node.isObject()) {
            Iterator<Map.Entry<String, JsonNode>> fields = node.properties().iterator();
            while (fields.hasNext()) {
                Map.Entry<String, JsonNode> entry = fields.next();
                String key = entry.getKey().toLowerCase(Locale.ROOT);
                for (String token : FORBIDDEN_KEY_TOKENS) {
                    if (key.contains(token)) {
                        throw new IllegalArgumentException(
                                "配置正文禁止包含凭据字段：" + path + "." + entry.getKey());
                    }
                }
                rejectCredentials(entry.getValue(), path + "." + entry.getKey());
            }
        } else if (node.isArray()) {
            int index = 0;
            for (JsonNode child : node) {
                rejectCredentials(child, path + "[" + index + "]");
                index++;
            }
        }
    }

    private String checksum(JsonNode content) {
        String canonical = canonicalForm(content);
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            return HexFormat.of().formatHex(digest.digest(canonical.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("JVM 不支持 SHA-256", ex);
        }
    }

    private String canonicalForm(JsonNode content) {
        return objectMapper.writeValueAsString(canonicalize(content));
    }

    private JsonNode canonicalize(JsonNode node) {
        if (node.isObject()) {
            ObjectNode result = objectMapper.createObjectNode();
            node.propertyNames().stream()
                    .sorted()
                    .forEach(name -> result.set(name, canonicalize(node.get(name))));
            return result;
        }
        if (node.isArray()) {
            ArrayNode result = objectMapper.createArrayNode();
            for (JsonNode child : node) {
                result.add(canonicalize(child));
            }
            return result;
        }
        return node;
    }

    private static String normalizeType(String raw) {
        String trimmed = raw == null ? "" : raw.trim();
        if (!TYPE_PATTERN.matcher(trimmed).matches()) {
            throw new IllegalArgumentException("type 必须为 1-64 字符的字母开头标识");
        }
        return trimmed.toUpperCase(Locale.ROOT);
    }

    private static String normalizeScope(String raw) {
        String trimmed = raw == null ? "" : raw.trim();
        if (!SCOPE_PATTERN.matcher(trimmed).matches()) {
            throw new IllegalArgumentException("scope 必须为 1-128 字符的标识（如 region:<id>）");
        }
        return trimmed;
    }

    private static String normalizeStatus(String raw) {
        String normalized = raw.trim().toUpperCase(Locale.ROOT);
        if (!STATUSES.contains(normalized)) {
            throw new IllegalArgumentException("status 仅支持 DRAFT/PUBLISHED/ARCHIVED");
        }
        return normalized;
    }

    private static String normalizeRolloutMode(String raw) {
        String normalized = raw.trim().toUpperCase(Locale.ROOT);
        if (!ROLLOUT_MODES.contains(normalized)) {
            throw new IllegalArgumentException(
                    "rolloutMode 仅支持 FULL/INCREMENTAL/CANARY/SCHEDULED");
        }
        return normalized;
    }

    private static Integer normalizeCanaryPercent(String rolloutMode, Integer canaryPercent) {
        if ("CANARY".equals(rolloutMode) || "INCREMENTAL".equals(rolloutMode)) {
            if (canaryPercent == null || canaryPercent < 1 || canaryPercent > 100) {
                throw new IllegalArgumentException(
                        rolloutMode + " 模式必须提供 1-100 的 canaryPercent");
            }
            return canaryPercent;
        }
        if (canaryPercent != null) {
            throw new IllegalArgumentException("仅 CANARY 或 INCREMENTAL 模式允许设置 canaryPercent");
        }
        return null;
    }

    private static void validateWindow(String rolloutMode, Instant from, Instant until) {
        if ("SCHEDULED".equals(rolloutMode) && from == null) {
            throw new IllegalArgumentException("SCHEDULED 模式必须提供 effectiveFrom");
        }
        if (from != null && until != null && !until.isAfter(from)) {
            throw new IllegalArgumentException("effectiveUntil 必须晚于 effectiveFrom");
        }
    }

    private static String summary(ConfigVersion config) {
        return "type=" + config.type()
                + ";scope=" + config.scope()
                + ";version=" + config.version()
                + ";checksum=" + config.checksum()
                + ";contentRef=" + config.contentRef()
                + ";rolloutMode=" + config.rolloutMode()
                + ";canaryPercent=" + config.canaryPercent()
                + ";status=" + config.status();
    }

    private void audit(
            TenantContext context,
            String action,
            String resource,
            String beforeState,
            String afterState) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                resource,
                beforeState,
                afterState,
                "ALLOW",
                "",
                context.requestId(),
                context.userAgent(),
                clock.instant()));
    }
}
