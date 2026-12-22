package com.tcgp.controlplane.security.oidc;

/**
 * OIDC 发现文档中的必要端点。
 */
public record OidcProviderMetadata(
        String issuer,
        String authorizationEndpoint,
        String tokenEndpoint,
        String jwksUri,
        String endSessionEndpoint) {
}
