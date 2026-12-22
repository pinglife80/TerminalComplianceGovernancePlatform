package com.tcgp.controlplane.security.oidc;

/**
 * 令牌端点响应中的 BFF 会话所需字段。
 */
public record OidcTokenResponse(
        String idToken,
        String accessToken,
        String refreshToken,
        Long expiresIn) {
}
