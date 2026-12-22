package com.tcgp.controlplane.security.oidc;

import java.security.PublicKey;

/**
 * JWKS 中可用于签名校验的公钥。
 */
public record JwkKey(String kid, String kty, String alg, PublicKey publicKey) {
}
