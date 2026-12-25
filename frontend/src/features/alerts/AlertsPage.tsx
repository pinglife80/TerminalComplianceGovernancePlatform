import { localized, tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Alert as AntdAlert,
  Button,
  Card,
  Descriptions,
  Input,
  Modal,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import {
  createAlertMaintenanceWindow,
  createAlertSuppressionRule,
  deleteAlertMaintenanceWindow,
  deleteAlertSuppressionRule,
  generateIdempotencyKey,
  listAlertMaintenanceWindows,
  listAlertSuppressionRules,
  listAlerts,
  transitionAlert,
  type Alert,
  type AlertEventType,
  type AlertLevel,
  type AlertMaintenanceWindow,
  type AlertSource,
  type AlertState,
  type AlertSuppressionRule,
  type AlertTransitionAction,
} from "../../shared/api/bffClient";
import {
  PortalConflictError,
  PortalForbiddenError,
  PortalTimeoutError,
  PortalUnauthorizedError,
  PortalUnavailableError,
  PortalValidationError,
  type PortalApiError,
} from "../../shared/api/errors";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime, truncateHash } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const PAGE_SIZE = 20;

const ALERT_STATE_LABELS: Record<AlertState, string> = localized({
  NEW: "新建",
  ACKNOWLEDGED: "已确认",
  ESCALATED: "已升级",
  RESOLVED: "已解决",
  CLOSED: "已关闭",
});

const ALERT_STATE_COLORS: Record<AlertState, string> = {
  NEW: "red",
  ACKNOWLEDGED: "blue",
  ESCALATED: "red",
  RESOLVED: "green",
  CLOSED: "default",
};

const ALERT_LEVEL_LABELS: Record<AlertLevel, string> = localized({
  LOW: "低",
  MEDIUM: "中",
  HIGH: "高",
  CRITICAL: "严重",
});

const ALERT_LEVEL_COLORS: Record<AlertLevel, string> = {
  LOW: "green",
  MEDIUM: "blue",
  HIGH: "red",
  CRITICAL: "red",
};

const ALERT_SOURCE_LABELS: Record<AlertSource, string> = localized({
  ENFORCEMENT: "处置执行",
  RECONCILIATION: "对账",
  DELIVERY: "投递/通知",
  CERTIFICATE: "证书",
  CAPACITY: "容量",
  INGEST: "接入",
  AUDIT: "审计",
  PLATFORM: "平台",
});

const EVENT_TYPE_LABELS: Record<AlertEventType, string> = localized({
  CREATED: "创建",
  RECURRED: "再次发生",
  ACKNOWLEDGED: "确认",
  ESCALATED: "升级",
  RESOLVED: "解决",
  CLOSED: "关闭",
  NOTIFICATION_FAILED: "通知失败",
});

const TRANSITION_LABELS: Record<AlertTransitionAction, string> = localized({
  ack: "确认（ACK）",
  escalate: "升级（ESCALATE）",
  resolve: "解决（RESOLVE）",
  close: "关闭（CLOSE）",
});

const ALLOWED_TRANSITIONS: Record<AlertState, AlertTransitionAction[]> = {
  NEW: ["ack", "escalate", "resolve"],
  ACKNOWLEDGED: ["escalate", "resolve"],
  ESCALATED: ["resolve"],
  RESOLVED: ["close"],
  CLOSED: [],
};

const STATE_OPTIONS = localized((Object.keys(ALERT_STATE_LABELS) as AlertState[]).map((value) => ({
  value,
  label: ALERT_STATE_LABELS[value],
})));
const LEVEL_OPTIONS = localized((Object.keys(ALERT_LEVEL_LABELS) as AlertLevel[]).map((value) => ({
  value,
  label: ALERT_LEVEL_LABELS[value],
})));
const SOURCE_OPTIONS = localized((Object.keys(ALERT_SOURCE_LABELS) as AlertSource[]).map((value) => ({
  value,
  label: `${ALERT_SOURCE_LABELS[value]}（${value}）`,
})));

function isNotificationFailed(alert: Alert): boolean {
  return (
    alert.kind === "NOTIFICATION_FAILED" ||
    (alert.source === "DELIVERY" && alert.kind.toUpperCase().includes("NOTIFICATION")) ||
    (alert.events ?? []).some((event) => event.type === "NOTIFICATION_FAILED")
  );
}

interface TransitionFailure {
  title: string;
  description: string;
  traceId?: string;
}

