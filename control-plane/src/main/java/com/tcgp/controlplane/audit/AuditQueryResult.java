package com.tcgp.controlplane.audit;

import java.util.List;

/**
 * 审计查询结果，{@code total} 为过滤后的总数。
 */
public record AuditQueryResult(
        List<AuditRecord> records,
        long total,
        int page,
        int pageSize,
        String nextCursor,
        int limit) {

    public AuditQueryResult(List<AuditRecord> records, long total, int page, int pageSize) {
        this(records, total, page, pageSize, null, 0);
    }

    public AuditQueryResult {
        records = records == null ? List.of() : List.copyOf(records);
    }
}
