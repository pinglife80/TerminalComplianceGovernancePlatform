package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.rule.RuleReleaseService.ApprovalRecord;
import com.tcgp.controlplane.rule.RuleReleaseService.RegionActualState;
import com.tcgp.controlplane.rule.RuleReleaseService.RuleRelease;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.context.annotation.Profile;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Repository;
import tools.jackson.databind.ObjectMapper;

@Repository
@Profile("!in-memory & !demo")
public class PostgresRuleReleaseRepository implements RuleReleaseRepository {

    private static final String RELEASE_SELECT = """
            SELECT r.id, r.tenant_id, r.region_id, r.rule_id, r.desired_version,
                   r.checksum, r.content_fingerprint, r.status, r.requires_approval,
                   r.approved_by, r.submitted_by, r.created_at, r.updated_at, rv.version AS rule_version,
                   rv.dsl_json::text AS dsl_json,
                   r.rollout_mode, r.canary_percent, r.effective_from, r.effective_until
            FROM rule_release r
            JOIN rule_version rv ON rv.id = r.rule_version_id AND rv.tenant_id = r.tenant_id
            """;

    private final JdbcClient jdbc;
    private final ObjectMapper objectMapper;

    public PostgresRuleReleaseRepository(JdbcClient jdbc, ObjectMapper objectMapper) {
        this.jdbc = jdbc;
        this.objectMapper = objectMapper;
    }

    @Override
    public void scope(UUID tenantId, UUID regionId) {
        jdbc.sql("""
                SELECT set_config('app.tenant_id', :tenantId, true)
                    || set_config('app.region_id', :regionId, true)
                """)
                .param("tenantId", tenantId.toString())
                .param("regionId", regionId.toString())
                .query(String.class)
                .single();
    }

    @Override
    public void lockRule(UUID tenantId, UUID regionId, String ruleId) {
        lock(tenantId, regionId, "RULE:" + ruleId);
    }

    @Override
    public void lockIdempotency(UUID tenantId, UUID regionId, String operation, String key) {
        lock(tenantId, regionId, "IDEM:" + operation + ":" + key);
    }

    private void lock(UUID tenantId, UUID regionId, String key) {
        jdbc.sql("SELECT pg_advisory_xact_lock(hashtext(:scope), hashtext(:key))")
                .param("scope", tenantId + "|" + regionId)
                .param("key", key)
                .query(String.class)
                .single();
    }

    @Override
    public Optional<RuleRelease> byId(UUID tenantId, UUID regionId, UUID releaseId) {
        return jdbc.sql(RELEASE_SELECT + """
                        WHERE r.tenant_id = :tenantId AND r.region_id = :regionId AND r.id = :releaseId
                        """)
                .param("tenantId", tenantId)
                .param("regionId", regionId)
                .param("releaseId", releaseId)
                .query(this::mapRelease)
                .optional();
    }

    @Override
    public Optional<RuleRelease> latest(UUID tenantId, UUID regionId, String ruleId) {
        return jdbc.sql(RELEASE_SELECT + """
                        WHERE r.tenant_id = :tenantId AND r.region_id = :regionId AND r.rule_id = :ruleId
                        ORDER BY r.desired_version DESC
                        LIMIT 1
                        """)
                .param("tenantId", tenantId)
                .param("regionId", regionId)
                .param("ruleId", ruleId)
                .query(this::mapRelease)
                .optional();
    }

    @Override
    public Optional<RuleRelease> desired(UUID tenantId, UUID regionId, String ruleId) {
        return jdbc.sql(RELEASE_SELECT + """
                        JOIN rule_region_state s
                          ON s.desired_release_id = r.id
                         AND s.tenant_id = r.tenant_id
                         AND s.region_id = r.region_id
                         AND s.rule_id = r.rule_id
                        WHERE r.tenant_id = :tenantId AND r.region_id = :regionId AND r.rule_id = :ruleId
                        """)
                .param("tenantId", tenantId)
                .param("regionId", regionId)
                .param("ruleId", ruleId)
                .query(this::mapRelease)
                .optional();
    }

    @Override
    public List<RuleRelease> history(UUID tenantId, UUID regionId, String ruleId) {
        return jdbc.sql(RELEASE_SELECT + """
                        WHERE r.tenant_id = :tenantId AND r.region_id = :regionId AND r.rule_id = :ruleId
                        ORDER BY r.desired_version
                        """)
                .param("tenantId", tenantId)
                .param("regionId", regionId)
                .param("ruleId", ruleId)
                .query(this::mapRelease)
                .list();
    }

