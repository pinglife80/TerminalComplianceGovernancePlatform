import { localized, tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Input,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { useState } from "react";
import { Link } from "react-router-dom";
import {
  createReportSubscription,
  exportReport,
  getComplianceReport,
  getRegionReportComparison,
  listReportSubscriptionRuns,
  listReportSubscriptions,
  runReportSubscription,
  updateReportSubscription,
  type ComplianceReportPage,
  type RegionComparison,
  type ReportExportResult,
  type ReportSubscription,
  type ReportSubscriptionRun,
  type RuleReport,
} from "../../shared/api/bffClient";
import {
  PortalApiError,
  PortalForbiddenError,
  PortalTimeoutError,
  PortalUnavailableError,
  PortalValidationError,
  errorMessage,
} from "../../shared/api/errors";
import { AsyncPage, PageLoading } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { InfoNotice } from "../../shared/components/InfoNotice";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime, truncateHash } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const SCHEDULE_OPTIONS = localized([
  { value: "HOURLY", label: "每小时（HOURLY）" },
  { value: "DAILY", label: "每天（DAILY）" },
  { value: "WEEKLY", label: "每周（WEEKLY）" },
]);

const CHANNEL_OPTIONS = localized([
  { value: "LOG", label: "聚合摘要日志（LOG）" },
  { value: "WEBHOOK", label: "Webhook 投递（WEBHOOK）" },
  { value: "EMAIL", label: "聚合摘要邮件（EMAIL）" },
  { value: "IM", label: "即时通讯 Webhook（IM）" },
]);

const SUBSCRIPTION_STATUS_COLORS: Record<string, string> = {
  SUCCEEDED: "success",
  RUNNING: "blue",
  RETRYING: "orange",
  FAILED: "red",
};

function formatRate(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "—";
  }
  return `${(value * 100).toFixed(1)}%`;
}

function reportFailure(error: unknown): { title: string; description: string; auditLink?: string } {
  if (error instanceof PortalForbiddenError) {
    return {
      title: tr("无权限或越域（403）"),
      description: tr("__p0__。报表仅允许当前租户/区域范围访问，控制面已写入 DENY 审计。", { p0: error.message }),
      auditLink: "/audit?action=access",
    };
  }
  if (error instanceof PortalValidationError) {
    return { title: tr("请求参数校验失败（422）"), description: error.message };
  }
  if (error instanceof PortalTimeoutError) {
    return {
      title: tr("区域报表聚合超时（504）"),
      description: tr("可重试或缩小时间范围；报表聚合在区域只读事务内执行。"),
    };
  }
  if (error instanceof PortalUnavailableError) {
    return {
      title: tr("区域报表依赖不可用（503）"),
      description: tr("__p0__；不会返回跨区域明细。", { p0: error.message }),
    };
  }
  if (error instanceof PortalApiError && error.status === 404) {
    return { title: tr("资源不存在（404）"), description: error.message };
  }
  return { title: tr("报表与订阅操作失败"), description: errorMessage(error, tr("请稍后重试。")) };
}

