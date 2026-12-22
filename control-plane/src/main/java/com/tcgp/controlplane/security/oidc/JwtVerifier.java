package com.tcgp.controlplane.security.oidc;

import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.InvalidIdTokenException;
import java.math.BigInteger;
import java.nio.charset.StandardCharsets;
import java.security.PublicKey;
import java.security.Signature;
import java.security.interfaces.ECPublicKey;
import java.security.interfaces.RSAPublicKey;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.util.Base64;
import java.util.List;
import java.util.Locale;
import org.springframework.stereotype.Component;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/**
 * 按 ADR-0006 校验 ID Token：JWKS 签名、iss/aud/exp/nbf/nonce 与 60 秒时钟偏差，
 * 未知 kid 时强制刷新一次 JWKS 以支持密钥轮换窗口。
 */
@Component
public class JwtVerifier {

    private final OidcAuthProperties properties;
    private final OidcClient oidcClient;
    private final ObjectMapper objectMapper;
    private final Clock clock;
    private volatile CachedJwks jwksCache;

    public JwtVerifier(
            OidcAuthProperties properties,
            OidcClient oidcClient,
            ObjectMapper objectMapper,
            Clock clock) {
        this.properties = properties;
        this.oidcClient = oidcClient;
        this.objectMapper = objectMapper;
        this.clock = clock;
    }

    public VerifiedIdToken verify(String idToken, String expectedNonce, boolean requireNonce) {
        if (idToken == null || idToken.isBlank()) {
            throw new InvalidIdTokenException("malformed", "ID Token 为空");
        }
        String[] parts = idToken.split("\\.", -1);
        if (parts.length != 3 || parts[0].isEmpty() || parts[1].isEmpty() || parts[2].isEmpty()) {
            throw new InvalidIdTokenException("malformed", "ID Token 格式非法");
        }
        JsonNode header = parseJson(decode(parts[0]), "malformed");
        String alg = textOf(header, "alg");
        if (alg == null) {
            throw new InvalidIdTokenException("alg_not_allowed", "ID Token 缺少 alg");
        }
        String normalizedAlg = alg.toUpperCase(Locale.ROOT);
        if (!properties.effectiveAlgorithms().contains(normalizedAlg)) {
            throw new InvalidIdTokenException("alg_not_allowed", "ID Token 签名算法不在允许列表");
        }
        String kid = textOf(header, "kid");
        if (kid == null) {
            throw new InvalidIdTokenException("kid_missing", "ID Token 缺少 kid");
        }
        JwkKey key = findKey(kid);
        if (key == null) {
            throw new InvalidIdTokenException("unknown_kid", "ID Token kid 不在 JWKS 中");
        }
        verifySignature(normalizedAlg, key, parts[0] + "." + parts[1], decode(parts[2]));

        JsonNode claims = parseJson(decode(parts[1]), "malformed");
        OidcClaims accessor = new OidcClaims(claims);
        validateClaims(accessor, expectedNonce, requireNonce);
        String subject = accessor.text("sub");
        if (subject == null) {
            throw new InvalidIdTokenException("subject_missing", "ID Token 缺少 sub");
        }
        return new VerifiedIdToken(subject, accessor);
    }

    private void validateClaims(OidcClaims claims, String expectedNonce, boolean requireNonce) {
        String issuer = claims.text("iss");
        if (issuer == null
                || !OidcAuthProperties.stripTrailingSlash(issuer)
                        .equals(properties.normalizedIssuer())) {
            throw new InvalidIdTokenException("issuer_mismatch", "ID Token issuer 不匹配");
        }
        if (!audienceMatches(claims.node(), properties.effectiveAudience())) {
            throw new InvalidIdTokenException("audience_mismatch", "ID Token aud 不匹配");
        }
        Instant now = clock.instant();
        Duration skew = properties.getClockSkew();
        Long exp = claims.epochSeconds("exp");
        if (exp == null) {
            throw new InvalidIdTokenException("exp_missing", "ID Token 缺少 exp");
        }
        if (now.isAfter(Instant.ofEpochSecond(exp).plus(skew))) {
            throw new InvalidIdTokenException("token_expired", "ID Token 已过期");
        }
        Long nbf = claims.epochSeconds("nbf");
        if (nbf != null && now.isBefore(Instant.ofEpochSecond(nbf).minus(skew))) {
            throw new InvalidIdTokenException("token_not_yet_valid", "ID Token 尚未生效");
        }
        Long iat = claims.epochSeconds("iat");
        if (iat != null && now.plus(skew).isBefore(Instant.ofEpochSecond(iat))) {
            throw new InvalidIdTokenException("issued_in_future", "ID Token 签发时间在未来");
        }
        requireNonceCompatible(expectedNonce, claims.text("nonce"), requireNonce);
    }

    private static boolean audienceMatches(JsonNode claims, String audience) {
        JsonNode aud = claims == null ? null : claims.get("aud");
        if (aud == null || aud.isNull()) {
            return false;
        }
        if (aud.isTextual()) {
            return audience.equals(aud.asText());
        }
        if (aud.isArray()) {
            for (JsonNode item : aud.values()) {
                if (item.isTextual() && audience.equals(item.asText())) {
                    return true;
                }
            }
        }
        return false;
    }

    private static void requireNonceCompatible(
            String expectedNonce, String actualNonce, boolean require) {
        if (require) {
            if (expectedNonce == null || !expectedNonce.equals(actualNonce)) {
                throw new InvalidIdTokenException("nonce_mismatch", "ID Token nonce 不匹配");
            }
            return;
        }
        if (actualNonce != null && expectedNonce != null && !expectedNonce.equals(actualNonce)) {
            throw new InvalidIdTokenException("nonce_mismatch", "ID Token nonce 不匹配");
        }
    }

