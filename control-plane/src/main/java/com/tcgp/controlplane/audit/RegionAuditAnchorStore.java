package com.tcgp.controlplane.audit;

import java.util.List;
import java.util.UUID;

/**
 * 控制面区域审计锚点摘要仓储；按租户与链域查询，按锚定日期升序返回。
 */
public interface RegionAuditAnchorStore {

    List<RegionAuditAnchorReport> list(UUID tenantId, String chainScope);

    void save(RegionAuditAnchorReport anchor);

    default void clear() {
        // 仅内存实现用于测试清理。
    }
}
