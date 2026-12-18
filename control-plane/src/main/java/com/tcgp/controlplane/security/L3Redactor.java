package com.tcgp.controlplane.security;

import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * L3 文本脱敏兜底：日志、审计快照与 API 响应中的 IP/MAC 一律去除唯一定位部分，
 * 保留网段与 OUI 以便排障。对应数据安全规范 §5 与系统设计 §5.4。
 */
public final class L3Redactor {

    private static final Pattern IPV4 =
            Pattern.compile("\\b(\\d{1,3}\\.\\d{1,3})\\.\\d{1,3}\\.\\d{1,3}\\b");
    private static final Pattern MAC = Pattern.compile(
            "(?i)\\b([0-9a-f]{2}[:-][0-9a-f]{2}[:-][0-9a-f]{2})(?:[:-][0-9a-f]{2}){3}\\b");

    private L3Redactor() {
    }

    public static String redact(String value) {
        if (value == null || value.isEmpty()) {
            return value;
        }
        String redacted = IPV4.matcher(value).replaceAll("$1.x.x");
        Matcher matcher = MAC.matcher(redacted);
        return matcher.replaceAll("$1:xx:xx:xx");
    }
}
