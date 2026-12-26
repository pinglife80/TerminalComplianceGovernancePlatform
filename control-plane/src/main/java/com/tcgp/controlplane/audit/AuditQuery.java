package com.tcgp.controlplane.audit;

import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.Base64;
import java.util.UUID;

/**
 * 审计组合查询条件：数据域 + 时间 + 用户 + 动作 + 资源 + 决策结果 + 模糊关键字，分页返回。
 */
public record AuditQuery(
        UUID tenantId,
        UUID regionId,
        Instant from,
        Instant to,
        String actor,
        String action,
        String resource,
        String decision,
        String keyword,
        int page,
        int pageSize,
        String cursor,
        int limit) {

    public static final int MAX_PAGE_SIZE = 200;

    public AuditQuery(
            UUID tenantId,
            UUID regionId,
            Instant from,
            Instant to,
            String actor,
            String action,
            String resource,
            int page,
            int pageSize) {
        this(tenantId, regionId, from, to, actor, action, resource, null, null, page, pageSize, null, 0);
    }

    public AuditQuery(
            UUID tenantId,
            UUID regionId,
            Instant from,
            Instant to,
            String actor,
            String action,
            String resource,
            int page,
            int pageSize,
            String cursor,
            int limit) {
        this(tenantId, regionId, from, to, actor, action, resource, null, null, page, pageSize, cursor, limit);
    }

    public AuditQuery {
        page = Math.max(page, 1);
        pageSize = pageSize <= 0 ? 20 : Math.min(pageSize, MAX_PAGE_SIZE);
    }

    public int effectiveLimit() {
        return limit > 0 ? limit : pageSize;
    }

    public boolean cursorPaging() {
        return cursor != null || limit > 0;
    }

    long offset() {
        return cursorPaging() ? decodeCursor(cursor) : (long) (page - 1) * effectiveLimit();
    }

    int resultPage(long offset) {
        if (!cursorPaging()) {
            return page;
        }
        long zeroBasedPage = offset / effectiveLimit();
        return zeroBasedPage >= Integer.MAX_VALUE ? Integer.MAX_VALUE : (int) zeroBasedPage + 1;
    }

    static String encodeCursor(long offset) {
        return Base64.getUrlEncoder()
                .withoutPadding()
                .encodeToString(("v1:" + offset).getBytes(StandardCharsets.UTF_8));
    }

    private static long decodeCursor(String cursor) {
        if (cursor == null || cursor.isBlank()) {
            return 0;
        }
        try {
            String value = new String(Base64.getUrlDecoder().decode(cursor), StandardCharsets.UTF_8);
            if (!value.startsWith("v1:")) {
                throw new IllegalArgumentException("审计游标版本无效");
            }
            long offset = Long.parseLong(value.substring(3));
            if (offset < 0) {
                throw new IllegalArgumentException("审计游标位置无效");
            }
            return offset;
        } catch (IllegalArgumentException ex) {
            throw new IllegalArgumentException("审计游标无效", ex);
        }
    }
}
