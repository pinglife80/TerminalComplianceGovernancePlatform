package com.tcgp.controlplane.governance;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Clock;
import java.time.DateTimeException;
import java.time.Instant;
import java.time.ZoneId;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Set;
import java.util.UUID;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

/**
 * 租户与区域治理服务（FR-GOV-01、系统设计 §5.11/§6.2）：
 * 租户初始化、当前租户区域元数据查询与更新（时区、数据留存、跨境策略、启停），
 * 所有写操作要求 ADMIN 并写审计；区域元数据按当前会话租户隔离，跨区域请求由授权层拒绝并审计。
 */
@Service
public class TenantRegionService {

    private static final int MAX_NAME_LENGTH = 128;
    private static final int MIN_RETENTION_DAYS = 1;
    private static final int MAX_RETENTION_DAYS = 3650;
    private static final int DEFAULT_RETENTION_DAYS = 365;
    private static final String DEFAULT_TIMEZONE = "UTC";
    private static final String DEFAULT_CROSS_BORDER_POLICY = "DENY";
    private static final Set<String> CROSS_BORDER_POLICIES = Set.of("ALLOW", "DENY", "REVIEW");
    private static final Set<String> STATUSES = Set.of("ACTIVE", "SUSPENDED");

    private final TenantRegionStore store;
    private final AuditSink auditSink;
    private final Clock clock;

    public TenantRegionService(TenantRegionStore store, AuditSink auditSink, Clock clock) {
        this.store = store;
        this.auditSink = auditSink;
        this.clock = clock;
    }

    public TenantPage listTenants(TenantContext context, int page, int pageSize) {
        if (page > 1) {
            return new TenantPage(List.of(), page, pageSize, 1);
        }
        Tenant tenant = store.findTenant(context.tenantId()).orElseGet(() -> defaultTenant(context));
        List<Region> stored = store.listRegions(context.tenantId());
        List<Region> regions = new ArrayList<>(stored);
        boolean containsCurrent = stored.stream()
                .anyMatch(region -> region.regionId().equals(context.regionId()));
        if (!containsCurrent) {
            regions.add(defaultRegion(context));
        }
        List<RegionView> views = regions.stream()
                .map(RegionView::from)
                .sorted((left, right) -> left.name().compareTo(right.name()))
                .toList();
        return new TenantPage(List.of(toView(tenant, views)), page, pageSize, 1);
    }

