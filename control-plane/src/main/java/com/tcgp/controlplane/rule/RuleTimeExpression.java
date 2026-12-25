package com.tcgp.controlplane.rule;

import java.time.DateTimeException;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.util.Iterator;
import java.util.Locale;
import tools.jackson.databind.JsonNode;

/**
 * 规则 DSL 相对时间函数（FR-DET-03）：{@code now()}、{@code today(timezone)}、{@code ago(duration)}。
 * 参考时刻取事件时间（event.timestamp），缺失时使用当前时间，保证同一样例回归可复现。
 */
final class RuleTimeExpression {

    enum Fn {
        NOW,
        TODAY,
        AGO
    }

    private final Fn fn;
    private final ZoneId zone;
    private final Duration duration;

    private RuleTimeExpression(Fn fn, ZoneId zone, Duration duration) {
        this.fn = fn;
        this.zone = zone;
        this.duration = duration;
    }

    static RuleTimeExpression parse(JsonNode node) {
        if (node == null || !node.isObject() || node.isEmpty()) {
            throw new IllegalArgumentException("时间函数表达式必须是对象");
        }
        Iterator<String> names = node.propertyNames().iterator();
        while (names.hasNext()) {
            String name = names.next();
            if (!name.equals("fn") && !name.equals("timezone") && !name.equals("duration")) {
                throw new IllegalArgumentException("时间函数表达式包含未知属性 " + name);
            }
        }
        JsonNode fnNode = node.get("fn");
        if (fnNode == null || !fnNode.isTextual()) {
            throw new IllegalArgumentException("时间函数表达式必须提供 fn");
        }
        String rawFn = fnNode.asText().trim().toLowerCase(Locale.ROOT);
        Fn fn = switch (rawFn) {
            case "now" -> Fn.NOW;
            case "today" -> Fn.TODAY;
            case "ago" -> Fn.AGO;
            default -> throw new IllegalArgumentException("未知时间函数: " + fnNode.asText());
        };
        boolean hasTimezone = node.has("timezone") && !node.get("timezone").isNull();
        boolean hasDuration = node.has("duration") && !node.get("duration").isNull();
        if (hasTimezone && fn != Fn.TODAY) {
            throw new IllegalArgumentException("timezone 仅适用于 today 函数");
        }
        if (hasDuration && fn != Fn.AGO) {
            throw new IllegalArgumentException("duration 仅适用于 ago 函数");
        }
        ZoneId zone = ZoneOffset.UTC;
        if (hasTimezone) {
            JsonNode timezone = node.get("timezone");
            if (!timezone.isTextual()) {
                throw new IllegalArgumentException("today.timezone 必须为 IANA 时区字符串");
            }
            String timezoneText = timezone.asText().trim();
            if (timezoneText.isEmpty() || timezoneText.length() > 64) {
                throw new IllegalArgumentException("today.timezone 长度必须为 1..64");
            }
            try {
                zone = ZoneId.of(timezoneText);
            } catch (DateTimeException ex) {
                throw new IllegalArgumentException("today.timezone 非法: " + timezoneText);
            }
        }
        Duration duration = Duration.ZERO;
        if (fn == Fn.AGO) {
            JsonNode durationNode = node.get("duration");
            if (durationNode == null || !durationNode.isTextual()) {
                throw new IllegalArgumentException("ago.duration 必须为时长字符串");
            }
            duration = RuleDurations.parse(durationNode.asText())
                    .orElseThrow(() -> new IllegalArgumentException(
                            "ago.duration 格式非法: " + durationNode.asText()));
        }
        return new RuleTimeExpression(fn, zone, duration);
    }

    Instant resolve(Instant reference) {
        Instant base = reference == null ? Instant.now() : reference;
        return switch (fn) {
            case NOW -> base;
            case TODAY -> LocalDate.ofInstant(base, zone).atStartOfDay(zone).toInstant();
            case AGO -> base.minus(duration);
        };
    }

    String describe() {
        return switch (fn) {
            case NOW -> "now()";
            case TODAY -> ZoneOffset.UTC.equals(zone) ? "today()" : "today(" + zone + ")";
            case AGO -> "ago(" + duration + ")";
        };
    }
}
