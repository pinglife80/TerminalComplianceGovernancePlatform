package com.tcgp.controlplane.slo;

import com.tcgp.controlplane.slo.SloModels.SloFreezeState;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;

/** 控制面 PostgreSQL 发布冻结仓储（V16 迁移）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.slo.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresSloFreezeStore implements SloFreezeStore {

    private final JdbcTemplate jdbc;

    public PostgresSloFreezeStore(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Override
    public void scope(UUID tenantId, UUID regionId) {
        jdbc.queryForObject(
                """
                SELECT set_config('app.tenant_id', ?, true)
                    || set_config('app.region_id', ?, true)
                """,
                String.class,
                tenantId.toString(),
                regionId.toString());
    }

    @Override
    public Optional<SloFreezeState> find(UUID tenantId, UUID regionId) {
        return jdbc.query(
                        """
                        SELECT tenant_id, region_id, frozen, source, trigger_slo, reason,
                               error_budget_remaining, change_ticket, updated_by, updated_at, version
                        FROM release_freeze_state
                        WHERE tenant_id = ? AND region_id = ?
                        """,
                        this::map,
                        tenantId,
                        regionId)
                .stream()
                .findFirst();
    }

    @Override
    public SloFreezeState save(SloFreezeState state) {
        jdbc.update(
                """
                INSERT INTO release_freeze_state
                    (tenant_id, region_id, frozen, source, trigger_slo, reason,
                     error_budget_remaining, change_ticket, updated_by, updated_at, version)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT (tenant_id, region_id) DO UPDATE SET
                    frozen = EXCLUDED.frozen,
                    source = EXCLUDED.source,
                    trigger_slo = EXCLUDED.trigger_slo,
                    reason = EXCLUDED.reason,
                    error_budget_remaining = EXCLUDED.error_budget_remaining,
                    change_ticket = EXCLUDED.change_ticket,
                    updated_by = EXCLUDED.updated_by,
                    updated_at = EXCLUDED.updated_at,
                    version = EXCLUDED.version
                """,
                state.tenantId(),
                state.regionId(),
                state.frozen(),
                state.source(),
                state.triggerSlo(),
                state.reason(),
                state.errorBudgetRemaining(),
                state.changeTicket(),
                state.updatedBy(),
                Timestamp.from(state.updatedAt()),
                state.version());
        return state;
    }

    private SloFreezeState map(ResultSet rs, int rowNum) throws SQLException {
        Timestamp updatedAt = rs.getTimestamp("updated_at");
        Double budget = rs.getObject("error_budget_remaining") == null
                ? null
                : rs.getDouble("error_budget_remaining");
        return new SloFreezeState(
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getBoolean("frozen"),
                rs.getString("source"),
                rs.getString("trigger_slo"),
                rs.getString("reason"),
                budget,
                rs.getString("change_ticket"),
                rs.getString("updated_by"),
                updatedAt == null ? null : updatedAt.toInstant(),
                rs.getInt("version"));
    }
}
