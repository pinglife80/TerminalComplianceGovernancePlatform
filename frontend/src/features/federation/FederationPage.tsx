import { localized } from "../../shared/portal/text";
import { tr } from "../../shared/portal/text";
import { useMutation } from "@tanstack/react-query";
import { Alert, Button, Card, Descriptions, Input, Space, Tag, Typography } from "antd";
import { useState } from "react";
import { Link } from "react-router-dom";
import {
  queryRegionFederation,
  queryRegionFederationDevices,
  type FederationAggregate,
  type FederationDevice,
  type FederationDevicePage,
  type RiskLevel,
  type Verdict,
} from "../../shared/api/bffClient";
import {
  PortalForbiddenError,
  PortalTimeoutError,
  PortalUnavailableError,
  PortalValidationError,
  errorMessage,
} from "../../shared/api/errors";
import { ApiErrorNotice } from "../../shared/components/ApiErrorNotice";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { InfoNotice } from "../../shared/components/InfoNotice";
import { PageHeader } from "../../shared/components/PageHeader";
import {
  RISK_LEVEL_COLORS,
  RISK_LEVEL_LABELS,
  VERDICT_COLORS,
  VERDICT_LABELS,
} from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const VERDICT_OPTIONS = localized((Object.keys(VERDICT_LABELS) as Verdict[]).map((value) => ({
  value,
  label: `${VERDICT_LABELS[value]}（${value}）`,
})));

const RISK_LEVEL_OPTIONS = localized((Object.keys(RISK_LEVEL_LABELS) as RiskLevel[]).map((value) => ({
  value,
  label: `${RISK_LEVEL_LABELS[value]}（${value}）`,
})));

function federationFailure(error: unknown): { title: string; description: string; auditLink?: string } {
  if (error instanceof PortalForbiddenError) {
    return {
      title: tr("越域或无权限（403）"),
      description: tr("__p0__。目标区域必须与当前会话区域一致；控制面已写入 DENY 审计。", { p0: error.message }),
      auditLink: "/audit?action=access",
    };
  }
  if (error instanceof PortalTimeoutError) {
    return {
      title: tr("联邦查询超时（504）"),
      description: tr("区域数据面在约定时限内未返回聚合结果；可重试或缩小时间范围。"),
    };
  }
  if (error instanceof PortalUnavailableError) {
    return {
      title: tr("区域依赖不可用（503）"),
      description: tr("__p0__；聚合查询失败，不会返回跨区域明细。", { p0: error.message }),
    };
  }
  if (error instanceof PortalValidationError) {
    return {
      title: tr("查询参数校验失败（422）"),
      description: error.message,
    };
  }
  return {
    title: tr("联邦聚合查询失败"),
    description: errorMessage(error, tr("请稍后重试。")),
  };
}

