package com.tcgp.controlplane.audit;

import java.time.Instant;
import java.util.UUID;

/**
 * 审计组合查询条件：数据域 + 时间 + 用户 + 动作 + 资源，分页返回。
 */
public record AuditQuery(
        UUID tenantId,
        UUID regionId,
        Instant from,
        Instant to,
        String actor,
        String action,
        String resource,
        int page,
        int pageSize) {

    public static final int MAX_PAGE_SIZE = 200;

    public AuditQuery {
        page = Math.max(page, 1);
        pageSize = pageSize <= 0 ? 20 : Math.min(pageSize, MAX_PAGE_SIZE);
    }
}
