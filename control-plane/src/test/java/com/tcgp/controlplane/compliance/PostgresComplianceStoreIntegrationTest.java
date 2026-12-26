package com.tcgp.controlplane.compliance;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.compliance.ComplianceModels.Profile;
import com.tcgp.controlplane.compliance.ComplianceModels.ProfileVersion;
import com.tcgp.controlplane.compliance.ComplianceModels.RenderedRule;
import com.tcgp.controlplane.compliance.ComplianceModels.RuleTemplate;
import com.tcgp.controlplane.compliance.ComplianceModels.TailoringItem;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import javax.sql.DataSource;
import org.flywaydb.core.Flyway;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.postgresql.ds.PGSimpleDataSource;
import org.springframework.dao.DataAccessException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.datasource.DataSourceTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;
import org.testcontainers.containers.PostgreSQLContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import tools.jackson.databind.ObjectMapper;

/** V14 合规标准库 PostgreSQL 仓储集成测试：迁移、目录种子、RLS 隔离、版本不可变与 JSON 往返。 */
@Testcontainers(disabledWithoutDocker = true)
class PostgresComplianceStoreIntegrationTest {

    private static final ObjectMapper MAPPER = new ObjectMapper();
    private static final UUID TENANT_A = UUID.randomUUID();
    private static final UUID TENANT_B = UUID.randomUUID();
    private static final UUID REGION_A = UUID.randomUUID();
    private static final UUID REGION_B = UUID.randomUUID();
    private static final Instant NOW = Instant.parse("2026-12-25T04:00:00Z");

    @Container
    private static final PostgreSQLContainer<?> POSTGRES = new PostgreSQLContainer<>("postgres:16-alpine");

    private static JdbcTemplate jdbc;
    private static PostgresComplianceStore store;
    private static TransactionTemplate transactions;

    @BeforeAll
    static void migrateAndSeed() {
        PGSimpleDataSource dataSource = new PGSimpleDataSource();
        dataSource.setUrl(POSTGRES.getJdbcUrl());
        dataSource.setUser(POSTGRES.getUsername());
        dataSource.setPassword(POSTGRES.getPassword());
        Flyway.configure()
                .dataSource(dataSource)
                .locations("classpath:db/migration")
                .load()
                .migrate();
        jdbc = new JdbcTemplate((DataSource) dataSource);
        transactions = new TransactionTemplate(new DataSourceTransactionManager((DataSource) dataSource));
        store = new PostgresComplianceStore(jdbc, MAPPER);
        store.seedCatalog(ComplianceSeed.standards(), ComplianceSeed.clauses(), ComplianceSeed.templates());
        // 重复种子保持幂等。
        store.seedCatalog(ComplianceSeed.standards(), ComplianceSeed.clauses(), ComplianceSeed.templates());
    }

    @Test
    void seedsCatalogAndReadsTemplatesAndClauses() {
        assertThat(store.listStandards()).extracting(ComplianceModels.Standard::code)
                .containsExactly("CIS-V8", "DJBH-2.0", "ISO27001-2022");
        assertThat(store.listClauses("DJBH-2.0")).hasSize(12);
        assertThat(store.listClauses("CIS-V8")).hasSize(12);
        assertThat(store.listClauses("ISO27001-2022")).hasSize(12);
        assertThat(store.findClause("DJBH-2.0", "8.1.3.2")).isPresent();
        List<RuleTemplate> latest = store.listLatestTemplates("DJBH-2.0", null);
        assertThat(latest).hasSize(12);
        assertThat(latest).extracting(RuleTemplate::templateKey)
                .contains("djbh-malware-protection", "djbh-unauthorized-usb");
        RuleTemplate template = store.findLatestTemplate("DJBH-2.0", "djbh-malware-protection").orElseThrow();
        assertThat(template.version()).isEqualTo(1);
        assertThat(template.ruleDsl().path("id").asText()).isEqualTo("R-CMP-001");
        assertThat(template.defaultParams().path("cooldown").asText()).isEqualTo("10m");
        assertThat(store.listTemplateVersions("DJBH-2.0", "djbh-malware-protection")).hasSize(1);
        assertThatThrownBy(() -> jdbc.update(
                        "UPDATE compliance_rule_template SET name = 'tampered' WHERE template_key = ?",
                        "djbh-malware-protection"))
                .isInstanceOf(DataAccessException.class);
    }

