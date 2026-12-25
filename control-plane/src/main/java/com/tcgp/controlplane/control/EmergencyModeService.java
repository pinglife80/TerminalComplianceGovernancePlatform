package com.tcgp.controlplane.control;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.AccessDeniedException;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Clock;
import java.time.Instant;
import java.util.Comparator;
import java.util.List;
import java.util.Locale;
import java.util.Optional;
import java.util.UUID;
import org.springframework.stereotype.Service;

/**
 * 应急模式服务（系统设计 §11.4）：只读模式与单区域摘流。
 *
 * <p>只读模式支持 GLOBAL（仅 ADMIN）与 REGION 作用域，生效期间冻结平台管理与数据面写接口；
 * 单区域摘流仅支持 REGION，生效期间数据面丢弃该区域新采集事件并保留统计。
 * 启停均需审批编号与第二复核人（不得与操作人相同），变更写审计。
 */
@Service
public class EmergencyModeService {

    private static final List<String> MODES = List.of(
            EmergencyMode.MODE_READ_ONLY,
            EmergencyMode.MODE_REGION_SHED);

    private final EmergencyModeStore store;
    private final AuditSink auditSink;
    private final Clock clock;

    public EmergencyModeService(EmergencyModeStore store, AuditSink auditSink, Clock clock) {
        this.store = store;
        this.auditSink = auditSink;
        this.clock = clock;
    }

    public EmergencyModeStatus status(TenantContext context, String mode) {
        return buildStatus(context.tenantId(), context.regionId(), requireMode(mode));
    }

    public boolean readOnlyEffective(UUID tenantId, UUID regionId) {
        return effective(tenantId, regionId, EmergencyMode.MODE_READ_ONLY).active();
    }

    public boolean regionShedEffective(UUID tenantId, UUID regionId) {
        return effective(tenantId, regionId, EmergencyMode.MODE_REGION_SHED).active();
    }

    public EffectiveEmergencyMode effective(UUID tenantId, UUID regionId, String mode) {
        String normalizedMode = requireMode(mode);
        boolean global = false;
        boolean region = false;
        Instant updatedAt = null;
        for (EmergencyMode item : store.listForRegion(tenantId, regionId)) {
            if (!item.mode().equals(normalizedMode) || !item.enabled()) {
                continue;
            }
            if (updatedAt == null || item.updatedAt().isAfter(updatedAt)) {
                updatedAt = item.updatedAt();
            }
            if (item.global()) {
                global = true;
            } else if (regionId.equals(item.regionId())) {
                region = true;
            }
        }
        boolean active = EmergencyMode.MODE_REGION_SHED.equals(normalizedMode)
                ? region
                : global || region;
        return new EffectiveEmergencyMode(active, global, region, updatedAt);
    }

    public EmergencyModeStatus switchMode(
            TenantContext context, String mode, EmergencyModeRequest request) {
        String normalizedMode = requireMode(mode);
        if (request == null || request.enabled() == null) {
            throw new IllegalArgumentException("enabled 必填");
        }
        String scope = normalizeScope(normalizedMode, request.scope());
        String reason = requiredText(request.reason(), "reason", 500);
        String approvalId = requiredText(request.approvalId(), "approvalId", 128);
        String secondApprover = requiredText(request.secondApprover(), "secondApprover", 128);
        if (secondApprover.equalsIgnoreCase(trim(context.userId()))) {
            throw new IllegalArgumentException("secondApprover 不得与操作人相同（需双人复核）");
        }
        UUID regionId = resolveRegion(context, normalizedMode, scope, request.regionId());
        if (EmergencyMode.SCOPE_GLOBAL.equals(scope) && !isAdmin(context)) {
            throw new AccessDeniedException(
                    Permission.CONTROL_EMERGENCY_STOP,
                    context.tenantId(),
                    context.regionId(),
                    AccessDeniedException.PERMISSION_DENIED);
        }
        Optional<EmergencyMode> existing = store.findByScope(
                context.tenantId(), normalizedMode, scope, regionId);
        if (!request.enabled() && existing.isEmpty()) {
            throw new EmergencyModeNotFoundException(normalizedMode);
        }
        Instant now = clock.instant();
        EmergencyMode previous = existing.orElse(null);
        EmergencyMode updated = new EmergencyMode(
                previous == null ? UUID.randomUUID() : previous.modeId(),
                context.tenantId(),
                normalizedMode,
                scope,
                regionId,
                request.enabled(),
                reason,
                approvalId,
                secondApprover,
                trim(context.userId()),
                previous == null ? now : previous.createdAt(),
                now,
                previous == null ? 1 : previous.version() + 1);
        store.save(updated);
        String action = (EmergencyMode.MODE_READ_ONLY.equals(normalizedMode)
                ? "control.read_only."
                : "control.region_shed.") + (updated.enabled() ? "engage" : "release");
        audit(context, action, updated, previous == null ? null : summary(previous));
        return buildStatus(context.tenantId(), context.regionId(), normalizedMode);
    }

