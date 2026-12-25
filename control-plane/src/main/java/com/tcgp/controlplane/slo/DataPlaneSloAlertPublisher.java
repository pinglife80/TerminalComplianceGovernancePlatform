package com.tcgp.controlplane.slo;

import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.slo.SloModels.SloAlert;
import java.util.LinkedHashMap;
import java.util.Map;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;

/** 通过区域数据面统一告警记录端点发布/恢复 SLO 告警；下游不可用时降级记录日志，不影响评估结果。 */
@Component
public class DataPlaneSloAlertPublisher implements SloAlertPublisher {

    private static final Logger LOGGER = LoggerFactory.getLogger(DataPlaneSloAlertPublisher.class);

    private final DataPlaneClient dataPlaneClient;

    public DataPlaneSloAlertPublisher(DataPlaneClient dataPlaneClient) {
        this.dataPlaneClient = dataPlaneClient;
    }

    @Override
    public boolean publish(TenantContext context, SloAlert alert) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("kind", alert.kind());
        body.put("level", alert.level());
        body.put("title", alert.title());
        body.put("message", alert.message());
        body.put("ruleId", alert.ruleId());
        body.put("dedupeKey", alert.dedupeKey());
        body.put("actor", alert.actor());
        body.put("occurredAt", alert.occurredAt().toString());
        body.put("resolved", false);
        try {
            Map<String, Object> response = dataPlaneClient.recordPlatformAlert(
                    context, context.tenantId(), context.regionId(), body);
            return response != null && !Boolean.FALSE.equals(response.get("resolved"));
        } catch (RuntimeException ex) {
            LOGGER.warn("SLO alert publish failed dedupeKey={}: {}", alert.dedupeKey(), ex.getMessage());
            return false;
        }
    }

    @Override
    public boolean resolve(TenantContext context, String dedupeKey, String note) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("dedupeKey", dedupeKey);
        body.put("resolved", true);
        body.put("note", note == null ? "slo condition recovered" : note);
        try {
            Map<String, Object> response = dataPlaneClient.recordPlatformAlert(
                    context, context.tenantId(), context.regionId(), body);
            return response != null && Boolean.TRUE.equals(response.get("resolved"));
        } catch (RuntimeException ex) {
            LOGGER.warn("SLO alert resolve failed dedupeKey={}: {}", dedupeKey, ex.getMessage());
            return false;
        }
    }
}
