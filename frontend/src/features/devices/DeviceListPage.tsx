import { useQuery } from "@tanstack/react-query";
import { Alert, App as AntdApp, Button, Card, Input, Skeleton, Space, Tag, Typography } from "antd";
import type { TableProps } from "antd";
import { Suspense, useState } from "react";
import { useSearchParams } from "react-router-dom";
import {
  listDevices,
  parsePageState,
  revealDeviceSensitive,
  type DeviceStatus,
  type DeviceSummary,
} from "../../shared/api/bffClient";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DeferredTable } from "../../shared/components/DeferredTable";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { PageHeader } from "../../shared/components/PageHeader";
import { SensitiveValue } from "../../shared/components/SensitiveValue";
import {
  DEVICE_STATUS_COLORS,
  DEVICE_STATUS_LABELS,
  RISK_LEVEL_COLORS,
  RISK_LEVEL_LABELS,
  formatDateTime,
  truncateHash,
} from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const PAGE_SIZE = 20;

const DEVICE_STATUS_OPTIONS: readonly { value: DeviceStatus; label: string }[] = [
  { value: "ONLINE", label: "在线" },
  { value: "OFFLINE", label: "离线" },
  { value: "QUARANTINED", label: "隔离中" },
  { value: "BLOCKED", label: "已阻断" },
];

export default function DeviceListPage() {
  const { tenant, region, can } = usePortal();
  const [searchParams, setSearchParams] = useSearchParams();
  const [auditNotice, setAuditNotice] = useState<string | null>(null);

  const state = parsePageState(searchParams.get("state"));
  const status = (searchParams.get("status") as DeviceStatus | null) ?? undefined;
  const keyword = searchParams.get("keyword") ?? "";
  const page = Number(searchParams.get("page") ?? "1") || 1;
  const canRead = can("device:read");
  const canRevealSensitive = can("device:sensitive:read");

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
    queryKey: ["devices", tenant.id, region.id, state, status, keyword, page],
    queryFn: () =>
      listDevices({
        tenantId: tenant.id,
        regionId: region.id,
        state,
        status,
        keyword,
        page,
        pageSize: PAGE_SIZE,
      }),
    enabled: canRead,
  });

  const columns: TableProps<DeviceSummary>["columns"] = [
    {
      title: "设备摘要",
      dataIndex: "deviceIdHash",
      key: "deviceIdHash",
      width: 220,
      render: (value: string) => (
        <Typography.Text code title={value}>
          {truncateHash(value)}
        </Typography.Text>
      ),
    },
    {
      title: "主机名（L3 脱敏）",
      dataIndex: "hostnameMasked",
      key: "hostname",
      width: 260,
      render: (_value: string, record) => (
        <SensitiveValue
          label="主机名"
          masked={record.hostnameMasked}
          canReveal={canRevealSensitive}
          permission="device:sensitive:read"
          onReveal={async () => (await revealDeviceSensitive(record.deviceIdHash, "hostname")).value}
          onAudited={setAuditNotice}
        />
      ),
    },
    {
      title: "IP 地址（L3 脱敏）",
      dataIndex: "ipMasked",
      key: "ip",
      width: 260,
      render: (_value: string, record) => (
        <SensitiveValue
          label="IP 地址"
          masked={record.ipMasked}
          canReveal={canRevealSensitive}
          permission="device:sensitive:read"
          onReveal={async () => (await revealDeviceSensitive(record.deviceIdHash, "ip")).value}
          onAudited={setAuditNotice}
        />
      ),
    },
    {
      title: "状态",
      dataIndex: "status",
      key: "status",
      width: 110,
      render: (value: DeviceStatus) => (
        <Tag color={DEVICE_STATUS_COLORS[value]}>{DEVICE_STATUS_LABELS[value]}</Tag>
      ),
    },
    {
      title: "风险等级",
      dataIndex: "riskLevel",
      key: "riskLevel",
      width: 110,
      render: (value: DeviceSummary["riskLevel"]) => (
        <Tag color={RISK_LEVEL_COLORS[value]}>{RISK_LEVEL_LABELS[value]}</Tag>
      ),
    },
    {
      title: "最近上报",
      dataIndex: "lastSeenAt",
      key: "lastSeenAt",
      width: 210,
      render: (value: string) => formatDateTime(value),
    },
  ];

  const hasFilter = Boolean(status || keyword);

  return (
    <AntdApp>
      <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        title="设备资产"
        description={`设备列表按当前租户与区域收敛，L3 字段默认脱敏。当前区域：${region.name}。`}
        extra={
          <Button onClick={() => void query.refetch()} disabled={!canRead}>
            刷新
          </Button>
        }
      />

      <Card size="small">
        <Space wrap>
          <Input.Search
            key={keyword}
            allowClear
            placeholder="搜索设备摘要或脱敏主机名"
            aria-label="搜索设备"
            defaultValue={keyword}
            onSearch={(value) => updateParam("keyword", value.trim() || undefined)}
            style={{ width: 280 }}
          />
          <FilterSelect
            ariaLabel="按状态筛选"
            placeholder="全部状态"
            value={status}
            options={DEVICE_STATUS_OPTIONS}
            onChange={(value) => updateParam("status", value)}
            width={160}
          />
        </Space>
      </Card>

      {auditNotice ? (
        <Alert
          type="info"
          showIcon
          closable
          message={auditNotice}
          onClose={() => setAuditNotice(null)}
        />
      ) : null}

      <AsyncPage
        loading={query.isLoading}
        error={query.error}
        forbidden={!canRead}
        forbiddenTitle="无权限访问设备资产"
        loadingLabel="正在加载设备资产…"
        empty={query.data ? query.data.items.length === 0 : false}
        emptyTitle={hasFilter ? "没有符合筛选条件的设备" : "当前数据范围暂无设备"}
        emptyDescription={
          hasFilter
            ? "请调整关键字或状态筛选后重试。"
            : `${tenant.name} / ${region.name} 尚未接入设备。`
        }
        partial={query.data?.partial ?? false}
        failedRegions={query.data?.failedRegions ?? []}
        onRetry={() => void query.refetch()}
      >
        <Suspense fallback={<Skeleton active paragraph={{ rows: 6 }} />}>
          <DeferredTable<DeviceSummary>
            rowKey="deviceIdHash"
            size="middle"
            columns={columns}
            dataSource={query.data?.items ?? []}
            scroll={{ x: 1180 }}
            pagination={{
              current: page,
              pageSize: PAGE_SIZE,
              total: query.data?.total ?? 0,
              showSizeChanger: false,
              onChange: (nextPage) => updateParam("page", String(nextPage)),
            }}
          />
        </Suspense>
      </AsyncPage>
      </Space>
    </AntdApp>
  );
}
