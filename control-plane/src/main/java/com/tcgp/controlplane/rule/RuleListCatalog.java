package com.tcgp.controlplane.rule;

import java.util.Optional;
import java.util.UUID;

/**
 * 名单查询端口。名单必须存在、启用且与规则同租户，否则引用被拒绝。
 */
public interface RuleListCatalog {

    Optional<RuleList> find(UUID tenantId, String name);
}
