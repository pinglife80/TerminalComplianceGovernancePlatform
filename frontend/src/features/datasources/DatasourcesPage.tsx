import { localized, tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Alert,
  App,
  Button,
  Card,
  Input,
  Modal,
  Select,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { useState } from "react";
import {
  createDatasource,
  createTask,
  listDatasourceTasks,
  listDatasources,
  listDeadLetters,
  listTaskRuns,
  replayDeadLetter,
  retryTaskRun,
  runTask,
  testDatasource,
  updateDatasource,
  updateTask,
  type CollectionTask,
  type DatasourceMode,
  type DatasourceModel,
  type DatasourceProtocol,
  type DeadLetter,
  type TaskRun,
} from "../../shared/api/bffClient";
import {
  PortalConflictError,
  PortalForbiddenError,
  PortalTimeoutError,
  PortalUnavailableError,
  PortalValidationError,
  errorMessage,
} from "../../shared/api/errors";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { confirmDanger } from "../../shared/components/DangerConfirm";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const PROTOCOL_OPTIONS: { value: DatasourceProtocol; label: string }[] = localized([
  { value: "SYSLOG", label: "Syslog（SYSLOG）" },
  { value: "SNMP", label: "SNMP v1/v2c/v3" },
  { value: "DHCP", label: "DHCP" },
  { value: "DNS", label: "DNS" },
  { value: "RADIUS", label: "RADIUS 计费" },
  { value: "TACACS", label: "TACACS+" },
  { value: "NETFLOW", label: "NetFlow/IPFIX/sFlow" },
  { value: "LDAP", label: "AD/LDAP" },
  { value: "HTTP_PULL", label: "HTTP Pull（HTTP_PULL）" },
  { value: "WEBHOOK", label: "Webhook" },
  { value: "PROMETHEUS", label: "Prometheus" },
  { value: "OTEL", label: "OpenTelemetry" },
  { value: "FILEBEAT", label: "Filebeat" },
  { value: "ZEEK", label: "Zeek" },
  { value: "SURICATA", label: "Suricata" },
  { value: "CUSTOM", label: "自定义 SDK（CUSTOM）" },
]);

const MODE_OPTIONS: { value: DatasourceMode; label: string }[] = localized([
  { value: "PULL", label: "拉取（PULL）" },
  { value: "PUSH", label: "推送（PUSH）" },
  { value: "HYBRID", label: "混合（HYBRID）" },
]);

interface DatasourceFormState {
  name: string;
  protocol: DatasourceProtocol;
  mode: DatasourceMode;
  endpoint: string;
  sourceId: string;
  description: string;
  ratePerSecond: string;
  burst: string;
  maxInFlight: string;
  enabled: boolean;
  config: string;
}

interface TaskFormState {
  name: string;
  cron: string;
  timezone: string;
  batchParams: string;
}

function initialDatasourceForm(): DatasourceFormState {
  return {
    name: "",
    protocol: "SYSLOG",
    mode: "PUSH",
    endpoint: "",
    sourceId: "",
    description: "",
    ratePerSecond: "1000",
    burst: "1000",
    maxInFlight: "256",
    enabled: true,
    config: "{}",
  };
}

function initialTaskForm(): TaskFormState {
  return {
    name: "",
    cron: "*/5 * * * *",
    timezone: "UTC",
    batchParams: "{}",
  };
}

function errorText(error: unknown, fallback: string): string {
  if (error instanceof PortalConflictError) {
    return tr("状态冲突（409）：__p0__", { p0: error.message });
  }
  if (error instanceof PortalForbiddenError) {
    return tr("无权限或超出区域作用域（403）：__p0__", { p0: error.message });
  }
  if (error instanceof PortalValidationError) {
    return tr("参数校验失败（422）：__p0__", { p0: error.message });
  }
  if (error instanceof PortalUnavailableError) {
    return tr("数据面采集服务暂不可用（503）：__p0__", { p0: error.message });
  }
  if (error instanceof PortalTimeoutError) {
    return tr("数据源或采集任务请求超时（504），请稍后重试。");
  }
  return errorMessage(error, fallback);
}

function parseJsonObject(raw: string, label: string): Record<string, unknown> {
  const trimmed = raw.trim() || "{}";
  let parsed: unknown;
  try {
    parsed = JSON.parse(trimmed);
  } catch {
    throw new Error(tr("__p0__必须为合法 JSON 对象", { p0: label }));
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
    throw new Error(tr("__p0__必须为 JSON 对象", { p0: label }));
  }
  return parsed as Record<string, unknown>;
}

function parseBatchParams(raw: string): Record<string, string> {
  const parsed = parseJsonObject(raw, tr("批量参数"));
  const result: Record<string, string> = {};
  for (const [key, value] of Object.entries(parsed)) {
    if (typeof value !== "string") {
      throw new Error(tr("批量参数 __p0__ 的值必须为字符串", { p0: key }));
    }
    result[key] = value;
  }
  return result;
}

function protocolLabel(protocol: string): string {
  return PROTOCOL_OPTIONS.find((item) => item.value === protocol)?.label ?? protocol;
}

function modeLabel(mode: string): string {
  return MODE_OPTIONS.find((item) => item.value === mode)?.label ?? mode;
}

export default function DatasourcesPage() {
  const { modal } = App.useApp();
  const { tenant, region, role, can } = usePortal();
  const queryClient = useQueryClient();
  const canRead = can("datasource:read") && can("task:read");
  const canWriteDatasource = can("datasource:write");
  const canWriteTask = can("task:write");
  const readOnly = !canWriteDatasource || !canWriteTask;

  const [notice, setNotice] = useState<string | null>(null);
  const [dlqExpanded, setDlqExpanded] = useState(false);
  const [dlqPage, setDlqPage] = useState(1);
  const [dlqPageSize, setDlqPageSize] = useState(20);
  const [dlqSourceIdInput, setDlqSourceIdInput] = useState("");
  const [dlqReplayStateInput, setDlqReplayStateInput] = useState<
    "" | DeadLetter["replayState"]
  >("");
  const [dlqFilters, setDlqFilters] = useState<{
    sourceId?: string;
    replayState?: DeadLetter["replayState"];
  }>({});
  const [dlqReloadKey, setDlqReloadKey] = useState(0);
  const [selectedDatasourceId, setSelectedDatasourceId] = useState<string | null>(null);
  const [selectedTaskId, setSelectedTaskId] = useState<string | null>(null);

  const [datasourceModalOpen, setDatasourceModalOpen] = useState(false);
  const [datasourceForm, setDatasourceForm] = useState<DatasourceFormState>(() =>
    initialDatasourceForm(),
  );
  const [datasourceError, setDatasourceError] = useState<string | null>(null);

  const [taskModalOpen, setTaskModalOpen] = useState(false);
  const [taskForm, setTaskForm] = useState<TaskFormState>(() => initialTaskForm());
  const [taskError, setTaskError] = useState<string | null>(null);

  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const datasourcesQuery = useQuery({
    queryKey: ["datasources", tenant.id, region.id, role.id],
    queryFn: () => listDatasources({ ...context, page: 1, pageSize: 50 }),
    enabled: canRead,
  });
  const datasources = datasourcesQuery.data?.items ?? [];
  const activeDatasource =
    datasources.find((item) => item.datasourceId === selectedDatasourceId) ??
    datasources[0] ??
    null;

  const tasksQuery = useQuery({
    queryKey: ["datasource-tasks", tenant.id, region.id, role.id, activeDatasource?.datasourceId],
    queryFn: () =>
      listDatasourceTasks({
        ...context,
        datasourceId: activeDatasource?.datasourceId ?? "",
        page: 1,
        pageSize: 50,
      }),
    enabled: canRead && Boolean(activeDatasource),
  });
  const tasks = tasksQuery.data?.items ?? [];
  const activeTask =
    tasks.find((item) => item.taskId === selectedTaskId) ?? tasks[0] ?? null;

  const runsQuery = useQuery({
    queryKey: ["task-runs", tenant.id, region.id, role.id, activeTask?.taskId],
    queryFn: () =>
      listTaskRuns({
        ...context,
        taskId: activeTask?.taskId ?? "",
        page: 1,
        pageSize: 50,
      }),
    enabled: canRead && Boolean(activeTask),
  });
  const runs = runsQuery.data?.items ?? [];

  const deadLettersQuery = useQuery({
    queryKey: [
      "dead-letters",
      tenant.id,
      region.id,
      role.id,
      dlqPage,
      dlqPageSize,
      dlqFilters.sourceId ?? "",
      dlqFilters.replayState ?? "",
      dlqReloadKey,
    ],
    queryFn: () =>
      listDeadLetters({
        ...context,
        limit: dlqPageSize,
        offset: (dlqPage - 1) * dlqPageSize,
        sourceId: dlqFilters.sourceId,
        replayState: dlqFilters.replayState,
      }),
    enabled: canRead && dlqExpanded,
  });
  const deadLetters = deadLettersQuery.data?.items ?? [];
  const deadLetterTotal = deadLettersQuery.data?.count ?? 0;
  const replayDeadLetterMutation = useMutation({
    mutationFn: (eventId: string) => replayDeadLetter({ ...context, eventId }),
    onSuccess: (outcome, eventId) => {
      setNotice(
        tr("死信重放成功：__p0__（__p1__）", {
          p0: eventId,
          p1: outcome.data.alreadyReplayed
            ? tr("已存在重放记录")
            : outcome.data.replayed
              ? tr("已重放")
              : tr("未重放"),
        }),
      );
      void queryClient.invalidateQueries({ queryKey: ["dead-letters"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) => {
      setNotice(tr("死信重放失败：__p0__", { p0: errorText(error, tr("请稍后重试")) }));
    },
  });
  const handleDlqSearch = () => {
    setDlqPage(1);
    setDlqFilters({
      sourceId: dlqSourceIdInput.trim() || undefined,
      replayState: dlqReplayStateInput || undefined,
    });
    setDlqReloadKey((current) => current + 1);
  };
  const handleDlqReset = () => {
    setDlqPage(1);
    setDlqSourceIdInput("");
    setDlqReplayStateInput("");
    setDlqFilters({});
    setDlqReloadKey((current) => current + 1);
  };
  const handleReplayDeadLetter = (eventId: string) => {
    confirmDanger(modal, {
      title: tr("确认重放死信 __p0__？", { p0: eventId }),
      impact: tr("将把该死信重新投入采集处理链，保留 event_id 幂等并写入控制面与区域审计；请确认失败原因已定位。"),
      auditAction: "ingest.dead_letter.replay",
      okText: tr("确认重放"),
      onConfirm: async () => {
        await replayDeadLetterMutation.mutateAsync(eventId);
      },
    });
  };

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ["datasources"] });
    void queryClient.invalidateQueries({ queryKey: ["datasource-tasks"] });
    void queryClient.invalidateQueries({ queryKey: ["task-runs"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
  };

  const createDatasourceMutation = useMutation({
    mutationFn: () => {
      const config = parseJsonObject(datasourceForm.config, tr("协议配置"));
      return createDatasource({
        ...context,
        datasource: {
          name: datasourceForm.name,
          protocol: datasourceForm.protocol,
          mode: datasourceForm.mode,
          endpoint: datasourceForm.endpoint.trim() || undefined,
          sourceId: datasourceForm.sourceId.trim() || undefined,
          description: datasourceForm.description.trim() || undefined,
          ratePerSecond: Number(datasourceForm.ratePerSecond),
          burst: Number(datasourceForm.burst),
          maxInFlight: Number(datasourceForm.maxInFlight),
          enabled: datasourceForm.enabled,
          config,
        },
      });
    },
    onSuccess: (outcome) => {
      setDatasourceModalOpen(false);
      setDatasourceError(null);
      setSelectedDatasourceId(outcome.data.datasourceId);
      setSelectedTaskId(null);
      setNotice(
        tr("数据源 __p0__（__p1__/__p2__）已创建，版本 v__p3__；已写入 datasource.create 审计。", { p0: outcome.data.name, p1: outcome.data.protocol, p2: outcome.data.mode, p3: outcome.data.version }),
      );
      message.success(tr("数据源已创建"));
      invalidateAll();
    },
    onError: (error) => {
      const text = errorText(error, tr("数据源创建失败"));
      setDatasourceError(text);
      message.error(text);
    },
  });

  const toggleDatasourceMutation = useMutation({
    mutationFn: (target: DatasourceModel) =>
      updateDatasource({
        ...context,
        datasourceId: target.datasourceId,
        fields: { enabled: !target.enabled },
      }),
    onSuccess: (outcome) => {
      setNotice(
        tr("数据源 __p0__ 已__p1__，版本 v__p2__；已写入 datasource.update 审计。", { p0: outcome.data.name, p1: outcome.data.enabled ? tr("启用") : tr("停用"), p2: outcome.data.version }),
      );
      message.success(outcome.data.enabled ? tr("数据源已启用") : tr("数据源已停用"));
      invalidateAll();
    },
    onError: (error) => {
      const text = errorText(error, tr("数据源状态更新失败"));
      setNotice(text);
      message.error(text);
    },
  });

  const testMutation = useMutation({
    mutationFn: (datasourceId: string) => testDatasource({ ...context, datasourceId }),
    onSuccess: (outcome) => {
      const result = outcome.data;
      const summary = tr("连通性测试：__p0__（HTTP __p1__，__p2__ms）：__p3__", { p0: result.reachable ? tr("通过") : tr("失败"), p1: result.statusCode || "-", p2: result.latencyMs, p3: result.message });
      setNotice(summary);
      if (result.reachable) {
        message.success(tr("连通性测试通过"));
      } else {
        message.error(tr("连通性测试失败"));
      }
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) => {
      const text = errorText(error, tr("连通性测试失败"));
      setNotice(text);
      message.error(text);
    },
  });

  const createTaskMutation = useMutation({
    mutationFn: () => {
      const batchParams = parseBatchParams(taskForm.batchParams);
      return createTask({
        ...context,
        datasourceId: activeDatasource?.datasourceId ?? "",
        task: {
          name: taskForm.name,
          cron: taskForm.cron,
          timezone: taskForm.timezone,
          batchParams,
        },
      });
    },
    onSuccess: (outcome) => {
      setTaskModalOpen(false);
      setTaskError(null);
      setSelectedTaskId(outcome.data.taskId);
      setNotice(
        tr("采集任务 __p0__ 已创建（Cron __p1__，时区 __p2__），下次执行 __p3__；已写入 task.create 审计。", { p0: outcome.data.name, p1: outcome.data.cron, p2: outcome.data.timezone, p3: outcome.data.nextRunAt ?? "—" }),
      );
      message.success(tr("采集任务已创建"));
      invalidateAll();
    },
    onError: (error) => {
      const text = errorText(error, tr("采集任务创建失败"));
      setTaskError(text);
      message.error(text);
    },
  });

  const toggleTaskMutation = useMutation({
    mutationFn: (target: CollectionTask) =>
      updateTask({ ...context, taskId: target.taskId, fields: { enabled: !target.enabled } }),
    onSuccess: (outcome) => {
      setNotice(
        tr("采集任务 __p0__ 已__p1__，版本 v__p2__。", { p0: outcome.data.name, p1: outcome.data.enabled ? tr("启用") : tr("停用"), p2: outcome.data.version }),
      );
      message.success(outcome.data.enabled ? tr("采集任务已启用") : tr("采集任务已停用"));
      invalidateAll();
    },
    onError: (error) => {
      const text = errorText(error, tr("采集任务状态更新失败"));
      setNotice(text);
      message.error(text);
    },
  });

  const runTaskMutation = useMutation({
    mutationFn: (taskId: string) => runTask({ ...context, taskId }),
    onSuccess: (outcome) => {
      const run = outcome.data;
      setSelectedTaskId(run.taskId);
      const summary =
        run.status === "SUCCEEDED"
          ? tr("任务执行成功：解析 __p0__ 条记录，耗时 __p1__ms（attempt __p2__）", { p0: run.eventsIngested, p1: run.durationMs, p2: run.attempt })
          : tr("任务执行失败：__p0__ __p1__（attempt __p2__）", { p0: run.errorCode ?? "UNKNOWN", p1: run.errorMessage ?? "", p2: run.attempt });
      setNotice(summary);
      if (run.status === "SUCCEEDED") {
        message.success(tr("采集任务执行成功"));
      } else {
        message.error(tr("采集任务执行失败"));
      }
      invalidateAll();
    },
    onError: (error) => {
      const text = errorText(error, tr("采集任务执行失败"));
      setNotice(text);
      message.error(text);
    },
  });

  const retryMutation = useMutation({
    mutationFn: (run: TaskRun) =>
      retryTaskRun({ ...context, taskId: run.taskId, runId: run.runId }),
    onSuccess: (outcome) => {
      const run = outcome.data;
      setNotice(
        tr("重试执行 __p0__（attempt __p1__，原记录 __p2__）。", { p0: run.status === "SUCCEEDED" ? tr("成功") : tr("失败"), p1: run.attempt, p2: run.retryOf ?? "—" }),
      );
      if (run.status === "SUCCEEDED") {
        message.success(tr("重试执行成功"));
      } else {
        message.error(tr("重试执行失败"));
      }
      invalidateAll();
    },
    onError: (error) => {
      const text = errorText(error, tr("重试失败"));
      setNotice(text);
      message.error(text);
    },
  });

  const openDatasourceModal = () => {
    setDatasourceForm(initialDatasourceForm());
    setDatasourceError(null);
    setDatasourceModalOpen(true);
  };

  const openTaskModal = () => {
    setTaskForm(initialTaskForm());
    setTaskError(null);
    setTaskModalOpen(true);
  };

  const submitDatasource = () => {
    if (!datasourceForm.name.trim()) {
      setDatasourceError(tr("请填写数据源名称（1-128 字符）。"));
      return;
    }
    if (datasourceForm.mode !== "PUSH" && !datasourceForm.endpoint.trim()) {
      setDatasourceError(tr("PULL/HYBRID 模式必须填写端点（endpoint）。"));
      return;
    }
    const rate = Number(datasourceForm.ratePerSecond);
    const burst = Number(datasourceForm.burst);
    const maxInFlight = Number(datasourceForm.maxInFlight);
    if (!Number.isFinite(rate) || rate <= 0 || rate > 100000) {
      setDatasourceError(tr("限流（req/s）必须大于 0 且不超过 100000。"));
      return;
    }
    if (!Number.isInteger(burst) || burst < 1 || burst > 100000) {
      setDatasourceError(tr("突发容量必须为 1-100000 的整数。"));
      return;
    }
    if (!Number.isInteger(maxInFlight) || maxInFlight < 1 || maxInFlight > 4096) {
      setDatasourceError(tr("最大并发必须为 1-4096 的整数。"));
      return;
    }
    try {
      parseJsonObject(datasourceForm.config, tr("协议配置"));
    } catch (error) {
      setDatasourceError(error instanceof Error ? error.message : tr("协议配置非法"));
      return;
    }
    setDatasourceError(null);
    createDatasourceMutation.mutate();
  };

  const submitTask = () => {
    if (!taskForm.name.trim()) {
      setTaskError(tr("请填写采集任务名称（1-128 字符）。"));
      return;
    }
    if (!taskForm.cron.trim()) {
      setTaskError(tr("请填写 5 字段 Cron 表达式（分 时 日 月 周）。"));
      return;
    }
    if (!taskForm.timezone.trim()) {
      setTaskError(tr("请填写 IANA 时区标识（例如 Asia/Shanghai）。"));
      return;
    }
    try {
      parseBatchParams(taskForm.batchParams);
    } catch (error) {
      setTaskError(error instanceof Error ? error.message : tr("批量参数非法"));
      return;
    }
    setTaskError(null);
    createTaskMutation.mutate();
  };

  const datasourceColumns: DataTableColumn<DatasourceModel>[] = [
    {
      key: "name",
      title: tr("数据源"),
      width: 220,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text strong>{record.name}</Typography.Text>
          <Typography.Text code>{record.datasourceId}</Typography.Text>
          <Typography.Text type="secondary">sourceId: {record.sourceId}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "protocol",
      title: tr("协议 / 模式"),
      width: 220,
      render: (record) => (
        <Space wrap size={[4, 4]}>
          <Tag color="blue">{protocolLabel(record.protocol)}</Tag>
          <Tag>{modeLabel(record.mode)}</Tag>
        </Space>
      ),
    },
    {
      key: "endpoint",
      title: tr("端点与配置"),
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text>{record.endpoint || "—"}</Typography.Text>
          <Typography.Text type="secondary">
            {tr("配置键：")}{Object.keys(record.config ?? {}).sort().join(", ") || "—"}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "limits",
      title: tr("限流 / 并发"),
      width: 160,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <span>{record.ratePerSecond} req/s</span>
          <Typography.Text type="secondary">
            burst {record.burst} · in-flight {record.maxInFlight}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "status",
      title: tr("状态"),
      width: 100,
      render: (record) => (
        <Tag color={record.enabled ? "success" : "default"}>
          {record.enabled ? tr("已启用") : tr("已停用")}
        </Tag>
      ),
    },
    {
      key: "version",
      title: tr("版本 / 更新"),
      width: 180,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <span>v{record.version}</span>
          <Typography.Text type="secondary">
            {record.updatedBy} · {formatDateTime(record.updatedAt)}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 240,
      render: (record) => (
        <Space wrap size={[4, 4]}>
          <Button size="small" onClick={() => setSelectedDatasourceId(record.datasourceId)}>
            {tr("查看任务")}</Button>
          <Button
            size="small"
            disabled={!canWriteDatasource || testMutation.isPending}
            onClick={() => testMutation.mutate(record.datasourceId)}
          >
            {tr("测试连通性")}</Button>
          <Button
            size="small"
            disabled={!canWriteDatasource || toggleDatasourceMutation.isPending}
            onClick={() => toggleDatasourceMutation.mutate(record)}
          >
            {record.enabled ? tr("停用") : tr("启用")}
          </Button>
        </Space>
      ),
    },
  ];

  const taskColumns: DataTableColumn<CollectionTask>[] = [
    {
      key: "name",
      title: tr("采集任务"),
      width: 220,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text strong>{record.name}</Typography.Text>
          <Typography.Text code>{record.taskId}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "schedule",
      title: tr("Cron / 时区"),
      width: 200,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text code>{record.cron}</Typography.Text>
          <Typography.Text type="secondary">{record.timezone}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "params",
      title: tr("批量参数"),
      render: (record) => (
        <Typography.Text>
          {Object.entries(record.batchParams ?? {})
            .map(([key, value]) => `${key}=${value}`)
            .join(", ") || "—"}
        </Typography.Text>
      ),
    },
    {
      key: "status",
      title: tr("状态 / 调度"),
      width: 200,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Tag color={record.enabled ? "success" : "default"}>
            {record.enabled ? tr("已启用") : tr("已停用")}
          </Tag>
          <Typography.Text type="secondary">
            {tr("下次：")}{record.nextRunAt ? formatDateTime(record.nextRunAt) : "—"}
          </Typography.Text>
          <Typography.Text type="secondary">
            {tr("最近：")}{record.lastStatus || "—"}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "actions",
      title: tr("操作"),
      render: (record) => (
        <Space wrap size={[4, 4]}>
          <Button size="small" onClick={() => setSelectedTaskId(record.taskId)}>
            {tr("查看记录")}</Button>
          <Button
            size="small"
            disabled={!canWriteTask || runTaskMutation.isPending}
            onClick={() => runTaskMutation.mutate(record.taskId)}
          >
            {tr("立即执行")}</Button>
          <Button
            size="small"
            disabled={!canWriteTask || toggleTaskMutation.isPending}
            onClick={() => toggleTaskMutation.mutate(record)}
          >
            {record.enabled ? tr("停用") : tr("启用")}
          </Button>
        </Space>
      ),
    },
  ];

  const runColumns: DataTableColumn<TaskRun>[] = [
    {
      key: "run",
      title: tr("执行记录"),
      width: 200,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text code>{record.runId}</Typography.Text>
          <Typography.Text type="secondary">
            {record.trigger} · attempt {record.attempt}
            {record.retryOf ? ` · retryOf ${record.retryOf}` : ""}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "status",
      title: tr("状态"),
      width: 110,
      render: (record) => (
        <Tag color={record.status === "SUCCEEDED" ? "success" : "red"}>
          {record.status === "SUCCEEDED" ? tr("成功") : tr("失败")}
        </Tag>
      ),
    },
    {
      key: "metrics",
      title: tr("事件 / 耗时"),
      width: 150,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <span>{record.eventsIngested}{tr(" 条")}</span>
          <Typography.Text type="secondary">{record.durationMs} ms</Typography.Text>
        </Space>
      ),
    },
    {
      key: "summary",
      title: tr("摘要 / 错误"),
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text>{record.summary}</Typography.Text>
          {record.errorCode ? (
            <Typography.Text type="danger">
              {record.errorCode}: {record.errorMessage}
            </Typography.Text>
          ) : null}
        </Space>
      ),
    },
    {
      key: "time",
      title: tr("开始时间"),
      width: 180,
      render: (record) => formatDateTime(record.startedAt),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 110,
      render: (record) => (
        <Button
          size="small"
          disabled={
            !canWriteTask ||
            record.status !== "FAILED" ||
            record.attempt >= 3 ||
            retryMutation.isPending
          }
          onClick={() => retryMutation.mutate(record)}
        >
          {tr("重试")}</Button>
      ),
    },
  ];

  const deadLetterColumns: DataTableColumn<DeadLetter>[] = [
    {
      key: "event",
      title: tr("事件 ID"),
      width: 220,
      render: (record) => <Typography.Text code>{record.eventId}</Typography.Text>,
    },
    {
      key: "source",
      title: tr("来源"),
      width: 180,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <span>{record.sourceId}</span>
          <Typography.Text type="secondary">
            {record.sourceType} · {record.protocol}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "reason",
      title: tr("失败原因"),
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text>{record.reason}</Typography.Text>
          {record.lastReplayError ? (
            <Typography.Text type="danger">{record.lastReplayError}</Typography.Text>
          ) : null}
        </Space>
      ),
    },
    {
      key: "failedAt",
      title: tr("失败时间"),
      width: 180,
      render: (record) => formatDateTime(record.failedAt),
    },
    {
      key: "replayState",
      title: tr("重放状态"),
      width: 130,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Tag color={record.replayState === "REPLAYED" ? "success" : record.replayState === "FAILED" ? "red" : "blue"}>
            {record.replayState}
          </Tag>
          <Typography.Text type="secondary">
            {tr("重放次数")} {record.replayAttempts}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 110,
      render: (record) => (
        <Button
          size="small"
          disabled={
            !canWriteTask ||
            (record.replayState !== "PENDING" && record.replayState !== "FAILED") ||
            replayDeadLetterMutation.isPending
          }
          loading={replayDeadLetterMutation.isPending}
          onClick={() => handleReplayDeadLetter(record.eventId)}
        >
          {tr("重放")}</Button>
      ),
    },
  ];

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.datasources"
        description={tr("数据源协议/模式/端点与连接级限流配置、连通性测试，以及采集任务 Cron 调度、批量参数、立即执行、执行记录与失败重试。")}
        extra={
          <Button type="primary" disabled={!canWriteDatasource} onClick={openDatasourceModal}>
            {tr("新建数据源")}</Button>
        }
      />
      {readOnly ? (
        <Alert type="info" showIcon title={tr("当前角色只读：仅可查看数据源与采集任务。")} />
      ) : null}
      {notice ? <Alert type="success" showIcon title={notice} /> : null}

      <Card title={tr("数据源")}>
        <AsyncPage
          loading={canRead && datasourcesQuery.isPending}
          error={datasourcesQuery.error}
          forbidden={!canRead}
          forbiddenTitle={tr("无权限访问数据源与采集任务")}
          loadingLabel={tr("正在加载数据源与采集任务…")}
          empty={
            !datasourcesQuery.isPending &&
            !datasourcesQuery.error &&
            datasources.length === 0
          }
          emptyTitle={tr("当前区域暂无数据源")}
          emptyDescription={tr("管理员/运营可点击「新建数据源」配置采集协议、端点与限流参数。")}
          partial={Boolean((datasourcesQuery.data as { partial?: boolean } | undefined)?.partial)}
          failedRegions={((
            datasourcesQuery.data as { failedRegions?: string[] } | undefined
          )?.failedRegions) ?? []}
          onRetry={() => {
            void datasourcesQuery.refetch();
          }}
        >
          <DataTable<DatasourceModel>
            caption={tr("数据源列表")}
            columns={datasourceColumns}
            rows={datasources}
            rowKey={(record) => record.datasourceId}
            page={1}
            pageSize={Math.max(datasources.length, 20)}
            total={datasources.length}
            onPageChange={() => undefined}
          />
        </AsyncPage>
      </Card>

      {activeDatasource ? (
        <Card
          title={tr("采集任务：__p0__", { p0: activeDatasource.name })}
          extra={
            <Button
              size="small"
              disabled={!canWriteTask || activeDatasource.mode === "PUSH"}
              onClick={openTaskModal}
            >
              {tr("新建采集任务")}</Button>
          }
        >
          {activeDatasource.mode === "PUSH" ? (
            <Alert
              type="info"
              showIcon
              title={tr("PUSH 模式数据源由采集端主动上报，不支持定时拉取任务。")}
            />
          ) : null}
          {tasksQuery.isPending ? (
            <Typography.Text type="secondary">{tr("正在加载采集任务…")}</Typography.Text>
          ) : tasks.length === 0 ? (
            <Typography.Text type="secondary">{tr("当前数据源暂无采集任务。")}</Typography.Text>
          ) : (
            <DataTable<CollectionTask>
              caption={tr("采集任务列表")}
              columns={taskColumns}
              rows={tasks}
              rowKey={(record) => record.taskId}
              page={1}
              pageSize={Math.max(tasks.length, 20)}
              total={tasks.length}
              onPageChange={() => undefined}
            />
          )}
        </Card>
      ) : null}

      {activeTask ? (
        <Card title={tr("执行记录：__p0__", { p0: activeTask.name })}>
          {runsQuery.isPending ? (
            <Typography.Text type="secondary">{tr("正在加载执行记录…")}</Typography.Text>
          ) : runs.length === 0 ? (
            <Typography.Text type="secondary">{tr("暂无执行记录。")}</Typography.Text>
          ) : (
            <DataTable<TaskRun>
              caption={tr("执行记录列表")}
              columns={runColumns}
              rows={runs}
              rowKey={(record) => record.runId}
              page={1}
              pageSize={Math.max(runs.length, 20)}
              total={runs.length}
              onPageChange={() => undefined}
            />
          )}
        </Card>
      ) : null}

      <Card
        title={tr("死信队列（DLQ）")}
        extra={
          <Button
            size="small"
            disabled={!canRead || deadLettersQuery.isFetching}
            loading={deadLettersQuery.isFetching}
            onClick={() => {
              setDlqExpanded(true);
              if (dlqExpanded) {
                void deadLettersQuery.refetch();
              }
            }}
          >
            {dlqExpanded ? tr("刷新死信队列") : tr("加载死信队列")}</Button>
        }
      >
        {!dlqExpanded ? (
          <Typography.Text type="secondary">
            {tr("死信队列尚未加载，点击“加载死信队列”查看当前区域死信元数据（不回显原始敏感样本）。")}
          </Typography.Text>
        ) : (
          <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
            <Space wrap size={12} align="end">
              <Space orientation="vertical" size={2}>
                <span>{tr("来源 ID")}</span>
                <Input
                  aria-label={tr("死信来源 ID")}
                  value={dlqSourceIdInput}
                  onChange={(event) => setDlqSourceIdInput(event.target.value)}
                  style={{ width: 180 }}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>{tr("重放状态")}</span>
                <Select
                  aria-label={tr("重放状态筛选")}
                  style={{ width: 150 }}
                  value={dlqReplayStateInput}
                  options={[
                    { value: "", label: tr("全部状态") },
                    { value: "PENDING", label: "PENDING" },
                    { value: "REPLAYING", label: "REPLAYING" },
                    { value: "REPLAYED", label: "REPLAYED" },
                    { value: "FAILED", label: "FAILED" },
                  ]}
                  onChange={(value) =>
                    setDlqReplayStateInput(value as "" | DeadLetter["replayState"])
                  }
                />
              </Space>
              <Button onClick={handleDlqSearch}>{tr("查询")}</Button>
              <Button onClick={handleDlqReset}>{tr("重置")}</Button>
            </Space>
            {deadLettersQuery.isPending ? (
              <Typography.Text type="secondary">{tr("正在加载死信队列…")}</Typography.Text>
            ) : deadLettersQuery.error ? (
              <Alert
                type="error"
                showIcon
                title={tr("死信队列加载失败：__p0__", {
                  p0: errorText(deadLettersQuery.error, tr("请稍后重试")),
                })}
              />
            ) : deadLetters.length === 0 ? (
              <Typography.Text type="secondary">{tr("当前区域暂无死信。")}</Typography.Text>
            ) : (
              <DataTable<DeadLetter>
                caption={tr("死信列表")}
                columns={deadLetterColumns}
                rows={deadLetters}
                rowKey={(record) => record.eventId}
                page={dlqPage}
                pageSize={dlqPageSize}
                total={deadLetterTotal}
                onPageChange={(page) => setDlqPage(page)}
                pageSizeOptions={[20, 50, 100]}
                onPageSizeChange={(size) => {
                  setDlqPageSize(size);
                  setDlqPage(1);
                }}
              />
            )}
          </Space>
        )}
      </Card>

      <Modal
        title={tr("新建数据源")}
        open={datasourceModalOpen}
        onCancel={() => setDatasourceModalOpen(false)}
        onOk={submitDatasource}
        okText={tr("创建数据源")}
        confirmLoading={createDatasourceMutation.isPending}
        destroyOnHidden
      >
        <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
          <div>
            <label htmlFor="datasource-name">{tr("数据源名称")}</label>
            <Input
              id="datasource-name"
              value={datasourceForm.name}
              onChange={(event) =>
                setDatasourceForm((current) => ({ ...current, name: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="datasource-protocol">{tr("协议")}</label>
            <Select
              id="datasource-protocol"
              style={{ width: "100%" }}
              value={datasourceForm.protocol}
              options={PROTOCOL_OPTIONS}
              onChange={(value) =>
                setDatasourceForm((current) => ({ ...current, protocol: value }))
              }
            />
          </div>
          <div>
            <label htmlFor="datasource-mode">{tr("采集模式")}</label>
            <Select
              id="datasource-mode"
              style={{ width: "100%" }}
              value={datasourceForm.mode}
              options={MODE_OPTIONS}
              onChange={(value) => setDatasourceForm((current) => ({ ...current, mode: value }))}
            />
          </div>
          <div>
            <label htmlFor="datasource-endpoint">{tr("端点")}</label>
            <Input
              id="datasource-endpoint"
              value={datasourceForm.endpoint}
              placeholder={tr("PULL/HYBRID 必填，例如 https://ingest.example/events")}
              onChange={(event) =>
                setDatasourceForm((current) => ({ ...current, endpoint: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="datasource-source">sourceId</label>
            <Input
              id="datasource-source"
              value={datasourceForm.sourceId}
              onChange={(event) =>
                setDatasourceForm((current) => ({ ...current, sourceId: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="datasource-description">{tr("描述")}</label>
            <Input
              id="datasource-description"
              value={datasourceForm.description}
              onChange={(event) =>
                setDatasourceForm((current) => ({ ...current, description: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="datasource-rate">{tr("限流（req/s）")}</label>
            <Input
              id="datasource-rate"
              value={datasourceForm.ratePerSecond}
              onChange={(event) =>
                setDatasourceForm((current) => ({
                  ...current,
                  ratePerSecond: event.target.value,
                }))
              }
            />
          </div>
          <div>
            <label htmlFor="datasource-burst">{tr("突发容量")}</label>
            <Input
              id="datasource-burst"
              value={datasourceForm.burst}
              onChange={(event) =>
                setDatasourceForm((current) => ({ ...current, burst: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="datasource-inflight">{tr("最大并发")}</label>
            <Input
              id="datasource-inflight"
              value={datasourceForm.maxInFlight}
              onChange={(event) =>
                setDatasourceForm((current) => ({ ...current, maxInFlight: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="datasource-config">{tr("协议配置（JSON 对象）")}</label>
            <Input.TextArea
              id="datasource-config"
              rows={3}
              value={datasourceForm.config}
              onChange={(event) =>
                setDatasourceForm((current) => ({ ...current, config: event.target.value }))
              }
            />
          </div>
          {datasourceError ? <Alert type="error" showIcon title={datasourceError} /> : null}
        </Space>
      </Modal>

      <Modal
        title={tr("新建采集任务")}
        open={taskModalOpen}
        onCancel={() => setTaskModalOpen(false)}
        onOk={submitTask}
        okText={tr("创建采集任务")}
        confirmLoading={createTaskMutation.isPending}
        destroyOnHidden
      >
        <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
          <div>
            <label htmlFor="task-name">{tr("任务名称")}</label>
            <Input
              id="task-name"
              value={taskForm.name}
              onChange={(event) =>
                setTaskForm((current) => ({ ...current, name: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="task-cron">{tr("Cron（分 时 日 月 周）")}</label>
            <Input
              id="task-cron"
              value={taskForm.cron}
              onChange={(event) =>
                setTaskForm((current) => ({ ...current, cron: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="task-timezone">{tr("时区（IANA）")}</label>
            <Input
              id="task-timezone"
              value={taskForm.timezone}
              onChange={(event) =>
                setTaskForm((current) => ({ ...current, timezone: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="task-params">{tr("批量参数（JSON 字符串映射）")}</label>
            <Input.TextArea
              id="task-params"
              rows={3}
              value={taskForm.batchParams}
              onChange={(event) =>
                setTaskForm((current) => ({ ...current, batchParams: event.target.value }))
              }
            />
          </div>
          {taskError ? <Alert type="error" showIcon title={taskError} /> : null}
        </Space>
      </Modal>
    </Space>
  );
}