    @Override
    public List<RuleRelease> desiredReleases(UUID tenantId, UUID regionId) {
        return jdbc.sql(RELEASE_SELECT + """
                        JOIN rule_region_state s
                          ON s.desired_release_id = r.id
                         AND s.tenant_id = r.tenant_id
                         AND s.region_id = r.region_id
                         AND s.rule_id = r.rule_id
                        WHERE r.tenant_id = :tenantId AND r.region_id = :regionId
                        ORDER BY r.rule_id
                        """)
                .param("tenantId", tenantId)
                .param("regionId", regionId)
                .query(this::mapRelease)
                .list();
    }

    @Override
    public List<RuleRelease> latestReleases(UUID tenantId, UUID regionId) {
        return jdbc.sql(RELEASE_SELECT + """
                        WHERE r.tenant_id = :tenantId AND r.region_id = :regionId
                          AND r.id IN (
                              SELECT DISTINCT ON (r2.rule_id) r2.id
                              FROM rule_release r2
                              WHERE r2.tenant_id = :tenantId AND r2.region_id = :regionId
                              ORDER BY r2.rule_id, r2.desired_version DESC)
                        ORDER BY r.updated_at DESC
                        """)
                .param("tenantId", tenantId)
                .param("regionId", regionId)
                .query(this::mapRelease)
                .list();
    }

    @Override
    public void insert(RuleRelease release) {
        jdbc.sql("""
                        INSERT INTO rule_release (
                            id, tenant_id, region_id, rule_id, rule_version_id, desired_version,
                            checksum, content_fingerprint, status, requires_approval,
                            approved_by, submitted_by, created_at, updated_at,
                            rollout_mode, canary_percent, effective_from, effective_until)
                        VALUES (
                            :id, :tenantId, :regionId, :ruleId,
                            (SELECT id FROM rule_version
                             WHERE tenant_id = :tenantId AND rule_id = :ruleId AND version = :ruleVersion),
                            :desiredVersion, :checksum, :contentFingerprint, :status, :requiresApproval,
                            :approvedBy, :submittedBy, :createdAt, :updatedAt,
                            :rolloutMode, CAST(:canaryPercent AS integer),
                            CAST(:effectiveFrom AS timestamptz), CAST(:effectiveUntil AS timestamptz))
                        """)
                .param("id", release.releaseId())
                .param("tenantId", release.tenantId())
                .param("regionId", release.regionId())
                .param("ruleId", release.ruleId())
                .param("ruleVersion", release.ruleVersion())
                .param("desiredVersion", release.desiredVersion())
                .param("checksum", release.checksum())
                .param("contentFingerprint", release.contentFingerprint())
                .param("status", release.status().name())
                .param("requiresApproval", release.requiresApproval())
                .param("approvedBy", release.approvedBy())
                .param("submittedBy", release.submittedBy())
                .param("createdAt", Timestamp.from(release.createdAt()))
                .param("updatedAt", Timestamp.from(release.updatedAt()))
                .param("rolloutMode", release.rolloutMode() == null
                        ? RolloutMode.FULL.name()
                        : release.rolloutMode().name())
                .param("canaryPercent", release.canaryPercent())
                .param("effectiveFrom", release.effectiveFrom() == null
                        ? null
                        : Timestamp.from(release.effectiveFrom()))
                .param("effectiveUntil", release.effectiveUntil() == null
                        ? null
                        : Timestamp.from(release.effectiveUntil()))
                .update();
    }

    @Override
    public void update(RuleRelease original, RuleRelease updated) {
        int changed = jdbc.sql("""
                        UPDATE rule_release
                        SET status = :status, approved_by = :approvedBy, updated_at = :updatedAt
                        WHERE id = :id AND tenant_id = :tenantId AND region_id = :regionId
                          AND updated_at = :expectedUpdatedAt
                        """)
                .param("status", updated.status().name())
                .param("approvedBy", updated.approvedBy())
                .param("updatedAt", Timestamp.from(updated.updatedAt()))
                .param("id", original.releaseId())
                .param("tenantId", original.tenantId())
                .param("regionId", original.regionId())
                .param("expectedUpdatedAt", Timestamp.from(original.updatedAt()))
                .update();
        if (changed != 1) {
            throw new RuleConflictException("发布记录已被其他实例更新，请刷新后重试");
        }
    }

