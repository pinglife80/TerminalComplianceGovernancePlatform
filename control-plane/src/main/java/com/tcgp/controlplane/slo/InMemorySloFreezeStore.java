package com.tcgp.controlplane.slo;

import com.tcgp.controlplane.slo.SloModels.SloFreezeState;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 发布冻结内存仓储：仅用于本地 demo/测试；生产使用 PostgreSQL 仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.slo.store", havingValue = "memory")
public class InMemorySloFreezeStore implements SloFreezeStore {

    private final Map<String, SloFreezeState> states = new LinkedHashMap<>();

    @Override
    public void scope(UUID tenantId, UUID regionId) {
        // 内存仓储按 key 隔离。
    }

    @Override
    public synchronized Optional<SloFreezeState> find(UUID tenantId, UUID regionId) {
        return Optional.ofNullable(states.get(key(tenantId, regionId)));
    }

    @Override
    public synchronized SloFreezeState save(SloFreezeState state) {
        states.put(key(state.tenantId(), state.regionId()), state);
        return state;
    }

    private static String key(UUID tenantId, UUID regionId) {
        return tenantId + "|" + regionId;
    }
}
