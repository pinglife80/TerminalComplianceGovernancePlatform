package com.tcgp.controlplane.security.oidc;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.security.Role;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

/** ADR-0006 组映射、最小权限、ADMIN 独占与拒绝用例单元测试（STD-DATA-001/STD-SEC）。 */
class GroupRoleMapperTest {

    private static final ObjectMapper MAPPER = new ObjectMapper();
    private static final String TENANT = "11111111-1111-4111-8111-111111111111";
    private static final String REGION_A = "22222222-2222-4222-8222-222222222222";
    private static final String REGION_B = "33333333-3333-4333-8333-333333333333";

    private final GroupRoleMapper mapper = new GroupRoleMapper(new OidcAuthProperties());

    @Test
    void mapsAdrGroupsAndKeepsLeastPrivilegeUnion() throws Exception {
        OidcAuthenticationResult admin = map("""
                {"groups":["tcgp-security-admin"],"tenant_id":"%s","region_ids":["%s"],"amr":["pwd","mfa"]}
                """.formatted(TENANT, REGION_A));
        assertThat(admin).isInstanceOf(OidcAuthenticationResult.Allowed.class);
        AuthenticatedIdentity adminIdentity =
                ((OidcAuthenticationResult.Allowed) admin).identity();
        assertThat(adminIdentity.roles()).containsExactly(Role.ADMIN);
        assertThat(adminIdentity.tenantId()).isEqualTo(UUID.fromString(TENANT));
        assertThat(adminIdentity.regionIds()).containsExactly(UUID.fromString(REGION_A));
        assertThat(adminIdentity.mfaVerified()).isTrue();

        OidcAuthenticationResult operatorAuditor = map("""
                {"groups":["tcgp-operator","tcgp-auditor"],"tenant_id":"%s",
                 "region_ids":["%s","%s"],"amr":"mfa"}
                """.formatted(TENANT, REGION_A, REGION_B));
        assertThat(operatorAuditor).isInstanceOf(OidcAuthenticationResult.Allowed.class);
        AuthenticatedIdentity identity =
                ((OidcAuthenticationResult.Allowed) operatorAuditor).identity();
        assertThat(identity.roles()).containsExactlyInAnyOrder(Role.OPERATOR, Role.AUDITOR);
        assertThat(identity.regionIds())
                .containsExactlyInAnyOrder(UUID.fromString(REGION_A), UUID.fromString(REGION_B));

        OidcAuthenticationResult observer = map("""
                {"groups":["tcgp-observer","unrelated-group"],"tenant_id":"%s","region_ids":"%s"}
                """.formatted(TENANT, REGION_A));
        assertThat(observer).isInstanceOf(OidcAuthenticationResult.Allowed.class);
        assertThat(((OidcAuthenticationResult.Allowed) observer).identity().roles())
                .containsExactly(Role.VIEWER);
    }

    @Test
    void deniesMissingOrUnmappedGroupsByDefault() throws Exception {
        assertDenied("""
                {"tenant_id":"%s","region_ids":["%s"]}
                """.formatted(TENANT, REGION_A), "OIDC_GROUPS_MISSING");
        assertDenied("""
                {"groups":[],"tenant_id":"%s","region_ids":["%s"]}
                """.formatted(TENANT, REGION_A), "OIDC_GROUPS_MISSING");
        assertDenied("""
                {"groups":["tcgp-unknown"],"tenant_id":"%s","region_ids":["%s"]}
                """.formatted(TENANT, REGION_A), "OIDC_GROUP_UNMAPPED");
    }

    @Test
    void deniesAdminGroupCombinedWithAnyOtherRole() throws Exception {
        assertDenied("""
                {"groups":["tcgp-security-admin","tcgp-operator"],"tenant_id":"%s",
                 "region_ids":["%s"],"amr":["mfa"]}
                """.formatted(TENANT, REGION_A), "OIDC_ADMIN_GROUP_NOT_EXCLUSIVE");
    }

    @Test
    void requiresMfaForAdminAndAuditorButNotOperator() throws Exception {
        assertDenied("""
                {"groups":["tcgp-security-admin"],"tenant_id":"%s","region_ids":["%s"],"amr":["pwd"]}
                """.formatted(TENANT, REGION_A), "OIDC_MFA_REQUIRED");
        assertDenied("""
                {"groups":["tcgp-auditor"],"tenant_id":"%s","region_ids":["%s"]}
                """.formatted(TENANT, REGION_A), "OIDC_MFA_REQUIRED");
        OidcAuthenticationResult operator = map("""
                {"groups":["tcgp-operator"],"tenant_id":"%s","region_ids":["%s"],"amr":["pwd"]}
                """.formatted(TENANT, REGION_A));
        assertThat(operator).isInstanceOf(OidcAuthenticationResult.Allowed.class);
        assertThat(((OidcAuthenticationResult.Allowed) operator).identity().mfaVerified()).isFalse();
    }

