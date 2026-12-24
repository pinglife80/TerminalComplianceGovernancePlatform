package com.tcgp.controlplane.report;

import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 测试与 demo 内存报表仓储。 */
@Component
@ConditionalOnProperty(name = "tcgp.report.store", havingValue = "memory")
public class InMemoryReportSubscriptionStore implements ReportSubscriptionStore {

    private final Map<String, RegionReportSnapshot> snapshots = new LinkedHashMap<>();
    private final Map<String, ReportSubscription> subscriptions = new LinkedHashMap<>();
    private final Map<String, ReportSubscriptionRun> runs = new LinkedHashMap<>();

    @Override
    public synchronized void saveSnapshot(RegionReportSnapshot snapshot) {
        snapshots.put(snapshot.tenantId() + "|" + snapshot.regionId(), snapshot);
    }

    @Override
    public synchronized Optional<RegionReportSnapshot> findSnapshot(UUID tenantId, UUID regionId) {
        return Optional.ofNullable(snapshots.get(tenantId + "|" + regionId));
    }

    @Override
    public synchronized List<RegionReportSnapshot> listSnapshots(UUID tenantId) {
        return snapshots.values().stream()
                .filter(snapshot -> snapshot.tenantId().equals(tenantId))
                .sorted(Comparator.comparing(snapshot -> snapshot.regionId().toString()))
                .toList();
    }

    @Override
    public synchronized ReportSubscription saveSubscription(ReportSubscription subscription) {
        subscriptions.put(subscriptionKey(
                subscription.tenantId(), subscription.regionId(), subscription.subscriptionId()),
                subscription);
        return subscription;
    }

    @Override
    public synchronized Optional<ReportSubscription> findSubscription(
            UUID tenantId, UUID regionId, String subscriptionId) {
        return Optional.ofNullable(subscriptions.get(
                subscriptionKey(tenantId, regionId, subscriptionId)));
    }

    @Override
    public synchronized List<ReportSubscription> listSubscriptions(UUID tenantId, UUID regionId) {
        return subscriptions.values().stream()
                .filter(subscription -> subscription.tenantId().equals(tenantId))
                .filter(subscription -> subscription.regionId().equals(regionId))
                .sorted(Comparator.comparing(ReportSubscription::createdAt)
                        .thenComparing(ReportSubscription::subscriptionId))
                .toList();
    }

    @Override
    public synchronized List<ReportSubscription> listDueSubscriptions(Instant now) {
        return subscriptions.values().stream()
                .filter(ReportSubscription::enabled)
                .filter(subscription -> subscription.nextRunAt() != null
                        && !subscription.nextRunAt().isAfter(now))
                .sorted(Comparator.comparing(ReportSubscription::nextRunAt))
                .toList();
    }

    @Override
    public synchronized ReportSubscriptionRun saveRun(ReportSubscriptionRun run) {
        runs.put(runKey(run.tenantId(), run.regionId(), run.runId()), run);
        return run;
    }

    @Override
    public synchronized Optional<ReportSubscriptionRun> findRun(
            UUID tenantId, UUID regionId, String runId) {
        return Optional.ofNullable(runs.get(runKey(tenantId, regionId, runId)));
    }

    @Override
    public synchronized List<ReportSubscriptionRun> listRuns(
            UUID tenantId, UUID regionId, String subscriptionId) {
        List<ReportSubscriptionRun> result = new ArrayList<>();
        for (ReportSubscriptionRun run : runs.values()) {
            if (run.tenantId().equals(tenantId)
                    && run.regionId().equals(regionId)
                    && run.subscriptionId().equals(subscriptionId)) {
                result.add(run);
            }
        }
        result.sort(Comparator.comparing(ReportSubscriptionRun::createdAt)
                .reversed()
                .thenComparing(ReportSubscriptionRun::runId));
        return List.copyOf(result);
    }

    @Override
    public synchronized List<ReportSubscriptionRun> listDueRetries(Instant now) {
        return runs.values().stream()
                .filter(run -> "RETRYING".equals(run.status()))
                .filter(run -> run.nextAttemptAt() != null && !run.nextAttemptAt().isAfter(now))
                .sorted(Comparator.comparing(ReportSubscriptionRun::nextAttemptAt))
                .toList();
    }

    @Override
    public synchronized void clear() {
        snapshots.clear();
        subscriptions.clear();
        runs.clear();
    }

    private static String subscriptionKey(
            UUID tenantId, UUID regionId, String subscriptionId) {
        return tenantId + "|" + regionId + "|" + subscriptionId;
    }

    private static String runKey(UUID tenantId, UUID regionId, String runId) {
        return tenantId + "|" + regionId + "|" + runId;
    }
}
