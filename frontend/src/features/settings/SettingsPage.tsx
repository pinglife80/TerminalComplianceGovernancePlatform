import { localized, tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Alert,
  Button,
  Card,
  Descriptions,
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
  createTenantGovernance,
  getTenantGovernance,
  updateRegionGovernance,
  type CrossBorderPolicy,
  type GovernanceStatus,
  type RegionView,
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
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";
import PortalAppearancePanel from "./PortalAppearancePanel";

const CROSS_BORDER_OPTIONS: { value: CrossBorderPolicy; label: string }[] = localized([
  { value: "ALLOW", label: "允许（ALLOW）" },
  { value: "DENY", label: "禁止（DENY）" },
  { value: "REVIEW", label: "需复核（REVIEW）" },
]);

const STATUS_OPTIONS: { value: GovernanceStatus; label: string }[] = localized([
  { value: "ACTIVE", label: "生效中（ACTIVE）" },
  { value: "SUSPENDED", label: "已暂停（SUSPENDED）" },
]);

interface RegionFormState {
  name: string;
  timezone: string;
  dataRetentionDays: string;
  crossBorderPolicy: CrossBorderPolicy;
  status: GovernanceStatus;
}

interface TenantFormState {
  name: string;
  regionName: string;
  timezone: string;
  dataRetentionDays: string;
  crossBorderPolicy: CrossBorderPolicy;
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
    return tr("治理服务暂不可用（503）：__p0__", { p0: error.message });
  }
  if (error instanceof PortalTimeoutError) {
    return tr("治理配置请求超时（504），请稍后重试。");
  }
  return errorMessage(error, fallback);
}

