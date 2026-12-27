import { localized } from "./portal/text";
import type { ActionState, ActionType, DeviceStatus, RiskLevel, Verdict } from "./api/bffClient";

export const RISK_LEVEL_LABELS: Record<RiskLevel, string> = localized({
  LOW: "低",
  MEDIUM: "中",
  HIGH: "高",
  CRITICAL: "严重",
});

export const RISK_LEVEL_COLORS: Record<RiskLevel, string> = {
  LOW: "success",
  MEDIUM: "blue",
  HIGH: "red",
  CRITICAL: "red",
};

export const VERDICT_LABELS: Record<Verdict, string> = localized({
  PASS: "通过",
  FAIL: "不合规",
  UNKNOWN: "未知",
});

export const VERDICT_COLORS: Record<Verdict, string> = {
  PASS: "success",
  FAIL: "red",
  UNKNOWN: "default",
};

export const DEVICE_STATUS_LABELS: Record<DeviceStatus, string> = localized({
  ONLINE: "在线",
  STALE: "失联",
  OFFLINE: "离线",
  ARCHIVED: "已归档",
  QUARANTINED: "隔离中",
  BLOCKED: "已阻断",
  UNKNOWN: "未知",
});

export const DEVICE_STATUS_COLORS: Record<DeviceStatus, string> = {
  ONLINE: "success",
  STALE: "orange",
  OFFLINE: "default",
  ARCHIVED: "default",
  QUARANTINED: "blue",
  BLOCKED: "red",
  UNKNOWN: "default",
};

export const ACTION_STATE_LABELS: Record<ActionState, string> = localized({
  CREATED: "已创建",
  VALIDATING: "校验中",
  INVALID: "校验失败",
  APPROVED: "已审批",
  REJECTED: "已拒绝",
  DISPATCHING: "下发中",
  VERIFYING: "回读校验中",
  EFFECTIVE: "已生效",
  RETRYING: "重试中",
  COMPENSATING: "补偿中",
  ROLLED_BACK: "已回滚",
  FAILED: "失败",
});

export const ACTION_STATE_COLORS: Record<ActionState, string> = {
  CREATED: "blue",
  VALIDATING: "blue",
  INVALID: "red",
  APPROVED: "cyan",
  REJECTED: "default",
  DISPATCHING: "geekblue",
  VERIFYING: "purple",
  EFFECTIVE: "success",
  RETRYING: "blue",
  COMPENSATING: "red",
  ROLLED_BACK: "default",
  FAILED: "red",
};

export const ACTION_TYPE_LABELS: Record<ActionType, string> = localized({
  BLOCK: "阻断",
  QUARANTINE: "隔离",
  VLAN_MOVE: "VLAN 迁移",
  PORT_ISOLATE: "端口隔离",
  RATE_LIMIT: "限速",
});

interface FormattingOptions {
  locale: string;
  timeZone: string;
}

const DEFAULT_FORMATTING: FormattingOptions = {
  locale: "zh-CN",
  timeZone: "Asia/Shanghai",
};

let formatting: FormattingOptions = DEFAULT_FORMATTING;
let cachedDateTimeFormatter: { key: string; formatter: Intl.DateTimeFormat } | null = null;

export function configureFormatting(options: Partial<FormattingOptions>): void {
  const nextLocale = options.locale ?? formatting.locale;
  const nextTimeZone = options.timeZone ?? formatting.timeZone;
  if (nextLocale === formatting.locale && nextTimeZone === formatting.timeZone) {
    return;
  }
  formatting = { locale: nextLocale, timeZone: nextTimeZone };
  cachedDateTimeFormatter = null;
}

export function resetFormatting(): void {
  formatting = DEFAULT_FORMATTING;
  cachedDateTimeFormatter = null;
}

export function timeZoneLabel(timeZone: string): string {
  if (timeZone === "UTC" || timeZone === "Etc/UTC") {
    return "UTC";
  }
  try {
    const parts = new Intl.DateTimeFormat("en-US", {
      timeZone,
      timeZoneName: "shortOffset",
    }).formatToParts(new Date());
    const zone = parts.find((part) => part.type === "timeZoneName")?.value ?? "";
    if (!zone || zone === "GMT") {
      return zone === "GMT" ? "UTC" : timeZone;
    }
    return zone.replace("GMT", "UTC");
  } catch {
    return timeZone;
  }
}

function dateTimeFormatter(): Intl.DateTimeFormat {
  const key = `${formatting.locale}|${formatting.timeZone}`;
  if (!cachedDateTimeFormatter || cachedDateTimeFormatter.key !== key) {
    cachedDateTimeFormatter = {
      key,
      formatter: new Intl.DateTimeFormat(formatting.locale, {
        dateStyle: "short",
        timeStyle: "medium",
        timeZone: formatting.timeZone,
      }),
    };
  }
  return cachedDateTimeFormatter.formatter;
}

/** 后端与传输统一 UTC，界面按用户所选时区展示并在时间旁标注时区。 */
export function formatDateTime(isoValue: string): string {
  const value = new Date(isoValue);
  if (Number.isNaN(value.getTime())) {
    return "—";
  }
  return `${dateTimeFormatter().format(value)}（${timeZoneLabel(formatting.timeZone)}）`;
}

let cachedNumberFormatter: { key: string; formatter: Intl.NumberFormat } | null = null;

function numberFormatter(): Intl.NumberFormat {
  const key = formatting.locale;
  if (!cachedNumberFormatter || cachedNumberFormatter.key !== key) {
    cachedNumberFormatter = {
      key,
      formatter: new Intl.NumberFormat(formatting.locale),
    };
  }
  return cachedNumberFormatter.formatter;
}

export function formatNumber(value: number): string {
  if (!Number.isFinite(value)) {
    return "—";
  }
  return numberFormatter().format(value);
}

export function formatCurrency(value: number, currency = "CNY"): string {
  if (!Number.isFinite(value)) {
    return "—";
  }
  try {
    return new Intl.NumberFormat(formatting.locale, {
      style: "currency",
      currency,
      maximumFractionDigits: 2,
    }).format(value);
  } catch {
    return "—";
  }
}

export function truncateHash(hash: string): string {
  return hash.length > 22 ? `${hash.slice(0, 14)}…${hash.slice(-6)}` : hash;
}
