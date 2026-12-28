package com.tcgp.controlplane.rule;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.rule.RuleRegressionService.ExpectedOutcome;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionSample;
import com.tcgp.controlplane.rule.RuleReleaseService.AckRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.ApproveRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.DesiredRelease;
import com.tcgp.controlplane.rule.RuleReleaseService.DesiredState;
import com.tcgp.controlplane.rule.RuleReleaseService.PublishRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.ReleaseDiff;
import com.tcgp.controlplane.rule.RuleReleaseService.RollbackRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.RuleRelease;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.node.ObjectNode;

/**
 * M3-03 灰度与定时下发（FR-GOV-05、系统设计 §5.5/§5.11）：
 * 全量/增量/灰度/定时模式、灰度比例与生效窗口校验、灰度失败自动暂停与审计、
 * 审批不可绕过、幂等重放与回滚兼容。
 */
class RuleReleaseRolloutTest {

    private static final UUID TENANT_A = RuleFixtures.TENANT_A;
    private static final UUID REGION_A = RuleFixtures.REGION_A;

    private InMemoryAuditSink auditSink;
    private RuleReleaseService service;
    private TenantContext context;

    @BeforeEach
    void setUp() {
        InMemoryRuleListCatalog catalog = new InMemoryRuleListCatalog();
        auditSink = new InMemoryAuditSink();
        RuleDslValidator validator = new RuleDslValidator(catalog);
        RuleCompiler compiler = new RuleCompiler(RuleFixtures.MAPPER, catalog);
        RuleVersionStore versionStore = new RuleVersionStore(
                new InMemoryRuleVersionRepository(), validator, compiler, RuleFixtures.MAPPER);
        RuleRegressionService regressionService = new RuleRegressionService(validator, compiler);
        RuleReleaseRepository repository = new InMemoryRuleReleaseRepository();
        service = new RuleReleaseService(
                versionStore, compiler, regressionService, auditSink, repository, RuleFixtures.MAPPER);
        context = new TenantContext(
                TENANT_A, REGION_A, "rollout-tester", Set.of(Role.ADMIN), "rollout-test");
    }

    @Test
    void supportsFullIncrementalCanaryAndScheduledRolloutModesAndExposesFields() {
        RuleRelease full = service.publish(
                context,
                new PublishRequest(rule("R-GRAY-301", "ALLOW", false), null, samples("LOW", "ALLOW")),
                null);
        assertThat(full.rolloutMode()).isEqualTo(RolloutMode.FULL);
        assertThat(full.canaryPercent()).isNull();
        assertThat(full.effectiveFrom()).isNull();
        assertThat(full.effectiveUntil()).isNull();

        Instant from = Instant.parse("2026-12-24T00:00:00Z");
        Instant until = Instant.parse("2026-12-31T00:00:00Z");
        RuleRelease incremental = service.publish(
                context,
                request(rule("R-GRAY-302", "ALLOW", false), null, RolloutMode.INCREMENTAL, 25, null, null),
                null);
        RuleRelease canary = service.publish(
                context,
                request(rule("R-GRAY-303", "ALLOW", false), null, RolloutMode.CANARY, 10, null, null),
                null);
        RuleRelease scheduled = service.publish(
                context,
                request(rule("R-GRAY-304", "ALLOW", false), null, RolloutMode.SCHEDULED, null, from, until),
                null);

        assertThat(incremental.rolloutMode()).isEqualTo(RolloutMode.INCREMENTAL);
        assertThat(incremental.canaryPercent()).isEqualTo(25);
        assertThat(canary.rolloutMode()).isEqualTo(RolloutMode.CANARY);
        assertThat(canary.canaryPercent()).isEqualTo(10);
        assertThat(scheduled.rolloutMode()).isEqualTo(RolloutMode.SCHEDULED);
        assertThat(scheduled.canaryPercent()).isNull();
        assertThat(scheduled.effectiveFrom()).isEqualTo(from);
        assertThat(scheduled.effectiveUntil()).isEqualTo(until);

        DesiredState desiredState = service.desiredState(context);
        DesiredRelease desiredScheduled = desired(desiredState, "R-GRAY-304");
        assertThat(desiredScheduled.rolloutMode()).isEqualTo(RolloutMode.SCHEDULED);
        assertThat(desiredScheduled.effectiveFrom()).isEqualTo(from);
        assertThat(desiredScheduled.effectiveUntil()).isEqualTo(until);
        DesiredRelease desiredCanary = desired(desiredState, "R-GRAY-303");
        assertThat(desiredCanary.rolloutMode()).isEqualTo(RolloutMode.CANARY);
        assertThat(desiredCanary.canaryPercent()).isEqualTo(10);

        ReleaseDiff diffScheduled = diff(service.diff(context), "R-GRAY-304");
        assertThat(diffScheduled.rolloutMode()).isEqualTo(RolloutMode.SCHEDULED);
        assertThat(diffScheduled.effectiveFrom()).isEqualTo(from);
        assertThat(diffScheduled.effectiveUntil()).isEqualTo(until);
        ReleaseDiff diffIncremental = diff(service.diff(context), "R-GRAY-302");
        assertThat(diffIncremental.rolloutMode()).isEqualTo(RolloutMode.INCREMENTAL);
        assertThat(diffIncremental.canaryPercent()).isEqualTo(25);

        assertThat(service.latestReleases(context))
                .filteredOn(release -> release.ruleId().equals("R-GRAY-304"))
                .singleElement()
                .satisfies(release -> {
                    assertThat(release.rolloutMode()).isEqualTo(RolloutMode.SCHEDULED);
                    assertThat(release.effectiveFrom()).isEqualTo(from);
                    assertThat(release.effectiveUntil()).isEqualTo(until);
                });
        assertThat(auditSink.events())
                .filteredOn(event -> "rule.release.publish".equals(event.action()))
                .anySatisfy(event -> assertThat(event.reason())
                        .contains("rolloutMode=SCHEDULED")
                        .contains("effectiveFrom=" + from)
                        .contains("effectiveUntil=" + until));
    }

