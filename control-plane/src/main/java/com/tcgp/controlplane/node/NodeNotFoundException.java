package com.tcgp.controlplane.node;

/** 当前租户/区域范围内节点不存在。 */
public class NodeNotFoundException extends RuntimeException {

    public NodeNotFoundException(String nodeId) {
        super("节点不存在: " + nodeId);
    }
}
