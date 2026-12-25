package com.tcgp.controlplane.node;

/** 节点升级请求：设置目标版本，节点心跳上报匹配版本后自动收敛为 ONLINE。 */
public record NodeUpgradeRequest(String targetVersion, String reason) {}