    @Test
    void validatesCanaryPercentAndEffectiveWindowForAllModes() {
        JsonNode allowRule = rule("R-GRAY-311", "ALLOW", false);
        assertInvalid(
                request(allowRule, null, RolloutMode.CANARY, null, null, null),
                "CANARY_PERCENT_REQUIRED");
        assertInvalid(
                request(allowRule, null, RolloutMode.CANARY, 0, null, null),
                "CANARY_PERCENT_OUT_OF_RANGE");
        assertInvalid(
                request(allowRule, null, RolloutMode.INCREMENTAL, 101, null, null),
                "CANARY_PERCENT_OUT_OF_RANGE");
        assertInvalid(
                request(allowRule, null, RolloutMode.FULL, 20, null, null),
                "CANARY_PERCENT_NOT_APPLICABLE");
        assertInvalid(
                request(allowRule, null, RolloutMode.SCHEDULED, null, null, null),
                "EFFECTIVE_FROM_REQUIRED");

        Instant from = Instant.parse("2026-12-24T00:00:00Z");
        assertInvalid(
                request(allowRule, null, RolloutMode.SCHEDULED, null, from, from),
                "EFFECTIVE_WINDOW_INVALID");
        assertInvalid(
                request(allowRule, null, RolloutMode.CANARY, 10, from, until(from)),
                "EFFECTIVE_WINDOW_INVALID");

        assertThat(service.history(TENANT_A, REGION_A, "R-GRAY-311")).isEmpty();
        assertThat(service.desiredState(context).releases())
                .noneMatch(release -> release.ruleId().equals("R-GRAY-311"));
    }

