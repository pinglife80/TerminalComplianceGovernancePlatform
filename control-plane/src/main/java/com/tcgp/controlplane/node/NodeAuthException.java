package com.tcgp.controlplane.node;

/** 节点注册/心跳认证失败（令牌无效、过期、已使用、节点已吊销或缺少 mTLS）。 */
public class NodeAuthException extends RuntimeException {

    public NodeAuthException(String message) {
        super(message);
    }
}
