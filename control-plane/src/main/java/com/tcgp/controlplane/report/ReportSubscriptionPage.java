package com.tcgp.controlplane.report;

import java.util.List;

/** 报表订阅分页响应。 */
public record ReportSubscriptionPage(
        List<ReportSubscription> items, int page, int pageSize, long total) {}
