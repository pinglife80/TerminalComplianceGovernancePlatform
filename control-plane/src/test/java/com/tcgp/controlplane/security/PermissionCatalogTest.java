package com.tcgp.controlplane.security;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.Arrays;
import java.util.Set;
import java.util.stream.Collectors;
import org.junit.jupiter.api.Test;

class PermissionCatalogTest {

    @Test
    void permissionsCoverAllGovernedResources() {
        Set<String> resources = Arrays.stream(Permission.values())
                .map(Permission::resource)
                .collect(Collectors.toSet());

        assertThat(resources).containsExactlyInAnyOrder(
                "device", "rule", "policy", "node", "list", "enforcement", "alert", "audit",
                "false_positive", "report", "control", "auth", "access", "tenant", "region",
                "config", "datasource", "task", "model", "slo");
    }

    @Test
    void permissionIdsFollowResourceActionFormat() {
        assertThat(Permission.values())
                .allSatisfy(permission -> assertThat(permission.id()).matches("^[a-z][a-z_]*(:[a-z][a-z_]*)+$"));
    }

    @Test
    void adminRoleHoldsEveryPermission() {
        assertThat(Role.ADMIN.permissions()).containsExactlyInAnyOrder(Permission.values());
    }

    @Test
    void viewerRoleIsReadOnly() {
        assertThat(Role.VIEWER.permissions())
                .isNotEmpty()
                .allSatisfy(permission -> assertThat(permission.action()).isEqualTo("read"));
    }

    @Test
    void roleParsingIsCaseInsensitiveAndTolerantOfPrefix() {
        assertThat(Role.from("admin")).contains(Role.ADMIN);
        assertThat(Role.from(" ROLE_auditor ")).contains(Role.AUDITOR);
        assertThat(Role.from("unknown")).isEmpty();
        assertThat(Role.from("")).isEmpty();
        assertThat(Role.from(null)).isEmpty();
    }
}
