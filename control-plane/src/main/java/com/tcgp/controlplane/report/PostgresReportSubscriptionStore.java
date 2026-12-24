package com.tcgp.controlplane.report;

import com.tcgp.controlplane.bff.DataPlaneClient.ReportMetrics;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Component;
import tools.jackson.databind.ObjectMapper;

/** 控制面 PostgreSQL 报表快照、订阅与投递运行仓储（M3-08）。 */
@Component
@ConditionalOnProperty(name = "tcgp.report.store", havingValue = "postgres", matchIfMissing = true)
public class PostgresReportSubscriptionStore implements ReportSubscriptionStore {

    private static final String SNAPSHOT_COLUMNS = """
            tenant_id, region_id, timezone_name, window_from, window_to, generated_at, captured_at, metrics
            """;
    private static final String SUBSCRIPTION_COLUMNS = """
            subscription_id, tenant_id, region_id, name, schedule, timezone_name, rule_id, channel,
            target, enabled, created_by, updated_by, created_at, updated_at, next_run_at,
            last_run_at, last_run_status, version
            """;
    private static final String RUN_COLUMNS = """
            run_id, subscription_id, tenant_id, region_id, trigger_type, status, attempt,
            max_attempts, next_attempt_at, window_from, window_to, timezone_name, captured_at,
            completed_at, last_error, summary, created_by, created_at, updated_at
            """;

    private final JdbcTemplate jdbc;
    private final ObjectMapper objectMapper;

    public PostgresReportSubscriptionStore(JdbcTemplate jdbc, ObjectMapper objectMapper) {
        this.jdbc = jdbc;
        this.objectMapper = objectMapper;
    }

    @Override
    public void saveSnapshot(RegionReportSnapshot snapshot) {
        jdbc.update(
                """
                INSERT INTO report_snapshot (
                    tenant_id, region_id, timezone_name, window_from, window_to,
                    generated_at, captured_at, metrics)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?::jsonb)
                ON CONFLICT (tenant_id, region_id) DO UPDATE SET
                    timezone_name = EXCLUDED.timezone_name,
                    window_from = EXCLUDED.window_from,
                    window_to = EXCLUDED.window_to,
                    generated_at = EXCLUDED.generated_at,
                    captured_at = EXCLUDED.captured_at,
                    metrics = EXCLUDED.metrics
                """,
                snapshot.tenantId(),
                snapshot.regionId(),
                snapshot.timezone(),
                Timestamp.from(snapshot.from()),
                Timestamp.from(snapshot.to()),
                Timestamp.from(snapshot.generatedAt()),
                Timestamp.from(snapshot.capturedAt()),
                objectMapper.writeValueAsString(snapshot.summary()));
    }

    @Override
    public Optional<RegionReportSnapshot> findSnapshot(UUID tenantId, UUID regionId) {
        List<RegionReportSnapshot> result = jdbc.query(
                "SELECT " + SNAPSHOT_COLUMNS + " FROM report_snapshot"
                        + " WHERE tenant_id = ? AND region_id = ?",
                snapshotMapper(),
                tenantId,
                regionId);
        return result.stream().findFirst();
    }

    @Override
    public List<RegionReportSnapshot> listSnapshots(UUID tenantId) {
        return jdbc.query(
                "SELECT " + SNAPSHOT_COLUMNS + " FROM report_snapshot"
                        + " WHERE tenant_id = ? ORDER BY region_id",
                snapshotMapper(),
                tenantId);
    }

