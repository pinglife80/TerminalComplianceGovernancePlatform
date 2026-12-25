package com.tcgp.controlplane.security.apikey;

/** API Key 创建/轮换结果：明文密钥仅在本次响应返回一次，不落库、不写日志/审计。 */
public record ApiKeyIssued(ApiKeyView apiKey, String plaintextKey) {}
