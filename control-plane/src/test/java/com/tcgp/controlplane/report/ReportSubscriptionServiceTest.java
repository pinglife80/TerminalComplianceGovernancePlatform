package com.tcgp.controlplane.report;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.InMemoryAuditAlertSink;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.ComplianceReport;
import com.tcgp.controlplane.bff.DataPlaneClient.ReportMetrics;
import com.tcgp.controlplane.bff.DataPlaneClient.RuleReport;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.time.ZoneId;
import java.time.ZonedDateTime;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

class ReportSubscriptionServiceTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION = UUID.fromString("22222222-2222-4222-8222-222222222222");

    private InMemoryReportSubscriptionStore store;
    private InMemoryAuditSink auditSink;
    private InMemoryAuditAlertSink alertSink;
    private DataPlaneClient dataPlaneClient;
    private ReportSubscriptionService service;

    @BeforeEach
    void setUp() {
        store = new InMemoryReportSubscriptionStore();
        auditSink = new InMemoryAuditSink();
        alertSink = new InMemoryAuditAlertSink();
        dataPlaneClient = mock(DataPlaneClient.class);
        ReportService reportService = new ReportService(
                dataPlaneClient, store, auditSink, "local-test-report-signing-key", 500);
        ReportDeliveryService deliveryService = new ReportDeliveryService(1000);
        service = new ReportSubscriptionService(
                store, reportService, deliveryService, auditSink, alertSink, 3, 1000, 5000);
    }

    @Test
    void createComputesNextRunAlignedToSubscriptionTimezone() {
        ReportSubscription subscription = service.create(
                context(),
                new ReportSubscriptionRequest(
                        "日报", "DAILY", "Asia/Shanghai", null, "LOG", null, true));

        ZoneId zone = ZoneId.of("Asia/Shanghai");
        ZonedDateTime local = subscription.createdAt().atZone(zone);
        Instant expected = local.toLocalDate().plusDays(1).atStartOfDay(zone).toInstant();
        assertThat(subscription.nextRunAt()).isEqualTo(expected);
        assertThat(subscription.timezone()).isEqualTo("Asia/Shanghai");
        assertThat(auditSink.events()).singleElement().satisfies(event -> {
            assertThat(event.action()).isEqualTo("report.subscription.create");
            assertThat(event.afterState()).contains("schedule=DAILY").contains("timezone=Asia/Shanghai");
        });
    }

    @Test
    void scheduledDueSubscriptionDeliversOnceAndReschedules() {
        when(dataPlaneClient.getComplianceReport(
                        any(), eq(TENANT), eq(REGION), any(), any(), anyString(), any()))
                .thenReturn(report("Asia/Shanghai"));
        ReportSubscription created = service.create(
                context(),
                new ReportSubscriptionRequest(
                        "小时报", "HOURLY", "Asia/Shanghai", "R-1", "LOG", null, true));
        Instant now = created.nextRunAt().plusSeconds(1);
        store.saveSubscription(withNextRun(created, now.minusSeconds(30)));
        auditSink.clear();

        List<ReportSubscriptionRun> processed = service.runDue(now);

        assertThat(processed).singleElement().satisfies(run -> {
            assertThat(run.trigger()).isEqualTo("SCHEDULE");
            assertThat(run.status()).isEqualTo("SUCCEEDED");
            assertThat(run.attempt()).isEqualTo(1);
            assertThat(run.summary()).isNotNull();
        });
        ReportSubscription reloaded =
                store.findSubscription(TENANT, REGION, created.subscriptionId()).orElseThrow();
        assertThat(reloaded.lastRunStatus()).isEqualTo("SUCCEEDED");
        assertThat(reloaded.nextRunAt()).isAfter(now);
        assertThat(store.findSnapshot(TENANT, REGION)).isPresent();
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("report.subscription.delivered");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.actor()).isEqualTo("report-subscription-worker");
        });

        assertThat(service.runDue(now.plusSeconds(1))).isEmpty();
    }

    private static ReportSubscription withNextRun(ReportSubscription subscription, Instant nextRun) {
        return new ReportSubscription(
                subscription.subscriptionId(),
                subscription.tenantId(),
                subscription.regionId(),
                subscription.name(),
                subscription.schedule(),
                subscription.timezone(),
                subscription.ruleId(),
                subscription.channel(),
                subscription.target(),
                subscription.enabled(),
                subscription.createdBy(),
                subscription.updatedBy(),
                subscription.createdAt(),
                subscription.updatedAt(),
                nextRun,
                subscription.lastRunAt(),
                subscription.lastRunStatus(),
                subscription.version());
    }

    private static ComplianceReport report(String timezone) {
        Instant now = Instant.parse("2026-12-24T00:00:00Z");
        ReportMetrics summary = new ReportMetrics(
                10, 8, 0.8, 20, 15, 4, 1, 0.75,
                5, 4, 1, 0, 0, 0.8, 0.2, 3, 1, 1, 1);
        return new ComplianceReport(
                TENANT.toString(),
                REGION.toString(),
                now.minusSeconds(86400),
                now,
                "2026-12-23 08:00:00 +08:00",
                "2026-12-24 08:00:00 +08:00",
                timezone,
                now,
                Map.of("complianceRate", "PASS / 检测结果总数"),
                summary,
                List.of(new RuleReport("R-1", "v1", 20, 15, 4, 1, 0.75, 5, 4, 1, 0, 0.8, 0.2)));
    }

    private static TenantContext context() {
        return new TenantContext(
                TENANT, REGION, "operator", Set.of(Role.OPERATOR), "req-report-unit", "junit");
    }
}
