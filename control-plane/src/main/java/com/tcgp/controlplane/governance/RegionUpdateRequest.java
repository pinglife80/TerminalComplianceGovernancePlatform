package com.tcgp.controlplane.governance;

/** 区域治理更新请求；字段为空表示保持原值。 */
public record RegionUpdateRequest(
        String name,
        String timezone,
        Integer dataRetentionDays,
        String crossBorderPolicy,
        String status) {}