    private EmergencyModeStatus buildStatus(UUID tenantId, UUID regionId, String mode) {
        List<EmergencyModeView> items = store.listForRegion(tenantId, regionId).stream()
                .filter(item -> item.mode().equals(mode))
                .sorted(Comparator.comparing(EmergencyMode::scope)
                        .thenComparing(item -> item.regionId().toString()))
                .map(EmergencyModeView::from)
                .toList();
        return new EmergencyModeStatus(
                tenantId, regionId, mode, items, effective(tenantId, regionId, mode));
    }

    private static String requireMode(String raw) {
        String normalized = trim(raw).toUpperCase(Locale.ROOT);
        if (!MODES.contains(normalized)) {
            throw new IllegalArgumentException("mode 必须为 READ_ONLY 或 REGION_SHED");
        }
        return normalized;
    }

    private static String normalizeScope(String mode, String raw) {
        String normalized = trim(raw).toUpperCase(Locale.ROOT);
        if (normalized.isEmpty()) {
            normalized = EmergencyMode.SCOPE_REGION;
        }
        if (EmergencyMode.MODE_REGION_SHED.equals(mode)) {
            if (!EmergencyMode.SCOPE_REGION.equals(normalized)) {
                throw new IllegalArgumentException("单区域摘流仅支持 REGION 作用域");
            }
            return normalized;
        }
        if (!EmergencyMode.SCOPE_GLOBAL.equals(normalized)
                && !EmergencyMode.SCOPE_REGION.equals(normalized)) {
            throw new IllegalArgumentException("只读模式 scope 必须为 GLOBAL 或 REGION");
        }
        return normalized;
    }

    private static UUID resolveRegion(
            TenantContext context, String mode, String scope, String rawRegionId) {
        String regionText = trim(rawRegionId);
        if (EmergencyMode.SCOPE_GLOBAL.equals(scope)) {
            if (!regionText.isEmpty()) {
                throw new IllegalArgumentException("GLOBAL 不得指定 regionId");
            }
            return EmergencyMode.GLOBAL_REGION_SENTINEL;
        }
        if (regionText.isEmpty()) {
            return context.regionId();
        }
        UUID requested;
        try {
            requested = UUID.fromString(regionText);
        } catch (IllegalArgumentException ex) {
            throw new IllegalArgumentException("regionId 必须为 UUID");
        }
        if (!requested.equals(context.regionId())) {
            throw new AccessDeniedException(
                    Permission.CONTROL_EMERGENCY_STOP,
                    context.tenantId(),
                    requested,
                    AccessDeniedException.DATA_SCOPE_MISMATCH);
        }
        return requested;
    }

    private static boolean isAdmin(TenantContext context) {
        return context.roles().contains(Role.ADMIN);
    }

    private static String requiredText(String raw, String field, int maxLength) {
        String value = trim(raw);
        if (value.isEmpty() || value.length() > maxLength) {
            throw new IllegalArgumentException(field + " 长度必须在 1 到 " + maxLength + " 之间");
        }
        return value;
    }

    private static String trim(String value) {
        return value == null ? "" : value.trim();
    }

    private static String summary(EmergencyMode mode) {
        return "mode=" + mode.mode()
                + ";scope=" + mode.scope()
                + ";regionId=" + mode.regionId()
                + ";enabled=" + mode.enabled()
                + ";version=" + mode.version()
                + ";approvalId=" + mode.approvalId()
                + ";approvedBy=" + mode.approvedBy()
                + ";reason=" + mode.reason();
    }

    private void audit(
            TenantContext context, String action, EmergencyMode mode, String beforeState) {
        String resource = (EmergencyMode.MODE_READ_ONLY.equals(mode.mode())
                ? "read-only:"
                : "region-shed:") + mode.modeId();
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                resource,
                beforeState,
                summary(mode),
                "ALLOW",
                "",
                context.requestId(),
                context.userAgent(),
                Instant.now()));
    }
}
