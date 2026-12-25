package com.tcgp.controlplane.node;

/** 节点优雅下线（drain）/恢复（resume）请求说明。 */
public record NodeDrainRequest(String reason) {}