    @Override
    public ReportSubscription saveSubscription(ReportSubscription subscription) {
        jdbc.update(
                """
                INSERT INTO report_subscription (
                    subscription_id, tenant_id, region_id, name, schedule, timezone_name, rule_id,
                    channel, target, enabled, created_by, updated_by, created_at, updated_at,
                    next_run_at, last_run_at, last_run_status, version)
                VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT (tenant_id, region_id, subscription_id) DO UPDATE SET
                    name = EXCLUDED.name,
                    schedule = EXCLUDED.schedule,
                    timezone_name = EXCLUDED.timezone_name,
                    rule_id = EXCLUDED.rule_id,
                    channel = EXCLUDED.channel,
                    target = EXCLUDED.target,
                    enabled = EXCLUDED.enabled,
                    updated_by = EXCLUDED.updated_by,
                    updated_at = EXCLUDED.updated_at,
                    next_run_at = EXCLUDED.next_run_at,
                    last_run_at = EXCLUDED.last_run_at,
                    last_run_status = EXCLUDED.last_run_status,
                    version = EXCLUDED.version
                """,
                subscription.subscriptionId(),
                subscription.tenantId(),
                subscription.regionId(),
                subscription.name(),
                subscription.schedule(),
                subscription.timezone(),
                subscription.ruleId() == null ? "" : subscription.ruleId(),
                subscription.channel(),
                subscription.target() == null ? "" : subscription.target(),
                subscription.enabled(),
                subscription.createdBy(),
                subscription.updatedBy(),
                Timestamp.from(subscription.createdAt()),
                Timestamp.from(subscription.updatedAt()),
                timestampOf(subscription.nextRunAt()),
                timestampOf(subscription.lastRunAt()),
                subscription.lastRunStatus(),
                subscription.version());
        return subscription;
    }

    @Override
    public Optional<ReportSubscription> findSubscription(
            UUID tenantId, UUID regionId, String subscriptionId) {
        List<ReportSubscription> result = jdbc.query(
                "SELECT " + SUBSCRIPTION_COLUMNS + " FROM report_subscription"
                        + " WHERE tenant_id = ? AND region_id = ? AND subscription_id = ?",
                subscriptionMapper(),
                tenantId,
                regionId,
                subscriptionId);
        return result.stream().findFirst();
    }

    @Override
    public List<ReportSubscription> listSubscriptions(UUID tenantId, UUID regionId) {
        return jdbc.query(
                "SELECT " + SUBSCRIPTION_COLUMNS + " FROM report_subscription"
                        + " WHERE tenant_id = ? AND region_id = ?"
                        + " ORDER BY created_at, subscription_id",
                subscriptionMapper(),
                tenantId,
                regionId);
    }

    @Override
    public List<ReportSubscription> listDueSubscriptions(Instant now) {
        return jdbc.query(
                "SELECT " + SUBSCRIPTION_COLUMNS + " FROM report_subscription"
                        + " WHERE enabled = true AND next_run_at IS NOT NULL AND next_run_at <= ?"
                        + " ORDER BY next_run_at, subscription_id",
                subscriptionMapper(),
                Timestamp.from(now));
    }

    @Override
    public ReportSubscriptionRun saveRun(ReportSubscriptionRun run) {
        jdbc.update(
                """
                INSERT INTO report_subscription_run (
                    run_id, subscription_id, tenant_id, region_id, trigger_type, status,
                    attempt, max_attempts, next_attempt_at, window_from, window_to, timezone_name,
                    captured_at, completed_at, last_error, summary, created_by, created_at,
                    updated_at)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?::jsonb, ?, ?, ?)
                ON CONFLICT (tenant_id, region_id, run_id) DO UPDATE SET
                    status = EXCLUDED.status,
                    attempt = EXCLUDED.attempt,
                    max_attempts = EXCLUDED.max_attempts,
                    next_attempt_at = EXCLUDED.next_attempt_at,
                    captured_at = EXCLUDED.captured_at,
                    completed_at = EXCLUDED.completed_at,
                    last_error = EXCLUDED.last_error,
                    summary = EXCLUDED.summary,
                    updated_at = EXCLUDED.updated_at
                """,
                run.runId(),
                run.subscriptionId(),
                run.tenantId(),
                run.regionId(),
                run.trigger(),
                run.status(),
                run.attempt(),
                run.maxAttempts(),
                timestampOf(run.nextAttemptAt()),
                Timestamp.from(run.from()),
                Timestamp.from(run.to()),
                run.timezone(),
                Timestamp.from(run.capturedAt()),
                timestampOf(run.completedAt()),
                run.lastError() == null ? "" : run.lastError(),
                run.summary() == null ? null : objectMapper.writeValueAsString(run.summary()),
                run.createdBy(),
                Timestamp.from(run.createdAt()),
                Timestamp.from(run.updatedAt()));
        return run;
    }

