package com.tcgp.controlplane.control;

import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 急停开关内存仓储：仅用于测试与本地 demo；生产使用 PostgreSQL 仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.emergency-stop.store", havingValue = "memory")
public class InMemoryEmergencyStopStore implements EmergencyStopStore {

    private final Map<String, EmergencyStop> stops = new LinkedHashMap<>();

    @Override
    public synchronized Optional<EmergencyStop> findByScope(
            UUID tenantId, String scope, UUID regionId, String deviceGroup) {
        return Optional.ofNullable(stops.get(key(tenantId, scope, regionId, deviceGroup)));
    }

    @Override
    public synchronized List<EmergencyStop> listForRegion(UUID tenantId, UUID regionId) {
        return stops.values().stream()
                .filter(stop -> stop.tenantId().equals(tenantId))
                .filter(stop -> stop.global() || stop.regionId().equals(regionId))
                .sorted(Comparator.comparing(EmergencyStop::scope)
                        .thenComparing(stop -> stop.regionId().toString())
                        .thenComparing(EmergencyStop::deviceGroup))
                .toList();
    }

    @Override
    public synchronized EmergencyStop save(EmergencyStop stop) {
        stops.put(key(stop.tenantId(), stop.scope(), stop.regionId(), stop.deviceGroup()), stop);
        return stop;
    }

    private static String key(UUID tenantId, String scope, UUID regionId, String deviceGroup) {
        return tenantId + "|" + scope + "|" + regionId + "|" + deviceGroup;
    }
}
