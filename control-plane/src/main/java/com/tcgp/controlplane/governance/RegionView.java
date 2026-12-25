package com.tcgp.controlplane.governance;

import java.time.Instant;
import java.util.UUID;

/** 区域治理视图。 */
public record RegionView(
        UUID tenantId,
        UUID regionId,
        String name,
        String timezone,
        int dataRetentionDays,
        String crossBorderPolicy,
        String status,
        String createdBy,
        String updatedBy,
        Instant createdAt,
        Instant updatedAt,
        int version) {

    public static RegionView from(Region region) {
        return new RegionView(
                region.tenantId(),
                region.regionId(),
                region.name(),
                region.timezone(),
                region.dataRetentionDays(),
                region.crossBorderPolicy(),
                region.status(),
                region.createdBy(),
                region.updatedBy(),
                region.createdAt(),
                region.updatedAt(),
                region.version());
    }
}
