package com.tcgp.controlplane.compliance;

import org.springframework.boot.ApplicationArguments;
import org.springframework.boot.ApplicationRunner;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 启动时将内置合规标准目录（等保2.0/CIS/ISO 27001）幂等写入 PostgreSQL（V14 迁移后执行）。 */
@Component
@ConditionalOnProperty(
        name = "tcgp.compliance.store",
        havingValue = "postgres",
        matchIfMissing = true)
public class ComplianceSeedInitializer implements ApplicationRunner {

    private final ComplianceStore store;

    public ComplianceSeedInitializer(ComplianceStore store) {
        this.store = store;
    }

    @Override
    public void run(ApplicationArguments args) {
        store.seedCatalog(ComplianceSeed.standards(), ComplianceSeed.clauses(), ComplianceSeed.templates());
    }
}
