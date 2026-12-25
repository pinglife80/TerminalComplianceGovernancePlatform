package com.tcgp.controlplane.node;

/** 节点注册响应：节点密钥明文仅本次返回，服务端只保存哈希。 */
public record NodeRegistrationResponse(NodeView node, String nodeToken) {}
