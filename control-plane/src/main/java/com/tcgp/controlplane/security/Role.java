package com.tcgp.controlplane.security;

import java.util.Collections;
import java.util.EnumSet;
import java.util.Locale;
import java.util.Optional;
import java.util.Set;

/**
 * 内置角色到权限点的映射。真实 IdP 接入前由开发桩通过 {@code X-Roles} 请求头声明。
 */
public enum Role {
    VIEWER(EnumSet.of(
            Permission.DEVICE_READ,
            Permission.RULE_READ,
            Permission.POLICY_READ,
            Permission.NODE_READ,
            Permission.TENANT_READ,
            Permission.REGION_READ,
            Permission.CONFIG_READ,
            Permission.MODEL_READ,
            Permission.SLO_READ,
            Permission.DATASOURCE_READ,
            Permission.TASK_READ,
            Permission.LIST_READ,
            Permission.ENFORCEMENT_READ,
            Permission.ALERT_READ,
            Permission.AUDIT_READ,
            Permission.FALSE_POSITIVE_READ,
            Permission.REPORT_READ)),
    OPERATOR(EnumSet.of(
            Permission.DEVICE_READ,
            Permission.DEVICE_WRITE,
            Permission.DEVICE_SENSITIVE_READ,
            Permission.RULE_READ,
            Permission.POLICY_READ,
            Permission.NODE_READ,
            Permission.TENANT_READ,
            Permission.REGION_READ,
            Permission.CONFIG_READ,
            Permission.MODEL_READ,
            Permission.SLO_READ,
            Permission.DATASOURCE_READ,
            Permission.DATASOURCE_WRITE,
            Permission.TASK_READ,
            Permission.TASK_WRITE,
            Permission.CONTROL_EMERGENCY_STOP,
            Permission.LIST_READ,
            Permission.LIST_WRITE,
            Permission.ENFORCEMENT_READ,
            Permission.ENFORCEMENT_EXECUTE,
            Permission.ALERT_READ,
            Permission.ALERT_WRITE,
            Permission.AUDIT_READ,
            Permission.FALSE_POSITIVE_READ,
            Permission.FALSE_POSITIVE_WRITE,
            Permission.REPORT_READ,
            Permission.REPORT_WRITE)),
    AUDITOR(EnumSet.of(
            Permission.DEVICE_READ,
            Permission.RULE_READ,
            Permission.POLICY_READ,
            Permission.NODE_READ,
            Permission.TENANT_READ,
            Permission.REGION_READ,
            Permission.CONFIG_READ,
            Permission.MODEL_READ,
            Permission.SLO_READ,
            Permission.DATASOURCE_READ,
            Permission.TASK_READ,
            Permission.LIST_READ,
            Permission.ENFORCEMENT_READ,
            Permission.ALERT_READ,
            Permission.AUDIT_READ,
            Permission.AUDIT_EXPORT,
            Permission.FALSE_POSITIVE_READ,
            Permission.REPORT_READ,
            Permission.REPORT_EXPORT)),
    ADMIN(EnumSet.allOf(Permission.class));

    private final Set<Permission> permissions;

    Role(Set<Permission> permissions) {
        this.permissions = Collections.unmodifiableSet(permissions);
    }

    public Set<Permission> permissions() {
        return permissions;
    }

    public boolean allows(Permission permission) {
        return permissions.contains(permission);
    }

    /**
     * 解析角色名，大小写不敏感，并兼容 {@code ROLE_} 前缀。
     */
    public static Optional<Role> from(String raw) {
        if (raw == null) {
            return Optional.empty();
        }
        String normalized = raw.trim().toUpperCase(Locale.ROOT);
        if (normalized.startsWith("ROLE_")) {
            normalized = normalized.substring("ROLE_".length());
        }
        if (normalized.isEmpty()) {
            return Optional.empty();
        }
        try {
            return Optional.of(Role.valueOf(normalized));
        } catch (IllegalArgumentException ex) {
            return Optional.empty();
        }
    }
}
