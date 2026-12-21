import { useQuery } from "@tanstack/react-query";
import { Alert, App as AntdApp, Button, Card, Input, Space, Tag, Typography } from "antd";
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import {
  listDevices,
  parsePageState,
  revealDeviceSensitive,
  type DeviceStatus,
  type DeviceSummary,
} from "../../shared/api/bffClient";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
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
  const { tenant, region, role, can } = usePortal();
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
    queryKey: ["devices", tenant.id, region.id, role.id, state, status, keyword, page],
    queryFn: () =>
      listDevices({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        state,
        status,
        keyword,
        page,
        pageSize: PAGE_SIZE,
      }),
    enabled: canRead,
  });

  const columns: DataTableColumn<DeviceSummary>[] = [
    {
      key: "deviceIdHash",
      title: "设备摘要",
      width: 220,
      render: (record) => (
        <Typography.Text code title={record.deviceIdHash}>
          {truncateHash(record.deviceIdHash)}
        </Typography.Text>
      ),
    },
    {
      key: "hostname",
      title: "主机名（L3 脱敏）",
      width: 260,
      render: (record) => (
        <SensitiveValue
          label="主机名"
          masked={record.hostnameMasked}
          canReveal={canRevealSensitive}
          permission="device:sensitive:read"
          onReveal={async () =>
            (
              await revealDeviceSensitive({
                tenantId: tenant.id,
                regionId: region.id,
                role: role.id,
                deviceIdHash: record.deviceIdHash,
                field: "hostname",
              })
            ).value
          }
          onAudited={setAuditNotice}
        />
      ),
    },
    {
      key: "ip",
      title: "IP 地址（L3 脱敏）",
      width: 260,
      render: (record) => (
        <SensitiveValue
          label="IP 地址"
          masked={record.ipMasked}
          canReveal={canRevealSensitive}
          permission="device:sensitive:read"
          onReveal={async () =>
            (
              await revealDeviceSensitive({
                tenantId: tenant.id,
                regionId: region.id,
                role: role.id,
                deviceIdHash: record.deviceIdHash,
                field: "ip",
              })
            ).value
          }
          onAudited={setAuditNotice}
        />
      ),
    },
    {
      key: "status",
      title: "状态",
      width: 110,
      render: (record) => (
        <Tag color={DEVICE_STATUS_COLORS[record.status]}>
          {DEVICE_STATUS_LABELS[record.status]}
        </Tag>
      ),
    },
    {
      key: "riskLevel",
      title: "风险等级",
      width: 110,
      render: (record) => (
        <Tag color={RISK_LEVEL_COLORS[record.riskLevel]}>
          {RISK_LEVEL_LABELS[record.riskLevel]}
        </Tag>
      ),
    },
    {
      key: "lastSeenAt",
      title: "最近上报",
      width: 210,
      render: (record) => formatDateTime(record.lastSeenAt),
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
        <DataTable<DeviceSummary>
          caption="设备资产列表"
          columns={columns}
          rows={query.data?.items ?? []}
          rowKey={(record) => record.deviceIdHash}
          page={page}
          pageSize={PAGE_SIZE}
          total={query.data?.total ?? 0}
          onPageChange={(nextPage) => updateParam("page", String(nextPage))}
        />
      </AsyncPage>
      </Space>
    </AntdApp>
  );
}
