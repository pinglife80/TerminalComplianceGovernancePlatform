package com.tcgp.controlplane.audit;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;

/**
 * 审计变更字段推导与持久化编码（FR-AUD-01）。
 * 前后快照为 {@code key=value;key2=value2} 形式时按字段比较，否则回落到快照整体变更标记。
 */
public final class AuditFieldChanges {

    private static final String UNSTRUCTURED_FIELD = "state";

    private AuditFieldChanges() {
    }

    public static List<String> derive(String beforeState, String afterState) {
        Map<String, String> before = parse(beforeState);
        Map<String, String> after = parse(afterState);
        if (before.isEmpty() && after.isEmpty()) {
            if (Objects.equals(beforeState, afterState)) {
                return List.of();
            }
            return List.of(UNSTRUCTURED_FIELD);
        }
        LinkedHashSet<String> keys = new LinkedHashSet<>();
        keys.addAll(after.keySet());
        keys.addAll(before.keySet());
        List<String> changed = new ArrayList<>();
        for (String key : keys) {
            if (!Objects.equals(before.get(key), after.get(key))) {
                changed.add(key);
            }
        }
        return List.copyOf(changed);
    }

    public static List<String> normalize(List<String> fields) {
        if (fields == null || fields.isEmpty()) {
            return List.of();
        }
        LinkedHashSet<String> values = new LinkedHashSet<>();
        for (String field : fields) {
            if (field == null) {
                continue;
            }
            String trimmed = field.trim();
            if (!trimmed.isEmpty()) {
                values.add(trimmed);
            }
        }
        return List.copyOf(values);
    }

    public static String encode(List<String> fields) {
        List<String> normalized = normalize(fields);
        return normalized.isEmpty() ? "" : String.join(",", normalized);
    }

    public static List<String> decode(String raw) {
        if (raw == null || raw.isBlank()) {
            return List.of();
        }
        return normalize(List.of(raw.split(",")));
    }

    private static Map<String, String> parse(String snapshot) {
        Map<String, String> values = new LinkedHashMap<>();
        if (snapshot == null || snapshot.isBlank()) {
            return values;
        }
        for (String segment : snapshot.split(";")) {
            String item = segment.trim();
            if (item.isEmpty()) {
                continue;
            }
            int index = item.indexOf('=');
            if (index <= 0) {
                continue;
            }
            String key = item.substring(0, index).trim();
            if (!key.isEmpty()) {
                values.put(key, item.substring(index + 1).trim());
            }
        }
        return values;
    }
}
