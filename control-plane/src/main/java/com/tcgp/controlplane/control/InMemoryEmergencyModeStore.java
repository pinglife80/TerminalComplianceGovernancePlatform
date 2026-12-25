package com.tcgp.controlplane.control;

import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 应急模式内存仓储：仅用于测试与本地 demo；生产使用 PostgreSQL 仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.emergency-mode.store", havingValue = "memory")
public class InMemoryEmergencyModeStore implements EmergencyModeStore {

    private final Map<String, EmergencyMode> modes = new LinkedHashMap<>();

    @Override
    public synchronized Optional<EmergencyMode> findByScope(
            UUID tenantId, String mode, String scope, UUID regionId) {
        return Optional.ofNullable(modes.get(key(tenantId, mode, scope, regionId)));
    }

    @Override
    public synchronized List<EmergencyMode> listForRegion(UUID tenantId, UUID regionId) {
        return modes.values().stream()
                .filter(mode -> mode.tenantId().equals(tenantId))
                .filter(mode -> mode.global() || mode.regionId().equals(regionId))
                .sorted(Comparator.comparing(EmergencyMode::mode)
                        .thenComparing(EmergencyMode::scope)
                        .thenComparing(mode -> mode.regionId().toString()))
                .toList();
    }

    @Override
    public synchronized EmergencyMode save(EmergencyMode mode) {
        modes.put(key(mode.tenantId(), mode.mode(), mode.scope(), mode.regionId()), mode);
        return mode;
    }

    private static String key(UUID tenantId, String mode, String scope, UUID regionId) {
        return tenantId + "|" + mode + "|" + scope + "|" + regionId;
    }
}
