package com.tcgp.controlplane.api;

import com.tcgp.controlplane.bff.DataPlaneClient;
import java.util.List;

/**
 * 门户 BFF 统一分页响应。M1 单区域部署下 partial=false；跨区域聚合失败时由 BFF 置位。
 */
public record PageResponse<T>(
        List<T> items,
        int page,
        int pageSize,
        long total,
        boolean partial,
        List<String> failedRegions) {

    public static <T> PageResponse<T> from(DataPlaneClient.DataPlanePage<T> page) {
        return new PageResponse<>(
                page.items(), page.page(), page.pageSize(), page.total(), false, List.of());
    }
}
