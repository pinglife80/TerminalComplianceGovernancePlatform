import { localized, tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App,
  Alert,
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
import { useEffect, useState } from "react";
import {
  createConfig,
  listConfigs,
  publishConfig,
  rollbackConfig,
  type ConfigRolloutMode,
  type ConfigVersion,
  type ConfigVersionStatus,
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
import { AuditHint } from "../../shared/components/AuditHint";
import { confirmDanger } from "../../shared/components/DangerConfirm";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { useDebouncedValue } from "../../shared/hooks/useDebouncedValue";
import { useUnsavedChanges } from "../../shared/hooks/useUnsavedChanges";
import { useUrlQueryState } from "../../shared/hooks/useUrlQueryState";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const ROLLOUT_OPTIONS: { value: ConfigRolloutMode; label: string }[] = localized([
  { value: "FULL", label: "全量（FULL）" },
  { value: "INCREMENTAL", label: "增量（INCREMENTAL）" },
  { value: "CANARY", label: "灰度（CANARY）" },
  { value: "SCHEDULED", label: "定时（SCHEDULED）" },
]);

const STATUS_OPTIONS: { value: ConfigVersionStatus; label: string }[] = localized([
  { value: "DRAFT", label: "草稿（DRAFT）" },
  { value: "PUBLISHED", label: "已发布（PUBLISHED）" },
  { value: "ARCHIVED", label: "已归档（ARCHIVED）" },
]);

interface ConfigFormState {
  type: string;
  scope: string;
  content: string;
  rolloutMode: ConfigRolloutMode;
  canaryPercent: string;
  effectiveFrom: string;
  effectiveUntil: string;
}

function initialConfigForm(): ConfigFormState {
  return {
    type: "INGESTION",
    scope: "",
    content: '{\n  "batchSize": 100\n}',
    rolloutMode: "FULL",
    canaryPercent: "10",
    effectiveFrom: "",
    effectiveUntil: "",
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
    return tr("配置版本服务暂不可用（503）：__p0__", { p0: error.message });
  }
  if (error instanceof PortalTimeoutError) {
    return tr("配置版本请求超时（504），请稍后重试。");
  }
  return errorMessage(error, fallback);
}

function parseContent(raw: string): Record<string, unknown> {
  const trimmed = raw.trim();
  if (!trimmed) {
    throw new Error(tr("请填写配置正文 JSON 对象。"));
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(trimmed);
  } catch {
    throw new Error(tr("配置正文必须为合法 JSON 对象。"));
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
    throw new Error(tr("配置正文必须为 JSON 对象。"));
  }
  const rejectSecrets = (value: unknown, path: string): void => {
    if (Array.isArray(value)) {
      value.forEach((item, index) => rejectSecrets(item, `${path}[${index}]`));
      return;
    }
    if (value && typeof value === "object") {
      for (const [key, child] of Object.entries(value as Record<string, unknown>)) {
        const lower = key.toLowerCase();
        if (
          ["password", "passwd", "secret", "token", "credential", "api_key", "apikey", "private_key"].some(
            (token) => lower.includes(token),
          )
        ) {
          throw new Error(tr("配置正文禁止包含凭据字段：__p0__.__p1__", { p0: path, p1: key }));
        }
        rejectSecrets(child, `${path}.${key}`);
      }
    }
  };
  rejectSecrets(parsed, "content");
  return parsed as Record<string, unknown>;
}

function toIsoInstant(raw: string, label: string): string | undefined {
  const trimmed = raw.trim();
  if (!trimmed) {
    return undefined;
  }
  const parsed = new Date(trimmed);
  if (Number.isNaN(parsed.getTime())) {
    throw new Error(tr("__p0__必须为合法时间（ISO 8601，例如 2026-12-25T00:00:00Z）。", { p0: label }));
  }
  return parsed.toISOString();
}

function rolloutLabel(mode: string): string {
  return ROLLOUT_OPTIONS.find((item) => item.value === mode)?.label ?? mode;
}

function statusTag(status: ConfigVersionStatus) {
  if (status === "PUBLISHED") {
    return <Tag color="success">{tr("已发布")}</Tag>;
  }
  if (status === "ARCHIVED") {
    return <Tag>{tr("已归档")}</Tag>;
  }
  return <Tag>{tr("草稿")}</Tag>;
}

export default function ConfigsPage() {
  const { tenant, region, role, can } = usePortal();
  const { modal } = App.useApp();
  const queryClient = useQueryClient();
  const canRead = can("config:read");
  const canWrite = can("config:write");

  const urlState = useUrlQueryState();
  const typeFilter = urlState.get("type") ?? "";
  const statusFilter = (urlState.get("status") as ConfigVersionStatus | undefined) ?? undefined;
  const [typeInput, setTypeInput] = useState(typeFilter);
  const debouncedType = useDebouncedValue(typeInput, 300);
  const setTypeFilter = (next: string) => setTypeInput(next);
  const setStatusFilter = (next: ConfigVersionStatus | undefined) =>
    urlState.set("status", next);
  useEffect(() => {
    const normalized = debouncedType.trim();
    if ((urlState.get("type") ?? "") !== normalized) {
      urlState.set("type", normalized || undefined);
    }
  }, [debouncedType, urlState]);
  const [notice, setNotice] = useState<string | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState<ConfigFormState>(() => initialConfigForm());
  const [formError, setFormError] = useState<string | null>(null);
  useUnsavedChanges(modalOpen);

  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const query = useQuery({
    queryKey: ["config-versions", tenant.id, region.id, role.id, typeFilter, statusFilter],
    queryFn: () =>
      listConfigs({
        ...context,
        page: 1,
        pageSize: 100,
        type: typeFilter.trim() || undefined,
        status: statusFilter,
      }),
    enabled: canRead,
  });
  const configs = query.data?.items ?? [];

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ["config-versions"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
  };

  const createMutation = useMutation({
    mutationFn: () => {
      const content = parseContent(form.content);
      const rolloutMode = form.rolloutMode;
      const canaryPercent =
        rolloutMode === "CANARY" ? Number(form.canaryPercent) : undefined;
      if (
        rolloutMode === "CANARY" &&
        (!Number.isInteger(canaryPercent) || (canaryPercent ?? 0) < 1 || (canaryPercent ?? 0) > 100)
      ) {
        throw new Error(tr("灰度比例必须为 1-100 的整数。"));
      }
      const effectiveFrom = toIsoInstant(form.effectiveFrom, tr("生效开始时间"));
      const effectiveUntil = toIsoInstant(form.effectiveUntil, tr("生效结束时间"));
      if (rolloutMode === "SCHEDULED" && !effectiveFrom) {
        throw new Error(tr("定时模式必须填写生效开始时间。"));
      }
      return createConfig({
        ...context,
        type: form.type.trim(),
        scope: form.scope.trim() || undefined,
        content,
        rolloutMode,
        canaryPercent,
        effectiveFrom,
        effectiveUntil,
      });
    },
    onSuccess: (outcome) => {
      setModalOpen(false);
      setFormError(null);
      setNotice(
        tr("配置 __p0__/__p1__ v__p2__ 草稿已创建（__p3__，checksum __p4__…）；已写入 config.create 审计。", { p0: outcome.data.type, p1: outcome.data.scope, p2: outcome.data.version, p3: rolloutLabel(outcome.data.rolloutMode), p4: outcome.data.checksum.slice(0, 12) }),
      );
      message.success(tr("配置草稿已创建"));
      invalidateAll();
    },
    onError: (error) => {
      const text = errorText(error, tr("配置草稿创建失败"));
      setFormError(text);
      message.error(text);
    },
  });

  const publishMutation = useMutation({
    mutationFn: (config: ConfigVersion) =>
      publishConfig({ ...context, configId: config.configId }),
    onSuccess: (outcome) => {
      setNotice(
        tr("配置 __p0__/__p1__ v__p2__ 已发布（发布人 __p3__）；已写入 config.publish 审计。", { p0: outcome.data.type, p1: outcome.data.scope, p2: outcome.data.version, p3: outcome.data.publishedBy ?? "—" }),
      );
      message.success(tr("配置版本已发布"));
      invalidateAll();
    },
    onError: (error) => {
      const text = errorText(error, tr("配置版本发布失败"));
      setNotice(text);
      message.error(text);
    },
  });

  const rollbackMutation = useMutation({
    mutationFn: (config: ConfigVersion) =>
      rollbackConfig({ ...context, configId: config.configId }),
    onSuccess: (outcome, target) => {
      setNotice(
        tr("配置 __p0__/__p1__ 已回滚到 v__p2__ 内容并生成 v__p3__（__p4__）；已写入 config.rollback 审计。", { p0: outcome.data.type, p1: outcome.data.scope, p2: target.version, p3: outcome.data.version, p4: outcome.data.status }),
      );
      message.success(tr("配置版本已回滚"));
      invalidateAll();
    },
    onError: (error) => {
      const text = errorText(error, tr("配置版本回滚失败"));
      setNotice(text);
      message.error(text);
    },
  });

  const openModal = () => {
    setForm(initialConfigForm());
    setFormError(null);
    setModalOpen(true);
  };

  const submitForm = () => {
    if (!form.type.trim()) {
      setFormError(tr("请填写配置类型（1-64 字符，字母开头）。"));
      return;
    }
    try {
      parseContent(form.content);
      if (form.rolloutMode === "SCHEDULED" && !form.effectiveFrom.trim()) {
        setFormError(tr("定时模式必须填写生效开始时间。"));
        return;
      }
      const from = toIsoInstant(form.effectiveFrom, tr("生效开始时间"));
      const until = toIsoInstant(form.effectiveUntil, tr("生效结束时间"));
      if (from && until && new Date(until) <= new Date(from)) {
        setFormError(tr("生效结束时间必须晚于生效开始时间。"));
        return;
      }
      if (form.rolloutMode === "CANARY") {
        const percent = Number(form.canaryPercent);
        if (!Number.isInteger(percent) || percent < 1 || percent > 100) {
          setFormError(tr("灰度比例必须为 1-100 的整数。"));
          return;
        }
      }
    } catch (error) {
      setFormError(error instanceof Error ? error.message : tr("配置正文非法"));
      return;
    }
    setFormError(null);
    createMutation.mutate();
  };

  const columns: DataTableColumn<ConfigVersion>[] = [
    {
      key: "config",
      title: tr("配置类型 / 范围"),
      width: 240,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text strong>{record.type}</Typography.Text>
          <Typography.Text code>{record.scope}</Typography.Text>
          <Typography.Text type="secondary">{record.contentRef}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "version",
      title: tr("版本 / 校验和"),
      width: 200,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <span>v{record.version}</span>
          <Typography.Text code title={record.checksum}>
            {record.checksum.slice(0, 16)}…
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "rollout",
      title: tr("下发模式"),
      width: 180,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Tag color={record.rolloutMode === "CANARY" ? "purple" : "blue"}>
            {rolloutLabel(record.rolloutMode)}
          </Tag>
          {record.canaryPercent != null ? (
            <Typography.Text type="secondary">{tr("灰度 ")}{record.canaryPercent}%</Typography.Text>
          ) : null}
          {record.effectiveFrom ? (
            <Typography.Text type="secondary">
              {formatDateTime(record.effectiveFrom)} →{" "}
              {record.effectiveUntil ? formatDateTime(record.effectiveUntil) : tr("长期")}
            </Typography.Text>
          ) : null}
        </Space>
      ),
    },
    {
      key: "content",
      title: tr("正文键"),
      render: (record) => (
        <Typography.Text>
          {Object.keys(record.content ?? {}).sort().join(", ") || "—"}
        </Typography.Text>
      ),
    },
    {
      key: "status",
      title: tr("状态 / 轨迹"),
      width: 200,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          {statusTag(record.status)}
          <Typography.Text type="secondary">
            {tr("创建：")}{record.createdBy} · {formatDateTime(record.createdAt)}
          </Typography.Text>
          {record.publishedAt ? (
            <Typography.Text type="secondary">
              {tr("发布：")}{record.publishedBy ?? "—"} · {formatDateTime(record.publishedAt)}
            </Typography.Text>
          ) : null}
        </Space>
      ),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 210,
      render: (record) => (
        <Space size="small" wrap>
          <Button
            size="small"
            disabled={
              !canWrite || record.status !== "DRAFT" || publishMutation.isPending
            }
            onClick={() =>
              confirmDanger(modal, {
                title: tr("确认发布配置 __p0__/__p1__ v__p2__？", { p0: record.type, p1: record.scope, p2: record.version }),
                impact: tr("发布后该配置版本立即生效并下发区域，影响当前区域匹配设备；已发布版本不可直接修改。"),
                auditAction: "config.publish",
                okText: tr("确认发布"),
                reasonRequired: true,
                onConfirm: async () => {
                  await publishMutation.mutateAsync(record);
                },
              })
            }
          >
            {tr("发布")}</Button>
          <Button
            size="small"
            disabled={
              !canWrite || record.status === "DRAFT" || rollbackMutation.isPending
            }
            onClick={() =>
              confirmDanger(modal, {
                title: tr("确认回滚配置到 v__p0__？", { p0: record.version }),
                impact: tr("将按历史版本内容生成新的生效版本并下发区域，原版本历史保留；该操作会生成新的版本记录。"),
                auditAction: "config.rollback",
                okText: tr("确认回滚"),
                reasonRequired: true,
                irreversible: true,
                onConfirm: async () => {
                  await rollbackMutation.mutateAsync(record);
                },
              })
            }
          >
            {tr("回滚到此版本")}</Button>
        </Space>
      ),
    },
  ];

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.configs"
        description={tr("配置按类型与范围版本化（版本号单调递增）、规范化 checksum 与内容引用、全量/增量/灰度/定时下发元数据与发布轨迹审计。")}
        extra={
          <Button type="primary" disabled={!canWrite} onClick={openModal}>
            {tr("新建配置草稿")}</Button>
        }
      />
      {!canWrite ? (
        <Alert type="info" showIcon title={tr("当前角色只读：仅可查看配置版本，发布由管理员执行。")} />
      ) : null}
      {notice ? <Alert type="success" showIcon title={notice} /> : null}
      <Card
        title={tr("配置版本列表")}
        extra={
          <Space wrap>
            <Input
              aria-label={tr("按类型过滤配置")}
              placeholder={tr("配置类型（如 INGESTION）")}
              value={typeFilter}
              allowClear
              style={{ width: 200 }}
              onChange={(event) => setTypeFilter(event.target.value)}
            />
            <select
              aria-label={tr("按状态过滤配置")}
              style={{ height: 32, minWidth: 160, padding: "0 8px" }}
              value={statusFilter ?? ""}
              onChange={(event) =>
                setStatusFilter((event.target.value || undefined) as ConfigVersionStatus | undefined)
              }
            >
              <option value="">{tr("全部状态")}</option>
              {STATUS_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </Space>
        }
      >
        <AsyncPage
          loading={canRead && query.isPending}
          error={query.error}
          forbidden={!canRead}
          forbiddenTitle={tr("无权限访问配置版本管理")}
          loadingLabel={tr("正在加载配置版本…")}
          empty={!query.isPending && !query.error && configs.length === 0}
          emptyTitle={tr("当前区域暂无配置版本")}
          emptyDescription={tr("管理员可点击「新建配置草稿」创建版本化配置并发布下发。")}
          partial={Boolean((query.data as { partial?: boolean } | undefined)?.partial)}
          failedRegions={((
            query.data as { failedRegions?: string[] } | undefined
          )?.failedRegions) ?? []}
          onRetry={() => {
            void query.refetch();
          }}
        >
          <DataTable<ConfigVersion>
            caption={tr("配置版本列表")}
            columns={columns}
            rows={configs}
            rowKey={(record) => record.configId}
            page={1}
            pageSize={Math.max(configs.length, 20)}
            total={configs.length}
            onPageChange={() => undefined}
          />
        </AsyncPage>
      </Card>

      <Modal
        title={tr("新建配置草稿")}
        open={modalOpen}
        onCancel={() => setModalOpen(false)}
        onOk={submitForm}
        okText={tr("创建配置草稿")}
        confirmLoading={createMutation.isPending}
        destroyOnHidden
      >
        <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
          <div>
            <label htmlFor="config-type">{tr("配置类型")}</label>
            <Input
              id="config-type"
              value={form.type}
              placeholder="INGESTION / DETECTION / ALERTING"
              onChange={(event) =>
                setForm((current) => ({ ...current, type: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="config-scope">{tr("作用范围（可选）")}</label>
            <Input
              id="config-scope"
              value={form.scope}
              placeholder={tr("缺省为 region:__p0__", { p0: region.id })}
              onChange={(event) =>
                setForm((current) => ({ ...current, scope: event.target.value }))
              }
            />
          </div>
          <div>
            <label htmlFor="config-rollout">{tr("下发模式")}</label>
            <Select
              id="config-rollout"
              style={{ width: "100%" }}
              value={form.rolloutMode}
              options={ROLLOUT_OPTIONS}
              onChange={(value) =>
                setForm((current) => ({ ...current, rolloutMode: value }))
              }
            />
          </div>
          {form.rolloutMode === "CANARY" ? (
            <div>
              <label htmlFor="config-canary">{tr("灰度比例（1-100）")}</label>
              <Input
                id="config-canary"
                value={form.canaryPercent}
                onChange={(event) =>
                  setForm((current) => ({ ...current, canaryPercent: event.target.value }))
                }
              />
            </div>
          ) : null}
          {form.rolloutMode === "SCHEDULED" || form.rolloutMode === "CANARY" ? (
            <>
              <div>
                <label htmlFor="config-from">{tr("生效开始时间（ISO 8601）")}</label>
                <Input
                  id="config-from"
                  value={form.effectiveFrom}
                  placeholder="2026-12-25T00:00:00Z"
                  onChange={(event) =>
                    setForm((current) => ({ ...current, effectiveFrom: event.target.value }))
                  }
                />
              </div>
              <div>
                <label htmlFor="config-until">{tr("生效结束时间（可选）")}</label>
                <Input
                  id="config-until"
                  value={form.effectiveUntil}
                  placeholder="2027-01-01T00:00:00Z"
                  onChange={(event) =>
                    setForm((current) => ({ ...current, effectiveUntil: event.target.value }))
                  }
                />
              </div>
            </>
          ) : null}
          <div>
            <label htmlFor="config-content">{tr("配置正文（JSON 对象，禁止内嵌凭据）")}</label>
            <Input.TextArea
              id="config-content"
              rows={6}
              value={form.content}
              onChange={(event) =>
                setForm((current) => ({ ...current, content: event.target.value }))
              }
            />
          </div>
          {formError ? <Alert type="error" showIcon title={formError} /> : null}
          <AuditHint action="config.create" />
        </Space>
      </Modal>
    </Space>
  );
}