    @Test
    void profileVersionsRoundTripAndEnforceRlsAndImmutability() {
        UUID profileId = UUID.randomUUID();
        UUID versionId = UUID.randomUUID();
        Profile profile = new Profile(
                profileId, TENANT_A, REGION_A, "DJBH-2.0", "等保三级终端基线", "desc", 1, "admin-a", NOW, NOW);
        ProfileVersion version = new ProfileVersion(
                versionId,
                TENANT_A,
                REGION_A,
                profileId,
                1,
                "DJBH-2.0",
                "等保三级终端基线",
                "desc",
                "DRAFT",
                List.of(
                        new TailoringItem(
                                "8.1.3.2", "djbh-malware-protection", 1, true, null,
                                Map.of("cooldown", "20m")),
                        new TailoringItem(
                                "8.1.3.3", null, null, false, "开发态裁剪：由主机管理工具校验", null)),
                List.of(new RenderedRule(
                        "R-CMP-001",
                        "8.1.3.2",
                        "djbh-malware-protection",
                        1,
                        1,
                        "a".repeat(64),
                        UUID.randomUUID(),
                        7L,
                        "PENDING_APPROVAL",
                        true)),
                "admin-a",
                null,
                null,
                NOW,
                NOW);

        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_A);
            store.lockProfile(TENANT_A, REGION_A, "PROFILE:" + profileId);
            store.insertProfile(profile);
            store.insertVersion(version);
        });

        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_A);
            assertThat(store.findProfile(TENANT_A, REGION_A, profileId)).isPresent();
            ProfileVersion loaded = store.latestVersion(TENANT_A, REGION_A, profileId).orElseThrow();
            assertThat(loaded.tailoring()).hasSize(2);
            assertThat(loaded.tailoring().get(0).params()).containsEntry("cooldown", "20m");
            assertThat(loaded.tailoring().get(1).included()).isFalse();
            assertThat(loaded.tailoring().get(1).reason()).contains("主机管理工具");
            assertThat(loaded.renderedRules()).hasSize(1);
            assertThat(loaded.renderedRules().get(0).ruleId()).isEqualTo("R-CMP-001");
            assertThat(loaded.renderedRules().get(0).desiredVersion()).isEqualTo(7L);
            assertThatThrownBy(() -> jdbc.update(
                            "UPDATE compliance_profile_version SET tailoring = '{\"items\":[]}'::jsonb"
                                    + " WHERE id = ?",
                            versionId))
                    .isInstanceOf(DataAccessException.class);
            assertThatThrownBy(() -> jdbc.update(
                            "DELETE FROM compliance_profile_version WHERE id = ?", versionId))
                    .isInstanceOf(DataAccessException.class);
        });

        // 不同租户/区域在 RLS 下不可见。
        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_B, REGION_B);
            assertThat(store.findProfile(TENANT_B, REGION_B, profileId)).isEmpty();
            assertThat(store.latestVersion(TENANT_B, REGION_B, profileId)).isEmpty();
            assertThat(store.listProfiles(TENANT_B, REGION_B, null)).isEmpty();
        });
        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_B);
            assertThat(store.findProfile(TENANT_A, REGION_B, profileId)).isEmpty();
        });

        // 发布状态更新允许，但租户隔离查询仍生效。
        transactions.executeWithoutResult(status -> {
            store.scope(TENANT_A, REGION_A);
            ProfileVersion existing = store.findVersion(TENANT_A, REGION_A, profileId, 1).orElseThrow();
            ProfileVersion published = new ProfileVersion(
                    existing.id(),
                    existing.tenantId(),
                    existing.regionId(),
                    existing.profileId(),
                    existing.version(),
                    existing.standardCode(),
                    existing.name(),
                    existing.description(),
                    "PUBLISHED",
                    existing.tailoring(),
                    existing.renderedRules(),
                    existing.createdBy(),
                    "admin-a",
                    NOW,
                    existing.createdAt(),
                    NOW);
            store.updateVersion(published);
            assertThat(store.findVersion(TENANT_A, REGION_A, profileId, 1).orElseThrow().status())
                    .isEqualTo("PUBLISHED");
        });
    }
}
