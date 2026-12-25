package com.tcgp.controlplane.configversion;

import java.util.List;

/** 配置版本分页结果。 */
public record ConfigVersionPage(List<ConfigVersion> items, int page, int pageSize, long total) {}
