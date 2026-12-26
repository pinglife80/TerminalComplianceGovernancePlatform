package com.tcgp.controlplane.portal;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.portal.PortalModels.PortalConfig;
import com.tcgp.controlplane.portal.PortalModels.PortalConfigPreview;
import com.tcgp.controlplane.portal.PortalModels.PortalConfigUpdateRequest;
import com.tcgp.controlplane.portal.PortalModels.PortalConfigVersion;
import com.tcgp.controlplane.portal.PortalModels.PortalRollbackRequest;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Clock;
import java.time.DateTimeException;
import java.time.Instant;
import java.time.ZoneId;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.UUID;
import java.util.regex.Pattern;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

/**
 * 门户品牌、主题、文案、通知模板与术语表配置服务（FR-POR-02/03、系统设计 §5.12）：
 * 支持草稿保存、预览差异、发布、回滚到已发布版本与版本历史；兼容既有即时更新/重置接口。
 * 所有写操作写 portal.config.* 审计（不含 L3 明文），POST 幂等由 IdempotencyFilter 保障。
 */
@Service
public class PortalConfigService {

    public static final String LOCALE_ZH = "zh-CN";
    public static final String LOCALE_EN = "en-US";
    public static final Set<String> ALLOWED_LOCALES = Set.of(LOCALE_ZH, LOCALE_EN);
    public static final Set<String> ALLOWED_COPY_KEYS = Set.of(
            "app.title", "login.title", "login.subtitle", "login.button", "notice.banner");
    public static final Set<String> ALLOWED_NOTIFICATION_TEMPLATE_KEYS = Set.of(
            "alert.subject", "alert.body", "action.subject", "action.body",
            "report.subject", "report.body", "digest.subject", "digest.body");
    public static final Set<String> ALLOWED_GLOSSARY_KEYS = Set.of(
            "device", "region", "tenant", "alert", "enforcement", "compliance_result",
            "false_positive", "policy", "rule", "config_version", "model");
    public static final String STATUS_DRAFT = "DRAFT";
    public static final String STATUS_PUBLISHED = "PUBLISHED";
    public static final String STATUS_SUPERSEDED = "SUPERSEDED";
    private static final Pattern COLOR_PATTERN = Pattern.compile("^#[0-9a-fA-F]{6}$");
    private static final int MAX_BRAND_NAME = 64;
    private static final int MAX_LOGO_TEXT = 16;
    private static final int MAX_TIMEZONE = 64;
    private static final int MAX_COPY_VALUE = 200;
    private static final int MAX_TEMPLATE_VALUE = 500;
    private static final int MAX_GLOSSARY_VALUE = 200;
    private static final int MAX_ROLLBACK_REASON = 500;

    private final PortalConfigStore store;
    private final AuditSink auditSink;
    private final Clock clock;

    public PortalConfigService(PortalConfigStore store, AuditSink auditSink, Clock clock) {
        this.store = store;
        this.auditSink = auditSink;
        this.clock = clock;
    }

    @Transactional(readOnly = true)
    public PortalConfig get(TenantContext context) {
        store.scope(context.tenantId(), context.regionId());
        return store.find(context.tenantId(), context.regionId())
                .orElseGet(() -> PortalConfig.defaults(context.tenantId(), context.regionId()));
    }

    @Transactional(readOnly = true)
    public List<PortalConfigVersion> listVersions(TenantContext context) {
        store.scope(context.tenantId(), context.regionId());
        return store.listVersions(context.tenantId(), context.regionId());
    }

    @Transactional(readOnly = true)
    public PortalConfigVersion getVersion(TenantContext context, int version) {
        store.scope(context.tenantId(), context.regionId());
        return store.findVersion(context.tenantId(), context.regionId(), version)
                .orElseThrow(() -> new IllegalArgumentException("门户配置版本不存在: v" + version));
    }

    @Transactional
    public PortalConfig update(TenantContext context, PortalConfigUpdateRequest request) {
        PortalConfig candidate = validate(context, request);
        store.scope(context.tenantId(), context.regionId());
        PortalConfig existing = store.find(context.tenantId(), context.regionId()).orElse(null);
        Instant now = clock.instant();
        int version = store.maxVersion(context.tenantId(), context.regionId()) + 1;
        PortalConfig saved = materialize(context, candidate, version, now);
        store.save(saved);
        store.saveVersion(new PortalConfigVersion(
                context.tenantId(),
                context.regionId(),
                version,
                STATUS_PUBLISHED,
                saved,
                null,
                context.userId(),
                now,
                context.userId(),
                now));
        store.supersedePublishedVersions(context.tenantId(), context.regionId(), version);
        audit(context, "portal.config.update", existing, saved, "update");
        return saved;
    }

