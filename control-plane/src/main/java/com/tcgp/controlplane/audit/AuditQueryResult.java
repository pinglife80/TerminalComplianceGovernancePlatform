package com.tcgp.controlplane.audit;

import java.util.List;

/**
 * 审计查询结果，{@code total} 为过滤后的总数。
 */
public record AuditQueryResult(List<AuditRecord> records, long total, int page, int pageSize) {

    public AuditQueryResult {
        records = records == null ? List.of() : List.copyOf(records);
    }
}
