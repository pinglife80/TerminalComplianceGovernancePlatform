package com.tcgp.controlplane.security;

/**
 * RBAC 权限点，命名遵循 {@code resource:action}，覆盖设备、规则、策略、名单、处置与审计。
 */
public enum Permission {
    DEVICE_READ("device", "read"),
    DEVICE_WRITE("device", "write"),
    DEVICE_SENSITIVE_READ("device", "sensitive:read"),
    RULE_READ("rule", "read"),
    RULE_WRITE("rule", "write"),
    POLICY_READ("policy", "read"),
    POLICY_WRITE("policy", "write"),
    LIST_READ("list", "read"),
    LIST_WRITE("list", "write"),
    ENFORCEMENT_READ("enforcement", "read"),
    ENFORCEMENT_EXECUTE("enforcement", "execute"),
    ALERT_READ("alert", "read"),
    ALERT_WRITE("alert", "write"),
    AUDIT_READ("audit", "read"),
    AUDIT_EXPORT("audit", "export"),
    AUTH_BREAKGLASS("auth", "breakglass");

    private final String resource;
    private final String action;

    Permission(String resource, String action) {
        this.resource = resource;
        this.action = action;
    }

    public String resource() {
        return resource;
    }

    public String action() {
        return action;
    }

    public String id() {
        return resource + ":" + action;
    }
}