    @Override
    public void insertApproval(ApprovalRecord approval) {
        jdbc.sql("""
                        INSERT INTO rule_release_approval (
                            id, tenant_id, region_id, release_id, rule_id, decision,
                            approver, approval_id, comment, decided_at)
                        VALUES (
                            :id, :tenantId, :regionId, :releaseId, :ruleId, :decision,
                            :approver, :approvalId, :comment, :decidedAt)
                        """)
                .param("id", approval.approvalRecordId())
                .param("tenantId", approval.tenantId())
                .param("regionId", approval.regionId())
                .param("releaseId", approval.releaseId())
                .param("ruleId", approval.ruleId())
                .param("decision", approval.decision())
                .param("approver", approval.approver())
                .param("approvalId", approval.approvalId())
                .param("comment", approval.comment())
                .param("decidedAt", Timestamp.from(approval.decidedAt()))
                .update();
    }

    @Override
    public List<ApprovalRecord> approvals(UUID tenantId, UUID regionId, UUID releaseId) {
        return jdbc.sql("""
                        SELECT id, tenant_id, region_id, release_id, rule_id, decision,
                               approver, approval_id, comment, decided_at
                        FROM rule_release_approval
                        WHERE tenant_id = :tenantId AND region_id = :regionId
                          AND release_id = :releaseId
                        ORDER BY decided_at DESC, id DESC
                        """)
                .param("tenantId", tenantId)
                .param("regionId", regionId)
                .param("releaseId", releaseId)
                .query((rs, rowNum) -> new ApprovalRecord(
                        rs.getObject("id", UUID.class),
                        rs.getObject("tenant_id", UUID.class),
                        rs.getObject("region_id", UUID.class),
                        rs.getObject("release_id", UUID.class),
                        rs.getString("rule_id"),
                        rs.getString("decision"),
                        rs.getString("approver"),
                        rs.getString("approval_id"),
                        rs.getString("comment"),
                        rs.getTimestamp("decided_at").toInstant()))
                .list();
    }

    @Override
    public long nextDesiredVersion(UUID tenantId, UUID regionId) {
        Instant now = Instant.now();
        return jdbc.sql("""
                        INSERT INTO rule_region_sequence (
                            tenant_id, region_id, desired_version, created_at, updated_at)
                        VALUES (:tenantId, :regionId, 1, :now, :now)
                        ON CONFLICT (tenant_id, region_id) DO UPDATE
                        SET desired_version = rule_region_sequence.desired_version + 1,
                            updated_at = EXCLUDED.updated_at
                        RETURNING desired_version
                        """)
                .param("tenantId", tenantId)
                .param("regionId", regionId)
                .param("now", Timestamp.from(now))
                .query(Long.class)
                .single();
    }

    @Override
    public void setDesired(RuleRelease release) {
        Instant now = Instant.now();
        jdbc.sql("""
                        INSERT INTO rule_region_state (
                            tenant_id, region_id, rule_id, desired_release_id, desired_version,
                            desired_rule_version, desired_checksum, created_at, updated_at)
                        VALUES (
                            :tenantId, :regionId, :ruleId, :releaseId, :desiredVersion,
                            :ruleVersion, :checksum, :now, :now)
                        ON CONFLICT (tenant_id, region_id, rule_id) DO UPDATE
                        SET desired_release_id = EXCLUDED.desired_release_id,
                            desired_version = EXCLUDED.desired_version,
                            desired_rule_version = EXCLUDED.desired_rule_version,
                            desired_checksum = EXCLUDED.desired_checksum,
                            updated_at = EXCLUDED.updated_at
                        """)
                .param("tenantId", release.tenantId())
                .param("regionId", release.regionId())
                .param("ruleId", release.ruleId())
                .param("releaseId", release.releaseId())
                .param("desiredVersion", release.desiredVersion())
                .param("ruleVersion", release.ruleVersion())
                .param("checksum", release.checksum())
                .param("now", Timestamp.from(now))
                .update();
    }

    @Override
    public void recordActual(RegionActualState actual) {
        int changed = jdbc.sql("""
                        UPDATE rule_region_state
                        SET actual_version = :actualVersion, actual_checksum = :actualChecksum,
                            actual_desired_version = :actualDesiredVersion, outcome = :outcome,
                            reported_at = :reportedAt, updated_at = :reportedAt
                        WHERE tenant_id = :tenantId AND region_id = :regionId AND rule_id = :ruleId
                        """)
                .param("actualVersion", actual.actualVersion())
                .param("actualChecksum", actual.actualChecksum())
                .param("actualDesiredVersion", actual.desiredVersion())
                .param("outcome", actual.outcome())
                .param("reportedAt", Timestamp.from(actual.reportedAt()))
                .param("tenantId", actual.tenantId())
                .param("regionId", actual.regionId())
                .param("ruleId", actual.ruleId())
                .update();
        if (changed != 1) {
            throw new RuleConflictException("区域期望状态不存在");
        }
    }