    public TenantView createTenant(TenantContext context, TenantCreateRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("请求正文不能为空");
        }
        String name = normalizeName(request.name(), "name");
        String regionName = request.regionName() == null || request.regionName().isBlank()
                ? name
                : normalizeName(request.regionName(), "regionName");
        String timezone = request.timezone() == null || request.timezone().isBlank()
                ? DEFAULT_TIMEZONE
                : normalizeTimezone(request.timezone());
        int retentionDays = request.dataRetentionDays() == null
                ? DEFAULT_RETENTION_DAYS
                : normalizeRetentionDays(request.dataRetentionDays());
        String crossBorderPolicy = request.crossBorderPolicy() == null
                || request.crossBorderPolicy().isBlank()
                ? DEFAULT_CROSS_BORDER_POLICY
                : normalizeCrossBorderPolicy(request.crossBorderPolicy());
        if (store.findTenant(context.tenantId()).isPresent()) {
            throw new GovernanceConflictException("当前租户已初始化");
        }
        Instant now = clock.instant();
        Tenant tenant = new Tenant(
                context.tenantId(),
                name,
                "ACTIVE",
                context.userId(),
                context.userId(),
                now,
                now,
                1);
        store.saveTenant(tenant);
        Region region = store.findRegion(context.tenantId(), context.regionId())
                .orElseGet(() -> {
                    Region created = new Region(
                            context.tenantId(),
                            context.regionId(),
                            regionName,
                            timezone,
                            retentionDays,
                            crossBorderPolicy,
                            "ACTIVE",
                            context.userId(),
                            context.userId(),
                            now,
                            now,
                            1);
                    store.saveRegion(created);
                    return created;
                });
        audit(context, "tenant.create", "tenant:" + tenant.tenantId(), null,
                "name=" + tenant.name()
                        + ";status=" + tenant.status()
                        + ";regionId=" + region.regionId()
                        + ";regionName=" + region.name()
                        + ";timezone=" + region.timezone()
                        + ";retentionDays=" + region.dataRetentionDays()
                        + ";crossBorderPolicy=" + region.crossBorderPolicy());
        List<RegionView> regions = store.listRegions(context.tenantId()).stream()
                .map(RegionView::from)
                .toList();
        if (regions.isEmpty()) {
            regions = List.of(RegionView.from(region));
        }
        return toView(tenant, regions);
    }

    public RegionView getRegion(TenantContext context, UUID regionId) {
        Region region = store.findRegion(context.tenantId(), regionId)
                .orElseGet(() -> defaultRegion(context));
        return RegionView.from(region);
    }

    public RegionView updateRegion(
            TenantContext context, UUID regionId, RegionUpdateRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("请求正文不能为空");
        }
        boolean hasUpdate = request.name() != null
                || request.timezone() != null
                || request.dataRetentionDays() != null
                || request.crossBorderPolicy() != null
                || request.status() != null;
        if (!hasUpdate) {
            throw new IllegalArgumentException("至少提供一个可更新字段");
        }
        Instant now = clock.instant();
        Tenant tenant = store.findTenant(context.tenantId()).orElseGet(() -> {
            Tenant created = new Tenant(
                    context.tenantId(),
                    context.tenantId().toString(),
                    "ACTIVE",
                    "system",
                    "system",
                    now,
                    now,
                    1);
            return store.saveTenant(created);
        });
        Region stored = store.findRegion(context.tenantId(), regionId).orElse(null);
        Region existing = stored != null ? stored : defaultRegion(context);
        String name = request.name() == null
                ? existing.name()
                : normalizeName(request.name(), "name");
        String timezone = request.timezone() == null
                ? existing.timezone()
                : normalizeTimezone(request.timezone());
        int retentionDays = request.dataRetentionDays() == null
                ? existing.dataRetentionDays()
                : normalizeRetentionDays(request.dataRetentionDays());
        String crossBorderPolicy = request.crossBorderPolicy() == null
                ? existing.crossBorderPolicy()
                : normalizeCrossBorderPolicy(request.crossBorderPolicy());
        String status = request.status() == null
                ? existing.status()
                : normalizeStatus(request.status());
        Region updated = new Region(
                tenant.tenantId(),
                regionId,
                name,
                timezone,
                retentionDays,
                crossBorderPolicy,
                status,
                stored != null ? stored.createdBy() : context.userId(),
                context.userId(),
                stored != null ? stored.createdAt() : now,
                now,
                existing.version() + 1);
        store.saveRegion(updated);
        String before = stored == null ? null : summary(stored);
        audit(context, "region.update", "region:" + regionId, before, summary(updated));
        return RegionView.from(updated);
    }

    private Tenant defaultTenant(TenantContext context) {
        Instant now = clock.instant();
        return new Tenant(
                context.tenantId(),
                context.tenantId().toString(),
                "ACTIVE",
                "system",
                "system",
                now,
                now,
                0);
    }

    private Region defaultRegion(TenantContext context) {
        Instant now = clock.instant();
        return new Region(
                context.tenantId(),
                context.regionId(),
                context.regionId().toString(),
                DEFAULT_TIMEZONE,
                DEFAULT_RETENTION_DAYS,
                DEFAULT_CROSS_BORDER_POLICY,
                "ACTIVE",
                "system",
                "system",
                now,
                now,
                0);
    }

    private static TenantView toView(Tenant tenant, List<RegionView> regions) {
        return new TenantView(
                tenant.tenantId(),
                tenant.name(),
                tenant.status(),
                regions,
                tenant.createdBy(),
                tenant.updatedBy(),
                tenant.createdAt(),
                tenant.updatedAt(),
                tenant.version());
    }

    private static String normalizeName(String raw, String field) {
        if (!StringUtils.hasText(raw)) {
            throw new IllegalArgumentException(field + " 不能为空");
        }
        String trimmed = raw.trim();
        if (trimmed.length() > MAX_NAME_LENGTH) {
            throw new IllegalArgumentException(field + " 不能超过 " + MAX_NAME_LENGTH + " 字符");
        }
        return trimmed;
    }

    private static String normalizeTimezone(String raw) {
        String trimmed = raw.trim();
        if (trimmed.isEmpty() || trimmed.length() > 64) {
            throw new IllegalArgumentException("timezone 必须为 1-64 字符的 IANA 时区标识");
        }
        try {
            ZoneId.of(trimmed);
        } catch (DateTimeException ex) {
            throw new IllegalArgumentException("timezone 非法：" + trimmed);
        }
        return trimmed;
    }

    private static int normalizeRetentionDays(int days) {
        if (days < MIN_RETENTION_DAYS || days > MAX_RETENTION_DAYS) {
            throw new IllegalArgumentException(
                    "dataRetentionDays 必须在 " + MIN_RETENTION_DAYS + " 到 "
                            + MAX_RETENTION_DAYS + " 之间");
        }
        return days;
    }

    private static String normalizeCrossBorderPolicy(String raw) {
        String normalized = raw.trim().toUpperCase(Locale.ROOT);
        if (!CROSS_BORDER_POLICIES.contains(normalized)) {
            throw new IllegalArgumentException("crossBorderPolicy 仅支持 ALLOW/DENY/REVIEW");
        }
        return normalized;
    }

    private static String normalizeStatus(String raw) {
        String normalized = raw.trim().toUpperCase(Locale.ROOT);
        if (!STATUSES.contains(normalized)) {
            throw new IllegalArgumentException("status 仅支持 ACTIVE/SUSPENDED");
        }
        return normalized;
    }

    private static String summary(Region region) {
        return "name=" + region.name()
                + ";timezone=" + region.timezone()
                + ";retentionDays=" + region.dataRetentionDays()
                + ";crossBorderPolicy=" + region.crossBorderPolicy()
                + ";status=" + region.status();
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
