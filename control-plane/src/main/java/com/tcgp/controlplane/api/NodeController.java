package com.tcgp.controlplane.api;

import com.tcgp.controlplane.node.NodeAuthException;
import com.tcgp.controlplane.node.NodeDrainRequest;
import com.tcgp.controlplane.node.NodeHeartbeatRequest;
import com.tcgp.controlplane.node.NodeHeartbeatResponse;
import com.tcgp.controlplane.node.NodePage;
import com.tcgp.controlplane.node.NodeProperties;
import com.tcgp.controlplane.node.NodeRegistrationRequest;
import com.tcgp.controlplane.node.NodeRegistrationResponse;
import com.tcgp.controlplane.node.NodeRegistrationTokenRequest;
import com.tcgp.controlplane.node.NodeRegistrationTokenView;
import com.tcgp.controlplane.node.NodeService;
import com.tcgp.controlplane.node.NodeUpgradeRequest;
import com.tcgp.controlplane.node.NodeView;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.security.TenantContextFilter;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.security.cert.X509Certificate;
import java.util.UUID;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 节点治理接口（FR-GOV-04、系统设计 §5.11/§6.2/§8.1）：
 * 管理侧节点列表、一次性注册令牌签发、优雅下线/恢复、升级与吊销；
 * 节点侧注册与心跳使用节点令牌认证（默认要求 mTLS 客户端证书），不接受业务身份头伪造数据域。
 */
@RestController
@Validated
public class NodeController {

    private static final String HEADER_NODE_TOKEN = "X-Node-Token";

    private final AuthorizationService authorizationService;
    private final NodeService nodeService;
    private final NodeProperties nodeProperties;

    public NodeController(
            AuthorizationService authorizationService,
            NodeService nodeService,
            NodeProperties nodeProperties) {
        this.authorizationService = authorizationService;
        this.nodeService = nodeService;
        this.nodeProperties = nodeProperties;
    }

    @GetMapping("/api/v1/nodes")
    public NodePage list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String status) {
        authorizationService.require(
                context, Permission.NODE_READ, context.tenantId(), context.regionId());
        return nodeService.list(context, page, pageSize, status);
    }

    @PostMapping("/api/v1/nodes/registration-tokens")
    public ResponseEntity<NodeRegistrationTokenView> issueRegistrationToken(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) NodeRegistrationTokenRequest request) {
        authorizationService.require(
                context, Permission.NODE_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.status(HttpStatus.CREATED)
                .cacheControl(CacheControl.noStore())
                .body(nodeService.issueRegistrationToken(context, request));
    }

    @PostMapping("/api/v1/nodes/{nodeId}:drain")
    public ResponseEntity<NodeView> drain(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String nodeId,
            @RequestBody(required = false) NodeDrainRequest request) {
        authorizationService.require(
                context, Permission.NODE_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.ok(nodeService.drain(context, nodeId, request));
    }

    @PostMapping("/api/v1/nodes/{nodeId}:resume")
    public ResponseEntity<NodeView> resume(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String nodeId,
            @RequestBody(required = false) NodeDrainRequest request) {
        authorizationService.require(
                context, Permission.NODE_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.ok(nodeService.resume(context, nodeId, request));
    }

    @PostMapping("/api/v1/nodes/{nodeId}:upgrade")
    public ResponseEntity<NodeView> upgrade(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String nodeId,
            @RequestBody(required = false) NodeUpgradeRequest request) {
        authorizationService.require(
                context, Permission.NODE_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.ok(nodeService.upgrade(context, nodeId, request));
    }

    @PostMapping("/api/v1/nodes/{nodeId}:revoke")
    public ResponseEntity<NodeView> revoke(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String nodeId,
            @RequestBody(required = false) NodeDrainRequest request) {
        authorizationService.require(
                context, Permission.NODE_WRITE, context.tenantId(), context.regionId());
        return ResponseEntity.ok(nodeService.revoke(context, nodeId, request));
    }

    /** 节点健康快照：节点令牌认证，返回同租户/区域节点健康视图供区域告警中心评估离线。 */
    @GetMapping("/api/v1/nodes:health")
    public ResponseEntity<NodePage> health(
            @RequestHeader(value = HEADER_NODE_TOKEN, required = false) String nodeToken,
            HttpServletRequest httpRequest) {
        requireNodeMtls(httpRequest);
        return ResponseEntity.ok()
                .cacheControl(CacheControl.noStore())
                .body(nodeService.healthForNode(nodeToken));
    }

    /** 节点注册：一次性注册令牌或本地 demo bootstrap 令牌 + 可选 mTLS。 */
    @PostMapping("/api/v1/nodes/register")
    public ResponseEntity<NodeRegistrationResponse> register(
            @RequestHeader(value = HEADER_NODE_TOKEN, required = false) String nodeToken,
            @RequestHeader(value = "X-Tenant-Id", required = false) String tenantHeader,
            @RequestHeader(value = "X-Region-Id", required = false) String regionHeader,
            @RequestBody(required = false) NodeRegistrationRequest request,
            HttpServletRequest httpRequest) {
        requireNodeMtls(httpRequest);
        UUID tenantId = optionalUuid(tenantHeader, "租户上下文");
        UUID regionId = optionalUuid(regionHeader, "区域上下文");
        NodeRegistrationResponse response = nodeService.register(
                nodeToken,
                tenantId,
                regionId,
                request,
                TenantContextFilter.resolveRequestId(httpRequest),
                httpRequest.getHeader("User-Agent"));
        return ResponseEntity.status(HttpStatus.CREATED)
                .cacheControl(CacheControl.noStore())
                .body(response);
    }

    /** 节点心跳：上报版本与容量，返回当前生命周期状态与升级目标。 */
    @PostMapping("/api/v1/nodes:heartbeat")
    public ResponseEntity<NodeHeartbeatResponse> heartbeat(
            @RequestHeader(value = HEADER_NODE_TOKEN, required = false) String nodeToken,
            @RequestBody(required = false) NodeHeartbeatRequest request,
            HttpServletRequest httpRequest) {
        requireNodeMtls(httpRequest);
        NodeHeartbeatResponse response = nodeService.heartbeat(
                nodeToken,
                request,
                TenantContextFilter.resolveRequestId(httpRequest),
                httpRequest.getHeader("User-Agent"));
        return ResponseEntity.ok()
                .cacheControl(CacheControl.noStore())
                .body(response);
    }

    private void requireNodeMtls(HttpServletRequest request) {
        if (!nodeProperties.isRequireMtls()) {
            return;
        }
        Object certs = request.getAttribute("jakarta.servlet.request.X509Certificate");
        if (certs == null) {
            certs = request.getAttribute("javax.servlet.request.X509Certificate");
        }
        if (!(certs instanceof X509Certificate[] chain && chain.length > 0)) {
            throw new NodeAuthException("节点调用要求 mTLS 客户端证书");
        }
    }

    private static UUID optionalUuid(String raw, String label) {
        if (raw == null || raw.isBlank()) {
            return null;
        }
        try {
            return UUID.fromString(raw.trim());
        } catch (IllegalArgumentException ex) {
            throw new NodeAuthException(label + "格式非法");
        }
    }
}
