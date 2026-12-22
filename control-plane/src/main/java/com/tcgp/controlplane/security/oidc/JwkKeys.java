package com.tcgp.controlplane.security.oidc;

import java.math.BigInteger;
import java.security.AlgorithmParameters;
import java.security.KeyFactory;
import java.security.PublicKey;
import java.security.spec.ECGenParameterSpec;
import java.security.spec.ECParameterSpec;
import java.security.spec.ECPoint;
import java.security.spec.ECPublicKeySpec;
import java.security.spec.RSAPublicKeySpec;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/**
 * 解析标准 JWKS 文档为可供 JWS 校验的公钥集合，支持 RSA 与 EC（P-256/384/521）。
 */
final class JwkKeys {

    private static final Map<String, String> CURVES = Map.of(
            "P-256", "secp256r1",
            "P-384", "secp384r1",
            "P-521", "secp521r1");

    private JwkKeys() {
    }

    static List<JwkKey> parse(String jwksJson, ObjectMapper objectMapper) {
        JsonNode root;
        try {
            root = objectMapper.readTree(jwksJson);
        } catch (Exception ex) {
            throw new OidcAuthExceptions.OidcUnavailableException("JWKS 响应无法解析", ex);
        }
        JsonNode keys = root == null ? null : root.get("keys");
        if (keys == null || !keys.isArray()) {
            throw new OidcAuthExceptions.OidcUnavailableException("JWKS 缺少 keys 数组");
        }
        Map<String, JwkKey> parsed = new LinkedHashMap<>();
        for (JsonNode item : keys.values()) {
            JwkKey key = parseKey(item);
            if (key != null) {
                parsed.put(key.kid(), key);
            }
        }
        if (parsed.isEmpty()) {
            throw new OidcAuthExceptions.OidcUnavailableException("JWKS 没有可用签名公钥");
        }
        return List.copyOf(parsed.values());
    }

    private static JwkKey parseKey(JsonNode node) {
        if (node == null || !node.isObject()) {
            return null;
        }
        String use = text(node, "use");
        if (use != null && !"sig".equalsIgnoreCase(use)) {
            return null;
        }
        String kid = text(node, "kid");
        String kty = text(node, "kty");
        if (kid == null || kty == null) {
            return null;
        }
        String alg = text(node, "alg");
        try {
            PublicKey publicKey;
            if ("RSA".equalsIgnoreCase(kty)) {
                byte[] modulus = decode(text(node, "n"));
                byte[] exponent = decode(text(node, "e"));
                if (modulus == null || exponent == null) {
                    return null;
                }
                publicKey = KeyFactory.getInstance("RSA")
                        .generatePublic(new RSAPublicKeySpec(
                                new BigInteger(1, modulus), new BigInteger(1, exponent)));
            } else if ("EC".equalsIgnoreCase(kty)) {
                String crv = text(node, "crv");
                String curveName = crv == null ? null : CURVES.get(crv.toUpperCase(Locale.ROOT));
                byte[] x = decode(text(node, "x"));
                byte[] y = decode(text(node, "y"));
                if (curveName == null || x == null || y == null) {
                    return null;
                }
                AlgorithmParameters parameters = AlgorithmParameters.getInstance("EC");
                parameters.init(new ECGenParameterSpec(curveName));
                ECParameterSpec spec = parameters.getParameterSpec(ECParameterSpec.class);
                publicKey = KeyFactory.getInstance("EC")
                        .generatePublic(new ECPublicKeySpec(
                                new ECPoint(new BigInteger(1, x), new BigInteger(1, y)), spec));
            } else {
                return null;
            }
            return new JwkKey(kid, kty.toUpperCase(Locale.ROOT), alg, publicKey);
        } catch (Exception ex) {
            return null;
        }
    }

    private static String text(JsonNode node, String field) {
        JsonNode value = node.get(field);
        if (value == null || value.isNull() || !value.isTextual()) {
            return null;
        }
        String trimmed = value.asText().trim();
        return trimmed.isEmpty() ? null : trimmed;
    }

    private static byte[] decode(String value) {
        if (value == null) {
            return null;
        }
        try {
            return Base64.getUrlDecoder().decode(value);
        } catch (IllegalArgumentException ex) {
            return null;
        }
    }

    static Set<String> supportedKeyTypes() {
        return Set.of("RSA", "EC");
    }
}
