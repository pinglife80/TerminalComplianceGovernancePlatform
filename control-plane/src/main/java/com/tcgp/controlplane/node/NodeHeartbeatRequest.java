package com.tcgp.controlplane.node;

import java.util.Map;

/** 节点心跳请求：上报节点 ID、软件版本与容量快照。 */
public record NodeHeartbeatRequest(
        String nodeId,
        String agentVersion,
        Map<String, Object> capacity) {}
