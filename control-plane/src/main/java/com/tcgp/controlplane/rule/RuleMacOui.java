package com.tcgp.controlplane.rule;

import java.util.Locale;
import java.util.Optional;

/**
 * MAC OUI 函数（FR-DET-03）：接受常见分隔格式的 6 位十六进制 OUI，
 * 并与 MAC 地址前 3 字节比较，不落原始地址。
 */
final class RuleMacOui {

    private RuleMacOui() {
    }

    static Optional<String> normalize(String raw) {
        if (raw == null) {
            return Optional.empty();
        }
        String cleaned = raw.trim().toLowerCase(Locale.ROOT)
                .replace(":", "")
                .replace("-", "")
                .replace(".", "")
                .replace(" ", "");
        if (!cleaned.matches("^[0-9a-f]{6}$")) {
            return Optional.empty();
        }
        return Optional.of(cleaned);
    }

    static boolean matches(String mac, String normalizedOui) {
        if (mac == null || normalizedOui == null) {
            return false;
        }
        String cleaned = mac.trim().toLowerCase(Locale.ROOT)
                .replace(":", "")
                .replace("-", "")
                .replace(".", "")
                .replace(" ", "");
        return cleaned.length() >= 6 && cleaned.startsWith(normalizedOui);
    }
}