    @Transactional
    public PortalConfig reset(TenantContext context) {
        store.scope(context.tenantId(), context.regionId());
        PortalConfig existing = store.find(context.tenantId(), context.regionId()).orElse(null);
        Instant now = clock.instant();
        PortalConfig defaults = PortalConfig.defaults(context.tenantId(), context.regionId());
        int version = store.maxVersion(context.tenantId(), context.regionId()) + 1;
        PortalConfig saved = new PortalConfig(
                context.tenantId(),
                context.regionId(),
                defaults.brandName(),
                defaults.logoText(),
                defaults.themePrimaryColor(),
                defaults.themeHeaderBg(),
                defaults.themeSiderBg(),
                defaults.defaultLocale(),
                defaults.timezone(),
                Map.of(),
                version,
                context.userId(),
                now,
                Map.of(),
                Map.of());
        store.save(saved);
        store.saveVersion(new PortalConfigVersion(
                context.tenantId(),
                context.regionId(),
                version,
                STATUS_PUBLISHED,
                saved,
                null,
                context.userId(),
                now,
                context.userId(),
                now));
        store.supersedePublishedVersions(context.tenantId(), context.regionId(), version);
        audit(context, "portal.config.reset", existing, saved, "reset");
        return saved;
    }

    /** 保存草稿：生成新的 DRAFT 版本（与最新草稿配置相同则幂等返回该草稿），不影响生效配置。 */
    @Transactional
    public PortalConfigVersion saveDraft(TenantContext context, PortalConfigUpdateRequest request) {
        PortalConfig candidate = validate(context, request);
        store.scope(context.tenantId(), context.regionId());
        List<PortalConfigVersion> versions = store.listVersions(context.tenantId(), context.regionId());
        if (!versions.isEmpty()) {
            PortalConfigVersion latest = versions.get(0);
            if (STATUS_DRAFT.equals(latest.status()) && sameContent(latest.config(), candidate)) {
                return latest;
            }
        }
        Instant now = clock.instant();
        int version = store.maxVersion(context.tenantId(), context.regionId()) + 1;
        PortalConfigVersion draft = new PortalConfigVersion(
                context.tenantId(),
                context.regionId(),
                version,
                STATUS_DRAFT,
                candidate,
                null,
                context.userId(),
                now,
                null,
                null);
        store.saveVersion(draft);
        PortalConfigPreview preview = new PortalConfigPreview(
                candidate, changedFields(activeOrDefault(context), candidate));
        audit(context, "portal.config.draft", activeOrDefault(context), candidate,
                "draftVersion=" + version + ",changes=" + String.join(",", preview.changedFields()));
        return draft;
    }

    /** 预览候选配置：完成 schema 校验并返回与当前生效配置的差异字段，不持久化、不写审计。 */
    @Transactional(readOnly = true)
    public PortalConfigPreview preview(TenantContext context, PortalConfigUpdateRequest request) {
        PortalConfig candidate = validate(context, request);
        store.scope(context.tenantId(), context.regionId());
        PortalConfig active = activeOrDefault(context);
        PortalConfig previewConfig = new PortalConfig(
                context.tenantId(),
                context.regionId(),
                candidate.brandName(),
                candidate.logoText(),
                candidate.themePrimaryColor(),
                candidate.themeHeaderBg(),
                candidate.themeSiderBg(),
                candidate.defaultLocale(),
                candidate.timezone(),
                candidate.copy(),
                active.version(),
                active.updatedBy(),
                active.updatedAt(),
                candidate.notificationTemplates(),
                candidate.glossary());
        return new PortalConfigPreview(previewConfig, changedFields(active, previewConfig));
    }

