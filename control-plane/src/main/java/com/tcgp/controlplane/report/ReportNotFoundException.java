package com.tcgp.controlplane.report;

/** 报表订阅或运行记录在当前租户/区域内不存在。 */
public class ReportNotFoundException extends RuntimeException {

    public ReportNotFoundException(String message) {
        super(message);
    }
}
