package com.tcgp.controlplane.slo;

import com.tcgp.controlplane.security.TenantContext;
import com.tcgp.controlplane.slo.SloModels.SloAlert;

/** 将 SLO 燃烧率/错误预算告警接入统一告警中心（区域数据面 alert/alert_event/通知与审计）。 */
public interface SloAlertPublisher {

    boolean publish(TenantContext context, SloAlert alert);

    boolean resolve(TenantContext context, String dedupeKey, String note);
}
