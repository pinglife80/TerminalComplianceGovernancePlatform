package com.tcgp.controlplane.governance;

import java.util.List;

/** 租户治理分页响应；仅返回当前会话租户与其区域元数据。 */
public record TenantPage(List<TenantView> items, int page, int pageSize, long total) {}
