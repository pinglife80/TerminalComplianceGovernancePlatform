package com.tcgp.controlplane.report;

import java.util.List;

/** 报表订阅运行记录分页响应。 */
public record ReportSubscriptionRunPage(
        List<ReportSubscriptionRun> items, int page, int pageSize, long total) {}