    /** 发布指定草稿版本：切换当前生效配置、历史已发布版本置 SUPERSEDED 并写审计。 */
    @Transactional
    public PortalConfig publishDraft(TenantContext context, int version) {
        store.scope(context.tenantId(), context.regionId());
        PortalConfigVersion draft = store.findVersion(context.tenantId(), context.regionId(), version)
                .orElseThrow(() -> new IllegalArgumentException("门户配置版本不存在: v" + version));
        if (STATUS_PUBLISHED.equals(draft.status())) {
            PortalConfig active = store.find(context.tenantId(), context.regionId()).orElse(null);
            if (active != null && active.version() == version) {
                return active;
            }
            throw new IllegalArgumentException("版本已发布，不能重复发布: v" + version);
        }
        if (!STATUS_DRAFT.equals(draft.status())) {
            throw new IllegalArgumentException("仅草稿版本可发布: v" + version);
        }
        PortalConfig existing = store.find(context.tenantId(), context.regionId()).orElse(null);
        PortalConfig before = existing == null
                ? PortalConfig.defaults(context.tenantId(), context.regionId())
                : existing;
        Instant now = clock.instant();
        PortalConfig saved = materialize(context, draft.config(), version, now);
        store.save(saved);
        store.updateVersionStatus(
                context.tenantId(), context.regionId(), version, STATUS_PUBLISHED, context.userId(), now);
        store.supersedePublishedVersions(context.tenantId(), context.regionId(), version);
        audit(context, "portal.config.publish", existing, saved,
                "publishVersion=" + version + ",changes=" + String.join(",", changedFields(before, saved)));
        return saved;
    }

    /** 回滚到已发布历史版本：复制目标版本快照生成新的 PUBLISHED 版本并切换生效配置。 */
    @Transactional
    public PortalConfig rollback(TenantContext context, PortalRollbackRequest request) {
        if (request == null || request.targetVersion() == null || request.targetVersion() <= 0) {
            throw new IllegalArgumentException("targetVersion 必须为正整数");
        }
        String reason = request.reason() == null ? "" : request.reason().trim();
        if (reason.length() > MAX_ROLLBACK_REASON) {
            throw new IllegalArgumentException("回滚原因不得超过 " + MAX_ROLLBACK_REASON + " 字符");
        }
        store.scope(context.tenantId(), context.regionId());
        PortalConfigVersion target = store.findVersion(
                        context.tenantId(), context.regionId(), request.targetVersion())
                .orElseThrow(() -> new IllegalArgumentException(
                        "回滚目标版本不存在: v" + request.targetVersion()));
        if (!STATUS_PUBLISHED.equals(target.status()) && !STATUS_SUPERSEDED.equals(target.status())) {
            throw new IllegalArgumentException("只能回滚到已发布版本: v" + request.targetVersion());
        }
        PortalConfig existing = store.find(context.tenantId(), context.regionId()).orElse(null);
        Instant now = clock.instant();
        int nextVersion = store.maxVersion(context.tenantId(), context.regionId()) + 1;
        PortalConfig saved = materialize(context, target.config(), nextVersion, now);
        store.save(saved);
        store.saveVersion(new PortalConfigVersion(
                context.tenantId(),
                context.regionId(),
                nextVersion,
                STATUS_PUBLISHED,
                saved,
                target.version(),
                context.userId(),
                now,
                context.userId(),
                now));
        store.supersedePublishedVersions(context.tenantId(), context.regionId(), nextVersion);
        audit(context, "portal.config.rollback", existing, saved,
                "targetVersion=" + target.version() + ",reason=" + reason);
        return saved;
    }

    private PortalConfig activeOrDefault(TenantContext context) {
        return store.find(context.tenantId(), context.regionId())
                .orElseGet(() -> PortalConfig.defaults(context.tenantId(), context.regionId()));
    }

