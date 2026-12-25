package com.tcgp.controlplane.portal;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.portal.PortalModels.PortalConfig;
import com.tcgp.controlplane.portal.PortalModels.PortalConfigUpdateRequest;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Clock;
import java.time.DateTimeException;
import java.time.Instant;
import java.time.ZoneId;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.regex.Pattern;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

/**
 * 门户品牌、主题与文案配置服务（FR-POR-02/03、系统设计 §5.12）：
 * 按租户/区域读取与更新品牌名称、标识、主题色、默认语言/时区与文案覆盖；
 * 所有写操作写 portal.config.update / portal.config.reset 审计（不含 L3 明文）。
 */
@Service
public class PortalConfigService {

    public static final String LOCALE_ZH = "zh-CN";
    public static final String LOCALE_EN = "en-US";
    public static final Set<String> ALLOWED_LOCALES = Set.of(LOCALE_ZH, LOCALE_EN);
    public static final Set<String> ALLOWED_COPY_KEYS = Set.of(
            "app.title", "login.title", "login.subtitle", "login.button", "notice.banner");
    private static final Pattern COLOR_PATTERN = Pattern.compile("^#[0-9a-fA-F]{6}$");
    private static final int MAX_BRAND_NAME = 64;
    private static final int MAX_LOGO_TEXT = 16;
    private static final int MAX_TIMEZONE = 64;
    private static final int MAX_COPY_VALUE = 200;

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

    @Transactional
    public PortalConfig update(TenantContext context, PortalConfigUpdateRequest request) {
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
        store.scope(context.tenantId(), context.regionId());
        PortalConfig existing = store.find(context.tenantId(), context.regionId()).orElse(null);
        Instant now = clock.instant();
        int version = existing == null ? 1 : existing.version() + 1;
        PortalConfig saved = store.save(new PortalConfig(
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
                version,
                context.userId(),
                now));
        audit(context, "portal.config.update", existing, saved, "update");
        return saved;
    }

    @Transactional
    public PortalConfig reset(TenantContext context) {
        store.scope(context.tenantId(), context.regionId());
        PortalConfig existing = store.find(context.tenantId(), context.regionId()).orElse(null);
        Instant now = clock.instant();
        PortalConfig defaults = PortalConfig.defaults(context.tenantId(), context.regionId());
        PortalConfig saved = store.save(new PortalConfig(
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
                existing == null ? 1 : existing.version() + 1,
                context.userId(),
                now));
        audit(context, "portal.config.reset", existing, saved, "reset");
        return saved;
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
                + ";version=" + config.version();
    }
}
