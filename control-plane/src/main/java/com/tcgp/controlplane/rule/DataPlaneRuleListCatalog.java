package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.time.OffsetDateTime;
import java.time.format.DateTimeParseException;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import org.springframework.context.annotation.Profile;
import org.springframework.stereotype.Component;

/**
 * 生产名单目录：通过控制面 BFF 下游客户端读取当前租户/区域数据面的真实名单元数据
 * （名称、状态、生效窗口与到期时间），仅判断名单是否存在、启用且当前生效；不读取也不落库 L3 明文条目。
 *
 * <p>规则发布校验与编译使用该元数据目录；运行时成员匹配由区域数据面 {@code DetectionCatalog} 完成。
 * 数据面不可用时异常向上抛出（503/504），避免将依赖故障误判为 {@code LIST_NOT_FOUND}。
 */
@Component
@Profile("!in-memory & !demo")
public class DataPlaneRuleListCatalog implements RuleListCatalog {

    private static final int PAGE_SIZE = 200;
    private static final int MAX_PAGES = 50;

    private final DataPlaneClient dataPlaneClient;

    public DataPlaneRuleListCatalog(DataPlaneClient dataPlaneClient) {
        this.dataPlaneClient = dataPlaneClient;
    }

    @Override
    public Optional<RuleList> find(TenantContext context, String name) {
        if (context == null
                || context.tenantId() == null
                || context.regionId() == null
                || name == null
                || name.isBlank()) {
            return Optional.empty();
        }
        String target = name.trim();
        for (int page = 1; page <= MAX_PAGES; page++) {
            Map<String, Object> response = dataPlaneClient.listLists(
                    context,
                    context.tenantId(),
                    context.regionId(),
                    page,
                    PAGE_SIZE,
                    null,
                    target);
            List<Map<String, Object>> items = items(response);
            for (Map<String, Object> item : items) {
                if (target.equals(text(item.get("name")))) {
                    return Optional.of(new RuleList(
                            target, activeAt(item, Instant.now()), Set.of(), false));
                }
            }
            if (!hasNextPage(response, page, items.size())) {
                break;
            }
        }
        return Optional.empty();
    }

    private static boolean activeAt(Map<String, Object> item, Instant now) {
        if (!"ACTIVE".equalsIgnoreCase(text(item.get("state")))) {
            return false;
        }
        Instant from = parseTime(item.get("effectiveFrom"));
        if (from != null && now.isBefore(from)) {
            return false;
        }
        Instant until = parseTime(item.get("effectiveUntil"));
        if (until != null && !now.isBefore(until)) {
            return false;
        }
        Instant expireAt = parseTime(item.get("expireAt"));
        return expireAt == null || now.isBefore(expireAt);
    }

    private static boolean hasNextPage(
            Map<String, Object> response, int page, int itemCount) {
        if (itemCount == 0) {
            return false;
        }
        Object total = response == null ? null : response.get("total");
        if (total instanceof Number number) {
            return (long) page * PAGE_SIZE < number.longValue();
        }
        return itemCount == PAGE_SIZE;
    }

    private static List<Map<String, Object>> items(Map<String, Object> response) {
        Object raw = response == null ? null : response.get("items");
        if (!(raw instanceof List<?> list)) {
            return List.of();
        }
        return list.stream()
                .filter(Map.class::isInstance)
                .map(entry -> {
                    @SuppressWarnings("unchecked")
                    Map<String, Object> map = (Map<String, Object>) entry;
                    return map;
                })
                .toList();
    }

    private static Instant parseTime(Object value) {
        String raw = text(value);
        if (raw.isEmpty()) {
            return null;
        }
        try {
            return OffsetDateTime.parse(raw).toInstant();
        } catch (DateTimeParseException ignored) {
            return Instant.parse(raw);
        }
    }

    private static String text(Object value) {
        return value == null ? "" : String.valueOf(value);
    }
}
