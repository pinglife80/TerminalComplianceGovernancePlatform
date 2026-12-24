package com.tcgp.controlplane.audit;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 测试与 demo 内存锚点仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.audit.store", havingValue = "memory")
public class InMemoryRegionAuditAnchorStore implements RegionAuditAnchorStore {

    private final Map<String, RegionAuditAnchorReport> anchors = new LinkedHashMap<>();

    @Override
    public synchronized List<RegionAuditAnchorReport> list(UUID tenantId, String chainScope) {
        List<RegionAuditAnchorReport> result = new ArrayList<>();
        for (RegionAuditAnchorReport anchor : anchors.values()) {
            if (anchor.tenantId().equals(tenantId) && anchor.chainScope().equals(chainScope)) {
                result.add(anchor);
            }
        }
        result.sort(Comparator.comparing(RegionAuditAnchorReport::anchorDate));
        return List.copyOf(result);
    }

    @Override
    public synchronized void save(RegionAuditAnchorReport anchor) {
        anchors.put(anchor.tenantId() + "|" + anchor.chainScope() + "|" + anchor.anchorDate(), anchor);
    }

    @Override
    public synchronized void clear() {
        anchors.clear();
    }
}
