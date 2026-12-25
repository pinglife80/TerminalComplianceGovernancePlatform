package com.tcgp.controlplane.node;

/** 节点生命周期状态冲突（如已吊销节点执行业务操作）。 */
public class NodeConflictException extends RuntimeException {

    public NodeConflictException(String message) {
        super(message);
    }
}
