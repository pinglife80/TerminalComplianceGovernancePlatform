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
  deleteAlertMaintenanceWindow,
  generateIdempotencyKey,
  listAlertMaintenanceWindows,
  listAlerts,
  transitionAlert,
  type Alert,
  type AlertEventType,
  type AlertLevel,
  type AlertMaintenanceWindow,
  type AlertSource,
  type AlertState,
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

const ALERT_STATE_LABELS: Record<AlertState, string> = {
  NEW: "新建",
  ACKNOWLEDGED: "已确认",
  ESCALATED: "已升级",
  RESOLVED: "已解决",
  CLOSED: "已关闭",
};

const ALERT_STATE_COLORS: Record<AlertState, string> = {
  NEW: "red",
  ACKNOWLEDGED: "blue",
  ESCALATED: "red",
  RESOLVED: "green",
  CLOSED: "default",
};

const ALERT_LEVEL_LABELS: Record<AlertLevel, string> = {
  LOW: "低",
  MEDIUM: "中",
  HIGH: "高",
  CRITICAL: "严重",
};

const ALERT_LEVEL_COLORS: Record<AlertLevel, string> = {
  LOW: "green",
  MEDIUM: "blue",
  HIGH: "red",
  CRITICAL: "red",
};

const ALERT_SOURCE_LABELS: Record<AlertSource, string> = {
  ENFORCEMENT: "处置执行",
  RECONCILIATION: "对账",
  DELIVERY: "投递/通知",
  CERTIFICATE: "证书",
  CAPACITY: "容量",
  INGEST: "接入",
  AUDIT: "审计",
  PLATFORM: "平台",
};

const EVENT_TYPE_LABELS: Record<AlertEventType, string> = {
  CREATED: "创建",
  RECURRED: "再次发生",
  ACKNOWLEDGED: "确认",
  ESCALATED: "升级",
  RESOLVED: "解决",
  CLOSED: "关闭",
  NOTIFICATION_FAILED: "通知失败",
};

const TRANSITION_LABELS: Record<AlertTransitionAction, string> = {
  ack: "确认（ACK）",
  escalate: "升级（ESCALATE）",
  resolve: "解决（RESOLVE）",
  close: "关闭（CLOSE）",
};

const ALLOWED_TRANSITIONS: Record<AlertState, AlertTransitionAction[]> = {
  NEW: ["ack", "escalate", "resolve"],
  ACKNOWLEDGED: ["escalate", "resolve"],
  ESCALATED: ["resolve"],
  RESOLVED: ["close"],
  CLOSED: [],
};

