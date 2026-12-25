package com.tcgp.controlplane.slo;

/** SLO 与发布冻结异常。 */
public final class SloExceptions {

    private SloExceptions() {
    }

    /** 非紧急发布被冻结闸门拒绝（409 RELEASE_FROZEN）。 */
    public static class ReleaseFrozenException extends RuntimeException {

        private final String releaseType;
        private final String source;
        private final String triggerSlo;

        public ReleaseFrozenException(String releaseType, String source, String triggerSlo) {
            super("发布冻结中，非紧急发布已暂停：" + releaseType);
            this.releaseType = releaseType;
            this.source = source;
            this.triggerSlo = triggerSlo;
        }

        public String releaseType() {
            return releaseType;
        }

        public String source() {
            return source;
        }

        public String triggerSlo() {
            return triggerSlo;
        }
    }

    /** Prometheus 查询不可用或未配置，SLO 评估降级为无数据而不改变冻结状态。 */
    public static class SloMetricsUnavailableException extends RuntimeException {

        public SloMetricsUnavailableException(String message) {
            super(message);
        }

        public SloMetricsUnavailableException(String message, Throwable cause) {
            super(message, cause);
        }
    }
}
