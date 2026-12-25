package com.tcgp.controlplane.report;

import java.util.Locale;
import java.util.regex.Pattern;

/**
 * 报表订阅 EMAIL 通道 SMTP 配置（仅经环境变量/Secret 注入）。
 * 未配置 smtp-host 时 EMAIL 通道 fail-closed，不影响 LOG/WEBHOOK/IM 通道。
 */
record SmtpSettings(
        String host,
        int port,
        String username,
        String password,
        String from,
        String tlsMode,
        int timeoutMillis) {

    static final int DEFAULT_PORT = 587;
    static final String DEFAULT_FROM = "tcgp@localhost";
    static final String DEFAULT_TLS_MODE = "STARTTLS";
    static final int DEFAULT_TIMEOUT_MILLIS = 3000;
    private static final Pattern ADDRESS_PATTERN = Pattern.compile(
            "^[A-Za-z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?"
                    + "(?:\\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$");

    SmtpSettings {
        host = host == null ? "" : host.trim();
        port = port <= 0 ? DEFAULT_PORT : port;
        username = username == null ? "" : username.trim();
        password = password == null ? "" : password;
        from = from == null || from.isBlank() ? DEFAULT_FROM : from.trim();
        tlsMode = tlsMode == null || tlsMode.isBlank()
                ? DEFAULT_TLS_MODE
                : tlsMode.trim().toUpperCase(Locale.ROOT);
        timeoutMillis = timeoutMillis <= 0 ? DEFAULT_TIMEOUT_MILLIS : timeoutMillis;
    }

    static SmtpSettings disabled() {
        return new SmtpSettings("", 0, "", "", "", "", 0);
    }

    boolean configured() {
        return !host.isEmpty();
    }

    boolean valid() {
        if (!configured()) {
            return false;
        }
        if (port < 1 || port > 65535 || timeoutMillis < 100 || timeoutMillis > 60_000) {
            return false;
        }
        if (!("STARTTLS".equals(tlsMode) || "SSL".equals(tlsMode) || "NONE".equals(tlsMode))) {
            return false;
        }
        if (hasControlCharacter(host) || hasControlCharacter(username) || hasControlCharacter(password)) {
            return false;
        }
        return validAddress(from);
    }

    static boolean validAddress(String address) {
        if (address == null) {
            return false;
        }
        String value = address.trim();
        if (value.isEmpty() || value.length() > 254) {
            return false;
        }
        if (hasControlCharacter(value) || value.startsWith(".") || value.endsWith(".")
                || value.contains("..")) {
            return false;
        }
        return ADDRESS_PATTERN.matcher(value).matches();
    }

    static boolean hasControlCharacter(String value) {
        if (value == null) {
            return false;
        }
        for (int index = 0; index < value.length(); index++) {
            char ch = value.charAt(index);
            if (ch == '\r' || ch == '\n' || ch < 0x20 || ch == 0x7f) {
                return true;
            }
        }
        return false;
    }
}
