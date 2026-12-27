import { localized, tr } from "../../shared/portal/text";
import { useQuery } from "@tanstack/react-query";
import { Alert, Button, Card, Flex, Space, Tag, Typography } from "antd";
import { useMemo } from "react";
import { Link } from "react-router-dom";
import {
  getComplianceReport,
  getRegionReportComparison,
  listAlerts,
  listDevices,
  type Alert as AlertRecord,
  type ComplianceReportPage,
  type DeviceListResult,
  type RegionComparison,
} from "../../shared/api/bffClient";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime } from "../../shared/format";
import { useAppearance } from "../../shared/portal/AppearanceContext";
import { usePortal } from "../../shared/portal/PortalContext";
import { regionForId, type Region } from "../../shared/portal/catalog";
import type { PortalLocale } from "../../shared/portal/i18n";

const HOUR_MS = 3_600_000;
const TREND_WINDOWS = 7;
const DEVICE_SAMPLE_SIZE = 200;

interface TrendPoint {
  key: string;
  from: string;
  to: string;
  complianceRate: number;
  complianceTotal: number;
  pass: number;
  fail: number;
  unknown: number;
}

interface DeviceTypeSlice {
  deviceType: string;
  count: number;
  ratio: number;
}

const DEVICE_TYPE_LABELS: Record<string, string> = localized({
  WORKSTATION: "工作站",
  SERVER: "服务器",
  NETWORK_DEVICE: "网络设备",
  PRINTER: "打印机",
  IOT: "IoT 终端",
  MOBILE: "移动终端",
  UNKNOWN: "未识别",
});

const ALERT_LEVEL_LABELS: Record<string, string> = localized({
  LOW: "低",
  MEDIUM: "中",
  HIGH: "高",
  CRITICAL: "严重",
});

const ALERT_LEVEL_COLORS: Record<string, string> = {
  LOW: "success",
  MEDIUM: "blue",
  HIGH: "red",
  CRITICAL: "red",
};

const ALERT_STATE_LABELS: Record<string, string> = localized({
  NEW: "新建",
  ACKNOWLEDGED: "已确认",
  ESCALATED: "已升级",
  RESOLVED: "已解决",
  CLOSED: "已关闭",
});

const ALERT_STATE_COLORS: Record<string, string> = {
  NEW: "red",
  ACKNOWLEDGED: "blue",
  ESCALATED: "red",
  RESOLVED: "success",
  CLOSED: "default",
};

function formatPercent(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "—";
  }
  return `${(value * 100).toFixed(1)}%`;
}

function formatShortDate(iso: string, locale: PortalLocale, timezone: string): string {
  const value = new Date(iso);
  if (Number.isNaN(value.getTime())) {
    return "—";
  }
  return new Intl.DateTimeFormat(locale, {
    month: "2-digit",
    day: "2-digit",
    timeZone: timezone,
  }).format(value);
}

function buildTrendWindows(nowMs: number): { from: string; to: string }[] {
  const windows: { from: string; to: string }[] = [];
  for (let index = TREND_WINDOWS - 1; index >= 0; index -= 1) {
    const to = new Date(nowMs - index * 24 * HOUR_MS);
    const from = new Date(to.getTime() - 24 * HOUR_MS);
    windows.push({ from: from.toISOString(), to: to.toISOString() });
  }
  return windows;
}

function hasNoSituationData(report: ComplianceReportPage | undefined): boolean {
  if (!report) {
    return false;
  }
  const summary = report.summary;
  return (
    summary.totalDevices === 0 &&
    summary.complianceTotal === 0 &&
    summary.actionTotal === 0 &&
    summary.alertTotal === 0
  );
}

function regionLabel(regionId: string, regions: readonly Region[], tenantId: string): string {
  return regions.find((item) => item.id === regionId)?.name ?? regionForId(regionId, tenantId).name;
}

