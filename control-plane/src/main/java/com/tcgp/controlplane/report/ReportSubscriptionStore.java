package com.tcgp.controlplane.report;

import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

/** 报表聚合快照、订阅与投递运行记录的持久化接口（M3-08）。 */
public interface ReportSubscriptionStore {

    void saveSnapshot(RegionReportSnapshot snapshot);

    Optional<RegionReportSnapshot> findSnapshot(UUID tenantId, UUID regionId);

    List<RegionReportSnapshot> listSnapshots(UUID tenantId);

    ReportSubscription saveSubscription(ReportSubscription subscription);

    Optional<ReportSubscription> findSubscription(
            UUID tenantId, UUID regionId, String subscriptionId);

    List<ReportSubscription> listSubscriptions(UUID tenantId, UUID regionId);

    List<ReportSubscription> listDueSubscriptions(Instant now);

    ReportSubscriptionRun saveRun(ReportSubscriptionRun run);

    Optional<ReportSubscriptionRun> findRun(UUID tenantId, UUID regionId, String runId);

    List<ReportSubscriptionRun> listRuns(
            UUID tenantId, UUID regionId, String subscriptionId);

    List<ReportSubscriptionRun> listDueRetries(Instant now);

    void clear();
}
