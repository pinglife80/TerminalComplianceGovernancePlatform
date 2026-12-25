package com.tcgp.controlplane.security.apikey;

import java.util.List;

/** API Key 列表响应（仅安全视图，不含明文与哈希）。 */
public record ApiKeyListResponse(List<ApiKeyView> items, int total) {}