    @Test
    void deniesInvalidTenantOrRegionClaims() throws Exception {
        assertDenied("""
                {"groups":["tcgp-operator"],"region_ids":["%s"]}
                """.formatted(REGION_A), "OIDC_TENANT_CLAIM_INVALID");
        assertDenied("""
                {"groups":["tcgp-operator"],"tenant_id":"not-a-uuid","region_ids":["%s"]}
                """.formatted(REGION_A), "OIDC_TENANT_CLAIM_INVALID");
        assertDenied("""
                {"groups":["tcgp-operator"],"tenant_id":"%s"}
                """.formatted(TENANT), "OIDC_REGION_CLAIM_INVALID");
        assertDenied("""
                {"groups":["tcgp-operator"],"tenant_id":"%s","region_ids":["bad-region"]}
                """.formatted(TENANT), "OIDC_REGION_CLAIM_INVALID");
    }

    @Test
    void denialCarriesAuditTenantAndRegionWhenAvailable() throws Exception {
        OidcClaims claims = claims("""
                {"groups":["tcgp-security-admin","tcgp-operator"],"tenant_id":"%s",
                 "region_ids":["%s"],"amr":["mfa"]}
                """.formatted(TENANT, REGION_A));
        OidcAuthenticationResult result = mapper.map("user-1", claims);
        OidcAuthenticationResult.Denied denied = (OidcAuthenticationResult.Denied) result;
        assertThat(denied.code()).isEqualTo("OIDC_ADMIN_GROUP_NOT_EXCLUSIVE");
        assertThat(denied.auditTenantId()).isEqualTo(UUID.fromString(TENANT));
        assertThat(denied.auditRegionId()).isEqualTo(UUID.fromString(REGION_A));
        assertThat(denied.actor()).isEqualTo("user-1");
    }

    @Test
    void deniesMissingOrOversizedSubject() throws Exception {
        OidcClaims claims = claims("""
                {"groups":["tcgp-operator"],"tenant_id":"%s","region_ids":["%s"]}
                """.formatted(TENANT, REGION_A));
        assertThat(mapper.map("", claims)).isInstanceOf(OidcAuthenticationResult.Denied.class);
        assertThat(mapper.map("u".repeat(129), claims))
                .isInstanceOf(OidcAuthenticationResult.Denied.class);
    }

    @Test
    void supportsConfiguredGroupClaimAndMappingOverride() throws Exception {
        OidcAuthProperties properties = new OidcAuthProperties();
        properties.setGroupClaim("roles");
        properties.setGroupMapping(java.util.Map.of("corp-netops", "OPERATOR"));
        GroupRoleMapper customMapper = new GroupRoleMapper(properties);
        OidcAuthenticationResult result = customMapper.map("u-1", claims("""
                {"roles":["corp-netops"],"tenant_id":"%s","region_ids":["%s"]}
                """.formatted(TENANT, REGION_A)));
        assertThat(result).isInstanceOf(OidcAuthenticationResult.Allowed.class);
        assertThat(((OidcAuthenticationResult.Allowed) result).identity().roles())
                .containsExactly(Role.OPERATOR);
    }

    @Test
    void mapsDeviceGroupClaimForDataDomainScope_FR_GOV_01() throws Exception {
        OidcAuthenticationResult result = map("""
                {"groups":["tcgp-observer"],"tenant_id":"%s","region_ids":["%s"],
                 "device_groups":["office","lab"]}
                """.formatted(TENANT, REGION_A));
        assertThat(result).isInstanceOf(OidcAuthenticationResult.Allowed.class);
        assertThat(((OidcAuthenticationResult.Allowed) result).identity().deviceGroups())
                .containsExactlyInAnyOrder("office", "lab");

        OidcAuthenticationResult missing = map("""
                {"groups":["tcgp-observer"],"tenant_id":"%s","region_ids":["%s"]}
                """.formatted(TENANT, REGION_A));
        assertThat(((OidcAuthenticationResult.Allowed) missing).identity().deviceGroups()).isEmpty();

        assertDenied("""
                {"groups":["tcgp-observer"],"tenant_id":"%s","region_ids":["%s"],
                 "device_groups":["bad!group"]}
                """.formatted(TENANT, REGION_A), "OIDC_DEVICE_GROUP_CLAIM_INVALID");
    }

    private void assertDenied(String json, String expectedCode) throws Exception {
        OidcAuthenticationResult result = mapper.map("user-1", claims(json));
        assertThat(result).isInstanceOf(OidcAuthenticationResult.Denied.class);
        assertThat(((OidcAuthenticationResult.Denied) result).code()).isEqualTo(expectedCode);
    }

    private static OidcAuthenticationResult map(String json) throws Exception {
        return new GroupRoleMapper(new OidcAuthProperties()).map("user-1", claims(json));
    }

    private static OidcClaims claims(String json) throws Exception {
        return new OidcClaims(MAPPER.readTree(json));
    }
}
