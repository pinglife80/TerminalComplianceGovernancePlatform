package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.security.TenantContext;
import java.util.Optional;

/**
 * 名单查询端口。名单必须存在于当前租户/区域的真实名单存储、启用且处于生效窗口内，
 * 否则引用被拒绝；请求上下文用于租户隔离与区域数据面路由。
 */
public interface RuleListCatalog {

    Optional<RuleList> find(TenantContext context, String name);
}
