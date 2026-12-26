package com.tcgp.controlplane.security.oidc;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatCode;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.security.Role;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.function.Consumer;
import org.junit.jupiter.api.Test;

/** OIDC 配置启动断言单元测试（ADR-0006、F-07 生产禁桩与安全 Cookie）。 */
class OidcAuthPropertiesTest {

    @Test
    void disabledConfigurationSkipsValidation() {
        OidcAuthProperties properties = new OidcAuthProperties();
        assertThatCode(() -> properties.validate(true)).doesNotThrowAnyException();
        assertThat(properties.isEnabled()).isFalse();
        assertThat(properties.isCookieSecure()).isTrue();
        assertThat(properties.isAllowInsecureCookies()).isFalse();
        assertThat(properties.getSessionAbsoluteTtl()).isEqualTo(Duration.ofHours(8));
        assertThat(properties.getSessionIdleTtl()).isEqualTo(Duration.ofMinutes(30));
        assertThat(properties.getClockSkew()).isEqualTo(Duration.ofSeconds(60));
    }

    @Test
    void enabledValidationRejectsTrustedHeadersCombination() {
        OidcAuthProperties properties = validProperties();
        assertThatThrownBy(() -> properties.validate(true))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("不能同时启用");
    }

    @Test
    void enabledValidationRequiresIssuerClientSecretAndRedirectUri() {
        assertInvalid(properties -> properties.setIssuer(""), "AUTH_OIDC_ISSUER");
        assertInvalid(properties -> properties.setClientId(""), "AUTH_OIDC_CLIENT_ID");
        assertInvalid(properties -> properties.setClientSecret(""), "AUTH_OIDC_CLIENT_SECRET");
        assertInvalid(properties -> properties.setRedirectUri("not-a-uri"), "AUTH_OIDC_REDIRECT_URI");
    }

    @Test
    void enabledValidationRejectsInsecureCookiesWithoutExplicitLocalOptIn() {
        assertInvalid(properties -> properties.setCookieSecure(false), "Secure");

        OidcAuthProperties properties = validProperties();
        properties.setCookieSecure(false);
        properties.setAllowInsecureCookies(true);
        assertThatCode(() -> properties.validate(false)).doesNotThrowAnyException();
    }

    @Test
    void enabledValidationRejectsUnsafeRedirectsAndBadDurations() {
        assertInvalid(
                properties -> properties.setPostLoginRedirect("https://evil.example.test/"),
                "AUTH_OIDC_POST_LOGIN_REDIRECT");
        assertInvalid(
                properties -> properties.setPostLogoutRedirect("//evil.example.test"),
                "AUTH_OIDC_POST_LOGOUT_REDIRECT");
        assertInvalid(
                properties -> properties.setSessionIdleTtl(Duration.ofHours(9)), "空闲时长");
        assertInvalid(
                properties -> properties.setSessionAbsoluteTtl(Duration.ZERO), "session-absolute-ttl");
        assertInvalid(
                properties -> properties.setAllowedAlgorithms(List.of("HS256")), "allowed-algorithms");
        assertInvalid(
                properties -> properties.setIssuer("http://idp.example.test"), "必须使用 https");
        assertInvalid(
                properties -> properties.setRedirectUri("http://portal.example.test/callback"),
                "必须使用 https");
        assertInvalid(
                properties -> properties.setMfaAmrValues(List.of()), "mfa-amr-values");
        assertInvalid(
                properties -> properties.setInternalIssuer("not-a-uri"), "AUTH_OIDC_INTERNAL_ISSUER");
        assertInvalid(
                properties -> properties.setInternalIssuer("http://keycloak:8080/realms/tcgp"),
                "AUTH_OIDC_INTERNAL_ISSUER 在安全配置下必须使用 https");
    }

    @Test
    void internalIssuerAllowsHttpOnlyWithExplicitLocalOptIn() {
        OidcAuthProperties properties = validProperties();
        properties.setIssuer("http://localhost:18083/realms/tcgp");
        properties.setRedirectUri("http://localhost:15173/api/v1/auth/callback");
        properties.setInternalIssuer("http://keycloak:8080/realms/tcgp/");
        properties.setCookieSecure(false);
        properties.setAllowInsecureCookies(true);
        assertThatCode(() -> properties.validate(false)).doesNotThrowAnyException();
        assertThat(properties.normalizedInternalIssuer()).isEqualTo("http://keycloak:8080/realms/tcgp");
    }

    @Test
    void groupMappingDefaultsMatchAdrAndOverridesAreValidated() {
        OidcAuthProperties properties = validProperties();
        assertThat(properties.effectiveGroupMapping())
                .containsEntry("tcgp-security-admin", Role.ADMIN)
                .containsEntry("tcgp-operator", Role.OPERATOR)
                .containsEntry("tcgp-auditor", Role.AUDITOR)
                .containsEntry("tcgp-observer", Role.VIEWER);
        assertThat(properties.effectiveAudience()).isEqualTo("tcgp-control-plane");

        properties.setGroupMapping(Map.of("corp-ops", "OPERATOR"));
        assertThat(properties.effectiveGroupMapping())
                .containsEntry("corp-ops", Role.OPERATOR)
                .containsEntry("tcgp-security-admin", Role.ADMIN);

        assertInvalid(
                candidate -> candidate.setGroupMapping(Map.of("corp-ops", "SUPERUSER")),
                "group-mapping");
    }

    @Test
    void audienceFallsBackToClientId() {
        OidcAuthProperties properties = validProperties();
        properties.setAudience("");
        assertThat(properties.effectiveAudience()).isEqualTo(properties.getClientId());
    }

    private static void assertInvalid(Consumer<OidcAuthProperties> mutation, String messagePart) {
        OidcAuthProperties properties = validProperties();
        mutation.accept(properties);
        assertThatThrownBy(() -> properties.validate(false))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining(messagePart);
    }

    private static OidcAuthProperties validProperties() {
        OidcAuthProperties properties = new OidcAuthProperties();
        properties.setEnabled(true);
        properties.setIssuer("https://idp.example.test/realms/tcgp");
        properties.setClientId("tcgp-bff");
        properties.setClientSecret("test-secret");
        properties.setAudience("tcgp-control-plane");
        properties.setRedirectUri("https://portal.example.test/api/v1/auth/callback");
        properties.setPostLoginRedirect("/");
        properties.setPostLogoutRedirect("/login");
        return properties;
    }
}
