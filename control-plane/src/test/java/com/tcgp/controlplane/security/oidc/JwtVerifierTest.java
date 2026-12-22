package com.tcgp.controlplane.security.oidc;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.InvalidIdTokenException;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

/** ID Token 签名与声明校验单元测试（ADR-0006 令牌校验、密钥轮换窗口）。 */
class JwtVerifierTest {

    private static final String ISSUER = "https://idp.example.test/realms/tcgp";
    private static final String AUDIENCE = "tcgp-control-plane";
    private static final Instant NOW = Instant.parse("2026-12-22T10:00:00Z");

    private TestJwtSupport.KeyMaterial rsaKey;
    private TestJwtSupport.KeyMaterial ecKey;
    private OidcClient oidcClient;
    private OidcAuthProperties properties;
    private MutableClock clock;
    private JwtVerifier verifier;

    @BeforeEach
    void setUp() {
        rsaKey = TestJwtSupport.rsaKey("key-rsa-1");
        ecKey = TestJwtSupport.ecKey("key-ec-1");
        oidcClient = mock(OidcClient.class);
        properties = new OidcAuthProperties();
        properties.setIssuer(ISSUER);
        properties.setAudience(AUDIENCE);
        properties.setJwksCacheTtl(Duration.ofMinutes(5));
        properties.setClockSkew(Duration.ofSeconds(60));
        clock = new MutableClock(NOW);
        verifier = new JwtVerifier(properties, oidcClient, new ObjectMapper(), clock);
    }

    @Test
    void acceptsValidRs256AndEs256Tokens() {
        when(oidcClient.fetchJwks()).thenReturn(List.of(
                new JwkKey(rsaKey.kid(), "RSA", "RS256", rsaKey.keyPair().getPublic()),
                new JwkKey(ecKey.kid(), "EC", "ES256", ecKey.keyPair().getPublic())));
        Map<String, Object> claims = validClaims();

        VerifiedIdToken rsa = verifier.verify(
                TestJwtSupport.signJwt(rsaKey, claims), "nonce-1", true);
        assertThat(rsa.subject()).isEqualTo("user-1");
        assertThat(rsa.claims().stringList("groups")).containsExactly("tcgp-operator");
        assertThat(rsa.claims().epochSeconds("exp")).isEqualTo(NOW.plusSeconds(300).getEpochSecond());

        VerifiedIdToken ec = verifier.verify(
                TestJwtSupport.signJwt(ecKey, claims), "nonce-1", true);
        assertThat(ec.subject()).isEqualTo("user-1");
    }

    @Test
    void rejectsExpiredTokenOutsideClockSkewOnly() {
        when(oidcClient.fetchJwks()).thenReturn(List.of(
                new JwkKey(rsaKey.kid(), "RSA", "RS256", rsaKey.keyPair().getPublic())));
        Map<String, Object> withinSkew = validClaims();
        withinSkew.put("exp", NOW.minusSeconds(30).getEpochSecond());
        assertThat(verifier.verify(TestJwtSupport.signJwt(rsaKey, withinSkew), "nonce-1", true)
                .subject()).isEqualTo("user-1");

        Map<String, Object> expired = validClaims();
        expired.put("exp", NOW.minusSeconds(61).getEpochSecond());
        assertReason(() -> verifier.verify(
                TestJwtSupport.signJwt(rsaKey, expired), "nonce-1", true), "token_expired");
    }

    @Test
    void rejectsNotYetValidAndFutureIssuedAt() {
        when(oidcClient.fetchJwks()).thenReturn(List.of(
                new JwkKey(rsaKey.kid(), "RSA", "RS256", rsaKey.keyPair().getPublic())));
        Map<String, Object> futureNbf = validClaims();
        futureNbf.put("nbf", NOW.plusSeconds(61).getEpochSecond());
        assertReason(() -> verifier.verify(
                TestJwtSupport.signJwt(rsaKey, futureNbf), "nonce-1", true), "token_not_yet_valid");

        Map<String, Object> futureIat = validClaims();
        futureIat.put("iat", NOW.plusSeconds(61).getEpochSecond());
        assertReason(() -> verifier.verify(
                TestJwtSupport.signJwt(rsaKey, futureIat), "nonce-1", true), "issued_in_future");
    }

    @Test
    void rejectsIssuerAudienceAndNonceMismatch() {
        when(oidcClient.fetchJwks()).thenReturn(List.of(
                new JwkKey(rsaKey.kid(), "RSA", "RS256", rsaKey.keyPair().getPublic())));
        Map<String, Object> wrongIssuer = validClaims();
        wrongIssuer.put("iss", "https://evil.example.test");
        assertReason(() -> verifier.verify(
                TestJwtSupport.signJwt(rsaKey, wrongIssuer), "nonce-1", true), "issuer_mismatch");

        Map<String, Object> wrongAudience = validClaims();
        wrongAudience.put("aud", "other-client");
        assertReason(() -> verifier.verify(
                TestJwtSupport.signJwt(rsaKey, wrongAudience), "nonce-1", true), "audience_mismatch");

        assertReason(() -> verifier.verify(
                TestJwtSupport.signJwt(rsaKey, validClaims()), "other-nonce", true), "nonce_mismatch");
        Map<String, Object> missingNonce = validClaims();
        missingNonce.remove("nonce");
        assertReason(() -> verifier.verify(
                TestJwtSupport.signJwt(rsaKey, missingNonce), "nonce-1", true), "nonce_mismatch");
        // 刷新场景允许 IdP 不下发 nonce；若下发则必须与原会话一致。
        assertThat(verifier.verify(TestJwtSupport.signJwt(rsaKey, missingNonce), "nonce-1", false)
                .subject()).isEqualTo("user-1");
    }