    @Test
    void canaryAndIncrementalFailureAutoPauseWithAuditWhileFullKeepsFailed() {
        RuleRelease canary = service.publish(
                context,
                request(rule("R-GRAY-321", "BLOCK", true), "AP-CANARY",
                        RolloutMode.CANARY, 20, null, null),
                null);
        assertThat(canary.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);

        RuleRelease paused = service.ack(context, ack(canary, "FAILED"), null);

        assertThat(paused.status()).isEqualTo(RuleReleaseStatus.PAUSED);
        assertThat(service.history(TENANT_A, REGION_A, "R-GRAY-321"))
                .singleElement()
                .satisfies(release -> assertThat(release.status()).isEqualTo(RuleReleaseStatus.PAUSED));
        assertThat(desired(service.desiredState(context), "R-GRAY-321").status())
                .isEqualTo(RuleReleaseStatus.PAUSED);
        ReleaseDiff pausedDiff = diff(service.diff(context), "R-GRAY-321");
        assertThat(pausedDiff.status()).isEqualTo(RuleReleaseStatus.PAUSED);
        assertThat(pausedDiff.inSync()).isFalse();
        assertThat(auditSink.events())
                .anySatisfy(event -> {
                    assertThat(event.action()).isEqualTo("rule.release.paused");
                    assertThat(event.decision()).isEqualTo("PAUSE");
                    assertThat(event.resource()).isEqualTo("rule:R-GRAY-321");
                    assertThat(event.reason())
                            .contains("rolloutMode=CANARY")
                            .contains("canaryPercent=20");
                });

        RuleRelease lateSuccess = service.ack(context, ack(canary, null), null);
        assertThat(lateSuccess.status()).isEqualTo(RuleReleaseStatus.PAUSED);
        assertThat(diff(service.diff(context), "R-GRAY-321").status())
                .isEqualTo(RuleReleaseStatus.PAUSED);

        RuleRelease incremental = service.publish(
                context,
                request(rule("R-GRAY-322", "ALLOW", false), null,
                        RolloutMode.INCREMENTAL, 50, null, null),
                null);
        assertThat(service.ack(context, ack(incremental, "FAILED"), null).status())
                .isEqualTo(RuleReleaseStatus.PAUSED);
        assertThat(auditSink.events())
                .anyMatch(event -> "rule.release.paused".equals(event.action())
                        && "rule:R-GRAY-322".equals(event.resource()));

        RuleRelease full = service.publish(
                context,
                request(rule("R-GRAY-323", "ALLOW", false), null, RolloutMode.FULL, null, null, null),
                null);
        RuleRelease failed = service.ack(context, ack(full, "FAILED"), null);
        assertThat(failed.status()).isEqualTo(RuleReleaseStatus.FAILED);
        assertThat(auditSink.events())
                .noneMatch(event -> "rule.release.paused".equals(event.action())
                        && "rule:R-GRAY-323".equals(event.resource()));
    }