const STATE_OPTIONS = (Object.keys(ALERT_STATE_LABELS) as AlertState[]).map((value) => ({
  value,
  label: ALERT_STATE_LABELS[value],
}));
const LEVEL_OPTIONS = (Object.keys(ALERT_LEVEL_LABELS) as AlertLevel[]).map((value) => ({
  value,
  label: ALERT_LEVEL_LABELS[value],
}));
const SOURCE_OPTIONS = (Object.keys(ALERT_SOURCE_LABELS) as AlertSource[]).map((value) => ({
  value,
  label: `${ALERT_SOURCE_LABELS[value]}（${value}）`,
}));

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
      title: "非法状态迁移（409）",
      description: `${error.message}。告警可能已被其他操作人处理或当前状态不允许该流转，请刷新后重试。`,
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalValidationError) {
    return {
      title: "参数校验失败（422）",
      description: error.message,
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalForbiddenError) {
    return {
      title: "无权限（403）",
      description: `${error.message}。需要 alert:write 权限，且 OIDC 会话写请求需携带有效 CSRF 令牌。`,
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalUnauthorizedError) {
    return {
      title: "会话已过期（401）",
      description: `${error.message}，请重新登录后重试。`,
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalUnavailableError) {
    return {
      title: "依赖暂时不可用（503）",
      description: `${error.message}；可使用相同幂等键安全重试。`,
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalTimeoutError) {
    return {
      title: "请求超时",
      description: "BFF 在约定时限内未返回；可使用相同幂等键安全重试。",
    };
  }
  const apiError = error as PortalApiError | undefined;
  return {
    title: "告警操作失败",
    description: error instanceof Error ? error.message : "请稍后重试。",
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
      message.success(`维护窗口已创建：${outcome.data.windowId}（${outcome.data.name}）`);
      void queryClient.invalidateQueries({ queryKey: ["alert-maintenance-windows"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) =>
      message.error(error instanceof Error ? error.message : "维护窗口创建失败"),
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
      message.success(`维护窗口已删除：${outcome.data.windowId}`);
      void queryClient.invalidateQueries({ queryKey: ["alert-maintenance-windows"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) =>
      message.error(error instanceof Error ? error.message : "维护窗口删除失败"),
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
      setWindowFormError("请填写维护窗口名称。");
      return;
    }
    if (!startsAt || !endsAt) {
      setWindowFormError("请填写开始与结束时间（RFC3339，例如 2026-12-24T09:00:00Z）。");
      return;
    }
    if (windowNote.trim().length > 500) {
      setWindowFormError("说明不能超过 500 字符。");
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
        `告警 ${outcome.data.alertId} 已执行 ${TRANSITION_LABELS[variables.action]}，当前状态 ${ALERT_STATE_LABELS[outcome.data.state]}，版本 v${outcome.data.version}。`,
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
      setFormError("请填写处理说明（不能为空，最多 500 字符）。");
      return;
    }
    if (trimmedNote.length > 500) {
      setFormError("处理说明不能超过 500 字符。");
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
      title: "告警 ID",
      width: 200,
      render: (record) => (
        <Typography.Text code title={record.alertId}>
          {truncateHash(record.alertId)}
        </Typography.Text>
      ),
    },
    {
      key: "level",
      title: "级别",
      width: 90,
      render: (record) => (
        <Tag color={ALERT_LEVEL_COLORS[record.level]}>{ALERT_LEVEL_LABELS[record.level]}</Tag>
      ),
    },
    {
      key: "state",
      title: "状态",
      width: 110,
      render: (record) => (
        <Tag color={ALERT_STATE_COLORS[record.state]}>{ALERT_STATE_LABELS[record.state]}</Tag>
      ),
    },
    {
      key: "source",
      title: "来源",
      width: 170,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text>{ALERT_SOURCE_LABELS[record.source]}</Typography.Text>
          <Typography.Text type="secondary">{record.source}</Typography.Text>
          {isNotificationFailed(record) ? <Tag color="red">通知失败告警</Tag> : null}
        </Space>
      ),
    },
    {
      key: "title",
      title: "标题 / 类型",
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
      title: "发生/升级",
      width: 120,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <span>发生 {record.occurrences} 次</span>
          <Typography.Text type="secondary">升级 {record.escalationCount} 次</Typography.Text>
        </Space>
      ),
    },
    {
      key: "lastSeenAt",
      title: "最近发生",
      width: 210,
      render: (record) => formatDateTime(record.lastSeenAt),
    },
    {
      key: "updatedAt",
      title: "更新时间",
      width: 210,
      render: (record) => formatDateTime(record.updatedAt),
    },
    {
      key: "actions",
      title: "操作",
      width: 140,
      render: (record) => (
        <Button
          size="small"
          type={ALLOWED_TRANSITIONS[record.state].length > 0 ? "primary" : "default"}
          onClick={() => openDetail(record)}
        >
          {ALLOWED_TRANSITIONS[record.state].length > 0 ? "详情与处理" : "查看详情"}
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
        description={`查询区域告警并执行生命周期流转（NEW → ACKNOWLEDGED → ESCALATED → RESOLVED → CLOSED），非法迁移由服务端返回 409。当前区域：${region.name}。`}
        extra={
          <Button onClick={() => void query.refetch()} disabled={!canRead}>
            刷新
          </Button>
        }
      />

      <Card size="small">
        <Space wrap size={12}>
          <FilterSelect
            ariaLabel="按告警状态筛选"
            placeholder="全部状态"
            value={state}
            options={STATE_OPTIONS}
            onChange={(value) => updateParam("state", value)}
            width={150}
          />
          <FilterSelect
            ariaLabel="按告警级别筛选"
            placeholder="全部级别"
            value={level}
            options={LEVEL_OPTIONS}
            onChange={(value) => updateParam("level", value)}
            width={140}
          />
          <FilterSelect
            ariaLabel="按告警来源筛选"
            placeholder="全部来源"
            value={source}
            options={SOURCE_OPTIONS}
            onChange={(value) => updateParam("source", value)}
            width={240}
          />
        </Space>
      </Card>

      <Card
        size="small"
        title="告警静默/维护窗口"
        extra={
          <Button size="small" disabled={!canWrite} onClick={openWindowModal}>
            新增维护窗口
          </Button>
        }
      >
        <Space direction="vertical" size="small" style={{ width: "100%" }}>
          <Typography.Text type="secondary">
            窗口内保留告警与事件，通知延迟到窗口结束补发；写操作需 alert:write 并写审计，不支持超过 30 天的长期静默。
          </Typography.Text>
          {windowsQuery.error ? (
            <AntdAlert
              type="error"
              showIcon
              message="维护窗口加载失败"
              description={
                windowsQuery.error instanceof Error
                  ? windowsQuery.error.message
                  : "请稍后重试"
              }
            />
          ) : null}
          {(windowsQuery.data?.items ?? []).length === 0 ? (
            <Typography.Text type="secondary">暂无维护窗口。</Typography.Text>
          ) : (
            <Space wrap size={[12, 8]}>
              {(windowsQuery.data?.items ?? []).map((window: AlertMaintenanceWindow) => (
                <Space key={window.windowId} wrap size={6} className="maintenance-window-item">
                  <Tag color="blue">{window.name}</Tag>
                  <Typography.Text>
                    {formatDateTime(window.startsAt)} ~ {formatDateTime(window.endsAt)}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    来源：{window.sources?.length ? window.sources.join("、") : "全部"}；级别：
                    {window.levels?.length ? window.levels.join("、") : "全部"}
                  </Typography.Text>
                  {window.note ? <Typography.Text type="secondary">{window.note}</Typography.Text> : null}
                  <Button
                    size="small"
                    danger
                    disabled={!canWrite}
                    loading={deleteWindowMutation.isPending}
                    aria-label={`删除维护窗口 ${window.name}`}
                    onClick={() => deleteWindowMutation.mutate(window.windowId)}
                  >
                    删除
                  </Button>
                </Space>
              ))}
            </Space>
          )}
        </Space>
      </Card>

      <Modal
        title="新增告警静默/维护窗口"
        open={windowModalOpen}
        onCancel={() => setWindowModalOpen(false)}
        onOk={submitWindow}
        okText="创建维护窗口"
        confirmLoading={createWindowMutation.isPending}
        okButtonProps={{ disabled: !canWrite }}
        destroyOnHidden
      >
        <Space direction="vertical" size="small" style={{ width: "100%" }}>
          <label htmlFor="alert-window-name">维护窗口名称</label>
          <Input
            id="alert-window-name"
            aria-label="维护窗口名称"
            value={windowName}
            maxLength={128}
            onChange={(event) => setWindowName(event.target.value)}
          />
          <label htmlFor="alert-window-starts">开始时间（RFC3339）</label>
          <Input
            id="alert-window-starts"
            aria-label="维护窗口开始时间"
            placeholder="2026-12-24T09:00:00Z"
            value={windowStartsAt}
            onChange={(event) => setWindowStartsAt(event.target.value)}
          />
          <label htmlFor="alert-window-ends">结束时间（RFC3339）</label>
          <Input
            id="alert-window-ends"
            aria-label="维护窗口结束时间"
            placeholder="2026-12-24T11:00:00Z"
            value={windowEndsAt}
            onChange={(event) => setWindowEndsAt(event.target.value)}
          />
          <label htmlFor="alert-window-sources">来源过滤（可选，逗号分隔）</label>
          <Input
            id="alert-window-sources"
            aria-label="维护窗口来源过滤"
            placeholder="CAPACITY,ENFORCEMENT"
            value={windowSources}
            onChange={(event) => setWindowSources(event.target.value)}
          />
          <label htmlFor="alert-window-levels">级别过滤（可选，逗号分隔）</label>
          <Input
            id="alert-window-levels"
            aria-label="维护窗口级别过滤"
            placeholder="HIGH,CRITICAL"
            value={windowLevels}
            onChange={(event) => setWindowLevels(event.target.value)}
          />
          <label htmlFor="alert-window-kinds">类型过滤（可选，逗号分隔）</label>
          <Input
            id="alert-window-kinds"
            aria-label="维护窗口类型过滤"
            placeholder="INGEST_DEAD_LETTER"
            value={windowKinds}
            onChange={(event) => setWindowKinds(event.target.value)}
          />
          <label htmlFor="alert-window-note">说明（可选，最多 500 字符）</label>
          <Input.TextArea
            id="alert-window-note"
            aria-label="维护窗口说明"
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

      <AsyncPage
        loading={query.isLoading}
        error={query.error}
        forbidden={!canRead}
        forbiddenTitle="无权限访问告警中心"
        loadingLabel="正在加载告警…"
        empty={query.data ? query.data.items.length === 0 : false}
        emptyTitle={state || level || source ? "没有符合筛选条件的告警" : "当前数据范围暂无告警"}
        emptyDescription={
          state || level || source
            ? "请调整状态、级别或来源筛选后重试。"
            : `${tenant.name} / ${region.name} 尚未产生告警。`
        }
        partial={query.data?.partial ?? false}
        failedRegions={query.data?.failedRegions ?? []}
        onRetry={() => void query.refetch()}
      >
        <DataTable<Alert>
          caption="告警列表"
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
        title={selectedAlert ? `告警详情 · ${selectedAlert.alertId}` : "告警详情"}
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
                message="通知投递失败告警"
                description="该告警与通知渠道投递失败/降级相关（source=DELIVERY 或事件类型 NOTIFICATION_FAILED），请检查通知渠道配置、重试次数与降级日志。"
              />
            ) : null}

            {outcomeNotice ? (
              <AntdAlert
                type="success"
                showIcon
                message={replayedOutcome ? "生命周期操作已完成（幂等重放）" : "生命周期操作已完成"}
                description={
                  <Space direction="vertical" size={2}>
                    <span>{outcomeNotice}</span>
                    <span>
                      操作已写入控制面审计（{auditAction ? `alert.${auditAction}` : "alert.*"}
                      ，含操作人、时间、状态迁移与处理说明）。
                    </span>
                    <Link to={auditLink}>查看对应审计记录</Link>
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
              <Descriptions.Item label="级别">
                <Tag color={ALERT_LEVEL_COLORS[selectedAlert.level]}>
                  {ALERT_LEVEL_LABELS[selectedAlert.level]}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label="状态">
                <Tag color={ALERT_STATE_COLORS[selectedAlert.state]}>
                  {ALERT_STATE_LABELS[selectedAlert.state]}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label="来源">
                {ALERT_SOURCE_LABELS[selectedAlert.source]}（{selectedAlert.source}）
              </Descriptions.Item>
              <Descriptions.Item label="类型">{selectedAlert.kind}</Descriptions.Item>
              <Descriptions.Item label="标题" span={2}>
                {selectedAlert.title}
              </Descriptions.Item>
              <Descriptions.Item label="详情" span={2}>
                {selectedAlert.message}
              </Descriptions.Item>
              <Descriptions.Item label="发生次数">{selectedAlert.occurrences}</Descriptions.Item>
              <Descriptions.Item label="升级次数">{selectedAlert.escalationCount}</Descriptions.Item>
              <Descriptions.Item label="负责人">{selectedAlert.owner ?? "—"}</Descriptions.Item>
              <Descriptions.Item label="版本">v{selectedAlert.version}</Descriptions.Item>
              <Descriptions.Item label="确认">
                {selectedAlert.acknowledgedBy
                  ? `${selectedAlert.acknowledgedBy} · ${selectedAlert.acknowledgedAt ? formatDateTime(selectedAlert.acknowledgedAt) : "—"}`
                  : "—"}
              </Descriptions.Item>
              <Descriptions.Item label="升级">
                {selectedAlert.escalatedBy
                  ? `${selectedAlert.escalatedBy} · ${selectedAlert.escalatedAt ? formatDateTime(selectedAlert.escalatedAt) : "—"}`
                  : "—"}
              </Descriptions.Item>
              <Descriptions.Item label="解决">
                {selectedAlert.resolvedBy
                  ? `${selectedAlert.resolvedBy} · ${selectedAlert.resolvedAt ? formatDateTime(selectedAlert.resolvedAt) : "—"}`
                  : "—"}
              </Descriptions.Item>
              <Descriptions.Item label="关闭">
                {selectedAlert.closedBy
                  ? `${selectedAlert.closedBy} · ${selectedAlert.closedAt ? formatDateTime(selectedAlert.closedAt) : "—"}`
                  : "—"}
              </Descriptions.Item>
              <Descriptions.Item label="首次发生">
                {formatDateTime(selectedAlert.firstSeenAt)}
              </Descriptions.Item>
              <Descriptions.Item label="最近发生">
                {formatDateTime(selectedAlert.lastSeenAt)}
              </Descriptions.Item>
              <Descriptions.Item label="关联设备摘要" span={2}>
                {selectedAlert.deviceIdHash ? (
                  <Typography.Text code title={selectedAlert.deviceIdHash}>
                    {truncateHash(selectedAlert.deviceIdHash)}
                  </Typography.Text>
                ) : (
                  "—"
                )}
              </Descriptions.Item>
              <Descriptions.Item label="关联规则 / 命令">
                {selectedAlert.ruleId || selectedAlert.commandId
                  ? [selectedAlert.ruleId, selectedAlert.commandId && truncateHash(selectedAlert.commandId)]
                      .filter(Boolean)
                      .join(" / ")
                  : "—"}
              </Descriptions.Item>
              <Descriptions.Item label="租户 / 区域">
                {selectedAlert.tenantId} / {selectedAlert.regionId}
              </Descriptions.Item>
            </Descriptions>

            <Card size="small" title="事件时间线（通知状态）">
              {events.length === 0 ? (
                <Typography.Text type="secondary">暂无告警事件。</Typography.Text>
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
                          <Tag color="red">通知失败</Tag>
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
              <Card size="small" title="生命周期操作">
                <Space direction="vertical" size="small" style={{ width: "100%" }}>
                  <Typography.Text type="secondary">
                    合法迁移：{
                      selectedAlert.state === "NEW"
                        ? "NEW → ACKNOWLEDGED / ESCALATED / RESOLVED"
                        : selectedAlert.state === "ACKNOWLEDGED"
                          ? "ACKNOWLEDGED → ESCALATED / RESOLVED"
                          : selectedAlert.state === "ESCALATED"
                            ? "ESCALATED → RESOLVED"
                            : "RESOLVED → CLOSED"
                    }
                    。操作将写入告警事件与控制面审计链。
                  </Typography.Text>
                  {pendingAction ? (
                    <>
                      <Space wrap size={12}>
                        <Tag color="blue">{TRANSITION_LABELS[pendingAction]}</Tag>
                        <Button size="small" onClick={() => setPendingAction(null)}>
                          返回
                        </Button>
                      </Space>
                      <label htmlFor="alert-transition-note">处理说明（必填，最多 500 字符）</label>
                      <Input.TextArea
                        id="alert-transition-note"
                        value={note}
                        maxLength={500}
                        showCount
                        rows={3}
                        aria-label="处理说明"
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
                          执行{TRANSITION_LABELS[pendingAction]}
                        </Button>
                        {transitionMutation.isError ? (
                          <Typography.Text type="secondary">
                            可使用同一幂等键重试；若冲突为 409，请刷新后按最新状态处理。
                          </Typography.Text>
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
                          title={canWrite ? undefined : "需要 alert:write 权限"}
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
                          当前角色缺少 alert:write，仅可查看告警详情与事件。
                        </Typography.Text>
                      ) : null}
                    </Space>
                  )}
                </Space>
              </Card>
            ) : (
              <AntdAlert type="info" showIcon message="告警已关闭，无可用生命周期操作。" />
            )}
          </Space>
        ) : null}
      </Modal>
    </Space>
  );
}
