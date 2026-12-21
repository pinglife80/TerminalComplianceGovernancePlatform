package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.rule.RuleVersionStore.PublishedRule;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface RuleVersionRepository {

    void scope(UUID tenantId);

    void lockRule(UUID tenantId, String ruleId);

    int latestVersion(UUID tenantId, String ruleId);

    void insert(UUID tenantId, PublishedRule rule, String createdBy, Instant createdAt);

    List<PublishedRule> history(UUID tenantId, String ruleId);

    Optional<PublishedRule> at(UUID tenantId, String ruleId, int version);

    Optional<PublishedRule> latest(UUID tenantId, String ruleId);
}
