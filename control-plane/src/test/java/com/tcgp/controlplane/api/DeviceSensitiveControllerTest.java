package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditWriteResult;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.http.ResponseEntity;

class DeviceSensitiveControllerTest {

    @Test
    void queuedAuditIsNotReportedAsPersisted_STD_DATA_001_6() {
        AuthorizationService authorization = mock(AuthorizationService.class);
        DataPlaneClient dataPlane = mock(DataPlaneClient.class);
        TenantContext context = new TenantContext(
                UUID.fromString("11111111-1111-1111-1111-111111111111"),
                UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
                "operator",
                Set.of(Role.OPERATOR),
                "req-reveal",
                "test-agent");
        when(dataPlane.getDeviceSensitive(any(), any(), any(), eq("abc123"), eq("hostname")))
                .thenReturn(new DataPlaneClient.SensitiveValue("abc123", "hostname", "host-001"));
        DeviceSensitiveController controller = new DeviceSensitiveController(
                authorization,
                dataPlane,
                (eventId, event) -> new AuditWriteResult(eventId, AuditWriteResult.Status.QUEUED));

        ResponseEntity<?> response = controller.reveal(context, "abc123", "hostname");

        assertThat(response.getBody()).isInstanceOf(DeviceSensitiveController.SensitiveRevealResponse.class);
        DeviceSensitiveController.SensitiveRevealResponse body =
                (DeviceSensitiveController.SensitiveRevealResponse) response.getBody();
        assertThat(body.auditRecorded()).isFalse();
        assertThat(body.auditStatus()).isEqualTo("QUEUED");
    }
}
