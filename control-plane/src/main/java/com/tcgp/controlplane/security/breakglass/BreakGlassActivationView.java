package com.tcgp.controlplane.security.breakglass;

import java.time.Instant;
import java.util.List;
import java.util.UUID;

/** break-glass 激活窗口只读视图；不包含凭证、口令或会话令牌。 */
public record BreakGlassActivationView(
        String activationId,
        String status,
        UUID tenantId,
        List<UUID> regionIds,
        String requestedBy,
        String reason,
        String changeTicket,
        Instant requestedAt,
        Instant approvalExpiresAt,
        int requiredApprovers,
        List<String> approvers,
        Instant activatedAt,
        Instant expiresAt,
        String revokedBy,
        Instant revokedAt,
        String revokeReason) {

    public BreakGlassActivationView {
        regionIds = regionIds == null ? List.of() : List.copyOf(regionIds);
        approvers = approvers == null ? List.of() : List.copyOf(approvers);
    }
}