function aggregateDeviceTypes(devices: DeviceListResult | undefined): DeviceTypeSlice[] {
  if (!devices || devices.items.length === 0) {
    return [];
  }
  const counts = new Map<string, number>();
  for (const item of devices.items) {
    const key = item.deviceType?.trim() || "UNKNOWN";
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  const total = devices.items.length;
  return [...counts.entries()]
    .map(([deviceType, count]) => ({ deviceType, count, ratio: count / total }))
    .sort((left, right) => right.count - left.count || left.deviceType.localeCompare(right.deviceType));
}

export default function OverviewPage() {
  const { tenant, region, regions, role, can } = usePortal();
  const { locale, timezone } = useAppearance();
  const canReport = can("report:read");
  const canDevice = can("device:read");
  const canAlert = can("alert:read");
  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const reportQuery = useQuery({
    queryKey: ["overview-report", tenant.id, region.id, role.id, timezone],
    queryFn: () =>
      getComplianceReport({
        ...context,
        timezone,
        page: 1,
        pageSize: 1,
      }),
    enabled: canReport,
    staleTime: 30_000,
  });

  const regionsQuery = useQuery({
    queryKey: ["overview-regions", tenant.id, region.id, role.id, timezone],
    queryFn: () => getRegionReportComparison({ ...context, timezone }),
    enabled: canReport,
    staleTime: 30_000,
  });

  const onlineQuery = useQuery({
    queryKey: ["overview-online", tenant.id, region.id, role.id],
    queryFn: () =>
      listDevices({
        ...context,
        status: "ONLINE",
        page: 1,
        pageSize: 1,
      }),
    enabled: canDevice,
    staleTime: 30_000,
  });

  const devicesQuery = useQuery({
    queryKey: ["overview-devices", tenant.id, region.id, role.id],
    queryFn: () =>
      listDevices({
        ...context,
        page: 1,
        pageSize: DEVICE_SAMPLE_SIZE,
      }),
    enabled: canDevice,
    staleTime: 30_000,
  });

  const alertsQuery = useQuery({
    queryKey: ["alerts", tenant.id, region.id, role.id, "overview"],
    queryFn: () => listAlerts({ ...context, page: 1, pageSize: 10 }),
    enabled: canAlert,
    staleTime: 15_000,
  });

  const trendQuery = useQuery<TrendPoint[]>({
    queryKey: ["overview-trend", tenant.id, region.id, role.id, timezone],
    queryFn: async () => {
      const windows = buildTrendWindows(Date.now());
      const pages = await Promise.all(
        windows.map((window) =>
          getComplianceReport({
            ...context,
            from: window.from,
            to: window.to,
            timezone,
            page: 1,
            pageSize: 1,
          }),
        ),
      );
      return windows.map((window, index) => ({
        key: window.to,
        from: window.from,
        to: window.to,
        complianceRate: pages[index].summary.complianceRate,
        complianceTotal: pages[index].summary.complianceTotal,
        pass: pages[index].summary.pass,
        fail: pages[index].summary.fail,
        unknown: pages[index].summary.unknown,
      }));
    },
    enabled: canReport,
    staleTime: 60_000,
  });

  const report = reportQuery.data;
  const summary = report?.summary;
  const onlineTotal = onlineQuery.data?.total;
  const deviceTypes = useMemo(() => aggregateDeviceTypes(devicesQuery.data), [devicesQuery.data]);
  const deviceSampleSize = devicesQuery.data?.items.length ?? 0;
  const deviceTotal = devicesQuery.data?.total ?? 0;
  const trendPoints = trendQuery.data ?? [];
  const alerts = alertsQuery.data?.items ?? [];

  const moduleErrors: string[] = [];
  if (regionsQuery.error) moduleErrors.push(tr("区域地理分布"));
  if (onlineQuery.error) moduleErrors.push(tr("在线终端"));
  if (devicesQuery.error) moduleErrors.push(tr("设备类型分布"));
  if (trendQuery.error) moduleErrors.push(tr("合规趋势"));
  if (alertsQuery.error) moduleErrors.push(tr("实时告警流"));
  const partial = moduleErrors.length > 0 || Boolean(alertsQuery.data?.partial);
  const empty = hasNoSituationData(report);

  const refetchAll = () => {
    void reportQuery.refetch();
    void regionsQuery.refetch();
    void onlineQuery.refetch();
    void devicesQuery.refetch();
    void trendQuery.refetch();
    void alertsQuery.refetch();
  };

  const kpiItems = [
    {
      key: "complianceRate",
      title: tr("合规率"),
      value: formatPercent(summary?.complianceRate),
      hint: tr("PASS __p0__ / 检测总数 __p1__", { p0: summary?.pass ?? "—", p1: summary?.complianceTotal ?? "—" }),
    },
    {
      key: "onlineDevices",
      title: tr("在线终端"),
      value: onlineTotal === undefined ? "—" : tr("__p0__ 台", { p0: onlineTotal }),
      hint: tr("设备总数 __p0__（status=ONLINE）", { p0: summary?.totalDevices ?? "—" }),
    },
    {
      key: "openAlerts",
      title: tr("未闭环告警"),
      value: summary ? tr("__p0__ 条", { p0: summary.alertOpen }) : "—",
      hint: tr("告警总数 __p0__（未闭环 = NEW/ACKNOWLEDGED/ESCALATED）", { p0: summary?.alertTotal ?? "—" }),
    },
    {
      key: "enforcementRate",
      title: tr("处置成功率"),
      value: formatPercent(summary?.enforcementRate),
      hint: tr("EFFECTIVE __p0__ / 已终态处置 __p1__", { p0: summary?.effective ?? "—", p1: summary ? summary.effective + summary.failed + summary.rolledBack : "—" }),
    },
  ];

  const regionColumns: DataTableColumn<RegionComparison["regions"][number]>[] = [
    {
      key: "region",
      title: tr("区域"),
      width: 200,
      render: (record) => regionLabel(record.regionId, regions, tenant.id),
    },
    {
      key: "complianceRate",
      title: tr("合规率"),
      width: 120,
      render: (record) => formatPercent(record.summary.complianceRate),
    },
    {
      key: "devices",
      title: tr("设备数"),
      width: 100,
      render: (record) => record.summary.totalDevices,
    },
    {
      key: "openAlerts",
      title: tr("未闭环告警"),
      width: 120,
      render: (record) => record.summary.alertOpen,
    },
    {
      key: "capturedAt",
      title: tr("快照时间"),
      render: (record) => formatDateTime(record.capturedAt),
    },
  ];

  const deviceTypeColumns: DataTableColumn<DeviceTypeSlice>[] = [
    {
      key: "deviceType",
      title: tr("设备类型"),
      width: 200,
      render: (record) => (
        <Space size={6}>
          <span>{DEVICE_TYPE_LABELS[record.deviceType] ?? record.deviceType}</span>
          <Typography.Text code>{record.deviceType}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "count",
      title: tr("数量"),
      width: 120,
      render: (record) => record.count,
    },
    {
      key: "ratio",
      title: tr("占比"),
      width: 120,
      render: (record) => formatPercent(record.ratio),
    },
  ];

  const trendColumns: DataTableColumn<TrendPoint>[] = [
    {
      key: "window",
      title: tr("窗口截止（24h）"),
      width: 180,
      render: (record) => formatShortDate(record.to, locale, timezone),
    },
    {
      key: "complianceRate",
      title: tr("合规率"),
      width: 120,
      render: (record) => formatPercent(record.complianceRate),
    },
    {
      key: "pass",
      title: "PASS",
      width: 90,
      render: (record) => record.pass,
    },
    {
      key: "fail",
      title: "FAIL",
      width: 90,
      render: (record) => record.fail,
    },
    {
      key: "total",
      title: tr("检测总数"),
      width: 110,
      render: (record) => record.complianceTotal,
    },
  ];

  const alertColumns: DataTableColumn<AlertRecord>[] = [
    {
      key: "level",
      title: tr("级别"),
      width: 90,
      render: (record) => (
        <Tag color={ALERT_LEVEL_COLORS[record.level]}>
          {ALERT_LEVEL_LABELS[record.level] ?? record.level}
        </Tag>
      ),
    },
    {
      key: "state",
      title: tr("状态"),
      width: 110,
      render: (record) => (
        <Tag color={ALERT_STATE_COLORS[record.state]}>
          {ALERT_STATE_LABELS[record.state] ?? record.state}
        </Tag>
      ),
    },
    {
      key: "title",
      title: tr("标题"),
      width: 220,
      render: (record) => record.title,
    },
    {
      key: "source",
      title: tr("来源"),
      width: 140,
      render: (record) => <Typography.Text code>{record.source}</Typography.Text>,
    },
    {
      key: "lastSeenAt",
      title: tr("最近发生时间"),
      render: (record) => formatDateTime(record.lastSeenAt),
    },
  ];

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.overview"
        description={tr("聚合当前数据范围的合规率、在线终端、未闭环告警、处置成功率，以及区域地理分布、设备类型分布、合规趋势与实时告警流。当前数据范围：__p0__ / __p1__。", { p0: tenant.name, p1: region.name })}
        extra={
          <Button onClick={refetchAll} disabled={!canReport}>
            {tr("刷新态势")}</Button>
        }
      />

      <Alert
        type="info"
        showIcon
        title={tr("数据来源与边界")}
        description={
          <Space orientation="vertical" size={2}>
            <span>
              {tr("指标复用控制面 BFF 的报表聚合、区域快照、设备摘要与告警接口，仅展示聚合计数与脱敏摘要，不展示主机名、IP、 MAC 或设备明细；告警流随 SSE 实时事件自动刷新，SSE 不可用时降级轮询。")}</span>
            <span>
              {tr("合规趋势按近 7 个 24 小时滚动窗口查询合规报表（写入 report.compliance.query 审计），设备类型分布基于当前区域设备列表最多 200 条画像样本。")}</span>
          </Space>
        }
      />

      <AsyncPage
        loading={canReport && reportQuery.isLoading}
        error={reportQuery.error}
        forbidden={!canReport}
        forbiddenTitle={tr("无权限访问态势总览")}
        loadingLabel={tr("正在聚合态势指标、分布与实时告警…")}
        empty={empty}
        emptyTitle={tr("当前数据范围暂无态势数据")}
        emptyDescription={tr("设备、检测、处置与告警均为空，待数据接入后再查看态势指标。")}
        partial={false}
        failedRegions={[]}
        onRetry={refetchAll}
      >
        {partial ? (
          <Alert
            type="warning"
            showIcon
            title={tr("部分态势模块加载失败")}
            description={tr("__p0__暂时不可达，以下仅展示已成功加载的数据。", { p0: moduleErrors.length > 0 ? moduleErrors.join("、") : tr("实时告警流") })}
            action={
              <Button size="small" onClick={refetchAll}>
                {tr("重试")}</Button>
            }
          />
        ) : null}

        <Flex wrap gap={16}>
          {kpiItems.map((item) => (
            <Card key={item.key} size="small" style={{ flex: "1 1 220px", minWidth: 220 }}>
              <Space orientation="vertical" size={4}>
                <Typography.Text type="secondary">{item.title}</Typography.Text>
                <Typography.Title level={3} style={{ margin: 0 }}>
                  {item.value}
                </Typography.Title>
                <Typography.Text type="secondary">{item.hint}</Typography.Text>
              </Space>
            </Card>
          ))}
        </Flex>

        <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
          <Card
            size="small"
            title={tr("地理分布（区域聚合快照）")}
            extra={<Typography.Text type="secondary">{tr("范围：")}{regionsQuery.data?.scope ?? "—"}</Typography.Text>}
          >
            {regionsQuery.data && regionsQuery.data.regions.length > 0 ? (
              <DataTable
                caption={tr("区域地理分布")}
                columns={regionColumns}
                rows={regionsQuery.data.regions}
                rowKey={(record) => record.regionId}
                page={1}
                pageSize={Math.max(regionsQuery.data.regions.length, 10)}
                total={regionsQuery.data.regions.length}
                onPageChange={() => undefined}
              />
            ) : (
              <Typography.Text type="secondary">
                {tr("暂无区域聚合快照（非 ADMIN 角色仅可见当前会话区域快照）。")}</Typography.Text>
            )}
          </Card>

          <Card
            size="small"
            title={tr("设备类型分布")}
            extra={
              <Typography.Text type="secondary">
                {tr("样本 ")}{deviceSampleSize}/{deviceTotal || "—"}{tr(" 台")}</Typography.Text>
            }
          >
            {deviceTypes.length > 0 ? (
              <DataTable
                caption={tr("设备类型分布")}
                columns={deviceTypeColumns}
                rows={deviceTypes}
                rowKey={(record) => record.deviceType}
                page={1}
                pageSize={Math.max(deviceTypes.length, 10)}
                total={deviceTypes.length}
                onPageChange={() => undefined}
              />
            ) : (
              <Typography.Text type="secondary">{tr("当前数据范围暂无设备类型画像。")}</Typography.Text>
            )}
            {deviceTotal > deviceSampleSize && deviceSampleSize > 0 ? (
              <Typography.Paragraph type="secondary" style={{ marginTop: 8, marginBottom: 0 }}>
                {tr("设备总数 ")}{deviceTotal}{tr(" 台，当前分布基于设备列表接口分页上限内的前 ")}{deviceSampleSize}{" "}
                {tr("条画像统计。")}</Typography.Paragraph>
            ) : null}
          </Card>

          <Card size="small" title={tr("合规趋势（近 7 个 24 小时滚动窗口）")}>
            {trendPoints.length > 0 ? (
              <DataTable
                caption={tr("合规率趋势")}
                columns={trendColumns}
                rows={trendPoints}
                rowKey={(record) => record.key}
                page={1}
                pageSize={Math.max(trendPoints.length, 10)}
                total={trendPoints.length}
                onPageChange={() => undefined}
              />
            ) : (
              <Typography.Text type="secondary">
                {trendQuery.isLoading ? tr("正在加载合规趋势…") : tr("暂无合规趋势数据。")}
              </Typography.Text>
            )}
          </Card>

          <Card
            size="small"
            title={tr("实时告警流")}
            extra={<Link to="/alerts">{tr("查看全部告警")}</Link>}
          >
            {alerts.length > 0 ? (
              <DataTable
                caption={tr("实时告警流")}
                columns={alertColumns}
                rows={alerts}
                rowKey={(record) => record.alertId}
                page={1}
                pageSize={Math.max(alerts.length, 10)}
                total={alertsQuery.data?.total ?? alerts.length}
                onPageChange={() => undefined}
              />
            ) : (
              <Typography.Text type="secondary">{tr("当前数据范围暂无告警。")}</Typography.Text>
            )}
          </Card>
        </Space>
      </AsyncPage>
    </Space>
  );
}
