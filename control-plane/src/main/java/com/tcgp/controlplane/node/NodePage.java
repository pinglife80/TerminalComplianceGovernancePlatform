package com.tcgp.controlplane.node;

import java.util.List;

/** 节点分页查询结果。 */
public record NodePage(List<NodeView> items, int page, int pageSize, long total) {}
