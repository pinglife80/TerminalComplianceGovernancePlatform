package com.tcgp.controlplane.rule;

import java.time.Duration;
import java.util.Optional;

/**
 * DSL 时长解析，仅支持 {@code <正整数><s|m|h|d>}，与 JSON Schema 保持一致。
 */
public final class RuleDurations {

    private RuleDurations() {
    }

    public static Optional<Duration> parse(String raw) {
        if (raw == null || raw.length() < 2) {
            return Optional.empty();
        }
        char unit = raw.charAt(raw.length() - 1);
        String amountPart = raw.substring(0, raw.length() - 1);
        if (!amountPart.matches("^[1-9][0-9]*$")) {
            return Optional.empty();
        }
        long amount;
        try {
            amount = Long.parseLong(amountPart);
        } catch (NumberFormatException ex) {
            return Optional.empty();
        }
        return switch (unit) {
            case 's' -> Optional.of(Duration.ofSeconds(amount));
            case 'm' -> Optional.of(Duration.ofMinutes(amount));
            case 'h' -> Optional.of(Duration.ofHours(amount));
            case 'd' -> Optional.of(Duration.ofDays(amount));
            default -> Optional.empty();
        };
    }
}
