package com.tcgp.controlplane.policy;

import java.util.List;
import java.util.UUID;

/** 区域数据面上报实际生效策略版本（FR-GOV-05 对账）。 */
public record PolicyAckRequest(List<Item> items) {

    public record Item(UUID policyId, String deviceGroup, Integer version) {}
}
