package com.tcgp.controlplane.slo;

import com.tcgp.controlplane.slo.SloModels.SloFreezeState;
import java.util.Optional;
import java.util.UUID;

/** 发布冻结状态仓储（租户/区域 RLS）。 */
public interface SloFreezeStore {

    void scope(UUID tenantId, UUID regionId);

    Optional<SloFreezeState> find(UUID tenantId, UUID regionId);

    SloFreezeState save(SloFreezeState state);
}
