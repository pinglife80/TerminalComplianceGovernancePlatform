package com.tcgp.controlplane.slo;

import com.tcgp.controlplane.slo.SloModels.SloDefinition;
import java.util.List;

/** 核心 SLO 目录与记录规则命名（系统设计 §11.3）：检测时延、处置成功率、接口可用性与区域同步滞后。 */
public final class SloCatalog {

    public static final List<String> WINDOWS = List.of("5m", "30m", "1h", "6h", "3d", "30d");
    public static final List<String> BURN_WINDOWS = List.of("5m", "1h", "30m", "6h", "3d");

    public static final double FAST_BURN_THRESHOLD = 14.4;
    public static final double SLOW_BURN_THRESHOLD = 6.0;
    public static final double TICKET_BURN_THRESHOLD = 1.0;
    public static final double RECOVERY_HYSTERESIS = 0.10;

    public static final List<SloDefinition> DEFINITIONS = List.of(
            new SloDefinition(
                    "detection_latency",
                    "检测时延",
                    "检测 P95 时延不超过 10 秒（30 天窗口内达标请求比例）",
                    0.95,
                    "30d",
                    "ratio"),
            new SloDefinition(
                    "enforcement_success",
                    "处置成功率",
                    "处置指令成功比例不低于 99%（30 天窗口）",
                    0.99,
                    "30d",
                    "ratio"),
            new SloDefinition(
                    "api_availability",
                    "接口可用性",
                    "核心 API 非 5xx 比例不低于 99.95%（30 天窗口）",
                    0.9995,
                    "30d",
                    "ratio"),
            new SloDefinition(
                    "region_sync",
                    "区域同步滞后",
                    "区域对账无差异时间比例不低于 99%（30 天窗口）",
                    0.99,
                    "30d",
                    "ratio"));

    private SloCatalog() {
    }

    /** 记录规则名：tcgp:slo_<id>:ratio_<window>，由 deploy/observability/prometheus/recording.yml 计算。 */
    public static String ratioRule(String sloId, String window) {
        return "tcgp:slo_" + sloId + ":ratio_" + window;
    }
}
