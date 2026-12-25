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
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime, truncateHash } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const SCHEDULE_OPTIONS = [
  { value: "HOURLY", label: "每小时（HOURLY）" },
  { value: "DAILY", label: "每天（DAILY）" },
  { value: "WEEKLY", label: "每周（WEEKLY）" },
];

const CHANNEL_OPTIONS = [
  { value: "LOG", label: "聚合摘要日志（LOG）" },
  { value: "WEBHOOK", label: "Webhook 投递（WEBHOOK）" },
  { value: "EMAIL", label: "聚合摘要邮件（EMAIL）" },
  { value: "IM", label: "即时通讯 Webhook（IM）" },
];

const SUBSCRIPTION_STATUS_COLORS: Record<string, string> = {
  SUCCEEDED: "green",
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
      title: "无权限或越域（403）",
      description: `${error.message}。报表仅允许当前租户/区域范围访问，控制面已写入 DENY 审计。`,
      auditLink: "/audit?action=access",
    };
  }
  if (error instanceof PortalValidationError) {
    return { title: "请求参数校验失败（422）", description: error.message };
  }
  if (error instanceof PortalTimeoutError) {
    return {
      title: "区域报表聚合超时（504）",
      description: "可重试或缩小时间范围；报表聚合在区域只读事务内执行。",
    };
  }
  if (error instanceof PortalUnavailableError) {
    return {
      title: "区域报表依赖不可用（503）",
      description: `${error.message}；不会返回跨区域明细。`,
    };
  }
  if (error instanceof PortalApiError && error.status === 404) {
    return { title: "资源不存在（404）", description: error.message };
  }
  return { title: "报表与订阅操作失败", description: errorMessage(error, "请稍后重试。") };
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
        `报表已生成：规则维度 ${data.total} 条，合规率 ${formatRate(data.summary.complianceRate)}，覆盖率 ${formatRate(data.summary.coverageRate)}。`,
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
      setNotice(`报表已导出：exportId ${outcome.data.exportId}，审批编号 ${outcome.data.approvalId}。`);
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
        `已创建订阅「${outcome.data.name}」：周期 ${outcome.data.schedule}，时区 ${outcome.data.timezone}，下次投递 ${outcome.data.nextRunAt ? formatDateTime(outcome.data.nextRunAt) : "已停用"}。`,
      );
      message.success("报表订阅已创建");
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
      setNotice(`订阅「${outcome.data.name}」已更新（版本 v${outcome.data.version}）。`);
      message.success("报表订阅已更新");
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
          ? `投递失败（尝试 ${run.attempt}/${run.maxAttempts}）：${run.lastError ?? "未知错误"}；已触发告警并写入审计。`
          : run.status === "RETRYING"
            ? `投递失败，已进入重试（第 ${run.attempt} 次尝试）：${run.lastError ?? "未知错误"}；下次重试 ${run.nextAttemptAt ? formatDateTime(run.nextAttemptAt) : "—"}。`
            : `投递成功（尝试 ${run.attempt}/${run.maxAttempts}）：合规率 ${formatRate(run.summary?.complianceRate)}，覆盖率 ${formatRate(run.summary?.coverageRate)}。`,
      );
      if (failed) {
        message.error("投递失败，已耗尽重试并告警");
      } else if (run.status === "RETRYING") {
        message.warning("投递失败，已进入重试队列");
      } else {
        message.success("报表订阅投递成功");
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
      title: "规则 ID",
      width: 150,
      render: (record) => <Typography.Text code>{record.ruleId}</Typography.Text>,
    },
    {
      key: "ruleVersion",
      title: "版本",
      width: 80,
      render: (record) => record.ruleVersion,
    },
    {
      key: "total",
      title: "检测数",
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
      title: "合规率",
      width: 100,
      render: (record) => formatRate(record.complianceRate),
    },
    {
      key: "actionTotal",
      title: "处置数",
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
      title: "处置率",
      width: 100,
      render: (record) => formatRate(record.enforcementRate),
    },
    {
      key: "falsePositiveRate",
      title: "误报率",
      width: 100,
      render: (record) => formatRate(record.falsePositiveRate),
    },
  ];

  const comparisonColumns: DataTableColumn<RegionComparison["regions"][number]>[] = [
    {
      key: "region",
      title: "区域",
      width: 160,
      render: (record) =>
        record.regionId === region.id ? `${regionName(record.regionId)}（当前）` : regionName(record.regionId),
    },
    {
      key: "complianceRate",
      title: "合规率",
      width: 100,
      render: (record) => formatRate(record.summary.complianceRate),
    },
    {
      key: "coverageRate",
      title: "覆盖率",
      width: 100,
      render: (record) => formatRate(record.summary.coverageRate),
    },
    {
      key: "enforcementRate",
      title: "处置率",
      width: 100,
      render: (record) => formatRate(record.summary.enforcementRate),
    },
    {
      key: "falsePositiveRate",
      title: "误报率",
      width: 100,
      render: (record) => formatRate(record.summary.falsePositiveRate),
    },
    {
      key: "capturedAt",
      title: "快照时间",
      width: 190,
      render: (record) => formatDateTime(record.capturedAt),
    },
  ];

  const subscriptionColumns: DataTableColumn<ReportSubscription>[] = [
    {
      key: "name",
      title: "订阅名称",
      width: 160,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text strong>{record.name}</Typography.Text>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {record.subscriptionId}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "schedule",
      title: "周期 / 时区",
      width: 150,
      render: (record) => `${record.schedule} / ${record.timezone}`,
    },
    {
      key: "channel",
      title: "通道 / 规则",
      width: 170,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <span>{record.channel}</span>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {record.ruleId ? `规则 ${record.ruleId}` : "全部规则"}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "enabled",
      title: "状态",
      width: 110,
      render: (record) => (
        <Tag color={record.enabled ? "green" : "default"}>{record.enabled ? "启用" : "停用"}</Tag>
      ),
    },
    {
      key: "next",
      title: "下次投递",
      width: 190,
      render: (record) => (record.nextRunAt ? formatDateTime(record.nextRunAt) : "—"),
    },
    {
      key: "last",
      title: "最近投递",
      width: 190,
      render: (record) => (
        <Space direction="vertical" size={0}>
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
      title: "操作",
      width: 260,
      render: (record) => (
        <Space wrap>
          <Button
            size="small"
            disabled={!canWrite}
            loading={runMutation.isPending && runMutation.variables === record.subscriptionId}
            onClick={() => runMutation.mutate(record.subscriptionId)}
          >
            立即投递
          </Button>
          <Button
            size="small"
            disabled={!canWrite}
            onClick={() => toggleSubscription(record)}
          >
            {record.enabled ? "停用" : "启用"}
          </Button>
          <Button size="small" disabled={!canWrite} onClick={() => startEdit(record)}>
            编辑
          </Button>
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
            运行记录
          </Button>
        </Space>
      ),
    },
  ];

  const runColumns: DataTableColumn<ReportSubscriptionRun>[] = [
    {
      key: "status",
      title: "状态",
      width: 120,
      render: (record) => (
        <Tag color={SUBSCRIPTION_STATUS_COLORS[record.status] ?? "default"}>{record.status}</Tag>
      ),
    },
    {
      key: "trigger",
      title: "触发方式",
      width: 100,
      render: (record) => record.trigger,
    },
    {
      key: "attempt",
      title: "尝试次数",
      width: 100,
      render: (record) => `${record.attempt} / ${record.maxAttempts}`,
    },
    {
      key: "createdAt",
      title: "创建时间",
      width: 190,
      render: (record) => formatDateTime(record.createdAt),
    },
    {
      key: "nextAttemptAt",
      title: "下次重试",
      width: 190,
      render: (record) => (record.nextAttemptAt ? formatDateTime(record.nextAttemptAt) : "—"),
    },
    {
      key: "lastError",
      title: "失败摘要（脱敏）",
      width: 240,
      render: (record) => record.lastError ?? "—",
    },
    {
      key: "summary",
      title: "合规率 / 覆盖率",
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
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.reports"
        description={`按租户/区域/规则维度出具合规率、覆盖率、处置率与误报率，支持同租户区域对比聚合与定时订阅投递。当前数据范围：${tenant.name} / ${region.name}。`}
        extra={
          <Button
            type="primary"
            disabled={!canRead}
            loading={reportMutation.isPending}
            onClick={() => loadReport(1)}
          >
            查询报表
          </Button>
        }
      />

      <Alert
        type="info"
        showIcon
        message="报表口径与边界"
        description={
          <Space direction="vertical" size={2}>
            <span>
              报表仅返回聚合指标与规则维度，不包含设备、IP、MAC、主机名等明细；误报率为独立误报标记口径
              （被标记为误报的 FAIL 结果数 / FAIL 结果总数）。查询、导出与订阅投递均写入控制面审计；区域聚合在只读事务内按 RLS
              执行。
            </span>
            <Link to="/audit?action=report.compliance.query">查看报表查询审计</Link>
          </Space>
        }
      />

      {!canRead ? (
        <Alert
          type="warning"
          showIcon
          message="当前角色无报表读取权限"
          description="查询报表需要 report:read 权限。"
        />
      ) : null}

      {failure ? (
        <Alert
          type="error"
          showIcon
          message={failure.title}
          description={
            <Space direction="vertical" size={2}>
              <span>{failure.description}</span>
              {failure.auditLink ? (
                <Link to={failure.auditLink}>查看访问拒绝审计</Link>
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
          message="最近一次报表操作"
          description={notice}
          onClose={() => setNotice(null)}
        />
      ) : null}

      <Card size="small" title="查询条件">
        <Space wrap size={12}>
          <Space direction="vertical" size={2}>
            <span>起始时间（RFC3339，可选）</span>
            <Input
              aria-label="报表起始时间"
              value={fromInput}
              onChange={(event) => setFromInput(event.target.value)}
              placeholder="2026-12-23T00:00:00Z"
              style={{ width: 220 }}
            />
          </Space>
          <Space direction="vertical" size={2}>
            <span>结束时间（RFC3339，可选）</span>
            <Input
              aria-label="报表结束时间"
              value={toInput}
              onChange={(event) => setToInput(event.target.value)}
              placeholder="2026-12-24T00:00:00Z"
              style={{ width: 220 }}
            />
          </Space>
          <Space direction="vertical" size={2}>
            <span>展示时区（IANA）</span>
            <Input
              aria-label="报表时区"
              value={timezoneInput}
              onChange={(event) => setTimezoneInput(event.target.value)}
              placeholder="Asia/Shanghai"
              style={{ width: 170 }}
              maxLength={64}
            />
          </Space>
          <Space direction="vertical" size={2}>
            <span>规则 ID（可选）</span>
            <Input
              aria-label="报表规则 ID"
              value={ruleIdInput}
              onChange={(event) => setRuleIdInput(event.target.value)}
              placeholder="例如 R-USB-001"
              style={{ width: 180 }}
              maxLength={128}
            />
          </Space>
          <Space direction="vertical" size={2}>
            <span>每页规则行数</span>
            <FilterSelect
              ariaLabel="每页规则行数"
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
          <Space direction="vertical" size={2}>
            <span>&nbsp;</span>
            <Button
              type="primary"
              disabled={!canRead}
              loading={reportMutation.isPending}
              onClick={() => loadReport(1)}
            >
              查询报表
            </Button>
          </Space>
        </Space>
      </Card>

      {report ? (
        <Space direction="vertical" size="middle" style={{ width: "100%" }}>
          <Alert
            type="success"
            showIcon
            message="仅返回聚合指标"
            description={`租户 ${report.tenantId} / 区域 ${regionName(report.regionId)}；时区 ${report.timezone}；本地时间窗口 ${report.fromLocal} 至 ${report.toLocal}；生成时间 ${formatDateTime(report.generatedAt)}。`}
          />
          <Card size="small" title="汇总指标">
            <Descriptions size="small" column={{ xs: 1, sm: 2, lg: 4 }} bordered>
              <Descriptions.Item label="合规率">
                {formatRate(report.summary.complianceRate)}
              </Descriptions.Item>
              <Descriptions.Item label="覆盖率">
                {formatRate(report.summary.coverageRate)}
              </Descriptions.Item>
              <Descriptions.Item label="处置率">
                {formatRate(report.summary.enforcementRate)}
              </Descriptions.Item>
              <Descriptions.Item label="误报率">
                {formatRate(report.summary.falsePositiveRate)}
              </Descriptions.Item>
              <Descriptions.Item label="设备总数">
                {report.summary.totalDevices}
              </Descriptions.Item>
              <Descriptions.Item label="已评估设备">
                {report.summary.evaluatedDevices}
              </Descriptions.Item>
              <Descriptions.Item label="检测结果总数">
                {report.summary.complianceTotal}（PASS {report.summary.pass} / FAIL {report.summary.fail} / UNKNOWN{" "}
                {report.summary.unknown}）
              </Descriptions.Item>
              <Descriptions.Item label="处置总数">
                {report.summary.actionTotal}（EFFECTIVE {report.summary.effective} / FAILED{" "}
                {report.summary.failed} / ROLLED_BACK {report.summary.rolledBack}）
              </Descriptions.Item>
              <Descriptions.Item label="告警总数">
                {report.summary.alertTotal}（未关闭 {report.summary.alertOpen} / 已解决{" "}
                {report.summary.alertResolved} / 已关闭 {report.summary.alertClosed}）
              </Descriptions.Item>
              <Descriptions.Item label="窗口（UTC）">
                {formatDateTime(report.from)} — {formatDateTime(report.to)}
              </Descriptions.Item>
            </Descriptions>
            <Space direction="vertical" size={2} style={{ marginTop: 12 }}>
              {Object.entries(report.metricDefinitions).map(([key, definition]) => (
                <Typography.Text key={key} type="secondary">
                  口径 {key}：{definition}
                </Typography.Text>
              ))}
            </Space>
          </Card>
          <Card size="small" title={`规则维度（共 ${report.total} 条）`}>
            <DataTable<RuleReport>
              caption="合规报表规则维度"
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
            选择时间范围、时区与规则过滤条件后点击“查询报表”。返回结果仅包含聚合指标与规则维度统计，不包含任何设备明细。
          </Typography.Text>
        </Card>
      )}

      <Card
        size="small"
        title="区域对比（同租户聚合快照）"
        extra={
          <Button
            disabled={!canRead}
            loading={comparisonMutation.isPending}
            onClick={() => comparisonMutation.mutate()}
          >
            刷新区域对比
          </Button>
        }
      >
        <Space direction="vertical" size="small" style={{ width: "100%" }}>
          <Typography.Text type="secondary">
            对比数据来自同租户各区域的聚合快照，仅含指标不含明细；非 ADMIN 仅可见当前会话区域，ADMIN 可见同租户其他区域聚合快照。
          </Typography.Text>
          {comparison ? (
            <>
              <Typography.Text>
                对比范围：{comparison.scope === "TENANT" ? "同租户全区域聚合" : "当前会话区域"}（
                {comparison.regions.length} 个区域），生成时间 {formatDateTime(comparison.generatedAt)}
              </Typography.Text>
              <DataTable<RegionComparison["regions"][number]>
                caption="区域对比聚合"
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
            <Typography.Text type="secondary">尚未加载区域对比，点击“刷新区域对比”获取聚合快照。</Typography.Text>
          )}
        </Space>
      </Card>

      <Card
        size="small"
        title="报表导出（审批、用途、水印与签名）"
      >
        <Space direction="vertical" size="small" style={{ width: "100%" }}>
          {!canExport ? (
            <Alert
              type="warning"
              showIcon
              message="当前角色无报表导出权限"
              description="报表导出需要 report:export 权限（对应 AUDITOR 或 ADMIN 角色）。"
            />
          ) : null}
          <Space wrap size={12}>
            <Space direction="vertical" size={2}>
              <span>审批编号</span>
              <Input
                aria-label="导出审批编号"
                value={approvalId}
                onChange={(event) => setApprovalId(event.target.value)}
                placeholder="例如 CHG-2026-010"
                style={{ width: 200 }}
                maxLength={128}
                disabled={!canExport}
              />
            </Space>
            <Space direction="vertical" size={2}>
              <span>导出用途</span>
              <Input
                aria-label="导出用途"
                value={purpose}
                onChange={(event) => setPurpose(event.target.value)}
                placeholder="例如 监管核查导出"
                style={{ width: 260 }}
                maxLength={200}
                disabled={!canExport}
              />
            </Space>
            <Space direction="vertical" size={2}>
              <span>&nbsp;</span>
              <Button
                disabled={!canExport}
                loading={exportMutation.isPending}
                onClick={() => exportMutation.mutate()}
              >
                导出报表
              </Button>
            </Space>
          </Space>
          {exported ? (
            <Alert
              type="success"
              showIcon
              message="报表导出成功"
              description={
                <Space direction="vertical" size={2}>
                  <span>
                    exportId：{exported.exportId}；审批编号：{exported.approvalId}；用途：{exported.purpose}；导出人：
                    {exported.exportedBy}
                  </span>
                  <span>水印：{exported.watermark}</span>
                  <span>
                    {exported.signatureAlgorithm} 签名：{" "}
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

      <Card size="small" title="报表订阅与定时投递">
        <Space direction="vertical" size="middle" style={{ width: "100%" }}>
          {!canWrite ? (
            <Alert
              type="warning"
              showIcon
              message="当前角色只读"
              description="创建/编辑订阅、启停与手动投递需要 report:write 权限（对应 OPERATOR 或 ADMIN 角色）。"
            />
          ) : null}

          <Card size="small" type="inner" title={editingId ? "编辑订阅" : "新建订阅"}>
            <Space wrap size={12}>
              <Space direction="vertical" size={2}>
                <span>订阅名称</span>
                <Input
                  aria-label="订阅名称"
                  value={subName}
                  onChange={(event) => setSubName(event.target.value)}
                  placeholder="例如 每日合规日报"
                  style={{ width: 200 }}
                  maxLength={128}
                  disabled={!canWrite}
                />
              </Space>
              <Space direction="vertical" size={2}>
                <span>调度周期</span>
                <FilterSelect
                  ariaLabel="调度周期"
                  placeholder="选择周期"
                  value={subSchedule}
                  options={SCHEDULE_OPTIONS}
                  onChange={(value) => setSubSchedule(value ?? "DAILY")}
                  width={180}
                />
              </Space>
              <Space direction="vertical" size={2}>
                <span>时区（IANA）</span>
                <Input
                  aria-label="订阅时区"
                  value={subTimezone}
                  onChange={(event) => setSubTimezone(event.target.value)}
                  placeholder="Asia/Shanghai"
                  style={{ width: 170 }}
                  maxLength={64}
                  disabled={!canWrite}
                />
              </Space>
              <Space direction="vertical" size={2}>
                <span>规则 ID（可选）</span>
                <Input
                  aria-label="订阅规则 ID"
                  value={subRuleId}
                  onChange={(event) => setSubRuleId(event.target.value)}
                  placeholder="不填则覆盖全部规则"
                  style={{ width: 190 }}
                  maxLength={128}
                  disabled={!canWrite}
                />
              </Space>
              <Space direction="vertical" size={2}>
                <span>投递通道</span>
                <FilterSelect
                  ariaLabel="投递通道"
                  placeholder="选择通道"
                  value={subChannel}
                  options={CHANNEL_OPTIONS}
                  onChange={(value) => setSubChannel(value ?? "LOG")}
                  width={220}
                />
              </Space>
              <Space direction="vertical" size={2}>
                <span>
                  {subChannel === "EMAIL"
                    ? "邮箱收件人（EMAIL 必填，逗号分隔）"
                    : subChannel === "IM"
                      ? "IM 地址（IM 必填）"
                      : "Webhook 地址（WEBHOOK 必填）"}
                </span>
                <Input
                  aria-label={
                    subChannel === "EMAIL"
                      ? "邮箱收件人"
                      : subChannel === "IM"
                        ? "IM 地址"
                        : "Webhook 地址"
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
              <Space direction="vertical" size={2}>
                <span>启用状态</span>
                <label style={{ display: "inline-flex", gap: 6, alignItems: "center" }}>
                  <input
                    type="checkbox"
                    aria-label="启用订阅"
                    checked={subEnabled}
                    onChange={(event) => setSubEnabled(event.target.checked)}
                    disabled={!canWrite}
                  />
                  <span>{subEnabled ? "启用" : "停用"}</span>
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
                {editingId ? "保存修改" : "创建订阅"}
              </Button>
              {editingId ? (
                <Button onClick={resetSubscriptionForm}>取消编辑</Button>
              ) : null}
            </Space>
          </Card>

          <AsyncPage
            loading={subscriptionsQuery.isLoading}
            error={subscriptionsQuery.error}
            forbidden={!canRead || subscriptionsQuery.error instanceof PortalForbiddenError}
            forbiddenTitle="无权限访问报表订阅"
            loadingLabel="正在加载报表订阅…"
            empty={!subscriptionsQuery.isLoading && subscriptions.length === 0}
            emptyTitle="当前数据范围暂无报表订阅"
            emptyDescription="点击上方“创建订阅”配置定时投递聚合报表。"
            partial={false}
            failedRegions={[]}
            onRetry={() => void subscriptionsQuery.refetch()}
          >
            <DataTable<ReportSubscription>
              caption="报表订阅列表"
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
              title={`投递运行记录：${activeSubscription.name}（含重试与脱敏失败摘要）`}
              extra={
                <Space>
                  <Button
                    size="small"
                    loading={runsQuery.isFetching}
                    onClick={() => void runsQuery.refetch()}
                  >
                    刷新运行记录
                  </Button>
                </Space>
              }
            >
              {runsQuery.isLoading ? (
                <PageLoading label="正在加载投递运行记录…" />
              ) : runsQuery.error ? (
                <Alert
                  type="error"
                  showIcon
                  message="投递运行记录加载失败"
                  description={reportFailure(runsQuery.error).description}
                />
              ) : (
                <DataTable<ReportSubscriptionRun>
                  caption="报表订阅投递运行记录"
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
