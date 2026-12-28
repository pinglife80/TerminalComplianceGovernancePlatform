import { localized, tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Input,
  Select,
  Space,
  Statistic,
  Tag,
  Typography,
  message,
} from "antd";
import { useState } from "react";
import { Link } from "react-router-dom";
import {
  getEmergencyStopStatus,
  getRuntimeOverview,
  runDemoJourney,
  switchEmergencyMode,
  switchEmergencyStop,
  type DemoJourneyReport,
  type DemoJourneyStep,
  type EmergencyMode,
  type EmergencyStopScope,
  type EmergencyStopStatus,
} from "../../shared/api/bffClient";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { InfoNotice } from "../../shared/components/InfoNotice";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime, truncateHash } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const FAILURE_OPTIONS = localized([
  { value: "", label: "正常链路（期望成功生效）" },
  { value: "command_rejected", label: "指令被设备拒绝（重试后失败）" },
  { value: "readback_mismatch", label: "回读不一致（触发补偿回滚）" },
]);

const EMERGENCY_SCOPE_OPTIONS: { value: EmergencyStopScope; label: string }[] = localized([
  { value: "REGION", label: "当前区域" },
  { value: "DEVICE_GROUP", label: "当前区域指定设备组" },
  { value: "GLOBAL", label: "租户全局（仅 ADMIN）" },
]);

function renderValue(value: unknown): string {
  if (value === null || value === undefined) {
    return "—";
  }
  if (typeof value === "object") {
    return JSON.stringify(value);
  }
  return String(value);
}

function StatsCard({ title, data }: { title: string; data?: Record<string, unknown> }) {
  const error = data && typeof data.error === "string" ? data.error : null;
  const entries = Object.entries(data ?? {}).filter(([key]) => key !== "error");
  return (
    <Card size="small" title={title}>
      {error ? (
        <Alert type="error" showIcon title={tr("加载失败")} description={error} />
      ) : entries.length === 0 ? (
        <Typography.Text type="secondary">{tr("暂无数据")}</Typography.Text>
      ) : (
        <Descriptions
          size="small"
          column={{ xs: 1, sm: 2 }}
          items={entries.map(([key, value]) => ({
            key,
            label: key,
            children: (
              <Typography.Text title={renderValue(value)}>{renderValue(value)}</Typography.Text>
            ),
          }))}
        />
      )}
    </Card>
  );
}

