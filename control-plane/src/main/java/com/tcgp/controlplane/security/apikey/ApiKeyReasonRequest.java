package com.tcgp.controlplane.security.apikey;

/** API Key 吊销请求：原因可选，最长 256 字符且不得包含控制字符。 */
public record ApiKeyReasonRequest(String reason) {}