    private PortalConfig validate(TenantContext context, PortalConfigUpdateRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("请求正文不能为空");
        }
        String brandName = requiredDisplayText(request.brandName(), "brandName", MAX_BRAND_NAME);
        String logoText = requiredDisplayText(request.logoText(), "logoText", MAX_LOGO_TEXT);
        String primary = requireColor(request.themePrimaryColor(), "themePrimaryColor");
        String headerBg = requireColor(request.themeHeaderBg(), "themeHeaderBg");
        String siderBg = requireColor(request.themeSiderBg(), "themeSiderBg");
        String defaultLocale = requireLocale(request.defaultLocale(), "defaultLocale");
        String timezone = requireTimezone(request.timezone());
        Map<String, Map<String, String>> copy = normalizeCopy(request.copy());
        Map<String, String> notificationTemplates = normalizeTemplateMap(
                request.notificationTemplates(),
                "notificationTemplates",
                MAX_TEMPLATE_VALUE,
                ALLOWED_NOTIFICATION_TEMPLATE_KEYS);
        Map<String, String> glossary = normalizeTemplateMap(
                request.glossary(),
                "glossary",
                MAX_GLOSSARY_VALUE,
                ALLOWED_GLOSSARY_KEYS);
        return new PortalConfig(
                context.tenantId(),
                context.regionId(),
                brandName,
                logoText,
                primary,
                headerBg,
                siderBg,
                defaultLocale,
                timezone,
                copy,
                0,
                null,
                null,
                notificationTemplates,
                glossary);
    }

    private PortalConfig materialize(
            TenantContext context, PortalConfig source, int version, Instant updatedAt) {
        return new PortalConfig(
                context.tenantId(),
                context.regionId(),
                source.brandName(),
                source.logoText(),
                source.themePrimaryColor(),
                source.themeHeaderBg(),
                source.themeSiderBg(),
                source.defaultLocale(),
                source.timezone(),
                source.copy() == null ? Map.of() : Map.copyOf(source.copy()),
                version,
                context.userId(),
                updatedAt,
                source.notificationTemplates() == null
                        ? Map.of()
                        : Map.copyOf(source.notificationTemplates()),
                source.glossary() == null ? Map.of() : Map.copyOf(source.glossary()));
    }

    private static List<String> changedFields(PortalConfig before, PortalConfig after) {
        List<String> changed = new ArrayList<>();
        if (!Objects.equals(before.brandName(), after.brandName())) {
            changed.add("brandName");
        }
        if (!Objects.equals(before.logoText(), after.logoText())) {
            changed.add("logoText");
        }
        if (!Objects.equals(before.themePrimaryColor(), after.themePrimaryColor())) {
            changed.add("themePrimaryColor");
        }
        if (!Objects.equals(before.themeHeaderBg(), after.themeHeaderBg())) {
            changed.add("themeHeaderBg");
        }
        if (!Objects.equals(before.themeSiderBg(), after.themeSiderBg())) {
            changed.add("themeSiderBg");
        }
        if (!Objects.equals(before.defaultLocale(), after.defaultLocale())) {
            changed.add("defaultLocale");
        }
        if (!Objects.equals(before.timezone(), after.timezone())) {
            changed.add("timezone");
        }
        if (!Objects.equals(before.copy(), after.copy())) {
            changed.add("copy");
        }
        if (!Objects.equals(before.notificationTemplates(), after.notificationTemplates())) {
            changed.add("notificationTemplates");
        }
        if (!Objects.equals(before.glossary(), after.glossary())) {
            changed.add("glossary");
        }
        return List.copyOf(changed);
    }

    private static boolean sameContent(PortalConfig left, PortalConfig right) {
        return Objects.equals(left.brandName(), right.brandName())
                && Objects.equals(left.logoText(), right.logoText())
                && Objects.equals(left.themePrimaryColor(), right.themePrimaryColor())
                && Objects.equals(left.themeHeaderBg(), right.themeHeaderBg())
                && Objects.equals(left.themeSiderBg(), right.themeSiderBg())
                && Objects.equals(left.defaultLocale(), right.defaultLocale())
                && Objects.equals(left.timezone(), right.timezone())
                && Objects.equals(left.copy(), right.copy())
                && Objects.equals(left.notificationTemplates(), right.notificationTemplates())
                && Objects.equals(left.glossary(), right.glossary());
    }

    private static String requiredDisplayText(String raw, String field, int maxLength) {
        String value = raw == null ? "" : raw.trim();
        if (value.isEmpty() || value.length() > maxLength) {
            throw new IllegalArgumentException(
                    field + " 长度必须在 1 到 " + maxLength + " 之间");
        }
        if (containsMarkupOrControl(value)) {
            throw new IllegalArgumentException(field + " 不能包含 HTML 标签或控制字符");
        }
        return value;
    }

    private static String requireColor(String raw, String field) {
        String value = raw == null ? "" : raw.trim();
        if (!COLOR_PATTERN.matcher(value).matches()) {
            throw new IllegalArgumentException(field + " 必须为 #RRGGBB 颜色值");
        }
        return value.toLowerCase(Locale.ROOT);
    }

    private static String requireLocale(String raw, String field) {
        String value = raw == null ? "" : raw.trim();
        if (!ALLOWED_LOCALES.contains(value)) {
            throw new IllegalArgumentException(field + " 必须为 zh-CN 或 en-US");
        }
        return value;
    }

    private static String requireTimezone(String raw) {
        String value = raw == null ? "" : raw.trim();
        if (value.isEmpty() || value.length() > MAX_TIMEZONE) {
            throw new IllegalArgumentException("timezone 长度必须在 1 到 " + MAX_TIMEZONE + " 之间");
        }
        try {
            ZoneId.of(value);
        } catch (DateTimeException ex) {
            throw new IllegalArgumentException("timezone 必须为合法 IANA 时区，例如 Asia/Shanghai");
        }
        return value;
    }

    private static Map<String, Map<String, String>> normalizeCopy(
            Map<String, Map<String, String>> raw) {
        if (raw == null || raw.isEmpty()) {
            return Map.of();
        }
        Map<String, Map<String, String>> normalized = new LinkedHashMap<>();
        for (Map.Entry<String, Map<String, String>> localeEntry : raw.entrySet()) {
            String locale = localeEntry.getKey() == null ? "" : localeEntry.getKey().trim();
            if (!ALLOWED_LOCALES.contains(locale)) {
                throw new IllegalArgumentException("copy 语言键必须为 zh-CN 或 en-US");
            }
            Map<String, String> entries = localeEntry.getValue();
            if (entries == null) {
                continue;
            }
            Map<String, String> values = new LinkedHashMap<>();
            for (Map.Entry<String, String> entry : entries.entrySet()) {
                String key = entry.getKey() == null ? "" : entry.getKey().trim();
                if (!ALLOWED_COPY_KEYS.contains(key)) {
                    throw new IllegalArgumentException(
                            "copy 文案键不在允许范围: " + key + "（允许: "
                                    + String.join(", ", ALLOWED_COPY_KEYS.stream().sorted().toList()) + "）");
                }
                String value = entry.getValue() == null ? "" : entry.getValue().trim();
                if (value.isEmpty() || value.length() > MAX_COPY_VALUE) {
                    throw new IllegalArgumentException(
                            "copy." + key + " 长度必须在 1 到 " + MAX_COPY_VALUE + " 之间");
                }
                if (containsMarkupOrControl(value)) {
                    throw new IllegalArgumentException("copy." + key + " 不能包含 HTML 标签或控制字符");
                }
                values.put(key, value);
            }
            if (!values.isEmpty()) {
                normalized.put(locale, Map.copyOf(values));
            }
        }
        return Map.copyOf(normalized);
    }

    private static Map<String, String> normalizeTemplateMap(
            Map<String, String> raw,
            String field,
            int maxValue,
            Set<String> allowedKeys) {
        if (raw == null || raw.isEmpty()) {
            return Map.of();
        }
        Map<String, String> normalized = new LinkedHashMap<>();
        for (Map.Entry<String, String> entry : raw.entrySet()) {
            String key = entry.getKey() == null ? "" : entry.getKey().trim();
            if (!allowedKeys.contains(key)) {
                throw new IllegalArgumentException(
                        field + " 键不在允许范围: " + key + "（允许: "
                                + String.join(", ", allowedKeys.stream().sorted().toList()) + "）");
            }
            String value = entry.getValue() == null ? "" : entry.getValue().trim();
            if (value.isEmpty() || value.length() > maxValue) {
                throw new IllegalArgumentException(
                        field + "." + key + " 长度必须在 1 到 " + maxValue + " 之间");
            }
            if (containsMarkupOrControl(value)) {
                throw new IllegalArgumentException(field + "." + key + " 不能包含 HTML 标签或控制字符");
            }
            normalized.put(key, value);
        }
        return Map.copyOf(normalized);
    }

    private static boolean containsMarkupOrControl(String value) {
        for (int index = 0; index < value.length(); index++) {
            char ch = value.charAt(index);
            if (ch == '<' || ch == '>' || Character.isISOControl(ch)) {
                return true;
            }
        }
        return false;
    }

    private void audit(
            TenantContext context,
            String action,
            PortalConfig before,
            PortalConfig after,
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
                "portal:" + context.regionId(),
                before == null ? "absent" : summary(before),
                summary(after),
                "ALLOW",
                reason,
                context.requestId(),
                context.userAgent(),
                clock.instant()));
    }

    private static String summary(PortalConfig config) {
        List<String> copyLocales = config.copy() == null
                ? List.of()
                : config.copy().keySet().stream().sorted().toList();
        return "brandName=" + config.brandName()
                + ";logoText=" + config.logoText()
                + ";primary=" + config.themePrimaryColor()
                + ";defaultLocale=" + config.defaultLocale()
                + ";timezone=" + config.timezone()
                + ";copyLocales=" + String.join(",", copyLocales)
                + ";notificationTemplates=" + (config.notificationTemplates() == null
                        ? 0 : config.notificationTemplates().size())
                + ";glossary=" + (config.glossary() == null ? 0 : config.glossary().size())
                + ";version=" + config.version();
    }
}
