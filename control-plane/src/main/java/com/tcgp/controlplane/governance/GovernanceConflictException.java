package com.tcgp.controlplane.governance;

/** 租户/区域治理资源冲突（例如租户已初始化）。 */
public class GovernanceConflictException extends RuntimeException {

    public GovernanceConflictException(String message) {
        super(message);
    }
}
