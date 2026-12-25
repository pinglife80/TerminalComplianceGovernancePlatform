package com.tcgp.controlplane.node;

/** 节点心跳响应：返回节点当前生命周期状态、升级目标与健康状态供节点侧收敛。 */
public record NodeHeartbeatResponse(NodeView node, String desiredStatus, String targetVersion) {}