    @Override
    public List<RegionActualState> actualStates(UUID tenantId, UUID regionId) {
        return jdbc.sql("""
                        SELECT tenant_id, region_id, rule_id, actual_version, actual_checksum,
                               actual_desired_version, outcome, reported_at
                        FROM rule_region_state
                        WHERE tenant_id = :tenantId AND region_id = :regionId AND actual_version IS NOT NULL
                        """)
                .param("tenantId", tenantId)
                .param("regionId", regionId)
                .query(PostgresRuleReleaseRepository::mapActual)
                .list();
    }

    @Override
    public Optional<IdempotencyRecord> idempotency(
            UUID tenantId, UUID regionId, String operation, String key) {
        return jdbc.sql("""
                        SELECT request_hash, response_json::text AS response_json
                        FROM rule_write_idempotency
                        WHERE tenant_id = :tenantId AND region_id = :regionId
                          AND operation = :operation AND idempotency_key = :key
                          AND expires_at > :now
                        """)
                .param("tenantId", tenantId)
                .param("regionId", regionId)
                .param("operation", operation)
                .param("key", key)
                .param("now", Timestamp.from(Instant.now()))
                .query((rs, rowNum) -> new IdempotencyRecord(
                        rs.getString("request_hash"), rs.getString("response_json")))
                .optional();
    }

    @Override
    public void saveIdempotency(
            UUID tenantId,
            UUID regionId,
            String operation,
            String key,
            String requestHash,
            String responseJson,
            Instant createdAt,
            Instant expiresAt) {
        jdbc.sql("""
                        INSERT INTO rule_write_idempotency (
                            tenant_id, region_id, operation, idempotency_key, request_hash,
                            response_json, created_at, updated_at, expires_at)
                        VALUES (
                            :tenantId, :regionId, :operation, :key, :requestHash,
                            CAST(:responseJson AS jsonb), :createdAt, :createdAt, :expiresAt)
                        ON CONFLICT (tenant_id, region_id, operation, idempotency_key) DO UPDATE
                        SET request_hash = EXCLUDED.request_hash,
                            response_json = EXCLUDED.response_json,
                            created_at = EXCLUDED.created_at,
                            updated_at = EXCLUDED.updated_at,
                            expires_at = EXCLUDED.expires_at
                        WHERE rule_write_idempotency.expires_at <= EXCLUDED.created_at
                        """)
                .param("tenantId", tenantId)
                .param("regionId", regionId)
                .param("operation", operation)
                .param("key", key)
                .param("requestHash", requestHash)
                .param("responseJson", responseJson)
                .param("createdAt", Timestamp.from(createdAt))
                .param("expiresAt", Timestamp.from(expiresAt))
                .update();
    }

    private RuleRelease mapRelease(ResultSet rs, int rowNum) throws SQLException {
        return new RuleRelease(
                rs.getObject("id", UUID.class),
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("rule_id"),
                rs.getInt("rule_version"),
                rs.getLong("desired_version"),
                rs.getString("checksum"),
                rs.getString("content_fingerprint"),
                RuleReleaseStatus.valueOf(rs.getString("status")),
                rs.getBoolean("requires_approval"),
                rs.getString("approved_by"),
                rs.getString("submitted_by"),
                rs.getTimestamp("created_at").toInstant(),
                rs.getTimestamp("updated_at").toInstant(),
                objectMapper.readTree(rs.getString("dsl_json")),
                RolloutMode.valueOf(rs.getString("rollout_mode")),
                rs.getObject("canary_percent", Integer.class),
                timestampToInstant(rs.getTimestamp("effective_from")),
                timestampToInstant(rs.getTimestamp("effective_until")));
    }

    private static Instant timestampToInstant(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant();
    }

    private static RegionActualState mapActual(ResultSet rs, int rowNum) throws SQLException {
        return new RegionActualState(
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("rule_id"),
                rs.getInt("actual_version"),
                rs.getString("actual_checksum"),
                rs.getObject("actual_desired_version", Long.class),
                rs.getString("outcome"),
                rs.getTimestamp("reported_at").toInstant());
    }
}
