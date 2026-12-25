import type { ActionState, ActionType, DeviceStatus, RiskLevel, Verdict } from "./api/bffClient";

export const RISK_LEVEL_LABELS: Record<RiskLevel, string> = {
  LOW: "低",
  MEDIUM: "中",
  HIGH: "高",
  CRITICAL: "严重",
};

export const RISK_LEVEL_COLORS: Record<RiskLevel, string> = {
  LOW: "green",
  MEDIUM: "blue",
  HIGH: "red",
  CRITICAL: "red",
};

export const VERDICT_LABELS: Record<Verdict, string> = {
  PASS: "通过",
  FAIL: "不合规",
  UNKNOWN: "未知",
};

export const VERDICT_COLORS: Record<Verdict, string> = {
  PASS: "green",
  FAIL: "red",
  UNKNOWN: "default",
};

export const DEVICE_STATUS_LABELS: Record<DeviceStatus, string> = {
  ONLINE: "在线",
  STALE: "失联",
  OFFLINE: "离线",
  ARCHIVED: "已归档",
  QUARANTINED: "隔离中",
  BLOCKED: "已阻断",
  UNKNOWN: "未知",
};

export const DEVICE_STATUS_COLORS: Record<DeviceStatus, string> = {
  ONLINE: "green",
  STALE: "orange",
  OFFLINE: "default",
  ARCHIVED: "default",
  QUARANTINED: "blue",
  BLOCKED: "red",
  UNKNOWN: "default",
};

export const ACTION_STATE_LABELS: Record<ActionState, string> = {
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
};

export const ACTION_STATE_COLORS: Record<ActionState, string> = {
  CREATED: "blue",
  VALIDATING: "blue",
  INVALID: "red",
  APPROVED: "cyan",
  REJECTED: "default",
  DISPATCHING: "geekblue",
  VERIFYING: "purple",
  EFFECTIVE: "green",
  RETRYING: "blue",
  COMPENSATING: "red",
  ROLLED_BACK: "default",
  FAILED: "red",
};

export const ACTION_TYPE_LABELS: Record<ActionType, string> = {
  BLOCK: "阻断",
  QUARANTINE: "隔离",
  VLAN_MOVE: "VLAN 迁移",
  PORT_ISOLATE: "端口隔离",
  RATE_LIMIT: "限速",
};

const dateTimeFormatter = new Intl.DateTimeFormat("zh-CN", {
  dateStyle: "short",
  timeStyle: "medium",
  timeZone: "Asia/Shanghai",
});

export function formatDateTime(isoValue: string): string {
  return `${dateTimeFormatter.format(new Date(isoValue))}（UTC+8）`;
}

export function truncateHash(hash: string): string {
  return hash.length > 22 ? `${hash.slice(0, 14)}…${hash.slice(-6)}` : hash;
}
