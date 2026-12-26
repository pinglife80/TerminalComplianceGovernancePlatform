package com.tcgp.controlplane.security;

import java.util.LinkedHashSet;
import java.util.Set;
import java.util.UUID;

/**
 * 请求级租户、区域与设备组数据域上下文，由 {@link TenantContextFilter} 解析后放入请求属性。
 *
 * <p>设备组为空或不含 {@code *} 表示无设备组限制（保持既有租户/区域范围行为）；否则主体仅可访问列出的设备组。
 */
public record TenantContext(
        UUID tenantId,
        UUID regionId,
        String userId,
        Set<Role> roles,
        String requestId,
        String userAgent,
        String sessionId,
        Set<String> deviceGroups) {

    public static final String ATTRIBUTE = "tenantContext";
    public static final String ALL_DEVICE_GROUPS = "*";

    public TenantContext {
        roles = roles == null ? Set.of() : Set.copyOf(roles);
        Set<String> normalized = new LinkedHashSet<>();
        if (deviceGroups != null) {
            for (String group : deviceGroups) {
                if (group == null) {
                    continue;
                }
                String trimmed = group.trim();
                if (!trimmed.isEmpty()) {
                    normalized.add(trimmed);
                }
            }
        }
        deviceGroups = Set.copyOf(normalized);
    }

    public TenantContext(
            UUID tenantId,
            UUID regionId,
            String userId,
            Set<Role> roles,
            String requestId,
            String userAgent,
            String sessionId) {
        this(tenantId, regionId, userId, roles, requestId, userAgent, sessionId, Set.of());
    }

    public TenantContext(
            UUID tenantId, UUID regionId, String userId, Set<Role> roles, String requestId) {
        this(tenantId, regionId, userId, roles, requestId, null, null, Set.of());
    }

    public TenantContext(
            UUID tenantId,
            UUID regionId,
            String userId,
            Set<Role> roles,
            String requestId,
            String userAgent) {
        this(tenantId, regionId, userId, roles, requestId, userAgent, null, Set.of());
    }

    /**
     * 返回受限设备组集合；空集合表示主体无设备组限制。
     */
    public Set<String> restrictedDeviceGroups() {
        if (deviceGroups.isEmpty() || deviceGroups.contains(ALL_DEVICE_GROUPS)) {
            return Set.of();
        }
        return deviceGroups;
    }

    public boolean deviceGroupRestricted() {
        return !restrictedDeviceGroups().isEmpty();
    }

    public boolean deviceGroupAllowed(String deviceGroup) {
        Set<String> restricted = restrictedDeviceGroups();
        if (restricted.isEmpty()) {
            return true;
        }
        return deviceGroup != null && restricted.contains(deviceGroup.trim());
    }
}
