package com.tcgp.controlplane.security.oidc;

import java.math.BigInteger;
import java.nio.charset.StandardCharsets;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.Signature;
import java.security.interfaces.ECPublicKey;
import java.security.interfaces.RSAPublicKey;
import java.security.spec.ECGenParameterSpec;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import tools.jackson.databind.ObjectMapper;

/** 测试用 JWS/JWKS 构造工具，供单元测试与本地标准 OIDC 测试 IdP 复用。 */
final class TestJwtSupport {

    static final ObjectMapper MAPPER = new ObjectMapper();
    private static final Base64.Encoder ENCODER = Base64.getUrlEncoder().withoutPadding();

    private TestJwtSupport() {
    }

    static KeyMaterial rsaKey(String kid) {
        try {
            KeyPairGenerator generator = KeyPairGenerator.getInstance("RSA");
            generator.initialize(2048);
            return new KeyMaterial(kid, "RSA", "RS256", generator.generateKeyPair());
        } catch (Exception ex) {
            throw new IllegalStateException(ex);
        }
    }

    static KeyMaterial ecKey(String kid) {
        try {
            KeyPairGenerator generator = KeyPairGenerator.getInstance("EC");
            generator.initialize(new ECGenParameterSpec("secp256r1"));
            return new KeyMaterial(kid, "EC", "ES256", generator.generateKeyPair());
        } catch (Exception ex) {
            throw new IllegalStateException(ex);
        }
    }

    static String jwksJson(KeyMaterial... keys) {
        List<Map<String, Object>> entries = new ArrayList<>();
        for (KeyMaterial key : keys) {
            Map<String, Object> entry = new LinkedHashMap<>();
            entry.put("kty", key.kty());
            entry.put("kid", key.kid());
            entry.put("use", "sig");
            entry.put("alg", key.alg());
            if ("RSA".equals(key.kty())) {
                RSAPublicKey publicKey = (RSAPublicKey) key.keyPair().getPublic();
                entry.put("n", encode(unsigned(publicKey.getModulus())));
                entry.put("e", encode(unsigned(publicKey.getPublicExponent())));
            } else {
                ECPublicKey publicKey = (ECPublicKey) key.keyPair().getPublic();
                int coordinateSize = (publicKey.getParams().getCurve().getField().getFieldSize() + 7) / 8;
                entry.put("crv", "P-256");
                entry.put("x", encode(unsigned(publicKey.getW().getAffineX(), coordinateSize)));
                entry.put("y", encode(unsigned(publicKey.getW().getAffineY(), coordinateSize)));
            }
            entries.add(entry);
        }
        try {
            return MAPPER.writeValueAsString(Map.of("keys", entries));
        } catch (Exception ex) {
            throw new IllegalStateException(ex);
        }
    }

    static String signJwt(KeyMaterial key, Map<String, Object> claims) {
        return signJwt(key, claims, key.alg());
    }

    static String signJwt(KeyMaterial key, Map<String, Object> claims, String alg) {
        Map<String, Object> header = new LinkedHashMap<>();
        header.put("alg", alg);
        header.put("typ", "JWT");
        header.put("kid", key.kid());
        String signingInput = encodeJson(header) + "." + encodeJson(claims);
        try {
            String javaAlgorithm = switch (alg) {
                case "RS256" -> "SHA256withRSA";
                case "ES256" -> "SHA256withECDSA";
                default -> throw new IllegalArgumentException("unsupported test alg " + alg);
            };
            Signature signature = Signature.getInstance(javaAlgorithm);
            signature.initSign(key.keyPair().getPrivate());
            signature.update(signingInput.getBytes(StandardCharsets.US_ASCII));
            byte[] signed = signature.sign();
            if (alg.startsWith("ES")) {
                int fieldSize = ((ECPublicKey) key.keyPair().getPublic())
                        .getParams().getCurve().getField().getFieldSize();
                signed = ecdsaDerToRaw(signed, (fieldSize + 7) / 8);
            }
            return signingInput + "." + encode(signed);
        } catch (Exception ex) {
            throw new IllegalStateException(ex);
        }
    }

    static Map<String, Object> claims(
            String issuer,
            String audience,
            String subject,
            long expiredAt,
            long issuedAt,
            String nonce) {
        Map<String, Object> claims = new LinkedHashMap<>();
        claims.put("iss", issuer);
        claims.put("aud", audience);
        claims.put("sub", subject);
        claims.put("exp", expiredAt);
        claims.put("iat", issuedAt);
        claims.put("nonce", nonce);
        claims.put("groups", List.of("tcgp-operator"));
        claims.put("tenant_id", "11111111-1111-4111-8111-111111111111");
        claims.put("region_ids", List.of("22222222-2222-4222-8222-222222222222"));
        claims.put("amr", List.of("pwd", "mfa"));
        return claims;
    }

    static String encode(byte[] bytes) {
        return ENCODER.encodeToString(bytes);
    }

    private static String encodeJson(Map<String, Object> value) {
        try {
            return encode(MAPPER.writeValueAsBytes(value));
        } catch (Exception ex) {
            throw new IllegalStateException(ex);
        }
    }

    private static byte[] unsigned(BigInteger value) {
        byte[] bytes = value.toByteArray();
        if (bytes.length > 1 && bytes[0] == 0) {
            byte[] trimmed = new byte[bytes.length - 1];
            System.arraycopy(bytes, 1, trimmed, 0, trimmed.length);
            return trimmed;
        }
        return bytes;
    }

    private static byte[] unsigned(BigInteger value, int size) {
        byte[] bytes = unsigned(value);
        if (bytes.length == size) {
            return bytes;
        }
        byte[] padded = new byte[size];
        int offset = size - bytes.length;
        if (offset < 0) {
            throw new IllegalStateException("coordinate larger than curve size");
        }
        System.arraycopy(bytes, 0, padded, offset, bytes.length);
        return padded;
    }

    private static byte[] ecdsaDerToRaw(byte[] der, int fieldSize) {
        int index = 0;
        if (der[index++] != 0x30) {
            throw new IllegalStateException("invalid DER sequence");
        }
        int length = der[index++] & 0xff;
        if ((length & 0x80) != 0) {
            int count = length & 0x7f;
            length = 0;
            for (int i = 0; i < count; i++) {
                length = (length << 8) | (der[index++] & 0xff);
            }
        }
        if (der[index++] != 0x02) {
            throw new IllegalStateException("invalid DER integer r");
        }
        int rLength = der[index++] & 0xff;
        byte[] r = java.util.Arrays.copyOfRange(der, index, index + rLength);
        index += rLength;
        if (der[index++] != 0x02) {
            throw new IllegalStateException("invalid DER integer s");
        }
        int sLength = der[index++] & 0xff;
        byte[] s = java.util.Arrays.copyOfRange(der, index, index + sLength);
        byte[] raw = new byte[fieldSize * 2];
        writeUnsigned(raw, 0, fieldSize, r);
        writeUnsigned(raw, fieldSize, fieldSize, s);
        return raw;
    }

    private static void writeUnsigned(byte[] target, int offset, int size, byte[] value) {
        byte[] normalized = value;
        int start = 0;
        while (normalized.length - start > size) {
            start++;
        }
        int length = normalized.length - start;
        System.arraycopy(normalized, start, target, offset + size - length, length);
    }

    record KeyMaterial(String kid, String kty, String alg, KeyPair keyPair) {
    }
}
