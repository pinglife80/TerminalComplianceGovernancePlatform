package com.tcgp.controlplane.node;

/** 签发一次性节点注册令牌请求；ttlSeconds 默认 3600，上限 86400。 */
public record NodeRegistrationTokenRequest(Long ttlSeconds, String note) {}
