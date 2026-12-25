package com.tcgp.controlplane.portal;

import com.tcgp.controlplane.portal.PortalModels.PortalConfig;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;
import tools.jackson.core.type.TypeReference;
import tools.jackson.databind.ObjectMapper;

/** 控制面 PostgreSQL 门户配置仓储（V17 迁移）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.portal.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class PostgresPortalConfigStore implements PortalConfigStore {

    private static final TypeReference<Map<String, Map<String, String>>> COPY_TYPE =
            new TypeReference<>() {};

    private final JdbcTemplate jdbc;
    private final ObjectMapper objectMapper;

    public PostgresPortalConfigStore(JdbcTemplate jdbc, ObjectMapper objectMapper) {
        this.jdbc = jdbc;
        this.objectMapper = objectMapper;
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
    public Optional<PortalConfig> find(UUID tenantId, UUID regionId) {
        return jdbc.query(
                        """
                        SELECT tenant_id, region_id, brand_name, logo_text, theme_primary_color,
                               theme_header_bg, theme_sider_bg, default_locale, timezone, copy,
                               version, updated_by, updated_at
                        FROM portal_config
                        WHERE tenant_id = ? AND region_id = ?
                        """,
                        this::map,
                        tenantId,
                        regionId)
                .stream()
                .findFirst();
    }

    @Override
    public PortalConfig save(PortalConfig config) {
        String copyJson = objectMapper.writeValueAsString(
                config.copy() == null ? Map.of() : config.copy());
        jdbc.update(
                """
                INSERT INTO portal_config
                    (tenant_id, region_id, brand_name, logo_text, theme_primary_color,
                     theme_header_bg, theme_sider_bg, default_locale, timezone, copy,
                     version, updated_by, updated_at)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?, ?)
                ON CONFLICT (tenant_id, region_id) DO UPDATE SET
                    brand_name = EXCLUDED.brand_name,
                    logo_text = EXCLUDED.logo_text,
                    theme_primary_color = EXCLUDED.theme_primary_color,
                    theme_header_bg = EXCLUDED.theme_header_bg,
                    theme_sider_bg = EXCLUDED.theme_sider_bg,
                    default_locale = EXCLUDED.default_locale,
                    timezone = EXCLUDED.timezone,
                    copy = EXCLUDED.copy,
                    version = EXCLUDED.version,
                    updated_by = EXCLUDED.updated_by,
                    updated_at = EXCLUDED.updated_at
                """,
                config.tenantId(),
                config.regionId(),
                config.brandName(),
                config.logoText(),
                config.themePrimaryColor(),
                config.themeHeaderBg(),
                config.themeSiderBg(),
                config.defaultLocale(),
                config.timezone(),
                copyJson,
                config.version(),
                config.updatedBy(),
                Timestamp.from(config.updatedAt()));
        return config;
    }

    private PortalConfig map(ResultSet rs, int rowNum) throws SQLException {
        Timestamp updatedAt = rs.getTimestamp("updated_at");
        String copyRaw = rs.getString("copy");
        Map<String, Map<String, String>> copy = new LinkedHashMap<>();
        if (copyRaw != null && !copyRaw.isBlank()) {
            Map<String, Map<String, String>> parsed = objectMapper.readValue(copyRaw, COPY_TYPE);
            if (parsed != null) {
                copy.putAll(parsed);
            }
        }
        return new PortalConfig(
                rs.getObject("tenant_id", UUID.class),
                rs.getObject("region_id", UUID.class),
                rs.getString("brand_name"),
                rs.getString("logo_text"),
                rs.getString("theme_primary_color"),
                rs.getString("theme_header_bg"),
                rs.getString("theme_sider_bg"),
                rs.getString("default_locale"),
                rs.getString("timezone"),
                copy,
                rs.getInt("version"),
                rs.getString("updated_by"),
                updatedAt == null ? null : updatedAt.toInstant());
    }
}