export default function ReportsPage() {
  const { tenant, region, regions, role, can } = usePortal();
  const queryClient = useQueryClient();
  const canRead = can("report:read");
  const canWrite = can("report:write");
  const canExport = can("report:export");
  const scope = `${tenant.id}:${region.id}:${role.id}`;
  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const [fromInput, setFromInput] = useState("");
  const [toInput, setToInput] = useState("");
  const [timezoneInput, setTimezoneInput] = useState("Asia/Shanghai");
  const [ruleIdInput, setRuleIdInput] = useState("");
  const [reportPageSize, setReportPageSize] = useState(20);
  const [reportState, setReportState] = useState<{
    scope: string;
    data: ComplianceReportPage;
  } | null>(null);
  const report = reportState?.scope === scope ? reportState.data : null;

  const [comparisonState, setComparisonState] = useState<{
    scope: string;
    data: RegionComparison;
  } | null>(null);
  const comparison = comparisonState?.scope === scope ? comparisonState.data : null;

  const [approvalId, setApprovalId] = useState("");
  const [purpose, setPurpose] = useState("");
  const [exportState, setExportState] = useState<{
    scope: string;
    data: ReportExportResult;
  } | null>(null);
  const exported = exportState?.scope === scope ? exportState.data : null;

  const [subPage, setSubPage] = useState(1);
  const [runsPage, setRunsPage] = useState(1);
  const [selectedSubscription, setSelectedSubscription] = useState<{
    scope: string;
    subscriptionId: string;
    name: string;
  } | null>(null);
  const activeSubscription =
    selectedSubscription?.scope === scope ? selectedSubscription : null;

  const [editingId, setEditingId] = useState<string | null>(null);
  const [subName, setSubName] = useState("");
  const [subSchedule, setSubSchedule] = useState("DAILY");
  const [subTimezone, setSubTimezone] = useState("Asia/Shanghai");
  const [subRuleId, setSubRuleId] = useState("");
  const [subChannel, setSubChannel] = useState("LOG");
  const [subTarget, setSubTarget] = useState("");
  const [subEnabled, setSubEnabled] = useState(true);
  const [notice, setNotice] = useState<string | null>(null);

  const reportMutation = useMutation({
    mutationFn: (input: {
      page: number;
      pageSize: number;
      from: string;
      to: string;
      timezone: string;
      ruleId: string;
    }) =>
      getComplianceReport({
        ...context,
        from: input.from,
        to: input.to,
        timezone: input.timezone,
        ruleId: input.ruleId,
        page: input.page,
        pageSize: input.pageSize,
      }),
    onSuccess: (data) => {
      setReportState({ scope, data });
      setNotice(
        tr("报表已生成：规则维度 __p0__ 条，合规率 __p1__，覆盖率 __p2__。", { p0: data.total, p1: formatRate(data.summary.complianceRate), p2: formatRate(data.summary.coverageRate) }),
      );
    },
  });

  const comparisonMutation = useMutation({
    mutationFn: () =>
      getRegionReportComparison({
        ...context,
        from: fromInput,
        to: toInput,
        timezone: timezoneInput,
      }),
    onSuccess: (data) => {
      setComparisonState({ scope, data });
    },
  });

  const exportMutation = useMutation({
    mutationFn: () =>
      exportReport({
        ...context,
        approvalId,
        purpose,
        from: fromInput,
        to: toInput,
        timezone: timezoneInput,
        ruleId: ruleIdInput,
      }),
    onSuccess: (outcome) => {
      setExportState({ scope, data: outcome.data });
      setNotice(tr("报表已导出：exportId __p0__，审批编号 __p1__。", { p0: outcome.data.exportId, p1: outcome.data.approvalId }));
    },
  });

  const subscriptionsQuery = useQuery({
    queryKey: ["report-subscriptions", tenant.id, region.id, role.id, subPage],
    queryFn: () => listReportSubscriptions({ ...context, page: subPage, pageSize: 10 }),
    enabled: canRead,
  });

  const runsQuery = useQuery({
    queryKey: [
      "report-subscription-runs",
      tenant.id,
      region.id,
      role.id,
      activeSubscription?.subscriptionId,
      runsPage,
    ],
    queryFn: () =>
      listReportSubscriptionRuns({
        ...context,
        subscriptionId: activeSubscription?.subscriptionId ?? "",
        page: runsPage,
        pageSize: 10,
      }),
    enabled: canRead && Boolean(activeSubscription),
  });

  const invalidateSubscriptions = () => {
    void queryClient.invalidateQueries({ queryKey: ["report-subscriptions"] });
    void queryClient.invalidateQueries({ queryKey: ["report-subscription-runs"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
  };

  const createMutation = useMutation({
    mutationFn: () =>
      createReportSubscription({
        ...context,
        subscription: {
          name: subName,
          schedule: subSchedule as "HOURLY" | "DAILY" | "WEEKLY",
          timezone: subTimezone,
          ruleId: subRuleId,
          channel: subChannel as "LOG" | "WEBHOOK" | "EMAIL" | "IM",
          target: subTarget,
          enabled: subEnabled,
        },
      }),
    onSuccess: (outcome) => {
      setNotice(
        tr("已创建订阅「__p0__」：周期 __p1__，时区 __p2__，下次投递 __p3__。", { p0: outcome.data.name, p1: outcome.data.schedule, p2: outcome.data.timezone, p3: outcome.data.nextRunAt ? formatDateTime(outcome.data.nextRunAt) : tr("已停用") }),
      );
      message.success(tr("报表订阅已创建"));
      resetSubscriptionForm();
      setSubPage(1);
      invalidateSubscriptions();
    },
    onError: (error) => message.error(reportFailure(error).description),
  });

  const updateMutation = useMutation({
    mutationFn: (input: {
      subscriptionId: string;
      name: string;
      schedule: string;
      timezone: string;
      ruleId?: string;
      channel: string;
      target?: string;
      enabled: boolean;
    }) =>
      updateReportSubscription({
        ...context,
        subscriptionId: input.subscriptionId,
        subscription: {
          name: input.name,
          schedule: input.schedule as "HOURLY" | "DAILY" | "WEEKLY",
          timezone: input.timezone,
          ruleId: input.ruleId,
          channel: input.channel as "LOG" | "WEBHOOK" | "EMAIL" | "IM",
          target: input.target,
          enabled: input.enabled,
        },
      }),
    onSuccess: (outcome) => {
      setNotice(tr("订阅「__p0__」已更新（版本 v__p1__）。", { p0: outcome.data.name, p1: outcome.data.version }));
      message.success(tr("报表订阅已更新"));
      resetSubscriptionForm();
      invalidateSubscriptions();
    },
    onError: (error) => message.error(reportFailure(error).description),
  });

  const runMutation = useMutation({
    mutationFn: (subscriptionId: string) =>
      runReportSubscription({ ...context, subscriptionId }),
    onSuccess: (outcome) => {
      const run = outcome.data;
      const failed = run.status === "FAILED";
      setNotice(
        failed
          ? tr("投递失败（尝试 __p0__/__p1__）：__p2__；已触发告警并写入审计。", { p0: run.attempt, p1: run.maxAttempts, p2: run.lastError ?? tr("未知错误") })
          : run.status === "RETRYING"
            ? tr("投递失败，已进入重试（第 __p0__ 次尝试）：__p1__；下次重试 __p2__。", { p0: run.attempt, p1: run.lastError ?? tr("未知错误"), p2: run.nextAttemptAt ? formatDateTime(run.nextAttemptAt) : "—" })
            : tr("投递成功（尝试 __p0__/__p1__）：合规率 __p2__，覆盖率 __p3__。", { p0: run.attempt, p1: run.maxAttempts, p2: formatRate(run.summary?.complianceRate), p3: formatRate(run.summary?.coverageRate) }),
      );
      if (failed) {
        message.error(tr("投递失败，已耗尽重试并告警"));
      } else if (run.status === "RETRYING") {
        message.warning(tr("投递失败，已进入重试队列"));
      } else {
        message.success(tr("报表订阅投递成功"));
      }
      setSelectedSubscription({
        scope,
        subscriptionId: run.subscriptionId,
        name: run.subscriptionId,
      });
      setRunsPage(1);
      invalidateSubscriptions();
    },
    onError: (error) => message.error(reportFailure(error).description),
  });

  const resetSubscriptionForm = () => {
    setEditingId(null);
    setSubName("");
    setSubSchedule("DAILY");
    setSubTimezone("Asia/Shanghai");
    setSubRuleId("");
    setSubChannel("LOG");
    setSubTarget("");
    setSubEnabled(true);
  };

  const startEdit = (subscription: ReportSubscription) => {
    setEditingId(subscription.subscriptionId);
    setSubName(subscription.name);
    setSubSchedule(subscription.schedule);
    setSubTimezone(subscription.timezone);
    setSubRuleId(subscription.ruleId ?? "");
    setSubChannel(subscription.channel);
    setSubTarget(subscription.target ?? "");
    setSubEnabled(subscription.enabled);
  };

  const submitSubscription = () => {
    if (editingId) {
      updateMutation.mutate({
        subscriptionId: editingId,
        name: subName,
        schedule: subSchedule,
        timezone: subTimezone,
        ruleId: subRuleId,
        channel: subChannel,
        target: subTarget,
        enabled: subEnabled,
      });
      return;
    }
    createMutation.mutate();
  };

  const toggleSubscription = (subscription: ReportSubscription) => {
    updateMutation.mutate({
      subscriptionId: subscription.subscriptionId,
      name: subscription.name,
      schedule: subscription.schedule,
      timezone: subscription.timezone,
      ruleId: subscription.ruleId ?? undefined,
      channel: subscription.channel,
      target: subscription.target ?? undefined,
      enabled: !subscription.enabled,
    });
  };

  const loadReport = (page: number) => {
    reportMutation.mutate({
      page,
      pageSize: reportPageSize,
      from: fromInput,
      to: toInput,
      timezone: timezoneInput,
      ruleId: ruleIdInput,
    });
  };

  const regionName = (id: string) => regions.find((item) => item.id === id)?.name ?? id;
  const reportError =
    reportMutation.error ?? comparisonMutation.error ?? exportMutation.error;
  const failure = reportError ? reportFailure(reportError) : null;

  const ruleColumns: DataTableColumn<RuleReport>[] = [
    {
      key: "ruleId",
      title: tr("规则 ID"),
      width: 150,
      render: (record) => <Typography.Text code>{record.ruleId}</Typography.Text>,
    },
    {
      key: "ruleVersion",
      title: tr("版本"),
      width: 80,
      render: (record) => record.ruleVersion,
    },
    {
      key: "total",
      title: tr("检测数"),
      width: 90,
      render: (record) => record.total,
    },
    {
      key: "pass",
      title: "PASS",
      width: 80,
      render: (record) => record.pass,
    },
    {
      key: "fail",
      title: "FAIL",
      width: 80,
      render: (record) => record.fail,
    },
    {
      key: "unknown",
      title: "UNKNOWN",
      width: 100,
      render: (record) => record.unknown,
    },
    {
      key: "complianceRate",
      title: tr("合规率"),
      width: 100,
      render: (record) => formatRate(record.complianceRate),
    },
    {
      key: "actionTotal",
      title: tr("处置数"),
      width: 90,
      render: (record) => record.actionTotal,
    },
    {
      key: "effective",
      title: "EFFECTIVE",
      width: 110,
      render: (record) => record.effective,
    },
    {
      key: "rolledBack",
      title: "ROLLED_BACK",
      width: 120,
      render: (record) => record.rolledBack,
    },
    {
      key: "enforcementRate",
      title: tr("处置率"),
      width: 100,
      render: (record) => formatRate(record.enforcementRate),
    },
    {
      key: "falsePositiveRate",
      title: tr("误报率"),
      width: 100,
      render: (record) => formatRate(record.falsePositiveRate),
    },
  ];

  const comparisonColumns: DataTableColumn<RegionComparison["regions"][number]>[] = [
    {
      key: "region",
      title: tr("区域"),
      width: 160,
      render: (record) =>
        record.regionId === region.id ? tr("__p0__（当前）", { p0: regionName(record.regionId) }) : regionName(record.regionId),
    },
    {
      key: "complianceRate",
      title: tr("合规率"),
      width: 100,
      render: (record) => formatRate(record.summary.complianceRate),
    },
    {
      key: "coverageRate",
      title: tr("覆盖率"),
      width: 100,
      render: (record) => formatRate(record.summary.coverageRate),
    },
    {
      key: "enforcementRate",
      title: tr("处置率"),
      width: 100,
      render: (record) => formatRate(record.summary.enforcementRate),
    },
    {
      key: "falsePositiveRate",
      title: tr("误报率"),
      width: 100,
      render: (record) => formatRate(record.summary.falsePositiveRate),
    },
    {
      key: "capturedAt",
      title: tr("快照时间"),
      width: 190,
      render: (record) => formatDateTime(record.capturedAt),
    },
  ];

  const subscriptionColumns: DataTableColumn<ReportSubscription>[] = [
    {
      key: "name",
      title: tr("订阅名称"),
      width: 160,
      render: (record) => (
        <Space orientation="vertical" size={0}>
          <Typography.Text strong>{record.name}</Typography.Text>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {record.subscriptionId}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "schedule",
      title: tr("周期 / 时区"),
      width: 150,
      render: (record) => `${record.schedule} / ${record.timezone}`,
    },
    {
      key: "channel",
      title: tr("通道 / 规则"),
      width: 170,
      render: (record) => (
        <Space orientation="vertical" size={0}>
          <span>{record.channel}</span>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {record.ruleId ? tr("规则 __p0__", { p0: record.ruleId }) : tr("全部规则")}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "enabled",
      title: tr("状态"),
      width: 110,
      render: (record) => (
        <Tag color={record.enabled ? "success" : "default"}>{record.enabled ? tr("启用") : tr("停用")}</Tag>
      ),
    },
    {
      key: "next",
      title: tr("下次投递"),
      width: 190,
      render: (record) => (record.nextRunAt ? formatDateTime(record.nextRunAt) : "—"),
    },
    {
      key: "last",
      title: tr("最近投递"),
      width: 190,
      render: (record) => (
        <Space orientation="vertical" size={0}>
          <span>{record.lastRunAt ? formatDateTime(record.lastRunAt) : "—"}</span>
          {record.lastRunStatus ? (
            <Tag color={SUBSCRIPTION_STATUS_COLORS[record.lastRunStatus] ?? "default"}>
              {record.lastRunStatus}
            </Tag>
          ) : null}
        </Space>
      ),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 260,
      render: (record) => (
        <Space wrap>
          <Button
            size="small"
            disabled={!canWrite}
            loading={runMutation.isPending && runMutation.variables === record.subscriptionId}
            onClick={() => runMutation.mutate(record.subscriptionId)}
          >
            {tr("立即投递")}</Button>
          <Button
            size="small"
            disabled={!canWrite}
            onClick={() => toggleSubscription(record)}
          >
            {record.enabled ? tr("停用") : tr("启用")}
          </Button>
          <Button size="small" disabled={!canWrite} onClick={() => startEdit(record)}>
            {tr("编辑")}</Button>
          <Button
            size="small"
            onClick={() => {
              setSelectedSubscription({
                scope,
                subscriptionId: record.subscriptionId,
                name: record.name,
              });
              setRunsPage(1);
            }}
          >
            {tr("运行记录")}</Button>
        </Space>
      ),
    },
  ];

  const runColumns: DataTableColumn<ReportSubscriptionRun>[] = [
    {
      key: "status",
      title: tr("状态"),
      width: 120,
      render: (record) => (
        <Tag color={SUBSCRIPTION_STATUS_COLORS[record.status] ?? "default"}>{record.status}</Tag>
      ),
    },
    {
      key: "trigger",
      title: tr("触发方式"),
      width: 100,
      render: (record) => record.trigger,
    },
    {
      key: "attempt",
      title: tr("尝试次数"),
      width: 100,
      render: (record) => `${record.attempt} / ${record.maxAttempts}`,
    },
    {
      key: "createdAt",
      title: tr("创建时间"),
      width: 190,
      render: (record) => formatDateTime(record.createdAt),
    },
    {
      key: "nextAttemptAt",
      title: tr("下次重试"),
      width: 190,
      render: (record) => (record.nextAttemptAt ? formatDateTime(record.nextAttemptAt) : "—"),
    },
    {
      key: "lastError",
      title: tr("失败摘要（脱敏）"),
      width: 240,
      render: (record) => record.lastError ?? "—",
    },
    {
      key: "summary",
      title: tr("合规率 / 覆盖率"),
      width: 160,
      render: (record) =>
        record.summary
          ? `${formatRate(record.summary.complianceRate)} / ${formatRate(record.summary.coverageRate)}`
          : "—",
    },
  ];

  const subscriptions = subscriptionsQuery.data?.items ?? [];
  const runs = runsQuery.data?.items ?? [];

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.reports"
        description={tr("按租户/区域/规则维度出具合规率、覆盖率、处置率与误报率，支持同租户区域对比聚合与定时订阅投递。当前数据范围：__p0__ / __p1__。", { p0: tenant.name, p1: region.name })}
        extra={
          <Button
            type="primary"
            disabled={!canRead}
            loading={reportMutation.isPending}
            onClick={() => loadReport(1)}
          >
            {tr("查询报表")}</Button>
        }
      />

      <InfoNotice title={tr("报表口径与边界")}>
        <Space orientation="vertical" size={2}>
          <span>
            {tr("报表仅返回聚合指标与规则维度，不包含设备、IP、MAC、主机名等明细；误报率为独立误报标记口径 （被标记为误报的 FAIL 结果数 / FAIL 结果总数）。查询、导出与订阅投递均写入控制面审计；区域聚合在只读事务内按 RLS 执行。")}</span>
          <Link to="/audit?action=report.compliance.query">{tr("查看报表查询审计")}</Link>
        </Space>
      </InfoNotice>

      {!canRead ? (
        <Alert
          type="warning"
          showIcon
          title={tr("当前角色无报表读取权限")}
          description={tr("查询报表需要 report:read 权限。")}
        />
      ) : null}

      {failure ? (
        <Alert
          type="error"
          showIcon
          title={failure.title}
          description={
            <Space orientation="vertical" size={2}>
              <span>{failure.description}</span>
              {failure.auditLink ? (
                <Link to={failure.auditLink}>{tr("查看访问拒绝审计")}</Link>
              ) : null}
            </Space>
          }
        />
      ) : null}

      {notice ? (
        <Alert
          type="success"
          showIcon
          closable
          title={tr("最近一次报表操作")}
          description={notice}
          onClose={() => setNotice(null)}
        />
      ) : null}

      <Card size="small" title={tr("查询条件")}>
        <Space wrap size={12}>
          <Space orientation="vertical" size={2}>
            <span>{tr("起始时间（RFC3339，可选）")}</span>
            <Input
              aria-label={tr("报表起始时间")}
              value={fromInput}
              onChange={(event) => setFromInput(event.target.value)}
              placeholder="2026-12-23T00:00:00Z"
              style={{ width: 220 }}
            />
          </Space>
          <Space orientation="vertical" size={2}>
            <span>{tr("结束时间（RFC3339，可选）")}</span>
            <Input
              aria-label={tr("报表结束时间")}
              value={toInput}
              onChange={(event) => setToInput(event.target.value)}
              placeholder="2026-12-24T00:00:00Z"
              style={{ width: 220 }}
            />
          </Space>
          <Space orientation="vertical" size={2}>
            <span>{tr("展示时区（IANA）")}</span>
            <Input
              aria-label={tr("报表时区")}
              value={timezoneInput}
              onChange={(event) => setTimezoneInput(event.target.value)}
              placeholder="Asia/Shanghai"
              style={{ width: 170 }}
              maxLength={64}
            />
          </Space>
          <Space orientation="vertical" size={2}>
            <span>{tr("规则 ID（可选）")}</span>
            <Input
              aria-label={tr("报表规则 ID")}
              value={ruleIdInput}
              onChange={(event) => setRuleIdInput(event.target.value)}
              placeholder={tr("例如 R-USB-001")}
              style={{ width: 180 }}
              maxLength={128}
            />
          </Space>
          <Space orientation="vertical" size={2}>
            <span>{tr("每页规则行数")}</span>
            <FilterSelect
              ariaLabel={tr("每页规则行数")}
              placeholder="20"
              value={String(reportPageSize)}
              options={[
                { value: "10", label: "10" },
                { value: "20", label: "20" },
                { value: "50", label: "50" },
              ]}
              onChange={(value) => setReportPageSize(Number(value ?? "20"))}
              width={110}
            />
          </Space>
          <Space orientation="vertical" size={2}>
            <span>&nbsp;</span>
            <Button
              type="primary"
              disabled={!canRead}
              loading={reportMutation.isPending}
              onClick={() => loadReport(1)}
            >
              {tr("查询报表")}</Button>
          </Space>
        </Space>
      </Card>

      {report ? (
        <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
          <Alert
            type="success"
            showIcon
            title={tr("仅返回聚合指标")}
            description={tr("租户 __p0__ / 区域 __p1__；时区 __p2__；本地时间窗口 __p3__ 至 __p4__；生成时间 __p5__。", { p0: report.tenantId, p1: regionName(report.regionId), p2: report.timezone, p3: report.fromLocal, p4: report.toLocal, p5: formatDateTime(report.generatedAt) })}
          />
          <Card size="small" title={tr("汇总指标")}>
            <Descriptions size="small" column={{ xs: 1, sm: 2, md: 4 }} bordered>
              <Descriptions.Item label={tr("合规率")}>
                {formatRate(report.summary.complianceRate)}
              </Descriptions.Item>
              <Descriptions.Item label={tr("覆盖率")}>
                {formatRate(report.summary.coverageRate)}
              </Descriptions.Item>
              <Descriptions.Item label={tr("处置率")}>
                {formatRate(report.summary.enforcementRate)}
              </Descriptions.Item>
              <Descriptions.Item label={tr("误报率")}>
                {formatRate(report.summary.falsePositiveRate)}
              </Descriptions.Item>
              <Descriptions.Item label={tr("设备总数")}>
                {report.summary.totalDevices}
              </Descriptions.Item>
              <Descriptions.Item label={tr("已评估设备")}>
                {report.summary.evaluatedDevices}
              </Descriptions.Item>
              <Descriptions.Item label={tr("检测结果总数")}>
                {report.summary.complianceTotal}（PASS {report.summary.pass} / FAIL {report.summary.fail} / UNKNOWN{" "}
                {report.summary.unknown}）
              </Descriptions.Item>
              <Descriptions.Item label={tr("处置总数")}>
                {report.summary.actionTotal}（EFFECTIVE {report.summary.effective} / FAILED{" "}
                {report.summary.failed} / ROLLED_BACK {report.summary.rolledBack}）
              </Descriptions.Item>
              <Descriptions.Item label={tr("告警总数")}>
                {report.summary.alertTotal}{tr("（未关闭 ")}{report.summary.alertOpen}{tr(" / 已解决")}{" "}
                {report.summary.alertResolved}{tr(" / 已关闭 ")}{report.summary.alertClosed}）
              </Descriptions.Item>
              <Descriptions.Item label={tr("窗口（UTC）")}>
                {formatDateTime(report.from)} — {formatDateTime(report.to)}
              </Descriptions.Item>
            </Descriptions>
            <Space orientation="vertical" size={2} style={{ marginTop: 12 }}>
              {Object.entries(report.metricDefinitions).map(([key, definition]) => (
                <Typography.Text key={key} type="secondary">
                  {tr("口径 ")}{key}：{definition}
                </Typography.Text>
              ))}
            </Space>
          </Card>
          <Card size="small" title={tr("规则维度（共 __p0__ 条）", { p0: report.total })}>
            <DataTable<RuleReport>
              caption={tr("合规报表规则维度")}
              columns={ruleColumns}
              rows={report.byRule}
              rowKey={(record) => `${record.ruleId}:${record.ruleVersion}`}
              page={report.page}
              pageSize={report.pageSize}
              total={report.total}
              onPageChange={(page) => loadReport(page)}
            />
          </Card>
        </Space>
      ) : (
        <Card size="small">
          <Typography.Text type="secondary">
            {tr("选择时间范围、时区与规则过滤条件后点击“查询报表”。返回结果仅包含聚合指标与规则维度统计，不包含任何设备明细。")}</Typography.Text>
        </Card>
      )}

      <Card
        size="small"
        title={tr("区域对比（同租户聚合快照）")}
        extra={
          <Button
            disabled={!canRead}
            loading={comparisonMutation.isPending}
            onClick={() => comparisonMutation.mutate()}
          >
            {tr("刷新区域对比")}</Button>
        }
      >
        <Space orientation="vertical" size="small" style={{ width: "100%" }}>
          <Typography.Text type="secondary">
            {tr("对比数据来自同租户各区域的聚合快照，仅含指标不含明细；非 ADMIN 仅可见当前会话区域，ADMIN 可见同租户其他区域聚合快照。")}</Typography.Text>
          {comparison ? (
            <>
              <Typography.Text>
                {tr("对比范围：")}{comparison.scope === "TENANT" ? tr("同租户全区域聚合") : tr("当前会话区域")}（
                {comparison.regions.length}{tr(" 个区域），生成时间 ")}{formatDateTime(comparison.generatedAt)}
              </Typography.Text>
              <DataTable<RegionComparison["regions"][number]>
                caption={tr("区域对比聚合")}
                columns={comparisonColumns}
                rows={comparison.regions}
                rowKey={(record) => record.regionId}
                page={1}
                pageSize={Math.max(comparison.regions.length, 10)}
                total={comparison.regions.length}
                onPageChange={() => undefined}
              />
            </>
          ) : (
            <Typography.Text type="secondary">{tr("尚未加载区域对比，点击“刷新区域对比”获取聚合快照。")}</Typography.Text>
          )}
        </Space>
      </Card>

      <Card
        size="small"
        title={tr("报表导出（审批、用途、水印与签名）")}
      >
        <Space orientation="vertical" size="small" style={{ width: "100%" }}>
          {!canExport ? (
            <Alert
              type="warning"
              showIcon
              title={tr("当前角色无报表导出权限")}
              description={tr("报表导出需要 report:export 权限（对应 AUDITOR 或 ADMIN 角色）。")}
            />
          ) : null}
          <Space wrap size={12}>
            <Space orientation="vertical" size={2}>
              <span>{tr("审批编号")}</span>
              <Input
                aria-label={tr("导出审批编号")}
                value={approvalId}
                onChange={(event) => setApprovalId(event.target.value)}
                placeholder={tr("例如 CHG-2026-010")}
                style={{ width: 200 }}
                maxLength={128}
                disabled={!canExport}
              />
            </Space>
            <Space orientation="vertical" size={2}>
              <span>{tr("导出用途")}</span>
              <Input
                aria-label={tr("导出用途")}
                value={purpose}
                onChange={(event) => setPurpose(event.target.value)}
                placeholder={tr("例如 监管核查导出")}
                style={{ width: 260 }}
                maxLength={200}
                disabled={!canExport}
              />
            </Space>
            <Space orientation="vertical" size={2}>
              <span>&nbsp;</span>
              <Button
                disabled={!canExport}
                loading={exportMutation.isPending}
                onClick={() => exportMutation.mutate()}
              >
                {tr("导出报表")}</Button>
            </Space>
          </Space>
          {exported ? (
            <Alert
              type="success"
              showIcon
              title={tr("报表导出成功")}
              description={
                <Space orientation="vertical" size={2}>
                  <span>
                    exportId：{exported.exportId}{tr("；审批编号：")}{exported.approvalId}{tr("；用途：")}{exported.purpose}{tr("；导出人：")}{exported.exportedBy}
                  </span>
                  <span>{tr("水印：")}{exported.watermark}</span>
                  <span>
                    {exported.signatureAlgorithm}{tr(" 签名：")}{" "}
                    <Typography.Text code title={exported.signature}>
                      {truncateHash(exported.signature)}
                    </Typography.Text>
                  </span>
                </Space>
              }
            />
          ) : null}
        </Space>
      </Card>

      <Card size="small" title={tr("报表订阅与定时投递")}>
        <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
          {!canWrite ? (
            <Alert
              type="warning"
              showIcon
              title={tr("当前角色只读")}
              description={tr("创建/编辑订阅、启停与手动投递需要 report:write 权限（对应 OPERATOR 或 ADMIN 角色）。")}
            />
          ) : null}

          <Card size="small" type="inner" title={editingId ? tr("编辑订阅") : tr("新建订阅")}>
            <Space wrap size={12}>
              <Space orientation="vertical" size={2}>
                <span>{tr("订阅名称")}</span>
                <Input
                  aria-label={tr("订阅名称")}
                  value={subName}
                  onChange={(event) => setSubName(event.target.value)}
                  placeholder={tr("例如 每日合规日报")}
                  style={{ width: 200 }}
                  maxLength={128}
                  disabled={!canWrite}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>{tr("调度周期")}</span>
                <FilterSelect
                  ariaLabel={tr("调度周期")}
                  placeholder={tr("选择周期")}
                  value={subSchedule}
                  options={SCHEDULE_OPTIONS}
                  onChange={(value) => setSubSchedule(value ?? "DAILY")}
                  width={180}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>{tr("时区（IANA）")}</span>
                <Input
                  aria-label={tr("订阅时区")}
                  value={subTimezone}
                  onChange={(event) => setSubTimezone(event.target.value)}
                  placeholder="Asia/Shanghai"
                  style={{ width: 170 }}
                  maxLength={64}
                  disabled={!canWrite}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>{tr("规则 ID（可选）")}</span>
                <Input
                  aria-label={tr("订阅规则 ID")}
                  value={subRuleId}
                  onChange={(event) => setSubRuleId(event.target.value)}
                  placeholder={tr("不填则覆盖全部规则")}
                  style={{ width: 190 }}
                  maxLength={128}
                  disabled={!canWrite}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>{tr("投递通道")}</span>
                <FilterSelect
                  ariaLabel={tr("投递通道")}
                  placeholder={tr("选择通道")}
                  value={subChannel}
                  options={CHANNEL_OPTIONS}
                  onChange={(value) => setSubChannel(value ?? "LOG")}
                  width={220}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>
                  {subChannel === "EMAIL"
                    ? tr("邮箱收件人（EMAIL 必填，逗号分隔）")
                    : subChannel === "IM"
                      ? tr("IM 地址（IM 必填）")
                      : tr("Webhook 地址（WEBHOOK 必填）")}
                </span>
                <Input
                  aria-label={
                    subChannel === "EMAIL"
                      ? tr("邮箱收件人")
                      : subChannel === "IM"
                        ? tr("IM 地址")
                        : tr("Webhook 地址")
                  }
                  value={subTarget}
                  onChange={(event) => setSubTarget(event.target.value)}
                  placeholder={
                    subChannel === "EMAIL"
                      ? "ops@example.internal, audit@example.internal"
                      : subChannel === "IM"
                        ? "https://im.internal/hook"
                        : "https://example.internal/reports"
                  }
                  style={{ width: 280 }}
                  maxLength={512}
                  disabled={!canWrite || subChannel === "LOG"}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>{tr("启用状态")}</span>
                <label style={{ display: "inline-flex", gap: 6, alignItems: "center" }}>
                  <input
                    type="checkbox"
                    aria-label={tr("启用订阅")}
                    checked={subEnabled}
                    onChange={(event) => setSubEnabled(event.target.checked)}
                    disabled={!canWrite}
                  />
                  <span>{subEnabled ? tr("启用") : tr("停用")}</span>
                </label>
              </Space>
            </Space>
            <Space style={{ marginTop: 12 }} wrap>
              <Button
                type="primary"
                disabled={!canWrite}
                loading={createMutation.isPending || updateMutation.isPending}
                onClick={submitSubscription}
              >
                {editingId ? tr("保存修改") : tr("创建订阅")}
              </Button>
              {editingId ? (
                <Button onClick={resetSubscriptionForm}>{tr("取消编辑")}</Button>
              ) : null}
            </Space>
          </Card>

          <AsyncPage
            loading={subscriptionsQuery.isLoading}
            error={subscriptionsQuery.error}
            forbidden={!canRead || subscriptionsQuery.error instanceof PortalForbiddenError}
            forbiddenTitle={tr("无权限访问报表订阅")}
            loadingLabel={tr("正在加载报表订阅…")}
            empty={!subscriptionsQuery.isLoading && subscriptions.length === 0}
            emptyTitle={tr("当前数据范围暂无报表订阅")}
            emptyDescription={tr("点击上方“创建订阅”配置定时投递聚合报表。")}
            partial={Boolean((subscriptionsQuery.data as { partial?: boolean } | undefined)?.partial)}
            failedRegions={((subscriptionsQuery.data as { failedRegions?: string[] } | undefined)?.failedRegions) ?? []}
            onRetry={() => void subscriptionsQuery.refetch()}
          >
            <DataTable<ReportSubscription>
              caption={tr("报表订阅列表")}
              columns={subscriptionColumns}
              rows={subscriptions}
              rowKey={(record) => record.subscriptionId}
              page={subscriptionsQuery.data?.page ?? subPage}
              pageSize={subscriptionsQuery.data?.pageSize ?? 10}
              total={subscriptionsQuery.data?.total ?? 0}
              onPageChange={(page) => setSubPage(page)}
            />
          </AsyncPage>

          {activeSubscription ? (
            <Card
              size="small"
              type="inner"
              title={tr("投递运行记录：__p0__（含重试与脱敏失败摘要）", { p0: activeSubscription.name })}
              extra={
                <Space>
                  <Button
                    size="small"
                    loading={runsQuery.isFetching}
                    onClick={() => void runsQuery.refetch()}
                  >
                    {tr("刷新运行记录")}</Button>
                </Space>
              }
            >
              {runsQuery.isLoading ? (
                <PageLoading label={tr("正在加载投递运行记录…")} />
              ) : runsQuery.error ? (
                <Alert
                  type="error"
                  showIcon
                  title={tr("投递运行记录加载失败")}
                  description={reportFailure(runsQuery.error).description}
                />
              ) : (
                <DataTable<ReportSubscriptionRun>
                  caption={tr("报表订阅投递运行记录")}
                  columns={runColumns}
                  rows={runs}
                  rowKey={(record) => record.runId}
                  page={runsQuery.data?.page ?? runsPage}
                  pageSize={runsQuery.data?.pageSize ?? 10}
                  total={runsQuery.data?.total ?? 0}
                  onPageChange={(page) => setRunsPage(page)}
                />
              )}
            </Card>
          ) : null}
        </Space>
      </Card>
    </Space>
  );
}
