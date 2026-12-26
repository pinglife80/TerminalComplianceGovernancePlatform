package com.tcgp.controlplane.configversion;

import java.util.List;
import java.util.UUID;

/** 区域数据面上报实际生效配置版本与灰度摘要（FR-GOV-05 对账）。 */
public record ConfigAckRequest(List<Item> items) {

    public record Item(
            UUID configId,
            String type,
            String scope,
            Integer version,
            String checksum,
            String rolloutMode,
            Integer canaryPercent,
            String rolloutSummary) {}
}