export default function SettingsPage() {
  const { tenant, region, role, can } = usePortal();
  const queryClient = useQueryClient();
  const canRead = can("tenant:read");
  const canCreateTenant = can("tenant:write");
  const canWriteRegion = can("region:write");

  const [notice, setNotice] = useState<string | null>(null);
  const [tenantModalOpen, setTenantModalOpen] = useState(false);
  const [tenantForm, setTenantForm] = useState<TenantFormState>({
    name: "",
    regionName: "",
    timezone: "Asia/Shanghai",
    dataRetentionDays: "365",
    crossBorderPolicy: "DENY",
  });
  const [tenantError, setTenantError] = useState<string | null>(null);
  const [regionModalOpen, setRegionModalOpen] = useState(false);
  const [regionForm, setRegionForm] = useState<RegionFormState>({
    name: "",
    timezone: "UTC",
    dataRetentionDays: "365",
    crossBorderPolicy: "DENY",
    status: "ACTIVE",
  });
  const [regionError, setRegionError] = useState<string | null>(null);

  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const query = useQuery({
    queryKey: ["tenant-governance", tenant.id, region.id, role.id],
    queryFn: () => getTenantGovernance(context),
    enabled: canRead,
  });

  const tenantView = query.data?.items[0];
  const regions = tenantView?.regions ?? [];
  const currentRegion =
    regions.find((item) => item.regionId === region.id) ?? regions[0] ?? null;

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ["tenant-governance"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
  };

  const createTenantMutation = useMutation({
    mutationFn: () =>
      createTenantGovernance({
        ...context,
        name: tenantForm.name.trim(),
        regionName: tenantForm.regionName.trim() || undefined,
        timezone: tenantForm.timezone.trim(),
        dataRetentionDays: Number(tenantForm.dataRetentionDays),
        crossBorderPolicy: tenantForm.crossBorderPolicy,
      }),
    onSuccess: (outcome) => {
      setTenantModalOpen(false);
      setTenantError(null);
      setNotice(
        tr("租户 __p0__ 已初始化（版本 v__p1__），区域 __p2__ 个；初始化已写入审计。", { p0: outcome.data.name, p1: outcome.data.version, p2: outcome.data.regions.length }),
      );
      message.success(tr("租户已初始化"));
      invalidateAll();
    },
    onError: (error) => {
      const text = errorText(error, tr("租户初始化失败"));
      setTenantError(text);
      message.error(text);
    },
  });

  const updateRegionMutation = useMutation({
    mutationFn: () =>
      updateRegionGovernance({
        ...context,
        targetRegionId: currentRegion?.regionId ?? region.id,
        name: regionForm.name.trim(),
        timezone: regionForm.timezone.trim(),
        dataRetentionDays: Number(regionForm.dataRetentionDays),
        crossBorderPolicy: regionForm.crossBorderPolicy,
        status: regionForm.status,
      }),
    onSuccess: (outcome) => {
      setRegionModalOpen(false);
      setRegionError(null);
      setNotice(
        tr("区域 __p0__ 已更新到 v__p1__：时区 __p2__，留存 __p3__ 天，跨境策略 __p4__，状态 __p5__。", { p0: outcome.data.name, p1: outcome.data.version, p2: outcome.data.timezone, p3: outcome.data.dataRetentionDays, p4: outcome.data.crossBorderPolicy, p5: outcome.data.status }),
      );
      message.success(tr("区域治理配置已保存"));
      invalidateAll();
    },
    onError: (error) => {
      const text = errorText(error, tr("区域配置保存失败"));
      setRegionError(text);
      message.error(text);
    },
  });

  const openTenantModal = () => {
    setTenantForm({
      name: tenantView?.name && tenantView.version > 0 ? tenantView.name : tenant.name,
      regionName: currentRegion?.name && currentRegion.version > 0 ? currentRegion.name : region.name,
      timezone: currentRegion?.timezone ?? "Asia/Shanghai",
      dataRetentionDays: String(currentRegion?.dataRetentionDays ?? 365),
      crossBorderPolicy: currentRegion?.crossBorderPolicy ?? "DENY",
    });
    setTenantError(null);
    setTenantModalOpen(true);
  };

  const openRegionModal = (target: RegionView) => {
    setRegionForm({
      name: target.name,
      timezone: target.timezone,
      dataRetentionDays: String(target.dataRetentionDays),
      crossBorderPolicy: target.crossBorderPolicy,
      status: target.status,
    });
    setRegionError(null);
    setRegionModalOpen(true);
  };

  const submitTenant = () => {
    if (!tenantForm.name.trim()) {
      setTenantError(tr("请填写租户名称（1-128 字符）。"));
      return;
    }
    const days = Number(tenantForm.dataRetentionDays);
    if (!Number.isInteger(days) || days < 1 || days > 3650) {
      setTenantError(tr("数据留存天数必须为 1-3650 的整数。"));
      return;
    }
    setTenantError(null);
    createTenantMutation.mutate();
  };

  const submitRegion = () => {
    if (!regionForm.name.trim()) {
      setRegionError(tr("请填写区域名称（1-128 字符）。"));
      return;
    }
    if (!regionForm.timezone.trim()) {
      setRegionError(tr("请填写 IANA 时区标识（例如 Asia/Shanghai）。"));
      return;
    }
    const days = Number(regionForm.dataRetentionDays);
    if (!Number.isInteger(days) || days < 1 || days > 3650) {
      setRegionError(tr("数据留存天数必须为 1-3650 的整数。"));
      return;
    }
    setRegionError(null);
    updateRegionMutation.mutate();
  };

  const columns: DataTableColumn<RegionView>[] = [
    {
      key: "region",
      title: tr("区域"),
      width: 240,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text strong>{record.name}</Typography.Text>
          <Typography.Text code>{record.regionId}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "timezone",
      title: tr("时区"),
      width: 150,
      render: (record) => <Tag>{record.timezone}</Tag>,
    },
    {
      key: "retention",
      title: tr("数据留存"),
      width: 120,
      render: (record) => tr("__p0__ 天", { p0: record.dataRetentionDays }),
    },
    {
      key: "crossBorder",
      title: tr("跨境策略"),
      width: 140,
      render: (record) => (
        <Tag color={record.crossBorderPolicy === "ALLOW" ? "orange" : "blue"}>
          {CROSS_BORDER_OPTIONS.find(
            (option) => option.value === record.crossBorderPolicy,
          )?.label ?? record.crossBorderPolicy}
        </Tag>
      ),
    },
    {
      key: "status",
      title: tr("状态"),
      width: 120,
      render: (record) => (
        <Tag color={record.status === "ACTIVE" ? "success" : "default"}>
          {record.status === "ACTIVE" ? tr("生效中") : tr("已暂停")}
        </Tag>
      ),
    },
    {
      key: "version",
      title: tr("版本 / 更新"),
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
      width: 150,
      render: (record) =>
        record.regionId === region.id ? (
          <Button
            size="small"
            disabled={!canWriteRegion}
            onClick={() => openRegionModal(record)}
          >
            {tr("编辑当前区域")}</Button>
        ) : (
          <Typography.Text type="secondary">{tr("切换区域后可编辑")}</Typography.Text>
        ),
    },
  ];

  const readOnly = !canCreateTenant && !canWriteRegion;

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.settings"
        description={tr("租户与区域治理配置：时区、数据留存天数、跨境策略与启停状态；跨区域访问受数据域约束并写入审计。")}
        extra={
          <Button
            type="primary"
            disabled={!canCreateTenant || (tenantView?.version ?? 0) > 0}
            onClick={openTenantModal}
          >
            {tr("初始化租户")}</Button>
        }
      />
      {readOnly ? <Alert type="info" showIcon title={tr("当前角色只读：仅可查看租户与区域治理配置。")} /> : null}
      {notice ? <Alert type="success" showIcon title={notice} /> : null}
      <PortalAppearancePanel key={`${tenant.id}-${region.id}`} />
      <Card title={tr("租户与区域治理")}>
        <AsyncPage
          loading={canRead && query.isPending}
          error={query.error}
          forbidden={!canRead}
          forbiddenTitle={tr("无权限访问系统设置")}
          loadingLabel={tr("正在加载租户与区域治理配置…")}
          empty={!query.isPending && !query.error && !tenantView}
          emptyTitle={tr("暂无租户治理配置")}
          emptyDescription={tr("当前租户尚未初始化，管理员可点击「初始化租户」提交治理配置。")}
          partial={Boolean((query.data as { partial?: boolean } | undefined)?.partial)}
          failedRegions={((
            query.data as { failedRegions?: string[] } | undefined
          )?.failedRegions) ?? []}
          onRetry={() => {
            void query.refetch();
          }}
        >
          {tenantView && currentRegion ? (
            <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
              {currentRegion.version === 0 ? (
                <Alert
                  type="warning"
                  showIcon
                  title={tr("当前租户/区域尚未初始化，展示默认治理配置（version=0）。")}
                  description={tr("管理员可初始化租户并提交区域时区、数据留存与跨境策略；保存后版本号递增并写入 tenant.create / region.update 审计。")}
                />
              ) : null}
              <Descriptions title={tr("当前租户")} size="small" column={{ xs: 1, sm: 2 }} bordered>
                <Descriptions.Item label={tr("租户名称")}>{tenantView.name}</Descriptions.Item>
                <Descriptions.Item label={tr("租户 ID")}>{tenantView.tenantId}</Descriptions.Item>
                <Descriptions.Item label={tr("状态")}>
                  <Tag color={tenantView.status === "ACTIVE" ? "success" : "default"}>
                    {tenantView.status}
                  </Tag>
                </Descriptions.Item>
                <Descriptions.Item label={tr("版本")}>v{tenantView.version}</Descriptions.Item>
                <Descriptions.Item label={tr("最近更新")}>
                  {tenantView.updatedBy} · {formatDateTime(tenantView.updatedAt)}
                </Descriptions.Item>
              </Descriptions>
              <DataTable<RegionView>
                caption={tr("区域治理配置")}
                columns={columns}
                rows={regions}
                rowKey={(record) => record.regionId}
                page={1}
                pageSize={Math.max(regions.length, 20)}
                total={regions.length}
                onPageChange={() => undefined}
              />
            </Space>
          ) : null}
        </AsyncPage>
      </Card>

      <Modal
        title={tr("初始化当前租户")}
        open={tenantModalOpen}
        onCancel={() => setTenantModalOpen(false)}
        onOk={submitTenant}
        okText={tr("提交初始化")}
        confirmLoading={createTenantMutation.isPending}
        destroyOnHidden
      >
        <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
          <div>
            <label htmlFor="tenant-name">{tr("租户名称")}</label>
            <Input
              id="tenant-name"
              value={tenantForm.name}
              onChange={(event) =>
                setTenantForm((current) => ({ ...current, name: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="tenant-region-name">{tr("区域名称")}</label>
            <Input
              id="tenant-region-name"
              value={tenantForm.regionName}
              onChange={(event) =>
                setTenantForm((current) => ({ ...current, regionName: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="tenant-timezone">{tr("时区（IANA）")}</label>
            <Input
              id="tenant-timezone"
              value={tenantForm.timezone}
              onChange={(event) =>
                setTenantForm((current) => ({ ...current, timezone: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="tenant-retention">{tr("数据留存天数")}</label>
            <Input
              id="tenant-retention"
              value={tenantForm.dataRetentionDays}
              onChange={(event) =>
                setTenantForm((current) => ({
                  ...current,
                  dataRetentionDays: event.target.value,
                }))
              }
            />
          </div>
          <div>
            <label htmlFor="tenant-cross-border">{tr("跨境策略")}</label>
            <Select
              id="tenant-cross-border"
              style={{ width: "100%" }}
              value={tenantForm.crossBorderPolicy}
              options={CROSS_BORDER_OPTIONS}
              onChange={(value) =>
                setTenantForm((current) => ({ ...current, crossBorderPolicy: value }))
              }
            />
          </div>
          {tenantError ? <Alert type="error" showIcon title={tenantError} /> : null}
        </Space>
      </Modal>

      <Modal
        title={tr("编辑当前区域")}
        open={regionModalOpen}
        onCancel={() => setRegionModalOpen(false)}
        onOk={submitRegion}
        okText={tr("保存区域配置")}
        confirmLoading={updateRegionMutation.isPending}
        destroyOnHidden
      >
        <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
          <div>
            <label htmlFor="region-name">{tr("区域名称")}</label>
            <Input
              id="region-name"
              value={regionForm.name}
              onChange={(event) =>
                setRegionForm((current) => ({ ...current, name: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="region-timezone">{tr("时区（IANA）")}</label>
            <Input
              id="region-timezone"
              value={regionForm.timezone}
              onChange={(event) =>
                setRegionForm((current) => ({ ...current, timezone: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="region-retention">{tr("数据留存天数")}</label>
            <Input
              id="region-retention"
              value={regionForm.dataRetentionDays}
              onChange={(event) =>
                setRegionForm((current) => ({
                  ...current,
                  dataRetentionDays: event.target.value,
                }))
              }
            />
          </div>
          <div>
            <label htmlFor="region-cross-border">{tr("跨境策略")}</label>
            <Select
              id="region-cross-border"
              style={{ width: "100%" }}
              value={regionForm.crossBorderPolicy}
              options={CROSS_BORDER_OPTIONS}
              onChange={(value) =>
                setRegionForm((current) => ({ ...current, crossBorderPolicy: value }))
              }
            />
          </div>
          <div>
            <label htmlFor="region-status">{tr("区域状态")}</label>
            <Select
              id="region-status"
              style={{ width: "100%" }}
              value={regionForm.status}
              options={STATUS_OPTIONS}
              onChange={(value) =>
                setRegionForm((current) => ({ ...current, status: value }))
              }
            />
          </div>
          {regionError ? <Alert type="error" showIcon title={regionError} /> : null}
        </Space>
      </Modal>
    </Space>
  );
}
