package com.tcgp.controlplane.audit;

import org.slf4j.MDC;

/**
 * 请求级审计上下文（FR-AUD-01）：把已脱敏/哈希后的会话标识从认证过滤器传递到审计事件构造，
 * 避免每个业务服务重复透传会话参数；不保存原始 Cookie 会话令牌。
 */
public final class AuditRequestContext {

    public static final String SESSION_MDC_KEY = "auditSessionId";

    private AuditRequestContext() {
    }

    public static String currentSessionId() {
        String value = MDC.get(SESSION_MDC_KEY);
        if (value == null || value.isBlank()) {
            return null;
        }
        return value.trim();
    }
}
