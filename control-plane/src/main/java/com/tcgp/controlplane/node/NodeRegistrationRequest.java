package com.tcgp.controlplane.node;

import java.util.Map;

/** 节点注册请求；由一次性注册令牌绑定租户/区域，不接受调用方伪造数据域。 */
public record NodeRegistrationRequest(
        String nodeId,
        String name,
        String role,
        String agentVersion,
        Map<String, Object> capacity) {}
