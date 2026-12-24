package com.tcgp.controlplane.audit;

import java.sql.Date;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Component;

/** 控制面 PostgreSQL 区域审计锚点摘要仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.audit.store", havingValue = "postgres", matchIfMissing = true)
public class PostgresRegionAuditAnchorStore implements RegionAuditAnchorStore {

    private static final String COLUMNS = """
            tenant_id, region_id, chain_scope, to_char(anchor_date, 'YYYY-MM-DD') AS anchor_date,
            chain_length, root_hash, object_key, object_checksum,
            to_char(previous_anchor_date, 'YYYY-MM-DD') AS previous_anchor_date,
            previous_root_hash, anchored_at
            """;

    private final JdbcTemplate jdbc;
    private final RowMapper<RegionAuditAnchorReport> mapper = this::map;

    public PostgresRegionAuditAnchorStore(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Override
    public List<RegionAuditAnchorReport> list(UUID tenantId, String chainScope) {
        return jdbc.query(
                "SELECT " + COLUMNS + " FROM region_audit_anchor"
                        + " WHERE tenant_id = ? AND chain_scope = ? ORDER BY anchor_date",
                mapper,
                tenantId,
                chainScope);
    }

    @Override
    public void save(RegionAuditAnchorReport anchor) {
        jdbc.update(
                """
                INSERT INTO region_audit_anchor (
                    tenant_id, region_id, chain_scope, anchor_date, chain_length, root_hash,
                    object_key, object_checksum, previous_anchor_date, previous_root_hash,
                    anchored_at, reported_at)
                VALUES (?, ?, ?, ?::date, ?, ?, ?, ?, NULLIF(?, '')::date, NULLIF(?, ''), ?, now())
                ON CONFLICT (tenant_id, chain_scope, anchor_date) DO UPDATE SET
                    region_id = EXCLUDED.region_id,
                    chain_length = EXCLUDED.chain_length,
                    root_hash = EXCLUDED.root_hash,
                    object_key = EXCLUDED.object_key,
                    object_checksum = EXCLUDED.object_checksum,
                    previous_anchor_date = EXCLUDED.previous_anchor_date,
                    previous_root_hash = EXCLUDED.previous_root_hash,
                    anchored_at = EXCLUDED.anchored_at,
                    reported_at = now()
                """,
                anchor.tenantId(),
                anchor.regionId(),
                anchor.chainScope(),
                anchor.anchorDate(),
                anchor.chainLength(),
                anchor.rootHash(),
                anchor.objectKey(),
                anchor.objectChecksum(),
                anchor.previousAnchorDate() == null ? "" : anchor.previousAnchorDate(),
                anchor.previousRootHash() == null ? "" : anchor.previousRootHash(),
                Timestamp.from(anchor.anchoredAt()));
    }

    private RegionAuditAnchorReport map(ResultSet rs, int rowNum) throws SQLException {
        return new RegionAuditAnchorReport(
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("chain_scope"),
                rs.getString("anchor_date"),
                rs.getLong("chain_length"),
                rs.getString("root_hash"),
                rs.getString("object_key"),
                rs.getString("object_checksum"),
                rs.getString("previous_anchor_date"),
                rs.getString("previous_root_hash"),
                rs.getTimestamp("anchored_at").toInstant());
    }

    static Date dateOf(String value) {
        return Date.valueOf(value);
    }

    static Instant instantOf(Timestamp value) {
        return value == null ? null : value.toInstant();
    }
}