    private JwkKey findKey(String kid) {
        JwkKey key = findKey(jwks(false), kid);
        if (key != null) {
            return key;
        }
        return findKey(jwks(true), kid);
    }

    private List<JwkKey> jwks(boolean forceRefresh) {
        Instant now = clock.instant();
        CachedJwks cached = jwksCache;
        if (!forceRefresh && cached != null && now.isBefore(cached.expiresAt())) {
            return cached.keys();
        }
        synchronized (this) {
            cached = jwksCache;
            if (!forceRefresh && cached != null && now.isBefore(cached.expiresAt())) {
                return cached.keys();
            }
            List<JwkKey> keys = oidcClient.fetchJwks();
            jwksCache = new CachedJwks(keys, now.plus(properties.getJwksCacheTtl()));
            return keys;
        }
    }

    private static JwkKey findKey(List<JwkKey> keys, String kid) {
        for (JwkKey key : keys) {
            if (kid.equals(key.kid())) {
                return key;
            }
        }
        return null;
    }

    private void verifySignature(String alg, JwkKey key, String signingInput, byte[] signatureBytes) {
        String javaAlgorithm = javaAlgorithm(alg);
        boolean rsa = alg.startsWith("RS");
        if (rsa && !(key.publicKey() instanceof RSAPublicKey)) {
            throw new InvalidIdTokenException("signature_invalid", "ID Token 签名公钥类型不匹配");
        }
        if (!rsa && !(key.publicKey() instanceof ECPublicKey)) {
            throw new InvalidIdTokenException("signature_invalid", "ID Token 签名公钥类型不匹配");
        }
        byte[] candidate = signatureBytes;
        if (!rsa) {
            int fieldSize = ((ECPublicKey) key.publicKey()).getParams().getCurve().getField().getFieldSize();
            candidate = ecdsaRawToDer(signatureBytes, (fieldSize + 7) / 8);
            if (candidate == null) {
                throw new InvalidIdTokenException("signature_invalid", "ID Token 签名长度非法");
            }
        }
        try {
            Signature verifier = Signature.getInstance(javaAlgorithm);
            verifier.initVerify(key.publicKey());
            verifier.update(signingInput.getBytes(StandardCharsets.US_ASCII));
            if (!verifier.verify(candidate)) {
                throw new InvalidIdTokenException("signature_invalid", "ID Token 签名校验失败");
            }
        } catch (InvalidIdTokenException ex) {
            throw ex;
        } catch (Exception ex) {
            throw new InvalidIdTokenException("signature_invalid", "ID Token 签名校验失败");
        }
    }

    private static String javaAlgorithm(String alg) {
        return switch (alg) {
            case "RS256" -> "SHA256withRSA";
            case "RS384" -> "SHA384withRSA";
            case "RS512" -> "SHA512withRSA";
            case "ES256" -> "SHA256withECDSA";
            case "ES384" -> "SHA384withECDSA";
            case "ES512" -> "SHA512withECDSA";
            default -> throw new InvalidIdTokenException("alg_not_allowed", "不支持的签名算法");
        };
    }

    /**
     * JWS 的 ECDSA 签名为定长 R||S，Java Signature 需要 DER SEQUENCE(INTEGER r, INTEGER s)。
     */
    private static byte[] ecdsaRawToDer(byte[] raw, int fieldSize) {
        if (raw == null || raw.length != fieldSize * 2) {
            return null;
        }
        byte[] r = new BigInteger(1, java.util.Arrays.copyOfRange(raw, 0, fieldSize)).toByteArray();
        byte[] s = new BigInteger(1, java.util.Arrays.copyOfRange(raw, fieldSize, fieldSize * 2)).toByteArray();
        int contentLength = 2 + r.length + 2 + s.length;
        byte[] out = new byte[2 + (contentLength < 128 ? 0 : 1) + contentLength];
        int index = 0;
        out[index++] = 0x30;
        if (contentLength < 128) {
            out[index++] = (byte) contentLength;
        } else {
            out[index++] = (byte) 0x81;
            out[index++] = (byte) contentLength;
        }
        out[index++] = 0x02;
        out[index++] = (byte) r.length;
        System.arraycopy(r, 0, out, index, r.length);
        index += r.length;
        out[index++] = 0x02;
        out[index++] = (byte) s.length;
        System.arraycopy(s, 0, out, index, s.length);
        return out;
    }

    private JsonNode parseJson(byte[] bytes, String reason) {
        try {
            JsonNode node = objectMapper.readTree(bytes);
            if (node == null || !node.isObject()) {
                throw new InvalidIdTokenException(reason, "ID Token 段不是 JSON 对象");
            }
            return node;
        } catch (InvalidIdTokenException ex) {
            throw ex;
        } catch (Exception ex) {
            throw new InvalidIdTokenException(reason, "ID Token 段无法解析");
        }
    }

    private static String textOf(JsonNode node, String field) {
        JsonNode value = node == null ? null : node.get(field);
        if (value == null || value.isNull() || !value.isTextual()) {
            return null;
        }
        String trimmed = value.asText().trim();
        return trimmed.isEmpty() ? null : trimmed;
    }

    private static byte[] decode(String value) {
        try {
            return Base64.getUrlDecoder().decode(value);
        } catch (IllegalArgumentException ex) {
            throw new InvalidIdTokenException("malformed", "ID Token Base64URL 解码失败");
        }
    }

    private record CachedJwks(List<JwkKey> keys, Instant expiresAt) {
    }
}
