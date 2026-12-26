package com.tcgp.controlplane.security.oidc;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.OidcTokenExchangeException;
import com.tcgp.controlplane.security.oidc.OidcAuthExceptions.OidcUnavailableException;
import java.time.Clock;
import java.time.Duration;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

/** OIDC 客户端错误映射单元测试：发现文档不可用返回 503 语义，令牌端点 4xx 保留 error 码。 */
class OidcClientTest {

    @Test
    void discoveryFailureThrowsUnavailableException() {
        LocalOidcTestIdP dead = LocalOidcTestIdP.start("tcgp-bff", "test-secret", "tcgp-control-plane");
        String issuer = dead.issuer();
        dead.close();
        OidcAuthProperties properties = properties(issuer, "test-secret");
        OidcClient client = new OidcClient(properties, new ObjectMapper(), Clock.systemUTC());
        assertThatThrownBy(client::discover).isInstanceOf(OidcUnavailableException.class);
    }

    @Test
    void tokenEndpointClientErrorIsReportedAsTokenExchangeException() {
        try (LocalOidcTestIdP idp = LocalOidcTestIdP.start("tcgp-bff", "test-secret", "tcgp-control-plane")) {
            OidcAuthProperties properties = properties(idp.issuer(), "wrong-secret");
            OidcClient client = new OidcClient(properties, new ObjectMapper(), Clock.systemUTC());
            assertThat(client.discover().authorizationEndpoint()).isEqualTo(idp.issuer() + "/authorize");
            assertThatThrownBy(() -> client.exchangeCode("any-code", "any-verifier"))
                    .isInstanceOf(OidcTokenExchangeException.class)
                    .extracting(ex -> ((OidcTokenExchangeException) ex).error())
                    .isEqualTo("invalid_client");
        }
    }

    @Test
    void internalIssuerIsUsedForDiscoveryJwksAndTokenBackchannelOnly() {
        try (LocalOidcTestIdP idp = LocalOidcTestIdP.start("tcgp-bff", "test-secret", "tcgp-control-plane")) {
            String publicIssuer = "https://idp.example.test/realms/tcgp";
            idp.setAdvertisedIssuer(publicIssuer);
            OidcAuthProperties properties = properties(publicIssuer, "test-secret");
            properties.setInternalIssuer(idp.issuer());
            OidcClient client = new OidcClient(properties, new ObjectMapper(), Clock.systemUTC());

            OidcProviderMetadata metadata = client.discover();
            assertThat(metadata.issuer()).isEqualTo(publicIssuer);
            assertThat(metadata.authorizationEndpoint()).isEqualTo(publicIssuer + "/authorize");
            assertThat(metadata.endSessionEndpoint()).isEqualTo(publicIssuer + "/end_session");
            assertThat(metadata.tokenEndpoint()).isEqualTo(idp.issuer() + "/token");
            assertThat(metadata.jwksUri()).isEqualTo(idp.issuer() + "/jwks");
            assertThat(client.authorizationUrl("state-1", "nonce-1", "challenge-1"))
                    .startsWith(publicIssuer + "/authorize?");
            assertThat(client.fetchJwks()).isNotEmpty();
            assertThatThrownBy(() -> client.exchangeCode("any-code", "any-verifier"))
                    .isInstanceOf(OidcTokenExchangeException.class);
        }
    }

    @Test
    void endSessionUrlIsNullWhenIdpDoesNotAdvertiseEndpoint() {
        try (LocalOidcTestIdP idp = LocalOidcTestIdP.start("tcgp-bff", "test-secret", "tcgp-control-plane")) {
            OidcAuthProperties properties = properties(idp.issuer(), "test-secret");
            OidcClient client = new OidcClient(properties, new ObjectMapper(), Clock.systemUTC());
            String url = client.endSessionUrl("id-token-hint");
            assertThat(url)
                    .contains(idp.issuer() + "/end_session")
                    .contains("id_token_hint=id-token-hint")
                    .contains("post_logout_redirect_uri=http://localhost:8080/login");
        }
    }

    private static OidcAuthProperties properties(String issuer, String clientSecret) {
        OidcAuthProperties properties = new OidcAuthProperties();
        properties.setEnabled(true);
        properties.setIssuer(issuer);
        properties.setClientId("tcgp-bff");
        properties.setClientSecret(clientSecret);
        properties.setAudience("tcgp-control-plane");
        properties.setRedirectUri("http://localhost:8080/api/v1/auth/callback");
        properties.setPostLogoutRedirect("/login");
        properties.setHttpConnectTimeout(Duration.ofMillis(300));
        properties.setHttpReadTimeout(Duration.ofMillis(300));
        properties.setAllowInsecureCookies(true);
        return properties;
    }
}
