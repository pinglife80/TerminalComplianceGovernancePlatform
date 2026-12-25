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
import java.util.regex.Pattern;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

/**
 * 急停开关服务（系统设计 §5.11/§6.2/§8.2/§11.4）：全局、区域、设备组级停止自动处置；
 * 高风险操作要求审批编号与第二复核人（不得与操作人相同），变更写审计并持久化供数据面 10 秒内同步生效。
 */
@Service
public class EmergencyStopService {

    private static final Pattern DEVICE_GROUP_PATTERN = Pattern.compile("^[A-Za-z0-9_-]{1,64}$");
    private static final List<String> SCOPES = List.of(
            EmergencyStop.SCOPE_GLOBAL,
            EmergencyStop.SCOPE_REGION,
            EmergencyStop.SCOPE_DEVICE_GROUP);

    private final EmergencyStopStore store;
    private final EmergencyModeService modeService;
    private final AuditSink auditSink;
    private final Clock clock;

    public EmergencyStopService(
            EmergencyStopStore store,
            EmergencyModeService modeService,
            AuditSink auditSink,
            Clock clock) {
        this.store = store;
        this.modeService = modeService;
        this.auditSink = auditSink;
        this.clock = clock;
    }

    public EmergencyStopStatus status(TenantContext context) {
        return buildStatus(context.tenantId(), context.regionId());
    }

    public EmergencyStopStatus switchStop(
            TenantContext context, EmergencyStopRequest request) {
        if (request == null || request.enabled() == null) {
            throw new IllegalArgumentException("enabled 必填");
        }
        String scope = normalizeScope(request.scope());
        String reason = requiredText(request.reason(), "reason", 500);
        String approvalId = requiredText(request.approvalId(), "approvalId", 128);
        String secondApprover = requiredText(request.secondApprover(), "secondApprover", 128);
        if (secondApprover.equalsIgnoreCase(trim(context.userId()))) {
            throw new IllegalArgumentException("secondApprover 不得与操作人相同（需双人复核）");
        }
        UUID regionId = resolveRegion(context, scope, request.regionId());
        String deviceGroup = resolveDeviceGroup(scope, request.deviceGroup());
        if (EmergencyStop.SCOPE_GLOBAL.equals(scope) && !isAdmin(context)) {
            throw new AccessDeniedException(
                    Permission.CONTROL_EMERGENCY_STOP,
                    context.tenantId(),
                    context.regionId(),
                    AccessDeniedException.PERMISSION_DENIED);
        }

        Optional<EmergencyStop> existing = store.findByScope(
                context.tenantId(), scope, regionId, deviceGroup);
        if (!request.enabled() && existing.isEmpty()) {
            throw new EmergencyStopNotFoundException(scope);
        }
        Instant now = clock.instant();
        EmergencyStop previous = existing.orElse(null);
        EmergencyStop updated = new EmergencyStop(
                previous == null ? UUID.randomUUID() : previous.stopId(),
                context.tenantId(),
                scope,
                regionId,
                deviceGroup,
                request.enabled(),
                reason,
                approvalId,
                secondApprover,
                trim(context.userId()),
                previous == null ? now : previous.createdAt(),
                now,
                previous == null ? 1 : previous.version() + 1);
        store.save(updated);
        String action = updated.enabled()
                ? "control.emergency_stop.engage"
                : "control.emergency_stop.release";
        audit(context, action, updated, previous == null ? null : summary(previous));
        return buildStatus(context.tenantId(), context.regionId());
    }

    private EmergencyStopStatus buildStatus(UUID tenantId, UUID regionId) {
        List<EmergencyStopView> items = store.listForRegion(tenantId, regionId).stream()
                .sorted(Comparator.comparing(EmergencyStop::scope)
                        .thenComparing(stop -> stop.regionId().toString())
                        .thenComparing(EmergencyStop::deviceGroup))
                .map(EmergencyStopView::from)
                .toList();
        boolean global = false;
        boolean region = false;
        Instant updatedAt = null;
        List<String> groups = new java.util.ArrayList<>();
        for (EmergencyStop stop : store.listForRegion(tenantId, regionId)) {
            if (!stop.enabled()) {
                continue;
            }
            if (updatedAt == null || stop.updatedAt().isAfter(updatedAt)) {
                updatedAt = stop.updatedAt();
            }
            switch (stop.scope()) {
                case EmergencyStop.SCOPE_GLOBAL -> global = true;
                case EmergencyStop.SCOPE_REGION -> {
                    if (regionId.equals(stop.regionId())) {
                        region = true;
                    }
                }
                case EmergencyStop.SCOPE_DEVICE_GROUP -> {
                    if (regionId.equals(stop.regionId()) && !groups.contains(stop.deviceGroup())) {
                        groups.add(stop.deviceGroup());
                    }
                }
                default -> {
                    // 迁移约束已限制枚举值。
                }
            }
        }
        groups.sort(String::compareTo);
        EffectiveEmergencyStop effective = new EffectiveEmergencyStop(
                tenantId,
                regionId,
                global || region || !groups.isEmpty(),
                global,
                region,
                List.copyOf(groups),
                updatedAt);
        return new EmergencyStopStatus(
                tenantId,
                regionId,
                items,
                effective,
                modeService != null && modeService.readOnlyEffective(tenantId, regionId),
                modeService != null && modeService.regionShedEffective(tenantId, regionId));
    }

    private static String normalizeScope(String raw) {
        String normalized = trim(raw).toUpperCase(Locale.ROOT);
        if (!SCOPES.contains(normalized)) {
            throw new IllegalArgumentException("scope 必须为 GLOBAL、REGION 或 DEVICE_GROUP");
        }
        return normalized;
    }

    private static UUID resolveRegion(TenantContext context, String scope, String rawRegionId) {
        String regionText = trim(rawRegionId);
        if (EmergencyStop.SCOPE_GLOBAL.equals(scope)) {
            if (!regionText.isEmpty()) {
                throw new IllegalArgumentException("GLOBAL 急停不得指定 regionId");
            }
            return EmergencyStop.GLOBAL_REGION_SENTINEL;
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

    private static String resolveDeviceGroup(String scope, String raw) {
        String deviceGroup = trim(raw);
        if (EmergencyStop.SCOPE_DEVICE_GROUP.equals(scope)) {
            if (deviceGroup.isEmpty() || !DEVICE_GROUP_PATTERN.matcher(deviceGroup).matches()) {
                throw new IllegalArgumentException(
                        "deviceGroup 仅允许字母、数字、下划线、连字符（1-64 字符）");
            }
            return deviceGroup;
        }
        if (!deviceGroup.isEmpty()) {
            throw new IllegalArgumentException("仅 DEVICE_GROUP 急停可指定 deviceGroup");
        }
        return "";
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

    private static String summary(EmergencyStop stop) {
        return "scope=" + stop.scope()
                + ";regionId=" + stop.regionId()
                + ";deviceGroup=" + stop.deviceGroup()
                + ";enabled=" + stop.enabled()
                + ";version=" + stop.version()
                + ";approvalId=" + stop.approvalId()
                + ";approvedBy=" + stop.approvedBy()
                + ";reason=" + stop.reason();
    }

    private void audit(
            TenantContext context, String action, EmergencyStop stop, String beforeState) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                "emergency-stop:" + stop.stopId(),
                beforeState,
                summary(stop),
                "ALLOW",
                "",
                context.requestId(),
                context.userAgent(),
                Instant.now()));
    }
}
