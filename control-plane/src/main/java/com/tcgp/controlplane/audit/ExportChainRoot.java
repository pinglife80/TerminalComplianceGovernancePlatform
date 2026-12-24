package com.tcgp.controlplane.audit;

/** 导出时附带的链域根哈希摘要。 */
public record ExportChainRoot(
        String source,
        String chainScope,
        long length,
        String rootHash) {}
