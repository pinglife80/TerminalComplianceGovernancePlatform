package com.tcgp.controlplane.rule;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.rule.RuleRegressionService.ExpectedOutcome;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionSample;
import com.tcgp.controlplane.rule.RuleReleaseService.AckRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.ApproveRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.DesiredState;
import com.tcgp.controlplane.rule.RuleReleaseService.PublishRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.ReleaseDiff;
import com.tcgp.controlplane.rule.RuleReleaseService.RollbackRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.RuleRelease;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import javax.sql.DataSource;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import org.springframework.boot.SpringBootConfiguration;
import org.springframework.boot.WebApplicationType;
import org.springframework.boot.autoconfigure.EnableAutoConfiguration;
import org.springframework.boot.builder.SpringApplicationBuilder;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.ComponentScan;
import org.springframework.jdbc.core.JdbcTemplate;
import org.testcontainers.containers.PostgreSQLContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

@Testcontainers(disabledWithoutDocker = true)
class PostgresRuleReleasePersistenceIntegrationTest {

    private static final UUID TENANT_A = UUID.fromString("11111111-1111-1111-1111-111111111111");
    private static final UUID TENANT_B = UUID.fromString("22222222-2222-2222-2222-222222222222");
    private static final UUID REGION_A = UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa");
    private static final UUID REGION_B = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
    private static final ObjectMapper MAPPER = new ObjectMapper();

    @Container
    private static final PostgreSQLContainer<?> POSTGRES = new PostgreSQLContainer<>("postgres:16-alpine");

    private final List<ConfigurableApplicationContext> contexts = new ArrayList<>();

    @AfterEach
    void closeContexts() {
        for (int index = contexts.size() - 1; index >= 0; index--) {
            contexts.get(index).close();
        }
    }

    @Test
    void sharedDatabaseSupportsMultipleInstancesReplayAndRealContextRestart() {
        ConfigurableApplicationContext firstContext = newContext();
        ConfigurableApplicationContext secondContext = newContext();
        RuleReleaseService first = firstContext.getBean(RuleReleaseService.class);
        RuleReleaseService second = secondContext.getBean(RuleReleaseService.class);
        String ruleId = "R-PER-101";
        String key = "shared-publish-key";
        PublishRequest request = publishRequest(ruleId, "共享数据库版本");
        TenantContext context = context(TENANT_A, REGION_A);

        RuleRelease published = first.publish(context, request, key);
        RuleRelease replayed = second.publish(context, request, key);

        assertThat(replayed.releaseId()).isEqualTo(published.releaseId());
        assertThat(desired(second.desiredState(context), ruleId).desiredVersion())
                .isEqualTo(published.desiredVersion());
        RuleRelease active = second.ack(context, ack(published, published.checksum()), "shared-ack-key");
        assertThat(active.status()).isEqualTo(RuleReleaseStatus.ACTIVE);

        firstContext.close();
        ConfigurableApplicationContext restartedContext = newContext();
        RuleReleaseService restarted = restartedContext.getBean(RuleReleaseService.class);
        RuleVersionStore versions = restartedContext.getBean(RuleVersionStore.class);

        assertThat(restartedContext.getBean(RuleReleaseRepository.class))
                .isInstanceOf(PostgresRuleReleaseRepository.class);
        assertThat(versions.history(TENANT_A, ruleId)).hasSize(1);
        assertThat(restarted.history(TENANT_A, REGION_A, ruleId)).hasSize(1);
        assertThat(desired(restarted.desiredState(context), ruleId).status())
                .isEqualTo(RuleReleaseStatus.ACTIVE);
        assertThat(diff(restarted.diff(context), ruleId).inSync()).isTrue();
        assertThat(restarted.publish(context, request, key).releaseId()).isEqualTo(published.releaseId());

        PublishRequest different = publishRequest(ruleId, "同键不同请求");
        assertThatThrownBy(() -> restarted.publish(context, different, key))
                .isInstanceOf(RuleConflictException.class);
        assertThat(versions.history(TENANT_A, ruleId)).hasSize(1);

        JdbcTemplate jdbc = new JdbcTemplate(restartedContext.getBean(DataSource.class));
        Long idempotencyRows = jdbc.queryForObject(
                "SELECT count(*) FROM rule_write_idempotency "
                        + "WHERE tenant_id = ? AND region_id = ? AND operation = 'PUBLISH' AND idempotency_key = ?",
                Long.class,
                TENANT_A,
                REGION_A,
                key);
        assertThat(idempotencyRows).isEqualTo(1);
    }

