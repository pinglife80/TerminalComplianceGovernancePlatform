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
    AUDIT_ARCHIVE("audit", "archive"),
    AUDIT_DELETE("audit", "archive:delete"),
    FALSE_POSITIVE_READ("false_positive", "read"),
    FALSE_POSITIVE_WRITE("false_positive", "write"),
    REPORT_READ("report", "read"),
    REPORT_WRITE("report", "write"),
    REPORT_EXPORT("report", "export"),
    NODE_READ("node", "read"),
    NODE_WRITE("node", "write"),
    TENANT_READ("tenant", "read"),
    TENANT_WRITE("tenant", "write"),
    REGION_READ("region", "read"),
    REGION_WRITE("region", "write"),
    CONFIG_READ("config", "read"),
    CONFIG_WRITE("config", "write"),
    MODEL_READ("model", "read"),
    MODEL_WRITE("model", "write"),
    SLO_READ("slo", "read"),
    SLO_WRITE("slo", "write"),
    DATASOURCE_READ("datasource", "read"),
    DATASOURCE_WRITE("datasource", "write"),
    TASK_READ("task", "read"),
    TASK_WRITE("task", "write"),
    CONTROL_EMERGENCY_STOP("control", "emergency_stop"),
    AUTH_BREAKGLASS("auth", "breakglass"),
    AUTH_API_KEY("auth", "api_key:manage"),
    ACCESS_READ("access", "read");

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