    @Test
    void canaryRolloutDoesNotBypassApprovalAndPausedReleaseCanRollback() {
        JsonNode ruleV1 = rule("R-GRAY-331", "BLOCK", true);
        RuleRelease first = service.publish(
                context,
                new PublishRequest(ruleV1, "AP-V1", samples("HIGH", "BLOCK")),
                null);
        service.ack(context, ack(first, null), null);

        ObjectNode ruleV2 = rule("R-GRAY-331", "BLOCK", true);
        ruleV2.put("name", "灰度版本 v2");
        RuleRelease unapproved = service.publish(
                context,
                request(ruleV2, null, RolloutMode.CANARY, 10, null, null),
                null);
        assertThat(unapproved.status()).isEqualTo(RuleReleaseStatus.VALIDATED);
        assertThat(unapproved.requiresApproval()).isTrue();
        assertThat(service.desiredState(context).releases())
                .filteredOn(release -> release.ruleId().equals("R-GRAY-331"))
                .singleElement()
                .satisfies(release -> assertThat(release.ruleVersion()).isEqualTo(first.ruleVersion()));
        assertThat(service.history(TENANT_A, REGION_A, "R-GRAY-331"))
                .filteredOn(release -> release.releaseId().equals(unapproved.releaseId()))
                .singleElement()
                .satisfies(release -> assertThat(release.status())
                        .isEqualTo(RuleReleaseStatus.VALIDATED));

        RuleRelease approved = service.publish(
                approverContext(),
                request(ruleV2, "AP-V2", RolloutMode.CANARY, 10, null, null),
                null);
        assertThat(approved.releaseId()).isEqualTo(unapproved.releaseId());
        assertThat(approved.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(unapproved.submittedBy()).isEqualTo("rollout-tester");
        assertThat(approved.submittedBy()).isEqualTo("rollout-tester");
        RuleRelease paused = service.ack(context, ack(approved, "FAILED"), null);
        assertThat(paused.status()).isEqualTo(RuleReleaseStatus.PAUSED);

        RuleRelease rolledBack = service.rollback(
                context, new RollbackRequest("R-GRAY-331", first.ruleVersion()), null);

        assertThat(rolledBack.ruleVersion()).isEqualTo(first.ruleVersion());
        assertThat(rolledBack.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(rolledBack.rolloutMode()).isEqualTo(RolloutMode.FULL);
        assertThat(rolledBack.canaryPercent()).isNull();
        assertThat(rolledBack.effectiveFrom()).isNull();
        assertThat(rolledBack.desiredVersion()).isGreaterThan(paused.desiredVersion());
        assertThat(service.history(TENANT_A, REGION_A, "R-GRAY-331"))
                .anySatisfy(release -> assertThat(release.status())
                        .isEqualTo(RuleReleaseStatus.ROLLED_BACK));
        assertThat(desired(service.desiredState(context), "R-GRAY-331").desiredVersion())
                .isEqualTo(rolledBack.desiredVersion());
    }

    @Test
    void idempotentReplayAndRolloutConfigChangeBehavior() {
        JsonNode rule = rule("R-GRAY-341", "BLOCK", true);
        PublishRequest canaryRequest = request(rule, "AP-IDEM", RolloutMode.CANARY, 15, null, null);

        RuleRelease first = service.publish(context, canaryRequest, "canary-publish-key");
        RuleRelease replayed = service.publish(context, canaryRequest, "canary-publish-key");

        assertThat(replayed.releaseId()).isEqualTo(first.releaseId());
        assertThat(replayed.rolloutMode()).isEqualTo(RolloutMode.CANARY);
        assertThat(replayed.canaryPercent()).isEqualTo(15);
        assertThat(service.history(TENANT_A, REGION_A, "R-GRAY-341")).hasSize(1);

        AckRequest failedAck = ack(first, "FAILED");
        RuleRelease paused = service.ack(context, failedAck, "canary-ack-key");
        RuleRelease replayedAck = service.ack(context, failedAck, "canary-ack-key");
        assertThat(replayedAck.releaseId()).isEqualTo(paused.releaseId());
        assertThat(replayedAck.status()).isEqualTo(RuleReleaseStatus.PAUSED);
        assertThat(auditSink.events())
                .filteredOn(event -> "rule.release.paused".equals(event.action()))
                .hasSize(1);
        assertThatThrownBy(() -> service.ack(
                        context, ack(first, null), "canary-ack-key"))
                .isInstanceOf(RuleConflictException.class);

        RuleRelease full = service.publish(
                context,
                request(rule, "AP-IDEM", RolloutMode.FULL, null, null, null),
                "full-publish-key");
        assertThat(full.releaseId()).isNotEqualTo(first.releaseId());
        assertThat(full.rolloutMode()).isEqualTo(RolloutMode.FULL);
        assertThat(service.history(TENANT_A, REGION_A, "R-GRAY-341")).hasSize(2);
    }

    @Test
    void selfApprovalIsRejectedForPendingReleaseAndResubmitShortcut() {
        JsonNode rule = rule("R-GRAY-351", "BLOCK", true);
        RuleRelease pending = service.publish(
                context,
                new PublishRequest(rule, null, samples("HIGH", "BLOCK")),
                null);
        assertThat(pending.status()).isEqualTo(RuleReleaseStatus.VALIDATED);
        assertThat(pending.submittedBy()).isEqualTo("rollout-tester");

        assertThatThrownBy(() -> service.approve(
                        context, new ApproveRequest(pending.releaseId()), null))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anyMatch(item -> item.code().equals("SELF_APPROVAL_FORBIDDEN")));
        assertThat(service.history(TENANT_A, REGION_A, "R-GRAY-351"))
                .filteredOn(release -> release.releaseId().equals(pending.releaseId()))
                .singleElement()
                .satisfies(release -> assertThat(release.status()).isEqualTo(RuleReleaseStatus.VALIDATED));
        assertThat(service.approvals(context, pending.releaseId())).isEmpty();

        assertThatThrownBy(() -> service.publish(
                        context,
                        new PublishRequest(rule, "AP-SELF", samples("HIGH", "BLOCK")),
                        null))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anyMatch(item -> item.code().equals("SELF_APPROVAL_FORBIDDEN")));
        assertThat(service.approvals(context, pending.releaseId())).isEmpty();
    }

