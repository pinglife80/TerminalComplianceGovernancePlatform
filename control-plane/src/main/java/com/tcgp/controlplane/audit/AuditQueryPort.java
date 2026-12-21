package com.tcgp.controlplane.audit;

import java.util.List;
import java.util.Set;
import java.util.UUID;

/**
 * 审计记录查询出口，供查询与链校验复用。
 */
public interface AuditQueryPort {

    List<AuditRecord> records();

    List<AuditRecord> records(UUID tenantId, UUID regionId);

    default List<AuditChainAnchor> anchors() {
        return List.of();
    }

    default List<AuditChainAnchor> anchors(UUID tenantId, UUID regionId) {
        return List.of();
    }

    AuditQueryResult query(AuditQuery query);

    Set<UUID> tenantIds();
}