export default function RuntimePage() {
  const { tenant, region, role, can } = usePortal();
  const queryClient = useQueryClient();
  const canRead = can("enforcement:read");
  const canExecute = can("enforcement:execute");
  const canEmergencyStop = can("control:emergency_stop");
  const [failure, setFailure] = useState("");
  const [report, setReport] = useState<DemoJourneyReport | null>(null);
  const [emergencyScope, setEmergencyScope] = useState<EmergencyStopScope>("REGION");
  const [emergencyDeviceGroup, setEmergencyDeviceGroup] = useState("");
  const [emergencyReason, setEmergencyReason] = useState("");
  const [emergencyApprovalId, setEmergencyApprovalId] = useState("");
  const [emergencySecondApprover, setEmergencySecondApprover] = useState("");
  const [emergencyNotice, setEmergencyNotice] = useState("");
  const [modeNotice, setModeNotice] = useState("");

  const context = {
    tenantId: tenant.id,
    regionId: region.id,
    role: role.id,
  };

  const query = useQuery({
    queryKey: ["runtime-overview", tenant.id, region.id, role.id],
    queryFn: () => getRuntimeOverview(context),
    enabled: canRead,
  });

  const journeyMutation = useMutation({
    mutationFn: () =>
      runDemoJourney({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        failure: failure || undefined,
      }),
    onSuccess: (result) => {
      setReport(result);
      if (result.status === "PASS") {
        message.success(tr("演示链路执行成功，设备/处置/审计数据已刷新"));
      } else {
        message.warning(tr("演示链路未通过：__p0__", { p0: result.error ?? result.status ?? "" }));
      }
      void queryClient.invalidateQueries();
    },
    onError: (error) => message.error(error instanceof Error ? error.message : tr("演示链路执行失败")),
  });

  const emergencyQuery = useQuery({
    queryKey: ["emergency-stop", tenant.id, region.id, role.id],
    queryFn: () => getEmergencyStopStatus(context),
    enabled: canEmergencyStop,
  });

  const emergencyMutation = useMutation({
    mutationFn: (enabled: boolean) =>
      switchEmergencyStop({
        ...context,
        scope: emergencyScope,
        deviceGroup: emergencyScope === "DEVICE_GROUP" ? emergencyDeviceGroup : undefined,
        enabled,
        reason: emergencyReason,
        approvalId: emergencyApprovalId,
        secondApprover: emergencySecondApprover,
      }),
    onSuccess: (outcome, enabled) => {
      const effective = outcome.data.effective;
      const summary = effective.stopped
        ? tr("自动处置已停止（__p0__）", { p0: effective.global ? tr("全局") : effective.region ? tr("区域") : tr("设备组 __p0__", { p0: effective.deviceGroups.join("、") }) })
        : tr("自动处置运行中");
      setEmergencyNotice(
        tr("急停开关已__p0__：__p1__，生效版本 __p2__。", { p0: enabled ? tr("启用") : tr("解除"), p1: summary, p2: outcome.data.items[0]?.version ?? 1 }),
      );
      message.success(enabled ? tr("急停开关已启用，数据面将在 10 秒内停止自动处置") : tr("急停开关已解除"));
      void queryClient.invalidateQueries({ queryKey: ["emergency-stop"] });
    },
    onError: (error) =>
      message.error(error instanceof Error ? error.message : tr("急停开关操作失败")),
  });

  const modeMutation = useMutation({
    mutationFn: (variables: { mode: EmergencyMode; enabled: boolean }) =>
      switchEmergencyMode({
        ...context,
        mode: variables.mode,
        scope: emergencyScope === "GLOBAL" ? "GLOBAL" : "REGION",
        enabled: variables.enabled,
        reason: emergencyReason,
        approvalId: emergencyApprovalId,
        secondApprover: emergencySecondApprover,
      }),
    onSuccess: (outcome, variables) => {
      const label = variables.mode === "READ_ONLY" ? tr("只读模式") : tr("单区域摘流");
      setModeNotice(
        tr("__p0__已__p1__：当前生效状态 __p2__，版本 __p3__，数据面将在 10 秒内同步。", { p0: label, p1: variables.enabled ? tr("启用") : tr("解除"), p2: outcome.data.effective.active ? tr("生效中") : tr("未生效"), p3: outcome.data.items[0]?.version ?? 1 }),
      );
      message.success(tr("__p0__已__p1__", { p0: label, p1: variables.enabled ? tr("启用") : tr("解除") }));
      void queryClient.invalidateQueries({ queryKey: ["emergency-stop"] });
    },
    onError: (error) =>
      message.error(error instanceof Error ? error.message : tr("应急模式操作失败")),
  });

  const emergencyStatus: EmergencyStopStatus | undefined = emergencyQuery.data;
  const emergencyEffective = emergencyStatus?.effective;

  const overview = query.data;
  const dataPlane = overview?.dataPlane ?? {};
  const health = dataPlane.health ?? {};
  const dataPlaneSections = Object.values(dataPlane).filter(
    (section): section is Record<string, unknown> =>
      typeof section === "object" && section !== null,
  );
  const hasDataPlaneSection = dataPlaneSections.some(
    (section) =>
      section &&
      Object.entries(section).some(([key, value]) => key !== "error" && value !== undefined),
  );
  const hasControlPlaneMetrics = Boolean(
    overview &&
      (overview.controlPlane.metrics.rulesTotal !== 0 ||
        overview.controlPlane.metrics.reconciliationDiff !== 0),
  );
  const empty = Boolean(
    overview &&
      overview.controlPlane.status === "UNKNOWN" &&
      !hasControlPlaneMetrics &&
      !hasDataPlaneSection,
  );
  const partial = Boolean(
    overview?.partial ||
      dataPlaneSections.some(
        (section) => section && typeof section.error === "string" && section.error.length > 0,
      ),
  );

  const stepColumns: DataTableColumn<DemoJourneyStep>[] = [
    {
      key: "name",
      title: tr("步骤"),
      width: 140,
      render: (record) => <Typography.Text code>{record.name ?? tr("未命名步骤")}</Typography.Text>,
    },
    {
      key: "status",
      title: tr("结果"),
      width: 90,
      render: (record) => (
        <Tag color={record.status === "PASS" ? "success" : "red"}>{record.status ?? "UNKNOWN"}</Tag>
      ),
    },
    {
      key: "detail",
      title: tr("详情"),
      render: (record) => record.detail ?? "—",
    },
  ];

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.runtime"
        description={tr("聚合控制面与区域数据面的健康、采集、检测、处置、指标与审计能力，并提供运行状态与应急控制。当前区域：__p0__。", { p0: region.name })}
        extra={
          <Button onClick={() => void query.refetch()} disabled={!canRead}>
            {tr("刷新")}</Button>
        }
      />

      <InfoNotice title={tr("运行状态与应急控制入口")}>
        {tr("本页展示数据面 /api/v1/health、ingest、detection、enforcement、metrics 与运行状态；在具备权限时可执行急停、只读模式与区域摘流，demo 环境下提供端到端演示链路。")}
      </InfoNotice>

      <AsyncPage
        loading={query.isLoading}
        error={query.error}
        forbidden={!canRead}
        forbiddenTitle={tr("无权限访问运行与应急")}
        loadingLabel={tr("正在聚合控制面与数据面运行状态…")}
        empty={empty}
        emptyTitle={tr("暂无运行数据")}
        emptyDescription={tr("__p0__ / __p1__ 暂无运行观测数据。", { p0: tenant.name, p1: region.name })}
        partial={partial}
        failedRegions={partial ? [tr("区域边缘聚合节点")] : []}
        onRetry={() => void query.refetch()}
      >
        <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
          <Card
            size="small"
            title={tr("急停开关（停止自动处置）")}
            extra={
              canEmergencyStop ? (
                <Space size={8}>
                  <Tag color={emergencyEffective?.stopped ? "red" : "success"}>
                    {emergencyEffective?.stopped ? tr("自动处置已停止") : tr("自动处置运行中")}
                  </Tag>
                  <Tag color={emergencyStatus?.readOnly ? "red" : "default"}>
                    {emergencyStatus?.readOnly ? tr("只读模式生效") : tr("非只读模式")}
                  </Tag>
                  <Tag color={emergencyStatus?.regionShed ? "red" : "default"}>
                    {emergencyStatus?.regionShed ? tr("区域摘流生效") : tr("未摘流")}
                  </Tag>
                  <Button size="small" onClick={() => void emergencyQuery.refetch()}>
                    {tr("刷新急停状态")}</Button>
                </Space>
              ) : null
            }
          >
            {!canEmergencyStop ? (
              <Alert
                type="info"
                showIcon
                title={tr("当前角色不可操作急停开关")}
                description={tr("急停开关需 control:emergency_stop 权限（OPERATOR 可操作当前区域/设备组，GLOBAL 仅 ADMIN）。")}
              />
            ) : (
              <Space orientation="vertical" size="small" style={{ width: "100%" }}>
                <Alert
                  type={emergencyEffective?.stopped ? "error" : "warning"}
                  showIcon
                  title={
                    emergencyEffective?.stopped
                      ? tr("当前区域存在生效中的急停开关，数据面自动处置已停止")
                      : tr("当前区域未启用急停开关")
                  }
                  description={tr("需要审批编号与第二复核人（不得与操作人相同）；启停写审计并持久化，数据面每 2 秒同步，10 秒内生效。__p0__", { p0: emergencyEffective?.updatedAt ? tr(" 最近变更：__p0__", { p0: formatDateTime(emergencyEffective.updatedAt) }) : "" })}
                />
                {emergencyQuery.error ? (
                  <Alert
                    type="error"
                    showIcon
                    title={tr("急停状态加载失败")}
                    description={
                      emergencyQuery.error instanceof Error
                        ? emergencyQuery.error.message
                        : tr("请稍后重试")
                    }
                  />
                ) : null}
                {emergencyStatus?.items.length ? (
                  <Descriptions
                    size="small"
                    column={{ xs: 1, sm: 2 }}
                    items={emergencyStatus.items.map((item) => ({
                      key: item.stopId,
                      label: `${item.scope}${item.deviceGroup ? ` / ${item.deviceGroup}` : ""}（v${item.version}）`,
                      children: (
                        <Space size={6} wrap>
                          <Tag color={item.enabled ? "red" : "default"}>
                            {item.enabled ? tr("已启用") : tr("已解除")}
                          </Tag>
                          <Typography.Text>{item.reason}</Typography.Text>
                          <Typography.Text type="secondary">
                            {tr("审批 ")}{item.approvalId}{tr(" / 复核 ")}{item.approvedBy}
                          </Typography.Text>
                        </Space>
                      ),
                    }))}
                  />
                ) : (
                  <Typography.Text type="secondary">{tr("当前区域暂无急停开关记录。")}</Typography.Text>
                )}
                <Space wrap size="small">
                  <Select
                    aria-label={tr("急停作用域")}
                    value={emergencyScope}
                    options={EMERGENCY_SCOPE_OPTIONS}
                    onChange={(value) => setEmergencyScope(value)}
                    style={{ width: 200 }}
                  />
                  {emergencyScope === "DEVICE_GROUP" ? (
                    <Input
                      aria-label={tr("急停设备组")}
                      placeholder={tr("设备组（如 office）")}
                      value={emergencyDeviceGroup}
                      onChange={(event) => setEmergencyDeviceGroup(event.target.value)}
                      style={{ width: 160 }}
                    />
                  ) : null}
                  <Input
                    aria-label={tr("急停原因")}
                    placeholder={tr("原因（必填）")}
                    value={emergencyReason}
                    onChange={(event) => setEmergencyReason(event.target.value)}
                    style={{ width: 200 }}
                  />
                  <Input
                    aria-label={tr("急停审批编号")}
                    placeholder={tr("审批编号（必填）")}
                    value={emergencyApprovalId}
                    onChange={(event) => setEmergencyApprovalId(event.target.value)}
                    style={{ width: 170 }}
                  />
                  <Input
                    aria-label={tr("急停第二复核人")}
                    placeholder={tr("第二复核人（必填）")}
                    value={emergencySecondApprover}
                    onChange={(event) => setEmergencySecondApprover(event.target.value)}
                    style={{ width: 170 }}
                  />
                  <Button
                    danger
                    loading={emergencyMutation.isPending}
                    onClick={() => emergencyMutation.mutate(true)}
                  >
                    {tr("启用急停")}</Button>
                  <Button
                    loading={emergencyMutation.isPending}
                    onClick={() => emergencyMutation.mutate(false)}
                  >
                    {tr("解除急停")}</Button>
                </Space>
                {emergencyNotice ? (
                  <Typography.Text type="success">{emergencyNotice}</Typography.Text>
                ) : null}
                <Space wrap size="small">
                  <Typography.Text type="secondary">{tr("应急模式（§11.4）：")}</Typography.Text>
                  <Button
                    danger
                    size="small"
                    loading={modeMutation.isPending}
                    onClick={() => modeMutation.mutate({ mode: "READ_ONLY", enabled: true })}
                  >
                    {tr("启用只读")}</Button>
                  <Button
                    size="small"
                    loading={modeMutation.isPending}
                    onClick={() => modeMutation.mutate({ mode: "READ_ONLY", enabled: false })}
                  >
                    {tr("解除只读")}</Button>
                  <Button
                    danger
                    size="small"
                    loading={modeMutation.isPending}
                    onClick={() => modeMutation.mutate({ mode: "REGION_SHED", enabled: true })}
                  >
                    {tr("启用摘流")}</Button>
                  <Button
                    size="small"
                    loading={modeMutation.isPending}
                    onClick={() => modeMutation.mutate({ mode: "REGION_SHED", enabled: false })}
                  >
                    {tr("解除摘流")}</Button>
                </Space>
                {modeNotice ? (
                  <Typography.Text type="success">{modeNotice}</Typography.Text>
                ) : null}
              </Space>
            )}
          </Card>

          <Card size="small" title={tr("控制面与连通性")}>
            <Space size={32} wrap>
              <Statistic
                title={tr("控制面状态")}
                value={overview?.controlPlane.status ?? "UNKNOWN"}
              />
              <Statistic
                title={tr("规则总数")}
                value={Number(overview?.controlPlane.metrics?.rulesTotal ?? 0)}
              />
              <Statistic
                title={tr("未同步规则差异")}
                value={Number(overview?.controlPlane.metrics?.reconciliationDiff ?? 0)}
              />
              <Space orientation="vertical" size={2}>
                <Typography.Text type="secondary">{tr("区域数据面连通性")}</Typography.Text>
                <Tag color={overview?.dataPlaneReachable ? "success" : "red"}>
                  {overview?.dataPlaneReachable ? tr("可达") : tr("不可达")}
                </Tag>
              </Space>
              <Space orientation="vertical" size={2}>
                <Typography.Text type="secondary">{tr("采集时间")}</Typography.Text>
                <Typography.Text>
                  {overview ? formatDateTime(overview.collectedAt) : "—"}
                </Typography.Text>
              </Space>
            </Space>
          </Card>

          <Space wrap size="middle" align="stretch">
            <StatsCard title={tr("数据面健康 /api/v1/health")} data={health} />
            <StatsCard title={tr("接入与标准化 /api/v1/ingest/stats")} data={dataPlane.ingest} />
            <StatsCard title={tr("检测引擎 /api/v1/detection/stats")} data={dataPlane.detection} />
            <StatsCard title={tr("处置执行 /api/v1/enforcement/stats")} data={dataPlane.enforcement} />
            <StatsCard title={tr("数据面指标 /api/v1/metrics")} data={dataPlane.metrics} />
          </Space>

          {overview?.demoEnabled ? (
          <Card
            size="small"
            title={tr("端到端演示链路（事件 → 检测 → 阻断 → 回读 → 审计）")}
            extra={
              <Space>
                <Select
                  aria-label={tr("选择演示链路失败注入")}
                  value={failure}
                  options={FAILURE_OPTIONS}
                  onChange={(value) => setFailure(value)}
                  style={{ width: 280 }}
                />
                <Button
                  type="primary"
                  disabled={!canExecute}
                  loading={journeyMutation.isPending}
                  onClick={() => journeyMutation.mutate()}
                >
                  {tr("运行演示链路")}</Button>
              </Space>
            }
          >
            <Space orientation="vertical" size="small" style={{ width: "100%" }}>
              {!canExecute ? (
                <Alert
                  type="warning"
                  showIcon
                  title={tr("当前角色不可触发演示链路")}
                  description={tr("需要 enforcement:execute 权限（OPERATOR 或 ADMIN），请切换角色后重试。")}
                />
              ) : (
                <Typography.Text type="secondary">
                  {tr("执行成功后会在区域库写入/更新设备、检测结果关联、处置指令，并在控制面审计链写入执行与审计查询事件。")}</Typography.Text>
              )}

              {report ? (
                <>
                  <Alert
                    type={report.status === "PASS" ? "success" : "error"}
                    showIcon
                    title={tr("演示链路结果：__p0____p1__", { p0: report.status ?? "", p1: report.case ? `（${report.case}）` : "" })}
                    description={report.error}
                  />
                  <Descriptions
                    size="small"
                    column={{ xs: 1, sm: 2 }}
                    items={[
                      {
                        key: "eventId",
                        label: tr("事件 ID"),
                        children: report.event_id ?? "—",
                      },
                      {
                        key: "resultId",
                        label: tr("检测结果"),
                        children: report.result_id ?? "—",
                      },
                      {
                        key: "deviceHash",
                        label: tr("设备摘要"),
                        children: report.device_id_hash ? (
                          <Typography.Text code title={report.device_id_hash}>
                            {truncateHash(report.device_id_hash)}
                          </Typography.Text>
                        ) : (
                          "—"
                        ),
                      },
                      {
                        key: "rule",
                        label: tr("命中规则 / 风险"),
                        children: `${report.rule_id ?? "—"} / ${report.risk_level ?? "—"}`,
                      },
                      {
                        key: "command",
                        label: tr("命令 ID"),
                        children: report.command_id ? (
                          <Typography.Text code title={report.command_id}>
                            {truncateHash(report.command_id)}
                          </Typography.Text>
                        ) : (
                          "—"
                        ),
                      },
                      {
                        key: "actionState",
                        label: tr("处置状态"),
                        children: report.action_state ?? "—",
                      },
                      {
                        key: "attempts",
                        label: tr("尝试次数 / 回读"),
                        children: `${report.attempts ?? "—"} / ${report.readback ?? "—"}`,
                      },
                      {
                        key: "audit",
                        label: tr("审计可见"),
                        children: (
                          <Tag color={report.audit_visible ? "success" : "red"}>
                            {report.audit_visible ? tr("可见") : tr("不可见")}
                          </Tag>
                        ),
                      },
                      {
                        key: "duration",
                        label: tr("耗时(ms)"),
                        children: report.duration_ms ?? "—",
                      },
                    ]}
                  />
                  {report.steps?.length ? (
                    <DataTable<DemoJourneyStep>
                      caption={tr("演示链路步骤")}
                      columns={stepColumns}
                      rows={report.steps}
                      rowKey={(record) => record.name ?? JSON.stringify(record)}
                      page={1}
                      pageSize={report.steps.length}
                      total={report.steps.length}
                      onPageChange={() => undefined}
                    />
                  ) : null}
                  <Space>
                    <Link to="/devices">{tr("查看设备资产")}</Link>
                    <Link to="/compliance-results">{tr("查看检测结果")}</Link>
                    <Link to="/actions">{tr("查看处置状态")}</Link>
                    <Link to="/audit">{tr("查看审计查询")}</Link>
                  </Space>
                </>
              ) : null}
            </Space>
          </Card>
          ) : null}
        </Space>
      </AsyncPage>
    </Space>
  );
}
