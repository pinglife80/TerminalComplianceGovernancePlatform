package com.tcgp.controlplane.report;

/** 报表订阅创建/更新请求。 */
public record ReportSubscriptionRequest(
        String name,
        String schedule,
        String timezone,
        String ruleId,
        String channel,
        String target,
        Boolean enabled) {}