    @Test
    void pullAckAndRollbackAreIsolatedByRegionAndTenant() {
        RuleReleaseService first = newContext().getBean(RuleReleaseService.class);
        RuleReleaseService second = newContext().getBean(RuleReleaseService.class);
        String ruleId = "R-ISO-101";
        TenantContext regionA = context(TENANT_A, REGION_A);
        TenantContext regionB = context(TENANT_A, REGION_B);

        RuleRelease a1 = first.publish(regionA, publishRequest(ruleId, "区域 A 版本一"), null);
        RuleRelease a2 = first.publish(regionA, publishRequest(ruleId, "区域 A 版本二"), null);

        assertThat(second.desiredState(regionB).releases()).isEmpty();
        assertThat(second.diff(regionB)).isEmpty();
        assertThatThrownBy(() -> second.ack(regionB, ack(a2, a2.checksum()), null))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anyMatch(item -> item.code().equals("RELEASE_NOT_FOUND")));
        assertThatThrownBy(() -> second.rollback(
                        regionB, new RollbackRequest(ruleId, a1.ruleVersion()), null))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anyMatch(item -> item.code().equals("RELEASE_NOT_FOUND")));
        assertThat(second.history(TENANT_A, REGION_B, ruleId)).isEmpty();
        assertThat(desired(second.desiredState(regionA), ruleId).desiredVersion())
                .isEqualTo(a2.desiredVersion());
        assertThat(desired(second.desiredState(regionA), ruleId).status())
                .isEqualTo(RuleReleaseStatus.DISTRIBUTING);

        RuleRelease b1 = second.publish(regionB, publishRequest(ruleId, "区域 B 版本"), null);
        first.ack(regionA, ack(a2, a2.checksum()), null);
        second.ack(regionB, ack(b1, b1.checksum()), null);

        RuleRelease rolledBack = second.rollback(regionA, new RollbackRequest(ruleId, null), null);

        assertThat(rolledBack.ruleVersion()).isEqualTo(a1.ruleVersion());
        assertThat(desired(first.desiredState(regionA), ruleId).desiredVersion())
                .isEqualTo(rolledBack.desiredVersion());
        assertThat(desired(first.desiredState(regionA), ruleId).status())
                .isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(desired(second.desiredState(regionB), ruleId).desiredVersion())
                .isEqualTo(b1.desiredVersion());
        assertThat(desired(second.desiredState(regionB), ruleId).status()).isEqualTo(RuleReleaseStatus.ACTIVE);
        assertThat(diff(second.diff(regionB), ruleId).inSync()).isTrue();

        TenantContext otherTenant = context(TENANT_B, REGION_A);
        assertThat(second.desiredState(otherTenant).releases())
                .noneMatch(release -> release.ruleId().equals(ruleId));
        assertThat(second.history(TENANT_B, REGION_A, ruleId)).isEmpty();
        assertThatThrownBy(() -> second.ack(otherTenant, ack(a2, a2.checksum()), null))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anyMatch(item -> item.code().equals("RELEASE_NOT_FOUND")));

        RuleRelease other = second.publish(otherTenant, publishRequest(ruleId, "其他租户"), null);
        assertThat(other.ruleVersion()).isEqualTo(1);
        assertThat(second.desiredState(otherTenant).tenantId()).isEqualTo(TENANT_B);
        assertThat(first.desiredState(regionA).tenantId()).isEqualTo(TENANT_A);
    }

    @Test
    void failedRegressionPersistsNothingAndChecksumMismatchDeactivatesRelease() {
        ConfigurableApplicationContext application = newContext();
        RuleReleaseService service = application.getBean(RuleReleaseService.class);
        RuleVersionStore versions = application.getBean(RuleVersionStore.class);
        TenantContext context = context(TENANT_A, REGION_A);
        String rejectedRule = "R-REG-101";
        PublishRequest failed = publishRequest(rejectedRule, "失败回归");
        List<RegressionSample> wrongSamples = new ArrayList<>(failed.samples());
        RegressionSample first = wrongSamples.get(0);
        wrongSamples.set(0, new RegressionSample(
                first.name(),
                first.event(),
                first.history(),
                new ExpectedOutcome("PASS", "LOW", "NONE")));

        assertThatThrownBy(() -> service.publish(
                        context, new PublishRequest(failed.rule(), null, wrongSamples), "failed-regression-key"))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anyMatch(item -> item.code().equals("REGRESSION_FAILED")));
        assertThat(versions.history(TENANT_A, rejectedRule)).isEmpty();
        assertThat(service.history(TENANT_A, REGION_A, rejectedRule)).isEmpty();
        assertThat(service.desiredState(context).releases())
                .noneMatch(release -> release.ruleId().equals(rejectedRule));

        String ruleId = "R-CHK-101";
        RuleRelease published = service.publish(context, publishRequest(ruleId, "校验和"), null);
        assertThat(service.ack(context, ack(published, published.checksum()), null).status())
                .isEqualTo(RuleReleaseStatus.ACTIVE);

        RuleRelease mismatch = service.ack(context, ack(published, "0".repeat(64)), null);

        assertThat(mismatch.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(diff(service.diff(context), ruleId).inSync()).isFalse();
        RuleReleaseRepository repository = application.getBean(RuleReleaseRepository.class);
        repository.scope(TENANT_A, REGION_A);
        assertThat(repository.actualStates(TENANT_A, REGION_A))
                .filteredOn(actual -> actual.ruleId().equals(ruleId))
                .singleElement()
                .satisfies(actual -> {
                    assertThat(actual.outcome()).isEqualTo("CHECKSUM_MISMATCH");
                    assertThat(actual.actualChecksum()).isEqualTo("0".repeat(64));
                });
    }

    @Test
    void rolloutControlsAndPausedStatusPersistAcrossRestart() {
        ConfigurableApplicationContext application = newContext();
        RuleReleaseService service = application.getBean(RuleReleaseService.class);
        InMemoryAuditSink auditSink = (InMemoryAuditSink) application.getBean(AuditSink.class);
        TenantContext context = context(TENANT_A, REGION_A);
        String canaryRule = "R-ROL-101";
        String scheduledRule = "R-ROL-102";
        Instant from = Instant.parse("2026-12-24T00:00:00Z");
        Instant until = Instant.parse("2026-12-31T00:00:00Z");

        RuleRelease canary = service.publish(
                context,
                new PublishRequest(
                        rule(canaryRule, "灰度持久化"),
                        "AP-ROLLOUT-1",
                        passingSamples(),
                        RolloutMode.CANARY,
                        35,
                        from,
                        until),
                null);
        assertThat(canary.rolloutMode()).isEqualTo(RolloutMode.CANARY);
        assertThat(canary.canaryPercent()).isEqualTo(35);
        RuleRelease paused = service.ack(context, ack(canary, canary.checksum(), "FAILED"), null);
        assertThat(paused.status()).isEqualTo(RuleReleaseStatus.PAUSED);

        RuleRelease scheduled = service.publish(
                context,
                new PublishRequest(
                        rule(scheduledRule, "定时持久化"),
                        "AP-ROLLOUT-2",
                        passingSamples(),
                        RolloutMode.SCHEDULED,
                        null,
                        from,
                        until),
                null);
        assertThat(scheduled.effectiveFrom()).isEqualTo(from);
        assertThat(scheduled.effectiveUntil()).isEqualTo(until);

        application.close();
        ConfigurableApplicationContext restartedContext = newContext();
        RuleReleaseService restarted = restartedContext.getBean(RuleReleaseService.class);
        DesiredState desiredState = restarted.desiredState(context);

        assertThat(desired(desiredState, canaryRule).status()).isEqualTo(RuleReleaseStatus.PAUSED);
        assertThat(desired(desiredState, canaryRule).rolloutMode()).isEqualTo(RolloutMode.CANARY);
        assertThat(desired(desiredState, canaryRule).canaryPercent()).isEqualTo(35);
        assertThat(desired(desiredState, canaryRule).effectiveFrom()).isEqualTo(from);
        assertThat(desired(desiredState, canaryRule).effectiveUntil()).isEqualTo(until);
        assertThat(diff(restarted.diff(context), canaryRule).status())
                .isEqualTo(RuleReleaseStatus.PAUSED);
        assertThat(diff(restarted.diff(context), canaryRule).rolloutMode())
                .isEqualTo(RolloutMode.CANARY);

        assertThat(desired(desiredState, scheduledRule).rolloutMode())
                .isEqualTo(RolloutMode.SCHEDULED);
        assertThat(desired(desiredState, scheduledRule).canaryPercent()).isNull();
        assertThat(desired(desiredState, scheduledRule).effectiveFrom()).isEqualTo(from);
        assertThat(desired(desiredState, scheduledRule).effectiveUntil()).isEqualTo(until);
        assertThat(restarted.history(TENANT_A, REGION_A, canaryRule))
                .singleElement()
                .satisfies(release -> assertThat(release.status())
                        .isEqualTo(RuleReleaseStatus.PAUSED));
        assertThat(auditSink.events()).anyMatch(event -> "rule.release.paused".equals(event.action()));
    }

    @Test
    void approvalLedgerPersistsAcrossRestartAndIsolatesScope() {
        // Task 29 / Issue #387：审批记录 PostgreSQL 持久化、重启后查询与租户/区域隔离。
        ConfigurableApplicationContext application = newContext();
        RuleReleaseService service = application.getBean(RuleReleaseService.class);
        TenantContext publisher = context(TENANT_A, REGION_A, "persistence-publisher");
        TenantContext approver = context(TENANT_A, REGION_A, "persistence-approver");
        String ruleId = "R-APP-101";
        RuleRelease pending = service.publish(
                publisher,
                new PublishRequest(blockingRule(ruleId, "审批记录持久化"), null, passingSamples("HIGH", "BLOCK")),
                null);
        assertThat(pending.status()).isEqualTo(RuleReleaseStatus.VALIDATED);
        assertThat(service.approvals(publisher, pending.releaseId())).isEmpty();

        RuleRelease approved = service.approve(
                approver, new ApproveRequest(pending.releaseId(), "审批通过"), null);
        assertThat(approved.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        application.close();

        ConfigurableApplicationContext restartedContext = newContext();
        RuleReleaseService restarted = restartedContext.getBean(RuleReleaseService.class);
        assertThat(restarted.approvals(publisher, pending.releaseId()))
                .singleElement()
                .satisfies(record -> {
                    assertThat(record.decision()).isEqualTo("APPROVED");
                    assertThat(record.approver()).isEqualTo("persistence-approver");
                    assertThat(record.approvalId()).isNull();
                    assertThat(record.comment()).isEqualTo("审批通过");
                });
        for (TenantContext otherScope : List.of(
                context(TENANT_A, REGION_B, "persistence-approver"),
                context(TENANT_B, REGION_A, "persistence-approver"))) {
            assertThatThrownBy(() -> restarted.approvals(otherScope, pending.releaseId()))
                    .isInstanceOf(RuleValidationException.class)
                    .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                            .anyMatch(item -> item.code().equals("RELEASE_NOT_FOUND")));
        }
    }

    @SpringBootConfiguration
    @EnableAutoConfiguration
    @ComponentScan(basePackages = "com.tcgp.controlplane.rule")
    static class RulePersistenceApplication {

        @Bean
        AuditSink auditSink() {
            return new InMemoryAuditSink();
        }

        @Bean
        DataPlaneClient dataPlaneClient() {
            return new DataPlaneClient("http://localhost:18081");
        }
    }

    private ConfigurableApplicationContext newContext() {
        ConfigurableApplicationContext context = new SpringApplicationBuilder(RulePersistenceApplication.class)
                .web(WebApplicationType.NONE)
                .run(
                        "--spring.profiles.active=postgres-integration",
                        "--spring.main.banner-mode=off",
                        "--spring.datasource.url=" + POSTGRES.getJdbcUrl(),
                        "--spring.datasource.username=" + POSTGRES.getUsername(),
                        "--spring.datasource.password=" + POSTGRES.getPassword(),
                        "--spring.datasource.hikari.maximum-pool-size=3",
                        "--spring.flyway.enabled=true",
                        "--tcgp.audit.store=memory");
        contexts.add(context);
        return context;
    }

    private static PublishRequest publishRequest(String ruleId, String name) {
        JsonNode rule = rule(ruleId, name);
        return new PublishRequest(rule, null, passingSamples());
    }

    private static JsonNode rule(String ruleId, String name) {
        ObjectNode rule = (ObjectNode) MAPPER.readTree("""
                {
                  "id": "R-PERSIST-BASE",
                  "name": "持久化测试",
                  "version": 1,
                  "dslVersion": 1,
                  "scope": { "tenant": "*", "region": "*", "deviceGroup": "office" },
                  "when": { "all": [
                    { "field": "device.type", "op": "eq", "value": "storage" },
                    { "field": "device.authorized", "op": "eq", "value": false }
                  ] },
                  "risk": "LOW",
                  "action": { "type": "ALLOW", "target": "device", "requireApproval": false },
                  "window": {
                    "cooldown": "10m",
                    "effective": { "from": "2026-01-01T00:00:00Z", "to": "2027-12-31T23:59:59Z" }
                  }
                }
                """);
        rule.put("id", ruleId);
        rule.put("name", name);
        return rule;
    }

    private static List<RegressionSample> passingSamples() {
        return passingSamples("LOW", "ALLOW");
    }

    private static List<RegressionSample> passingSamples(String risk, String action) {
        return List.of(
                sample("命中", "{ \"device\": { \"type\": \"storage\", \"authorized\": false } }",
                        "FAIL", risk, action),
                sample("不命中", "{ \"device\": { \"type\": \"printer\", \"authorized\": false } }",
                        "PASS", risk, "NONE"),
                sample("边界", "{ \"device\": {} }", "UNKNOWN", risk, "NONE"));
    }

    private static JsonNode blockingRule(String ruleId, String name) {
        ObjectNode rule = (ObjectNode) rule(ruleId, name);
        rule.put("risk", "HIGH");
        ObjectNode action = (ObjectNode) rule.get("action");
        action.put("type", "BLOCK");
        action.put("requireApproval", true);
        return rule;
    }

    private static RegressionSample sample(
            String name, String eventJson, String verdict, String risk, String action) {
        return new RegressionSample(
                name, MAPPER.readTree(eventJson), List.of(), new ExpectedOutcome(verdict, risk, action));
    }

    private static AckRequest ack(RuleRelease release, String checksum) {
        return ack(release, checksum, null);
    }

    private static AckRequest ack(RuleRelease release, String checksum, String outcome) {
        return new AckRequest(
                release.ruleId(), release.desiredVersion(), release.ruleVersion(), outcome, checksum);
    }

    private static TenantContext context(UUID tenantId, UUID regionId) {
        return context(tenantId, regionId, "persistence-tester");
    }

    private static TenantContext context(UUID tenantId, UUID regionId, String userId) {
        return new TenantContext(tenantId, regionId, userId, Set.of(Role.ADMIN), "postgres-test");
    }

    private static RuleReleaseService.DesiredRelease desired(DesiredState state, String ruleId) {
        return state.releases().stream()
                .filter(release -> release.ruleId().equals(ruleId))
                .findFirst()
                .orElseThrow();
    }

    private static ReleaseDiff diff(List<ReleaseDiff> diffs, String ruleId) {
        return diffs.stream().filter(diff -> diff.ruleId().equals(ruleId)).findFirst().orElseThrow();
    }
}
