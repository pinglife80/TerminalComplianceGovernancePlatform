package com.tcgp.controlplane.security.oidc;

/**
 * 已通过签名与基础声明校验的 ID Token 结果。
 */
public record VerifiedIdToken(String subject, OidcClaims claims) {
}
