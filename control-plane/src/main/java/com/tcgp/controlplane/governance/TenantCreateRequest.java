package com.tcgp.controlplane.governance;

/** 当前租户初始化请求（系统设计 §12.5：创建租户与区域）。 */
public record TenantCreateRequest(
        String name,
        String regionName,
        String timezone,
        Integer dataRetentionDays,
        String crossBorderPolicy) {}