    /**
     * Task 29 / Issue #387：独立审批记录写入、查询与租户/区域隔离。
     */
    @Test
    void approvalLedgerRecordsApprovalDecisionsAndIsolatesByScope() {
        JsonNode rule = rule("R-GRAY-361", "BLOCK", true);
        RuleRelease pending = service.publish(
                context,
                new PublishRequest(rule, null, samples("HIGH", "BLOCK")),
                null);
        assertThat(pending.status()).isEqualTo(RuleReleaseStatus.VALIDATED);
        assertThat(service.approvals(context, pending.releaseId())).isEmpty();

        assertThatThrownBy(() -> service.approve(
                        approverContext(),
                        new ApproveRequest(pending.releaseId(), "x".repeat(501)),
                        null))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anyMatch(item -> item.code().equals("COMMENT_TOO_LONG")));
        assertThat(service.approvals(context, pending.releaseId())).isEmpty();
        assertThatThrownBy(() -> service.publish(
                        context,
                        new PublishRequest(
                                rule("R-GRAY-364", "BLOCK", true),
                                "A".repeat(257),
                                samples("HIGH", "BLOCK")),
                        null))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anyMatch(item -> item.code().equals("APPROVAL_ID_TOO_LONG")));

        RuleRelease approved = service.approve(
                approverContext(),
                new ApproveRequest(pending.releaseId(), " 已复核影响面与回滚方案 "),
                null);
        assertThat(approved.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(service.approvals(context, pending.releaseId()))
                .singleElement()
                .satisfies(record -> {
                    assertThat(record.releaseId()).isEqualTo(pending.releaseId());
                    assertThat(record.ruleId()).isEqualTo("R-GRAY-361");
                    assertThat(record.tenantId()).isEqualTo(TENANT_A);
                    assertThat(record.regionId()).isEqualTo(REGION_A);
                    assertThat(record.decision()).isEqualTo("APPROVED");
                    assertThat(record.approver()).isEqualTo("rollout-approver");
                    assertThat(record.approvalId()).isNull();
                    assertThat(record.comment()).isEqualTo("已复核影响面与回滚方案");
                    assertThat(record.decidedAt()).isNotNull();
                });

        // 非 VALIDATED 状态的重复审批不重复写入审批记录。
        service.approve(approverContext(), new ApproveRequest(pending.releaseId(), "重复审批"), null);
        assertThat(service.approvals(context, pending.releaseId())).hasSize(1);

        TenantContext otherRegion = new TenantContext(
                TENANT_A, RuleFixtures.REGION_B, "rollout-approver", Set.of(Role.ADMIN), "other-region");
        TenantContext otherTenant = new TenantContext(
                RuleFixtures.TENANT_B, REGION_A, "rollout-approver", Set.of(Role.ADMIN), "other-tenant");
        for (TenantContext scoped : List.of(otherRegion, otherTenant)) {
            assertThatThrownBy(() -> service.approvals(scoped, pending.releaseId()))
                    .isInstanceOf(RuleValidationException.class)
                    .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                            .anyMatch(item -> item.code().equals("RELEASE_NOT_FOUND")));
        }

        // publish 补审快捷路径：发布人之外的用户携带 approvalId 审批同一待审发布。
        JsonNode ruleV2 = rule("R-GRAY-362", "BLOCK", true);
        RuleRelease pendingShortcut = service.publish(
                context,
                new PublishRequest(ruleV2, null, samples("HIGH", "BLOCK")),
                null);
        assertThat(pendingShortcut.status()).isEqualTo(RuleReleaseStatus.VALIDATED);
        RuleRelease shortcutApproved = service.publish(
                approverContext(),
                new PublishRequest(ruleV2, "AP-362", samples("HIGH", "BLOCK")),
                null);
        assertThat(shortcutApproved.releaseId()).isEqualTo(pendingShortcut.releaseId());
        assertThat(shortcutApproved.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(service.approvals(context, pendingShortcut.releaseId()))
                .singleElement()
                .satisfies(record -> {
                    assertThat(record.approver()).isEqualTo("rollout-approver");
                    assertThat(record.approvalId()).isEqualTo("AP-362");
                    assertThat(record.comment()).isNull();
                });

        // 新建发布携带 approvalId 的快捷路径同样写入审批记录。
        RuleRelease direct = service.publish(
                approverContext(),
                new PublishRequest(rule("R-GRAY-363", "BLOCK", true), "AP-363", samples("HIGH", "BLOCK")),
                null);
        assertThat(direct.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(service.approvals(context, direct.releaseId()))
                .singleElement()
                .satisfies(record -> {
                    assertThat(record.approver()).isEqualTo("rollout-approver");
                    assertThat(record.approvalId()).isEqualTo("AP-363");
                    assertThat(record.comment()).isNull();
                });
    }

    private TenantContext approverContext() {
        return new TenantContext(
                TENANT_A, REGION_A, "rollout-approver", Set.of(Role.ADMIN), "rollout-approval");
    }

    private void assertInvalid(PublishRequest request, String expectedCode) {
        assertThatThrownBy(() -> service.publish(context, request, null))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anyMatch(item -> item.code().equals(expectedCode)));
    }

    private static PublishRequest request(
            JsonNode rule,
            String approvalId,
            RolloutMode mode,
            Integer canaryPercent,
            Instant effectiveFrom,
            Instant effectiveUntil) {
        String action = rule.get("action").get("type").asText();
        String risk = rule.get("risk").asText();
        return new PublishRequest(
                rule,
                approvalId,
                samples(risk, action),
                mode,
                canaryPercent,
                effectiveFrom,
                effectiveUntil);
    }

    private static ObjectNode rule(String id, String actionType, boolean requireApproval) {
        ObjectNode rule = (ObjectNode) RuleFixtures.baseRule().deepCopy();
        String risk = "ALLOW".equals(actionType) ? "LOW" : "HIGH";
        rule.put("id", id);
        rule.put("name", "M3-03 " + id);
        rule.put("risk", risk);
        ObjectNode action = (ObjectNode) rule.get("action");
        action.put("type", actionType);
        action.put("requireApproval", requireApproval);
        return rule;
    }

    private static List<RegressionSample> samples(String risk, String action) {
        return List.of(
                sample("命中",
                        "{ \"device\": { \"type\": \"storage\", \"authorized\": false },"
                                + " \"event\": { \"type\": \"usb.insert\" } }",
                        "FAIL", risk, action),
                sample("不命中",
                        "{ \"device\": { \"type\": \"storage\", \"authorized\": true },"
                                + " \"event\": { \"type\": \"usb.insert\" } }",
                        "PASS", risk, "NONE"),
                sample("边界", "{ \"device\": {} }", "UNKNOWN", risk, "NONE"));
    }

    private static RegressionSample sample(
            String name, String eventJson, String verdict, String risk, String action) {
        return new RegressionSample(
                name,
                RuleFixtures.MAPPER.readTree(eventJson),
                List.of(),
                new ExpectedOutcome(verdict, risk, action));
    }

    private static AckRequest ack(RuleRelease release, String outcome) {
        return new AckRequest(
                release.ruleId(),
                release.desiredVersion(),
                release.ruleVersion(),
                outcome,
                release.checksum());
    }

    private static DesiredRelease desired(DesiredState state, String ruleId) {
        return state.releases().stream()
                .filter(release -> release.ruleId().equals(ruleId))
                .findFirst()
                .orElseThrow();
    }

    private static ReleaseDiff diff(List<ReleaseDiff> diffs, String ruleId) {
        return diffs.stream()
                .filter(diff -> diff.ruleId().equals(ruleId))
                .findFirst()
                .orElseThrow();
    }

    private static Instant until(Instant from) {
        return from.minusSeconds(60);
    }
}
