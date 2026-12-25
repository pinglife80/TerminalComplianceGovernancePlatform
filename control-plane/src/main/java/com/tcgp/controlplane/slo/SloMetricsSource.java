package com.tcgp.controlplane.slo;

import java.util.OptionalDouble;

/** SLO 指标查询源：从 Prometheus 查询记录规则标量（无数据返回空）。 */
public interface SloMetricsSource {

    OptionalDouble query(String query);
}
