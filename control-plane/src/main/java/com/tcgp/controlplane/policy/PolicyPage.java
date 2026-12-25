package com.tcgp.controlplane.policy;

import java.util.List;

/** 当前区域可见策略分页。 */
public record PolicyPage(List<Policy> items, int page, int pageSize, long total) {}
