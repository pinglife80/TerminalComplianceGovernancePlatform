package com.tcgp.controlplane.rule;

import java.util.List;
import tools.jackson.databind.JsonNode;

/**
 * 规则评估输入：当前事件与用于时间窗聚合的历史事件。
 */
public record RuleExecutionContext(JsonNode event, List<JsonNode> history) {

    public RuleExecutionContext {
        history = history == null ? List.of() : List.copyOf(history);
    }

    public static RuleExecutionContext of(JsonNode event) {
        return new RuleExecutionContext(event, List.of());
    }
}