function transitionFailureOf(error: unknown): TransitionFailure {
  if (error instanceof PortalConflictError) {
    return {
      title: tr("非法状态迁移（409）"),
      description: tr("__p0__。告警可能已被其他操作人处理或当前状态不允许该流转，请刷新后重试。", { p0: error.message }),
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalValidationError) {
    return {
      title: tr("参数校验失败（422）"),
      description: error.message,
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalForbiddenError) {
    return {
      title: tr("无权限（403）"),
      description: tr("__p0__。需要 alert:write 权限，且 OIDC 会话写请求需携带有效 CSRF 令牌。", { p0: error.message }),
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalUnauthorizedError) {
    return {
      title: tr("会话已过期（401）"),
      description: tr("__p0__，请重新登录后重试。", { p0: error.message }),
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalUnavailableError) {
    return {
      title: tr("依赖暂时不可用（503）"),
      description: tr("__p0__；可使用相同幂等键安全重试。", { p0: error.message }),
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalTimeoutError) {
    return {
      title: tr("请求超时"),
      description: tr("BFF 在约定时限内未返回；可使用相同幂等键安全重试。"),
    };
  }
  const apiError = error as PortalApiError | undefined;
  return {
    title: tr("告警操作失败"),
    description: error instanceof Error ? error.message : tr("请稍后重试。"),
    traceId: apiError?.traceId,
  };
}

export default function AlertsPage() {
  const { tenant, region, role, can } = usePortal();
  const queryClient = useQueryClient();
  const [searchParams, setSearchParams] = useSearchParams();

  const state = (searchParams.get("state") as AlertState | null) ?? undefined;
  const level = (searchParams.get("level") as AlertLevel | null) ?? undefined;
  const source = (searchParams.get("source") as AlertSource | null) ?? undefined;
  const page = Number(searchParams.get("page") ?? "1") || 1;
  const canRead = can("alert:read");
  const canWrite = can("alert:write");

  const [selectedAlert, setSelectedAlert] = useState<Alert | null>(null);
  const [pendingAction, setPendingAction] = useState<AlertTransitionAction | null>(null);
  const [lastAction, setLastAction] = useState<AlertTransitionAction | null>(null);
  const [note, setNote] = useState("");
  const [formError, setFormError] = useState<string | null>(null);
  const [outcomeNotice, setOutcomeNotice] = useState<string | null>(null);
  const [replayedOutcome, setReplayedOutcome] = useState(false);
  const attemptRef = useRef<{ fingerprint: string; key: string } | null>(null);
  const [windowModalOpen, setWindowModalOpen] = useState(false);
  const [windowName, setWindowName] = useState("");
  const [windowStartsAt, setWindowStartsAt] = useState("");
  const [windowEndsAt, setWindowEndsAt] = useState("");
  const [windowSources, setWindowSources] = useState("");
  const [windowLevels, setWindowLevels] = useState("");
  const [windowKinds, setWindowKinds] = useState("");
  const [windowNote, setWindowNote] = useState("");
  const [windowFormError, setWindowFormError] = useState<string | null>(null);
  const [suppressionModalOpen, setSuppressionModalOpen] = useState(false);
  const [suppressionName, setSuppressionName] = useState("");
  const [suppressionDeviceHash, setSuppressionDeviceHash] = useState("");
  const [suppressionRuleId, setSuppressionRuleId] = useState("");
  const [suppressionActionType, setSuppressionActionType] = useState("");
  const [suppressionStartsAt, setSuppressionStartsAt] = useState("");
  const [suppressionEndsAt, setSuppressionEndsAt] = useState("");
  const [suppressionNote, setSuppressionNote] = useState("");
  const [suppressionFormError, setSuppressionFormError] = useState<string | null>(null);

  const updateParam = (key: string, value: string | undefined) => {
    setSearchParams(
      (previous) => {
        const next = new URLSearchParams(previous);
        if (value) {
          next.set(key, value);
        } else {
          next.delete(key);
        }
        if (key !== "page") {
          next.delete("page");
        }
        return next;
      },
      { replace: true },
    );
  };

  const query = useQuery({
    queryKey: ["alerts", tenant.id, region.id, role.id, state, level, source, page],
    queryFn: () =>
      listAlerts({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        state,
        level,
        source,
        page,
        pageSize: PAGE_SIZE,
      }),
    enabled: canRead,
  });

  const windowsQuery = useQuery({
    queryKey: ["alert-maintenance-windows", tenant.id, region.id, role.id],
    queryFn: () =>
      listAlertMaintenanceWindows({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
      }),
    enabled: canRead,
  });

  const suppressionsQuery = useQuery({
    queryKey: ["alert-suppression-rules", tenant.id, region.id, role.id],
    queryFn: () =>
      listAlertSuppressionRules({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
      }),
    enabled: canRead,
  });

  const createSuppressionMutation = useMutation({
    mutationFn: (fields: {
      name: string;
      deviceIdHash?: string;
      ruleId?: string;
      actionType?: string;
      startsAt?: string;
      endsAt?: string;
      note?: string;
    }) =>
      createAlertSuppressionRule({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        ...fields,
      }),
    onSuccess: (outcome) => {
      setSuppressionModalOpen(false);
      setSuppressionName("");
      setSuppressionDeviceHash("");
      setSuppressionRuleId("");
      setSuppressionActionType("");
      setSuppressionStartsAt("");
      setSuppressionEndsAt("");
      setSuppressionNote("");
      setSuppressionFormError(null);
      message.success(tr("抑制规则已创建：__p0__（__p1__）", { p0: outcome.data.suppressionId, p1: outcome.data.name }));
      void queryClient.invalidateQueries({ queryKey: ["alert-suppression-rules"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) =>
      message.error(error instanceof Error ? error.message : tr("抑制规则创建失败")),
  });

  const deleteSuppressionMutation = useMutation({
    mutationFn: (suppressionId: string) =>
      deleteAlertSuppressionRule({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        suppressionId,
      }),
    onSuccess: (outcome) => {
      message.success(tr("抑制规则已删除：__p0__", { p0: outcome.data.suppressionId }));
      void queryClient.invalidateQueries({ queryKey: ["alert-suppression-rules"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) =>
      message.error(error instanceof Error ? error.message : tr("抑制规则删除失败")),
  });

  const openSuppressionModal = () => {
    setSuppressionName("");
    setSuppressionDeviceHash("");
    setSuppressionRuleId("");
    setSuppressionActionType("");
    setSuppressionStartsAt("");
    setSuppressionEndsAt("");
    setSuppressionNote("");
    setSuppressionFormError(null);
    setSuppressionModalOpen(true);
  };

  const submitSuppression = () => {
    const name = suppressionName.trim();
    const deviceIdHash = suppressionDeviceHash.trim();
    const ruleId = suppressionRuleId.trim();
    const actionType = suppressionActionType.trim();
    if (!name) {
      setSuppressionFormError(tr("请填写抑制规则名称。"));
      return;
    }
    if (!deviceIdHash && !ruleId && !actionType) {
      setSuppressionFormError(tr("至少填写设备摘要、规则 ID 或动作类型之一。"));
      return;
    }
    if (deviceIdHash && !/^[0-9a-fA-F]{64}$/.test(deviceIdHash)) {
      setSuppressionFormError(tr("设备摘要必须为 64 位十六进制。"));
      return;
    }
    if ((suppressionStartsAt.trim() && !suppressionEndsAt.trim()) || (!suppressionStartsAt.trim() && suppressionEndsAt.trim())) {
      setSuppressionFormError(tr("开始时间与结束时间必须同时填写或同时留空。"));
      return;
    }
    if (suppressionNote.trim().length > 500) {
      setSuppressionFormError(tr("说明不能超过 500 字符。"));
      return;
    }
    setSuppressionFormError(null);
    createSuppressionMutation.mutate({
      name,
      deviceIdHash: deviceIdHash || undefined,
      ruleId: ruleId || undefined,
      actionType: actionType || undefined,
      startsAt: suppressionStartsAt.trim() || undefined,
      endsAt: suppressionEndsAt.trim() || undefined,
      note: suppressionNote.trim() || undefined,
    });
  };

  const createWindowMutation = useMutation({
    mutationFn: (fields: {
      name: string;
      startsAt: string;
      endsAt: string;
      sources: string[];
      levels: string[];
      kinds: string[];
      note: string;
    }) =>
      createAlertMaintenanceWindow({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        name: fields.name,
        startsAt: fields.startsAt,
        endsAt: fields.endsAt,
        sources: fields.sources.length ? fields.sources : undefined,
        levels: fields.levels.length ? fields.levels : undefined,
        kinds: fields.kinds.length ? fields.kinds : undefined,
        note: fields.note || undefined,
      }),
    onSuccess: (outcome) => {
      setWindowModalOpen(false);
      setWindowName("");
      setWindowStartsAt("");
      setWindowEndsAt("");
      setWindowSources("");
      setWindowLevels("");
      setWindowKinds("");
      setWindowNote("");
      setWindowFormError(null);
      message.success(tr("维护窗口已创建：__p0__（__p1__）", { p0: outcome.data.windowId, p1: outcome.data.name }));
      void queryClient.invalidateQueries({ queryKey: ["alert-maintenance-windows"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) =>
      message.error(error instanceof Error ? error.message : tr("维护窗口创建失败")),
  });

  const deleteWindowMutation = useMutation({
    mutationFn: (windowId: string) =>
      deleteAlertMaintenanceWindow({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        windowId,
      }),
    onSuccess: (outcome) => {
      message.success(tr("维护窗口已删除：__p0__", { p0: outcome.data.windowId }));
      void queryClient.invalidateQueries({ queryKey: ["alert-maintenance-windows"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) =>
      message.error(error instanceof Error ? error.message : tr("维护窗口删除失败")),
  });

  const parseCsv = (raw: string) =>
    raw
      .split(",")
      .map((item) => item.trim())
      .filter((item) => item.length > 0);

  const openWindowModal = () => {
    setWindowName("");
    setWindowStartsAt("");
    setWindowEndsAt("");
    setWindowSources("");
    setWindowLevels("");
    setWindowKinds("");
    setWindowNote("");
    setWindowFormError(null);
    setWindowModalOpen(true);
  };

  const submitWindow = () => {
    const name = windowName.trim();
    const startsAt = windowStartsAt.trim();
    const endsAt = windowEndsAt.trim();
    if (!name) {
      setWindowFormError(tr("请填写维护窗口名称。"));
      return;
    }
    if (!startsAt || !endsAt) {
      setWindowFormError(tr("请填写开始与结束时间（RFC3339，例如 2026-12-24T09:00:00Z）。"));
      return;
    }
    if (windowNote.trim().length > 500) {
      setWindowFormError(tr("说明不能超过 500 字符。"));
      return;
    }
    setWindowFormError(null);
    createWindowMutation.mutate({
      name,
      startsAt,
      endsAt,
      sources: parseCsv(windowSources),
      levels: parseCsv(windowLevels),
      kinds: parseCsv(windowKinds),
      note: windowNote.trim(),
    });
  };

  const transitionMutation = useMutation({
    mutationFn: (params: {
      alert: Alert;
      action: AlertTransitionAction;
      note: string;
      idempotencyKey: string;
    }) =>
      transitionAlert({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        alertId: params.alert.alertId,
        action: params.action,
        note: params.note,
        idempotencyKey: params.idempotencyKey,
      }),
    onSuccess: (outcome, variables) => {
      setSelectedAlert(outcome.data);
      setLastAction(variables.action);
      setReplayedOutcome(outcome.replayed);
      setOutcomeNotice(
        tr("告警 __p0__ 已执行 __p1__，当前状态 __p2__，版本 v__p3__。", { p0: outcome.data.alertId, p1: TRANSITION_LABELS[variables.action], p2: ALERT_STATE_LABELS[outcome.data.state], p3: outcome.data.version }),
      );
      setPendingAction(null);
      setNote("");
      setFormError(null);
      attemptRef.current = null;
      void queryClient.invalidateQueries({ queryKey: ["alerts"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
  });

  const closeModal = () => {
    setSelectedAlert(null);
    setPendingAction(null);
    setLastAction(null);
    setNote("");
    setFormError(null);
    setOutcomeNotice(null);
    setReplayedOutcome(false);
    attemptRef.current = null;
    transitionMutation.reset();
  };

  const openDetail = (alert: Alert) => {
    setSelectedAlert(alert);
    setPendingAction(null);
    setLastAction(null);
    setNote("");
    setFormError(null);
    setOutcomeNotice(null);
    setReplayedOutcome(false);
    attemptRef.current = null;
    transitionMutation.reset();
  };

  const submitTransition = () => {
    if (!selectedAlert || !pendingAction) {
      return;
    }
    const trimmedNote = note.trim();
    if (!trimmedNote) {
      setFormError(tr("请填写处理说明（不能为空，最多 500 字符）。"));
      return;
    }
    if (trimmedNote.length > 500) {
      setFormError(tr("处理说明不能超过 500 字符。"));
      return;
    }
    setFormError(null);
    const fingerprint = JSON.stringify({
      alertId: selectedAlert.alertId,
      action: pendingAction,
      note: trimmedNote,
    });
    if (!attemptRef.current || attemptRef.current.fingerprint !== fingerprint) {
      attemptRef.current = { fingerprint, key: generateIdempotencyKey() };
    }
    transitionMutation.mutate({
      alert: selectedAlert,
      action: pendingAction,
      note: trimmedNote,
      idempotencyKey: attemptRef.current.key,
    });
  };

  const columns: DataTableColumn<Alert>[] = [
    {
      key: "alertId",
      title: tr("告警 ID"),
      width: 200,
      render: (record) => (
        <Typography.Text code title={record.alertId}>
          {truncateHash(record.alertId)}
        </Typography.Text>
      ),
    },
    {
      key: "level",
      title: tr("级别"),
      width: 90,
      render: (record) => (
        <Tag color={ALERT_LEVEL_COLORS[record.level]}>{ALERT_LEVEL_LABELS[record.level]}</Tag>
      ),
    },
    {
      key: "state",
      title: tr("状态"),
      width: 110,
      render: (record) => (
        <Tag color={ALERT_STATE_COLORS[record.state]}>{ALERT_STATE_LABELS[record.state]}</Tag>
      ),
    },
    {
      key: "source",
      title: tr("来源"),
      width: 170,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text>{ALERT_SOURCE_LABELS[record.source]}</Typography.Text>
          <Typography.Text type="secondary">{record.source}</Typography.Text>
          {isNotificationFailed(record) ? <Tag color="red">{tr("通知失败告警")}</Tag> : null}
        </Space>
      ),
    },
    {
      key: "title",
      title: tr("标题 / 类型"),
      width: 280,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text strong>{record.title}</Typography.Text>
          <Typography.Text type="secondary">kind={record.kind}</Typography.Text>
          <Typography.Text type="secondary">{record.message}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "occurrences",
      title: tr("发生/升级"),
      width: 120,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <span>{tr("发生 ")}{record.occurrences}{tr(" 次")}</span>
          <Typography.Text type="secondary">{tr("升级 ")}{record.escalationCount}{tr(" 次")}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "lastSeenAt",
      title: tr("最近发生"),
      width: 210,
      render: (record) => formatDateTime(record.lastSeenAt),
    },
    {
      key: "updatedAt",
      title: tr("更新时间"),
      width: 210,
      render: (record) => formatDateTime(record.updatedAt),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 140,
      render: (record) => (
        <Button
          size="small"
          type={ALLOWED_TRANSITIONS[record.state].length > 0 ? "primary" : "default"}
          onClick={() => openDetail(record)}
        >
          {ALLOWED_TRANSITIONS[record.state].length > 0 ? tr("详情与处理") : tr("查看详情")}
        </Button>
      ),
    },
  ];

  const events = selectedAlert?.events ?? [];
  const failure = transitionMutation.isError
    ? transitionFailureOf(transitionMutation.error)
    : null;
  const auditAction = pendingAction ?? lastAction;
  const auditLink = selectedAlert
    ? `/audit?resource=${encodeURIComponent(`alert:${selectedAlert.alertId}`)}${
        auditAction ? `&action=alert.${auditAction}` : ""
      }`
    : "/audit";
  const notificationFailed =
    (selectedAlert ? isNotificationFailed(selectedAlert) : false) ||
    events.some((event) => event.type === "NOTIFICATION_FAILED");

  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.alerts"
        description={tr("查询区域告警并执行生命周期流转（NEW → ACKNOWLEDGED → ESCALATED → RESOLVED → CLOSED），非法迁移由服务端返回 409。当前区域：__p0__。", { p0: region.name })}
        extra={
          <Button onClick={() => void query.refetch()} disabled={!canRead}>
            {tr("刷新")}</Button>
        }
      />

      <Card size="small">
        <Space wrap size={12}>
          <FilterSelect
            ariaLabel={tr("按告警状态筛选")}
            placeholder={tr("全部状态")}
            value={state}
            options={STATE_OPTIONS}
            onChange={(value) => updateParam("state", value)}
            width={150}
          />
          <FilterSelect
            ariaLabel={tr("按告警级别筛选")}
            placeholder={tr("全部级别")}
            value={level}
            options={LEVEL_OPTIONS}
            onChange={(value) => updateParam("level", value)}
            width={140}
          />
          <FilterSelect
            ariaLabel={tr("按告警来源筛选")}
            placeholder={tr("全部来源")}
            value={source}
            options={SOURCE_OPTIONS}
            onChange={(value) => updateParam("source", value)}
            width={240}
          />
        </Space>
      </Card>

      <Card
        size="small"
        title={tr("告警静默/维护窗口")}
        extra={
          <Button size="small" disabled={!canWrite} onClick={openWindowModal}>
            {tr("新增维护窗口")}</Button>
        }
      >
        <Space direction="vertical" size="small" style={{ width: "100%" }}>
          <Typography.Text type="secondary">
            {tr("窗口内保留告警与事件，通知延迟到窗口结束补发；写操作需 alert:write 并写审计，不支持超过 30 天的长期静默。")}</Typography.Text>
          {windowsQuery.error ? (
            <AntdAlert
              type="error"
              showIcon
              message={tr("维护窗口加载失败")}
              description={
                windowsQuery.error instanceof Error
                  ? windowsQuery.error.message
                  : tr("请稍后重试")
              }
            />
          ) : null}
          {(windowsQuery.data?.items ?? []).length === 0 ? (
            <Typography.Text type="secondary">{tr("暂无维护窗口。")}</Typography.Text>
          ) : (
            <Space wrap size={[12, 8]}>
              {(windowsQuery.data?.items ?? []).map((window: AlertMaintenanceWindow) => (
                <Space key={window.windowId} wrap size={6} className="maintenance-window-item">
                  <Tag color="blue">{window.name}</Tag>
                  <Typography.Text>
                    {formatDateTime(window.startsAt)} ~ {formatDateTime(window.endsAt)}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {tr("来源：")}{window.sources?.length ? window.sources.join("、") : tr("全部")}{tr("；级别：")}{window.levels?.length ? window.levels.join("、") : tr("全部")}
                  </Typography.Text>
                  {window.note ? <Typography.Text type="secondary">{window.note}</Typography.Text> : null}
                  <Button
                    size="small"
                    danger
                    disabled={!canWrite}
                    loading={deleteWindowMutation.isPending}
                    aria-label={tr("删除维护窗口 __p0__", { p0: window.name })}
                    onClick={() => deleteWindowMutation.mutate(window.windowId)}
                  >
                    {tr("删除")}</Button>
                </Space>
              ))}
            </Space>
          )}
        </Space>
      </Card>

      <Card
        size="small"
        title={tr("告警抑制规则")}
        extra={
          <Button size="small" disabled={!canWrite} onClick={openSuppressionModal}>
            {tr("新增抑制规则")}</Button>
        }
      >
        <Space direction="vertical" size="small" style={{ width: "100%" }}>
          <Typography.Text type="secondary">
            {tr("按设备摘要、规则 ID 或动作类型维度抑制通知（至少一项），保留告警记录与审计；写操作需 alert:write 并写审计。")}</Typography.Text>
          {suppressionsQuery.error ? (
            <AntdAlert
              type="error"
              showIcon
              message={tr("抑制规则加载失败")}
              description={
                suppressionsQuery.error instanceof Error
                  ? suppressionsQuery.error.message
                  : tr("请稍后重试")
              }
            />
          ) : null}
          {(suppressionsQuery.data?.items ?? []).length === 0 ? (
            <Typography.Text type="secondary">{tr("暂无抑制规则。")}</Typography.Text>
          ) : (
            <Space wrap size={[12, 8]}>
              {(suppressionsQuery.data?.items ?? []).map((rule: AlertSuppressionRule) => (
                <Space key={rule.suppressionId} wrap size={6} className="suppression-rule-item">
                  <Tag color={rule.enabled ? "blue" : "default"}>{rule.name}</Tag>
                  {rule.deviceIdHash ? (
                    <Typography.Text type="secondary">{tr("设备：")}{truncateHash(rule.deviceIdHash)}</Typography.Text>
                  ) : null}
                  {rule.ruleId ? <Typography.Text type="secondary">{tr("规则：")}{rule.ruleId}</Typography.Text> : null}
                  {rule.actionType ? <Typography.Text type="secondary">{tr("动作：")}{rule.actionType}</Typography.Text> : null}
                  {rule.startsAt && rule.endsAt ? (
                    <Typography.Text type="secondary">
                      {formatDateTime(rule.startsAt)} ~ {formatDateTime(rule.endsAt)}
                    </Typography.Text>
                  ) : null}
                  {rule.note ? <Typography.Text type="secondary">{rule.note}</Typography.Text> : null}
                  <Button
                    size="small"
                    danger
                    disabled={!canWrite}
                    loading={deleteSuppressionMutation.isPending}
                    aria-label={tr("删除抑制规则 __p0__", { p0: rule.name })}
                    onClick={() => deleteSuppressionMutation.mutate(rule.suppressionId)}
                  >
                    {tr("删除")}</Button>
                </Space>
              ))}
            </Space>
          )}
        </Space>
      </Card>

      <Modal
        title={tr("新增告警静默/维护窗口")}
        open={windowModalOpen}
        onCancel={() => setWindowModalOpen(false)}
        onOk={submitWindow}
        okText={tr("创建维护窗口")}
        confirmLoading={createWindowMutation.isPending}
        okButtonProps={{ disabled: !canWrite }}
        destroyOnHidden
      >
        <Space direction="vertical" size="small" style={{ width: "100%" }}>
          <label htmlFor="alert-window-name">{tr("维护窗口名称")}</label>
          <Input
            id="alert-window-name"
            aria-label={tr("维护窗口名称")}
            value={windowName}
            maxLength={128}
            onChange={(event) => setWindowName(event.target.value)}
          />
          <label htmlFor="alert-window-starts">{tr("开始时间（RFC3339）")}</label>
          <Input
            id="alert-window-starts"
            aria-label={tr("维护窗口开始时间")}
            placeholder="2026-12-24T09:00:00Z"
            value={windowStartsAt}
            onChange={(event) => setWindowStartsAt(event.target.value)}
          />
          <label htmlFor="alert-window-ends">{tr("结束时间（RFC3339）")}</label>
          <Input
            id="alert-window-ends"
            aria-label={tr("维护窗口结束时间")}
            placeholder="2026-12-24T11:00:00Z"
            value={windowEndsAt}
            onChange={(event) => setWindowEndsAt(event.target.value)}
          />
          <label htmlFor="alert-window-sources">{tr("来源过滤（可选，逗号分隔）")}</label>
          <Input
            id="alert-window-sources"
            aria-label={tr("维护窗口来源过滤")}
            placeholder="CAPACITY,ENFORCEMENT"
            value={windowSources}
            onChange={(event) => setWindowSources(event.target.value)}
          />
          <label htmlFor="alert-window-levels">{tr("级别过滤（可选，逗号分隔）")}</label>
          <Input
            id="alert-window-levels"
            aria-label={tr("维护窗口级别过滤")}
            placeholder="HIGH,CRITICAL"
            value={windowLevels}
            onChange={(event) => setWindowLevels(event.target.value)}
          />
          <label htmlFor="alert-window-kinds">{tr("类型过滤（可选，逗号分隔）")}</label>
          <Input
            id="alert-window-kinds"
            aria-label={tr("维护窗口类型过滤")}
            placeholder="INGEST_DEAD_LETTER"
            value={windowKinds}
            onChange={(event) => setWindowKinds(event.target.value)}
          />
          <label htmlFor="alert-window-note">{tr("说明（可选，最多 500 字符）")}</label>
          <Input.TextArea
            id="alert-window-note"
            aria-label={tr("维护窗口说明")}
            value={windowNote}
            maxLength={500}
            rows={2}
            onChange={(event) => setWindowNote(event.target.value)}
          />
          {windowFormError ? (
            <AntdAlert type="warning" showIcon message={windowFormError} />
          ) : null}
        </Space>
      </Modal>

      <Modal
        title={tr("新增告警抑制规则")}
        open={suppressionModalOpen}
        onCancel={() => setSuppressionModalOpen(false)}
        onOk={submitSuppression}
        okText={tr("创建抑制规则")}
        confirmLoading={createSuppressionMutation.isPending}
        okButtonProps={{ disabled: !canWrite }}
        destroyOnHidden
      >
        <Space direction="vertical" size="small" style={{ width: "100%" }}>
          <label htmlFor="alert-suppression-name">{tr("抑制规则名称")}</label>
          <Input
            id="alert-suppression-name"
            aria-label={tr("抑制规则名称")}
            value={suppressionName}
            maxLength={128}
            onChange={(event) => setSuppressionName(event.target.value)}
          />
          <label htmlFor="alert-suppression-device">{tr("设备摘要（可选，64 位十六进制）")}</label>
          <Input
            id="alert-suppression-device"
            aria-label={tr("抑制规则设备摘要")}
            placeholder={tr("填写 64 位十六进制设备摘要")}
            value={suppressionDeviceHash}
            onChange={(event) => setSuppressionDeviceHash(event.target.value)}
          />
          <label htmlFor="alert-suppression-rule">{tr("规则 ID（可选）")}</label>
          <Input
            id="alert-suppression-rule"
            aria-label={tr("抑制规则规则 ID")}
            placeholder="R-USB-001"
            value={suppressionRuleId}
            onChange={(event) => setSuppressionRuleId(event.target.value)}
          />
          <label htmlFor="alert-suppression-action">{tr("动作类型（可选）")}</label>
          <Input
            id="alert-suppression-action"
            aria-label={tr("抑制规则动作类型")}
            placeholder="BLOCK"
            value={suppressionActionType}
            onChange={(event) => setSuppressionActionType(event.target.value)}
          />
          <label htmlFor="alert-suppression-starts">{tr("开始时间（可选，RFC3339）")}</label>
          <Input
            id="alert-suppression-starts"
            aria-label={tr("抑制规则开始时间")}
            placeholder="2026-12-24T09:00:00Z"
            value={suppressionStartsAt}
            onChange={(event) => setSuppressionStartsAt(event.target.value)}
          />
          <label htmlFor="alert-suppression-ends">{tr("结束时间（可选，RFC3339）")}</label>
          <Input
            id="alert-suppression-ends"
            aria-label={tr("抑制规则结束时间")}
            placeholder="2026-12-24T11:00:00Z"
            value={suppressionEndsAt}
            onChange={(event) => setSuppressionEndsAt(event.target.value)}
          />
          <label htmlFor="alert-suppression-note">{tr("说明（可选，最多 500 字符）")}</label>
          <Input.TextArea
            id="alert-suppression-note"
            aria-label={tr("抑制规则说明")}
            value={suppressionNote}
            maxLength={500}
            rows={2}
            onChange={(event) => setSuppressionNote(event.target.value)}
          />
          {suppressionFormError ? (
            <AntdAlert type="warning" showIcon message={suppressionFormError} />
          ) : null}
        </Space>
      </Modal>

      <AsyncPage
        loading={query.isLoading}
        error={query.error}
        forbidden={!canRead}
        forbiddenTitle={tr("无权限访问告警中心")}
        loadingLabel={tr("正在加载告警…")}
        empty={query.data ? query.data.items.length === 0 : false}
        emptyTitle={state || level || source ? tr("没有符合筛选条件的告警") : tr("当前数据范围暂无告警")}
        emptyDescription={
          state || level || source
            ? tr("请调整状态、级别或来源筛选后重试。")
            : tr("__p0__ / __p1__ 尚未产生告警。", { p0: tenant.name, p1: region.name })
        }
        partial={query.data?.partial ?? false}
        failedRegions={query.data?.failedRegions ?? []}
        onRetry={() => void query.refetch()}
      >
        <DataTable<Alert>
          caption={tr("告警列表")}
          columns={columns}
          rows={query.data?.items ?? []}
          rowKey={(record) => record.alertId}
          page={page}
          pageSize={PAGE_SIZE}
          total={query.data?.total ?? 0}
          onPageChange={(nextPage) => updateParam("page", String(nextPage))}
        />
      </AsyncPage>

      <Modal
        title={selectedAlert ? tr("告警详情 · __p0__", { p0: selectedAlert.alertId }) : tr("告警详情")}
        open={selectedAlert !== null}
        onCancel={closeModal}
        width={860}
        footer={null}
        destroyOnHidden
      >
        {selectedAlert ? (
          <Space direction="vertical" size="middle" style={{ width: "100%" }}>
            {notificationFailed ? (
              <AntdAlert
                type="warning"
                showIcon
                message={tr("通知投递失败告警")}
                description={tr("该告警与通知渠道投递失败/降级相关（source=DELIVERY 或事件类型 NOTIFICATION_FAILED），请检查通知渠道配置、重试次数与降级日志。")}
              />
            ) : null}

            {outcomeNotice ? (
              <AntdAlert
                type="success"
                showIcon
                message={replayedOutcome ? tr("生命周期操作已完成（幂等重放）") : tr("生命周期操作已完成")}
                description={
                  <Space direction="vertical" size={2}>
                    <span>{outcomeNotice}</span>
                    <span>
                      {tr("操作已写入控制面审计（")}{auditAction ? `alert.${auditAction}` : "alert.*"}
                      {tr("，含操作人、时间、状态迁移与处理说明）。")}</span>
                    <Link to={auditLink}>{tr("查看对应审计记录")}</Link>
                  </Space>
                }
              />
            ) : null}

            {failure ? (
              <AntdAlert
                type="error"
                showIcon
                message={failure.title}
                description={
                  <Space direction="vertical" size={2}>
                    <span>{failure.description}</span>
                    {failure.traceId ? (
                      <Typography.Text code>traceId: {failure.traceId}</Typography.Text>
                    ) : null}
                  </Space>
                }
              />
            ) : null}

            <Descriptions size="small" column={2} bordered>
              <Descriptions.Item label={tr("级别")}>
                <Tag color={ALERT_LEVEL_COLORS[selectedAlert.level]}>
                  {ALERT_LEVEL_LABELS[selectedAlert.level]}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label={tr("状态")}>
                <Tag color={ALERT_STATE_COLORS[selectedAlert.state]}>
                  {ALERT_STATE_LABELS[selectedAlert.state]}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label={tr("来源")}>
                {ALERT_SOURCE_LABELS[selectedAlert.source]}（{selectedAlert.source}）
              </Descriptions.Item>
              <Descriptions.Item label={tr("类型")}>{selectedAlert.kind}</Descriptions.Item>
              <Descriptions.Item label={tr("标题")} span={2}>
                {selectedAlert.title}
              </Descriptions.Item>
              <Descriptions.Item label={tr("详情")} span={2}>
                {selectedAlert.message}
              </Descriptions.Item>
              <Descriptions.Item label={tr("发生次数")}>{selectedAlert.occurrences}</Descriptions.Item>
              <Descriptions.Item label={tr("升级次数")}>{selectedAlert.escalationCount}</Descriptions.Item>
              <Descriptions.Item label={tr("负责人")}>{selectedAlert.owner ?? "—"}</Descriptions.Item>
              <Descriptions.Item label={tr("版本")}>v{selectedAlert.version}</Descriptions.Item>
              <Descriptions.Item label={tr("确认")}>
                {selectedAlert.acknowledgedBy
                  ? `${selectedAlert.acknowledgedBy} · ${selectedAlert.acknowledgedAt ? formatDateTime(selectedAlert.acknowledgedAt) : "—"}`
                  : "—"}
              </Descriptions.Item>
              <Descriptions.Item label={tr("升级")}>
                {selectedAlert.escalatedBy
                  ? `${selectedAlert.escalatedBy} · ${selectedAlert.escalatedAt ? formatDateTime(selectedAlert.escalatedAt) : "—"}`
                  : "—"}
              </Descriptions.Item>
              <Descriptions.Item label={tr("解决")}>
                {selectedAlert.resolvedBy
                  ? `${selectedAlert.resolvedBy} · ${selectedAlert.resolvedAt ? formatDateTime(selectedAlert.resolvedAt) : "—"}`
                  : "—"}
              </Descriptions.Item>
              <Descriptions.Item label={tr("关闭")}>
                {selectedAlert.closedBy
                  ? `${selectedAlert.closedBy} · ${selectedAlert.closedAt ? formatDateTime(selectedAlert.closedAt) : "—"}`
                  : "—"}
              </Descriptions.Item>
              <Descriptions.Item label={tr("首次发生")}>
                {formatDateTime(selectedAlert.firstSeenAt)}
              </Descriptions.Item>
              <Descriptions.Item label={tr("最近发生")}>
                {formatDateTime(selectedAlert.lastSeenAt)}
              </Descriptions.Item>
              <Descriptions.Item label={tr("关联设备摘要")} span={2}>
                {selectedAlert.deviceIdHash ? (
                  <Typography.Text code title={selectedAlert.deviceIdHash}>
                    {truncateHash(selectedAlert.deviceIdHash)}
                  </Typography.Text>
                ) : (
                  "—"
                )}
              </Descriptions.Item>
              <Descriptions.Item label={tr("关联规则 / 命令")}>
                {selectedAlert.ruleId || selectedAlert.commandId
                  ? [selectedAlert.ruleId, selectedAlert.commandId && truncateHash(selectedAlert.commandId)]
                      .filter(Boolean)
                      .join(" / ")
                  : "—"}
              </Descriptions.Item>
              <Descriptions.Item label={tr("租户 / 区域")}>
                {selectedAlert.tenantId} / {selectedAlert.regionId}
              </Descriptions.Item>
            </Descriptions>

            <Card size="small" title={tr("事件时间线（通知状态）")}>
              {events.length === 0 ? (
                <Typography.Text type="secondary">{tr("暂无告警事件。")}</Typography.Text>
              ) : (
                <ul style={{ margin: 0, paddingLeft: 20 }}>
                  {events.map((event) => (
                    <li key={event.eventId}>
                      <Space wrap size={6}>
                        <Tag color={event.type === "NOTIFICATION_FAILED" ? "red" : "blue"}>
                          {EVENT_TYPE_LABELS[event.type]}
                        </Tag>
                        <Typography.Text strong>
                          {event.fromState ? `${event.fromState} → ` : ""}
                          {event.toState}
                        </Typography.Text>
                        <Typography.Text type="secondary">{event.actor}</Typography.Text>
                        <Typography.Text type="secondary">
                          {formatDateTime(event.occurredAt)}
                        </Typography.Text>
                        {event.type === "NOTIFICATION_FAILED" ? (
                          <Tag color="red">{tr("通知失败")}</Tag>
                        ) : null}
                      </Space>
                      <Typography.Paragraph style={{ margin: "2px 0 8px" }}>
                        {event.note}
                        {event.traceId ? (
                          <Typography.Text code> traceId={event.traceId}</Typography.Text>
                        ) : null}
                      </Typography.Paragraph>
                    </li>
                  ))}
                </ul>
              )}
            </Card>

            {ALLOWED_TRANSITIONS[selectedAlert.state].length > 0 ? (
              <Card size="small" title={tr("生命周期操作")}>
                <Space direction="vertical" size="small" style={{ width: "100%" }}>
                  <Typography.Text type="secondary">
                    {tr("合法迁移：")}{
                      selectedAlert.state === "NEW"
                        ? "NEW → ACKNOWLEDGED / ESCALATED / RESOLVED"
                        : selectedAlert.state === "ACKNOWLEDGED"
                          ? "ACKNOWLEDGED → ESCALATED / RESOLVED"
                          : selectedAlert.state === "ESCALATED"
                            ? "ESCALATED → RESOLVED"
                            : "RESOLVED → CLOSED"
                    }
                    {tr("。操作将写入告警事件与控制面审计链。")}</Typography.Text>
                  {pendingAction ? (
                    <>
                      <Space wrap size={12}>
                        <Tag color="blue">{TRANSITION_LABELS[pendingAction]}</Tag>
                        <Button size="small" onClick={() => setPendingAction(null)}>
                          {tr("返回")}</Button>
                      </Space>
                      <label htmlFor="alert-transition-note">{tr("处理说明（必填，最多 500 字符）")}</label>
                      <Input.TextArea
                        id="alert-transition-note"
                        value={note}
                        maxLength={500}
                        showCount
                        rows={3}
                        aria-label={tr("处理说明")}
                        onChange={(event) => setNote(event.target.value)}
                      />
                      {formError ? (
                        <AntdAlert type="warning" showIcon message={formError} />
                      ) : null}
                      <Space>
                        <Button
                          type="primary"
                          disabled={!canWrite}
                          loading={transitionMutation.isPending}
                          onClick={submitTransition}
                        >
                          {tr("执行")}{TRANSITION_LABELS[pendingAction]}
                        </Button>
                        {transitionMutation.isError ? (
                          <Typography.Text type="secondary">
                            {tr("可使用同一幂等键重试；若冲突为 409，请刷新后按最新状态处理。")}</Typography.Text>
                        ) : null}
                      </Space>
                    </>
                  ) : (
                    <Space wrap>
                      {ALLOWED_TRANSITIONS[selectedAlert.state].map((action) => (
                        <Button
                          key={action}
                          type={action === "close" ? "default" : "primary"}
                          danger={action === "close"}
                          disabled={!canWrite}
                          title={canWrite ? undefined : tr("需要 alert:write 权限")}
                          onClick={() => {
                            setPendingAction(action);
                            setNote("");
                            setFormError(null);
                            transitionMutation.reset();
                            attemptRef.current = null;
                          }}
                        >
                          {TRANSITION_LABELS[action]}
                        </Button>
                      ))}
                      {!canWrite ? (
                        <Typography.Text type="secondary">
                          {tr("当前角色缺少 alert:write，仅可查看告警详情与事件。")}</Typography.Text>
                      ) : null}
                    </Space>
                  )}
                </Space>
              </Card>
            ) : (
              <AntdAlert type="info" showIcon message={tr("告警已关闭，无可用生命周期操作。")} />
            )}
          </Space>
        ) : null}
      </Modal>
    </Space>
  );
}
