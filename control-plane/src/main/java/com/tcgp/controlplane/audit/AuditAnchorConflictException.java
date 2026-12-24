package com.tcgp.controlplane.audit;

/** 区域审计锚点连续性冲突（回退、分叉或乱序），统一映射 409。 */
public class AuditAnchorConflictException extends RuntimeException {

    public AuditAnchorConflictException(String message) {
        super(message);
    }
}