export default function FederationPage() {
  const { tenant, region, regions, role, can } = usePortal();
  const canRead = can("device:read");
  const scope = `${tenant.id}:${region.id}`;
  const [targetSelection, setTargetSelection] = useState<{
    scope: string;
    regionId: string;
  } | null>(null);
  const targetRegionId =
    targetSelection?.scope === scope ? targetSelection.regionId : region.id;
  const [verdict, setVerdict] = useState<Verdict | undefined>();
  const [riskLevel, setRiskLevel] = useState<RiskLevel | undefined>();
  const [ruleId, setRuleId] = useState("");
  const [startTime, setStartTime] = useState("");
  const [endTime, setEndTime] = useState("");
  const [reportState, setReportState] = useState<{
    scope: string;
    targetRegionId: string;
    data: FederationAggregate;
  } | null>(null);
  const report =
    reportState && reportState.scope === scope && reportState.targetRegionId === targetRegionId
      ? reportState.data
      : null;

  const mutation = useMutation({
    mutationFn: (input: {
      tenantId: string;
      regionId: string;
      role: typeof role.id;
      targetRegionId: string;
      verdict?: Verdict;
      riskLevel?: RiskLevel;
      ruleId: string;
      startTime: string;
      endTime: string;
    }) => queryRegionFederation(input),
    onSuccess: (aggregate, variables) => {
      setReportState({
        scope: `${variables.tenantId}:${variables.regionId}`,
        targetRegionId: variables.targetRegionId,
        data: aggregate,
      });
    },
  });

  const [deviceState, setDeviceState] = useState<{
    scope: string;
    targetRegionId: string;
    data: FederationDevicePage;
  } | null>(null);
  const deviceReport =
    deviceState &&
    deviceState.scope === scope &&
    deviceState.targetRegionId === targetRegionId
      ? deviceState.data
      : null;
  const deviceMutation = useMutation({
    mutationFn: (input: {
      tenantId: string;
      regionId: string;
      role: typeof role.id;
      targetRegionId: string;
      verdict?: Verdict;
      riskLevel?: RiskLevel;
      ruleId: string;
      startTime: string;
      endTime: string;
      cursor?: string;
      pageSize?: number;
      fields?: string[];
    }) => queryRegionFederationDevices(input),
    onSuccess: (page, variables) => {
      const nextScope = `${variables.tenantId}:${variables.regionId}`;
      setDeviceState((previous) => {
        const sameTarget =
          previous &&
          previous.scope === nextScope &&
          previous.targetRegionId === variables.targetRegionId;
        if (variables.cursor && sameTarget) {
          return {
            scope: nextScope,
            targetRegionId: variables.targetRegionId,
            data: {
              ...page,
              items: [...previous.data.items, ...page.items],
            },
          };
        }
        return {
          scope: nextScope,
          targetRegionId: variables.targetRegionId,
          data: page,
        };
      });
    },
  });

  const regionName = (id: string) => regions.find((item) => item.id === id)?.name ?? id;
  const otherRegions = regions.filter((item) => item.id !== region.id);

  const deviceFailure =
    deviceMutation.variables &&
    deviceMutation.variables.tenantId === tenant.id &&
    deviceMutation.variables.regionId === region.id &&
    deviceMutation.variables.targetRegionId === targetRegionId &&
    deviceMutation.error
      ? federationFailure(deviceMutation.error)
      : null;

  const deviceColumns: DataTableColumn<FederationDevice>[] = [
    {
      key: "deviceIdHash",
      title: tr("设备摘要"),
      width: 210,
      render: (record) => (
        <Typography.Text code>
          {record.deviceIdHash ? `${record.deviceIdHash.slice(0, 16)}…` : "—"}
        </Typography.Text>
      ),
    },
    { key: "hostnameMasked", title: tr("主机名（脱敏）"), width: 140, render: (record) => record.hostnameMasked ?? "—" },
    { key: "ipMasked", title: tr("IP（脱敏）"), width: 150, render: (record) => record.ipMasked ?? "—" },
    { key: "macMasked", title: tr("MAC（脱敏）"), width: 170, render: (record) => record.macMasked ?? "—" },
    { key: "deviceGroup", title: tr("设备组"), width: 120, render: (record) => record.deviceGroup ?? "—" },
    { key: "status", title: tr("状态"), width: 110, render: (record) => record.status ?? "—" },
    {
      key: "riskLevel",
      title: tr("风险级别"),
      width: 120,
      render: (record) =>
        record.riskLevel ? (
          <Tag color={RISK_LEVEL_COLORS[record.riskLevel as RiskLevel]}>
            {RISK_LEVEL_LABELS[record.riskLevel as RiskLevel] ?? record.riskLevel}
          </Tag>
        ) : (
          "—"
        ),
    },
    {
      key: "latestVerdict",
      title: tr("最新结论"),
      width: 120,
      render: (record) =>
        record.latestVerdict ? (
          <Tag color={VERDICT_COLORS[record.latestVerdict]}>
            {VERDICT_LABELS[record.latestVerdict] ?? record.latestVerdict}
          </Tag>
        ) : (
          "—"
        ),
    },
  ];

  const riskColumns: DataTableColumn<FederationAggregate["byRiskLevel"][number]>[] = [
    {
      key: "riskLevel",
      title: tr("风险级别"),
      width: 160,
      render: (record) => (
        <Tag color={RISK_LEVEL_COLORS[record.riskLevel]}>
          {RISK_LEVEL_LABELS[record.riskLevel] ?? record.riskLevel}
        </Tag>
      ),
    },
    {
      key: "count",
      title: tr("结果数量"),
      width: 160,
      render: (record) => record.count,
    },
  ];

  const ruleColumns: DataTableColumn<FederationAggregate["byRule"][number]>[] = [
    {
      key: "ruleId",
      title: tr("规则 ID"),
      width: 180,
      render: (record) => <Typography.Text code>{record.ruleId}</Typography.Text>,
    },
    {
      key: "ruleVersion",
      title: tr("规则版本"),
      width: 120,
      render: (record) => record.ruleVersion,
    },
    {
      key: "count",
      title: tr("命中总数"),
      width: 120,
      render: (record) => record.count,
    },
    {
      key: "failCount",
      title: tr("不合规数"),
      width: 120,
      render: (record) => record.failCount,
    },
  ];

  const failure =
    mutation.variables &&
    mutation.variables.tenantId === tenant.id &&
    mutation.variables.regionId === region.id &&
    mutation.variables.targetRegionId === targetRegionId &&
    mutation.error
      ? federationFailure(mutation.error)
      : null;

  return (
    <AsyncPage
      loading={false}
      error={null}
      forbidden={!canRead}
      forbiddenTitle={tr("无权限访问区域态势与联邦聚合")}
      loadingLabel={tr("正在加载页面模块…")}
      empty={false}
      emptyTitle=""
      emptyDescription=""
      partial={false}
      failedRegions={[]}
      onRetry={() => undefined}
    >
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.federation"
        description={tr("聚合查询下推到目标区域执行，仅返回聚合指标，设备/IP/MAC/主机名等明细不出域。当前数据范围：__p0__ / __p1__。", { p0: tenant.name, p1: region.name })}
        extra={
          <Button
            onClick={() => {
              setReportState(null);
              setDeviceState(null);
              mutation.reset();
              deviceMutation.reset();
            }}
            disabled={!canRead}
          >
            {tr("清空结果")}</Button>
        }
      />

      <InfoNotice title={tr("查询边界与审计")}>
        <Space orientation="vertical" size={2}>
          <span>
            {tr("查询必须限定在当前租户与当前区域上下文；跨区域/跨租户请求会返回 403 AUTHZ_403 并写 DENY 审计， 成功查询写入 federation.query 审计。页面不会请求或展示任何明细字段。")}</span>
          <Link to="/audit?action=federation.query">{tr("查看 federation.query 审计记录")}</Link>
        </Space>
      </InfoNotice>

      <Card size="small" title={tr("查询条件")}>
        <Space orientation="vertical" size="small" style={{ width: "100%" }}>
          <Space wrap size={12}>
            <Space orientation="vertical" size={2}>
              <span>{tr("目标区域")}</span>
              <FilterSelect
                ariaLabel={tr("联邦查询目标区域")}
                placeholder={tr("当前区域（__p0__）", { p0: region.name })}
                value={targetRegionId === region.id ? undefined : targetRegionId}
                options={otherRegions.map((item) => ({
                  value: item.id,
                  label: item.name,
                }))}
                onChange={(value) =>
                  setTargetSelection({ scope, regionId: value ?? region.id })
                }
                width={220}
              />
            </Space>
            <Space orientation="vertical" size={2}>
              <span>{tr("检测结论")}</span>
              <FilterSelect
                ariaLabel={tr("检测结论")}
                placeholder={tr("全部结论")}
                value={verdict}
                options={VERDICT_OPTIONS}
                onChange={(value) => setVerdict(value as Verdict | undefined)}
                width={170}
              />
            </Space>
            <Space orientation="vertical" size={2}>
              <span>{tr("风险级别")}</span>
              <FilterSelect
                ariaLabel={tr("风险级别")}
                placeholder={tr("全部风险级别")}
                value={riskLevel}
                options={RISK_LEVEL_OPTIONS}
                onChange={(value) => setRiskLevel(value as RiskLevel | undefined)}
                width={170}
              />
            </Space>
            <Space orientation="vertical" size={2}>
              <span>{tr("规则 ID（可选）")}</span>
              <Input
                aria-label={tr("规则 ID")}
                value={ruleId}
                onChange={(event) => setRuleId(event.target.value)}
                placeholder={tr("例如 R-USB-001")}
                style={{ width: 190 }}
                maxLength={128}
              />
            </Space>
            <Space orientation="vertical" size={2}>
              <span>{tr("起始时间（RFC3339，可选）")}</span>
              <Input
                aria-label={tr("起始时间")}
                value={startTime}
                onChange={(event) => setStartTime(event.target.value)}
                placeholder="2026-12-01T00:00:00Z"
                style={{ width: 220 }}
              />
            </Space>
            <Space orientation="vertical" size={2}>
              <span>{tr("结束时间（RFC3339，可选）")}</span>
              <Input
                aria-label={tr("结束时间")}
                value={endTime}
                onChange={(event) => setEndTime(event.target.value)}
                placeholder="2026-12-24T00:00:00Z"
                style={{ width: 220 }}
              />
            </Space>
          </Space>
          <Space wrap>
            <Button
              type="primary"
              disabled={!canRead}
              loading={mutation.isPending}
              onClick={() =>
                mutation.mutate({
                  tenantId: tenant.id,
                  regionId: region.id,
                  role: role.id,
                  targetRegionId,
                  verdict,
                  riskLevel,
                  ruleId,
                  startTime,
                  endTime,
                })
              }
            >
              {tr("查询聚合结果")}</Button>
            <Button
              disabled={!canRead}
              loading={deviceMutation.isPending}
              onClick={() =>
                deviceMutation.mutate({
                  tenantId: tenant.id,
                  regionId: region.id,
                  role: role.id,
                  targetRegionId,
                  verdict,
                  riskLevel,
                  ruleId,
                  startTime,
                  endTime,
                  pageSize: 20,
                  fields: [
                    "deviceIdHash",
                    "hostnameMasked",
                    "ipMasked",
                    "macMasked",
                    "deviceGroup",
                    "status",
                    "riskLevel",
                    "latestVerdict",
                  ],
                })
              }
            >
              {tr("下钻脱敏设备")}</Button>
            <Typography.Text type="secondary">
              {tr("目标区域：")}{regionName(targetRegionId)}
              {targetRegionId === region.id ? tr("（当前会话区域）") : tr("（非当前会话区域，预期返回 403 越域拒绝）")}
            </Typography.Text>
          </Space>
        </Space>
      </Card>

      <AsyncPage
        loading={(mutation.isPending || deviceMutation.isPending) && !report && !deviceReport}
        error={mutation.error ?? deviceMutation.error}
        errorContent={
          <>
            {failure ? (
              <ApiErrorNotice
                error={mutation.error}
                title={failure.title}
                messageOverride={failure.description}
                action={
                  failure.auditLink ? (
                    <Link to={failure.auditLink}>{tr("查看访问拒绝审计")}</Link>
                  ) : undefined
                }
              />
            ) : null}
            {deviceFailure ? (
              <ApiErrorNotice
                error={deviceMutation.error}
                title={deviceFailure.title}
                messageOverride={deviceFailure.description}
                action={
                  deviceFailure.auditLink ? (
                    <Link to={deviceFailure.auditLink}>{tr("查看访问拒绝审计")}</Link>
                  ) : undefined
                }
              />
            ) : null}
          </>
        }
        forbidden={false}
        forbiddenTitle=""
        loadingLabel={tr("正在查询联邦聚合结果…")}
        empty={!report && !deviceReport && !failure && !deviceFailure}
        emptyTitle={tr("尚未发起联邦查询")}
        emptyDescription={tr("选择目标区域与过滤条件后点击“查询聚合结果”。返回结果仅包含 total/pass/fail/unknown、风险级别统计与规则聚合，不包含任何设备明细。")}
        partial={false}
        failedRegions={[]}
        onRetry={() => {
          mutation.reset();
          deviceMutation.reset();
        }}
      >
        {report ? (
          <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
            <Alert
              type="success"
              showIcon
              title={tr("仅返回聚合结果")}
              description={
                <Space orientation="vertical" size={2}>
                  <span>
                    {tr("租户 ")}{report.tenantId}{tr(" / 区域 ")}{report.regionId}{tr("；报告由区域数据面在 RLS 只读事务内聚合计算。")}</span>
                  <Link
                    to={`/audit?action=federation.query&resource=${encodeURIComponent(
                      `region:${report.regionId}`,
                    )}`}
                  >
                    {tr("查看本次联邦查询审计")}</Link>
                </Space>
              }
            />
            <Card size="small" title={tr("聚合总览")}>
              <Descriptions size="small" column={{ xs: 1, sm: 2, md: 4 }} bordered>
                <Descriptions.Item label={tr("总数")}>{report.total}</Descriptions.Item>
                <Descriptions.Item label={tr("通过（PASS）")}>
                  <Tag color={VERDICT_COLORS.PASS}>PASS</Tag> {report.pass}
                </Descriptions.Item>
                <Descriptions.Item label={tr("不合规（FAIL）")}>
                  <Tag color={VERDICT_COLORS.FAIL}>FAIL</Tag> {report.fail}
                </Descriptions.Item>
                <Descriptions.Item label={tr("未知（UNKNOWN）")}>
                  <Tag color={VERDICT_COLORS.UNKNOWN}>UNKNOWN</Tag> {report.unknown}
                </Descriptions.Item>
              </Descriptions>
            </Card>
            <Card size="small" title={tr("按风险级别聚合")}>
              <DataTable
                caption={tr("联邦查询风险级别聚合")}
                columns={riskColumns}
                rows={report.byRiskLevel}
                rowKey={(record) => record.riskLevel}
                page={1}
                pageSize={Math.max(report.byRiskLevel.length, 10)}
                total={report.byRiskLevel.length}
                onPageChange={() => undefined}
              />
            </Card>
            <Card size="small" title={tr("按规则聚合")}>
              <DataTable
                caption={tr("联邦查询规则聚合")}
                columns={ruleColumns}
                rows={report.byRule}
                rowKey={(record) => `${record.ruleId}:${record.ruleVersion}`}
                page={1}
                pageSize={Math.max(report.byRule.length, 10)}
                total={report.byRule.length}
                onPageChange={() => undefined}
              />
            </Card>
          </Space>
        ) : null}

        {deviceReport ? (
          <Card
            size="small"
            title={tr("设备级脱敏下钻（中心不落明细）")}
            extra={
              <Link
                to={`/audit?action=federation.devices&resource=${encodeURIComponent(
                  `region:${targetRegionId}`,
                )}`}
              >
                {tr("查看本次下钻审计")}</Link>
            }
          >
            <Space orientation="vertical" size="small" style={{ width: "100%" }}>
              <Alert
                type="info"
                showIcon
                title={tr("仅返回脱敏字段")}
                description={tr("MAC 仅保留 OUI、IP 仅保留前两段、主机名保留首尾、账号仅保留首字符；查询下推到区域数据面执行，中心不落明细。共 __p0__ 台设备。", { p0: deviceReport.total })}
              />
              <DataTable
                caption={tr("联邦设备级脱敏下钻结果")}
                columns={deviceColumns}
                rows={deviceReport.items}
                rowKey={(record) => record.deviceIdHash}
                page={1}
                pageSize={Math.max(deviceReport.items.length, 10)}
                total={deviceReport.items.length}
                onPageChange={() => undefined}
              />
              {deviceReport.nextCursor ? (
                <Button
                  loading={deviceMutation.isPending}
                  onClick={() =>
                    deviceMutation.mutate({
                      tenantId: tenant.id,
                      regionId: region.id,
                      role: role.id,
                      targetRegionId,
                      verdict,
                      riskLevel,
                      ruleId,
                      startTime,
                      endTime,
                      cursor: deviceReport.nextCursor,
                      pageSize: 20,
                    })
                  }
                >
                  {tr("下一页")}</Button>
              ) : null}
            </Space>
          </Card>
        ) : null}
      </AsyncPage>
    </Space>
    </AsyncPage>
  );
}