    @Override
    public Optional<ReportSubscriptionRun> findRun(
            UUID tenantId, UUID regionId, String runId) {
        List<ReportSubscriptionRun> result = jdbc.query(
                "SELECT " + RUN_COLUMNS + " FROM report_subscription_run"
                        + " WHERE tenant_id = ? AND region_id = ? AND run_id = ?",
                runMapper(),
                tenantId,
                regionId,
                runId);
        return result.stream().findFirst();
    }

    @Override
    public List<ReportSubscriptionRun> listRuns(
            UUID tenantId, UUID regionId, String subscriptionId) {
        return jdbc.query(
                "SELECT " + RUN_COLUMNS + " FROM report_subscription_run"
                        + " WHERE tenant_id = ? AND region_id = ? AND subscription_id = ?"
                        + " ORDER BY created_at DESC, run_id",
                runMapper(),
                tenantId,
                regionId,
                subscriptionId);
    }

    @Override
    public List<ReportSubscriptionRun> listDueRetries(Instant now) {
        return jdbc.query(
                "SELECT " + RUN_COLUMNS + " FROM report_subscription_run"
                        + " WHERE status = 'RETRYING' AND next_attempt_at IS NOT NULL"
                        + " AND next_attempt_at <= ? ORDER BY next_attempt_at, run_id",
                runMapper(),
                Timestamp.from(now));
    }

    @Override
    public void clear() {
        jdbc.update("DELETE FROM report_subscription_run");
        jdbc.update("DELETE FROM report_subscription");
        jdbc.update("DELETE FROM report_snapshot");
    }

    private RowMapper<RegionReportSnapshot> snapshotMapper() {
        return (rs, rowNum) -> new RegionReportSnapshot(
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("timezone_name"),
                instantOf(rs, "window_from"),
                instantOf(rs, "window_to"),
                instantOf(rs, "generated_at"),
                instantOf(rs, "captured_at"),
                readMetrics(rs.getString("metrics")));
    }

    private RowMapper<ReportSubscription> subscriptionMapper() {
        return (rs, rowNum) -> new ReportSubscription(
                rs.getString("subscription_id"),
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("name"),
                rs.getString("schedule"),
                rs.getString("timezone_name"),
                rs.getString("rule_id"),
                rs.getString("channel"),
                rs.getString("target"),
                rs.getBoolean("enabled"),
                rs.getString("created_by"),
                rs.getString("updated_by"),
                instantOf(rs, "created_at"),
                instantOf(rs, "updated_at"),
                instantOf(rs, "next_run_at"),
                instantOf(rs, "last_run_at"),
                rs.getString("last_run_status"),
                rs.getInt("version"));
    }

    private RowMapper<ReportSubscriptionRun> runMapper() {
        return (rs, rowNum) -> new ReportSubscriptionRun(
                rs.getString("run_id"),
                rs.getString("subscription_id"),
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("trigger_type"),
                rs.getString("status"),
                rs.getInt("attempt"),
                rs.getInt("max_attempts"),
                instantOf(rs, "next_attempt_at"),
                instantOf(rs, "window_from"),
                instantOf(rs, "window_to"),
                rs.getString("timezone_name"),
                instantOf(rs, "captured_at"),
                instantOf(rs, "completed_at"),
                rs.getString("last_error"),
                readMetrics(rs.getString("summary")),
                rs.getString("created_by"),
                instantOf(rs, "created_at"),
                instantOf(rs, "updated_at"));
    }

    private ReportMetrics readMetrics(String raw) {
        if (raw == null || raw.isBlank()) {
            return null;
        }
        return objectMapper.readValue(raw, ReportMetrics.class);
    }

    private static Timestamp timestampOf(Instant instant) {
        return instant == null ? null : Timestamp.from(instant);
    }

    private static Instant instantOf(ResultSet rs, String column) throws SQLException {
        Timestamp value = rs.getTimestamp(column);
        return value == null ? null : value.toInstant();
    }
}