    @Test
    void rejectsTamperedSignatureAlgNoneMissingKidAndUnknownKid() {
        when(oidcClient.fetchJwks()).thenReturn(List.of(
                new JwkKey(rsaKey.kid(), "RSA", "RS256", rsaKey.keyPair().getPublic())));
        String token = TestJwtSupport.signJwt(rsaKey, validClaims());
        String[] parts = token.split("\\.");
        Map<String, Object> tampered = validClaims();
        tampered.put("sub", "attacker");
        String tamperedToken = parts[0] + "." + TestJwtSupport.encode(
                new ObjectMapper().writeValueAsBytes(tampered)) + "." + parts[2];
        assertReason(() -> verifier.verify(tamperedToken, "nonce-1", true), "signature_invalid");

        String algNone = TestJwtSupport.encode(
                        "{\"alg\":\"none\",\"typ\":\"JWT\",\"kid\":\"key-rsa-1\"}"
                                .getBytes(StandardCharsets.UTF_8))
                + "." + parts[1] + "." + parts[2];
        assertReason(() -> verifier.verify(algNone, "nonce-1", true), "alg_not_allowed");

        String missingKid = TestJwtSupport.encode(
                        "{\"alg\":\"RS256\",\"typ\":\"JWT\"}".getBytes(StandardCharsets.UTF_8))
                + "." + parts[1] + "." + parts[2];
        assertReason(() -> verifier.verify(missingKid, "nonce-1", true), "kid_missing");

        TestJwtSupport.KeyMaterial unknown = TestJwtSupport.rsaKey("unknown-kid");
        assertReason(() -> verifier.verify(
                TestJwtSupport.signJwt(unknown, validClaims()), "nonce-1", true), "unknown_kid");
        verify(oidcClient, times(2)).fetchJwks();
    }

    @Test
    void refreshesJwksOnUnknownKidAndSupportsKeyRotationWindow() {
        TestJwtSupport.KeyMaterial rotated = TestJwtSupport.rsaKey("key-rsa-2");
        when(oidcClient.fetchJwks()).thenReturn(
                List.of(new JwkKey(rsaKey.kid(), "RSA", "RS256", rsaKey.keyPair().getPublic())));
        String oldToken = TestJwtSupport.signJwt(rsaKey, validClaims());
        assertThat(verifier.verify(oldToken, "nonce-1", true).subject()).isEqualTo("user-1");
        verify(oidcClient, times(1)).fetchJwks();

        when(oidcClient.fetchJwks()).thenReturn(List.of(
                new JwkKey(rsaKey.kid(), "RSA", "RS256", rsaKey.keyPair().getPublic()),
                new JwkKey(rotated.kid(), "RSA", "RS256", rotated.keyPair().getPublic())));
        String newToken = TestJwtSupport.signJwt(rotated, validClaims());
        assertThat(verifier.verify(newToken, "nonce-1", true).subject()).isEqualTo("user-1");
        verify(oidcClient, times(2)).fetchJwks();

        // 轮换窗口结束后旧密钥从 JWKS 下线，旧令牌不再通过校验。
        clock.advance(Duration.ofMinutes(6));
        when(oidcClient.fetchJwks()).thenReturn(List.of(
                new JwkKey(rotated.kid(), "RSA", "RS256", rotated.keyPair().getPublic())));
        assertReason(() -> verifier.verify(oldToken, "nonce-1", true), "unknown_kid");
    }

    @Test
    void rejectsMissingExpAndSubject() {
        when(oidcClient.fetchJwks()).thenReturn(List.of(
                new JwkKey(rsaKey.kid(), "RSA", "RS256", rsaKey.keyPair().getPublic())));
        Map<String, Object> noExp = validClaims();
        noExp.remove("exp");
        assertReason(() -> verifier.verify(
                TestJwtSupport.signJwt(rsaKey, noExp), "nonce-1", true), "exp_missing");

        Map<String, Object> noSub = validClaims();
        noSub.remove("sub");
        assertReason(() -> verifier.verify(
                TestJwtSupport.signJwt(rsaKey, noSub), "nonce-1", true), "subject_missing");

        assertReason(() -> verifier.verify("not-a-jwt", "nonce-1", true), "malformed");
    }

    @Test
    void parsesJwksDocumentIntoRsaAndEcKeys() {
        List<JwkKey> keys = JwkKeys.parse(
                TestJwtSupport.jwksJson(rsaKey, ecKey), new ObjectMapper());
        assertThat(keys).extracting(JwkKey::kid).containsExactly("key-rsa-1", "key-ec-1");
        assertThat(keys.get(0).kty()).isEqualTo("RSA");
        assertThat(keys.get(1).kty()).isEqualTo("EC");
    }

    private Map<String, Object> validClaims() {
        Map<String, Object> claims = new LinkedHashMap<>(TestJwtSupport.claims(
                ISSUER,
                AUDIENCE,
                "user-1",
                NOW.plusSeconds(300).getEpochSecond(),
                NOW.getEpochSecond(),
                "nonce-1"));
        return claims;
    }

    private static void assertReason(Runnable action, String expectedReason) {
        assertThatThrownBy(action::run)
                .isInstanceOf(InvalidIdTokenException.class)
                .extracting(ex -> ((InvalidIdTokenException) ex).reason())
                .isEqualTo(expectedReason);
    }
}
