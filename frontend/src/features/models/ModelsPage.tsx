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
} from "antd";
import { useState } from "react";
import { Link } from "react-router-dom";
import {
  getGovernanceModel,
  listGovernanceModels,
  publishGovernanceModel,
  recordGovernanceModelDrift,
  registerGovernanceModel,
  resolveGovernanceModelRouting,
  rollbackGovernanceModel,
  type ModelDriftResult,
  type ModelGovernanceDriftRecord,
  type ModelGovernanceSummary,
  type ModelGovernanceVersion,
  type ModelPublishInput,
  type ModelRegisterInput,
  type ModelRoutingView,
} from "../../shared/api/bffClient";
import { PortalApiError, errorMessage } from "../../shared/api/errors";
import { ApiErrorNotice } from "../../shared/components/ApiErrorNotice";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { useUrlQueryState } from "../../shared/hooks/useUrlQueryState";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { InfoNotice } from "../../shared/components/InfoNotice";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime, truncateHash } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const PAGE_SIZE = 20;

const MODEL_STATUS_LABELS: Record<string, string> = localized({
  CANDIDATE: "候选",
  CANARY: "灰度",
  PRODUCTION: "生产",
  RETIRED: "已退役",
});

const MODEL_STATUS_COLORS: Record<string, string> = {
  CANDIDATE: "default",
  CANARY: "blue",
  PRODUCTION: "success",
  RETIRED: "default",
};

const DRIFT_ACTION_LABELS: Record<string, string> = localized({
  NONE: "无",
  ALERT: "告警",
  ROLLBACK: "回滚生产",
  ROLLBACK_CANARY: "回滚灰度",
});

const MODEL_NAME_PATTERN = /^[a-z][a-z0-9._-]{1,127}$/;
const CHECKSUM_PATTERN = /^[0-9a-f]{64}$/;

interface ActionNotice {
  kind: "register" | "publish" | "rollback" | "drift";
  text: string;
  modelName: string;
}

function actionErrorText(error: unknown): string {
  if (error instanceof PortalApiError) {
    const code = error.code ?? String(error.status);
    const trace = error.traceId ? `（traceId: ${error.traceId}）` : "";
    return `${code}：${error.message}${trace}`;
  }
  return errorMessage(error, tr("模型治理操作失败，请稍后重试。"));
}

function parsePositiveInteger(raw: string, label: string): number | null {
  const value = raw.trim();
  if (!value) {
    return null;
  }
  if (!/^\d+$/.test(value)) {
    throw new Error(tr("__p0__必须为正整数", { p0: label }));
  }
  const parsed = Number(value);
  if (!Number.isSafeInteger(parsed) || parsed < 1) {
    throw new Error(tr("__p0__必须为正整数", { p0: label }));
  }
  return parsed;
}

function parseNonNegativeNumber(raw: string, label: string): number {
  const value = raw.trim();
  if (!value) {
    throw new Error(tr("__p0__不能为空", { p0: label }));
  }
  const parsed = Number(value);
  if (!Number.isFinite(parsed) || parsed < 0) {
    throw new Error(tr("__p0__必须为非负有限数值", { p0: label }));
  }
  return parsed;
}

function splitGroups(raw: string): string[] {
  return raw
    .split(/[,，\s]+/)
    .map((item) => item.trim())
    .filter((item) => item.length > 0);
}

function formatJson(value: Record<string, unknown> | undefined): string {
  if (!value || Object.keys(value).length === 0) {
    return "—";
  }
  try {
    return JSON.stringify(value);
  } catch {
    return "—";
  }
}

export default function ModelsPage() {
  const { tenant, region, role, can } = usePortal();
  const queryClient = useQueryClient();
  const canRead = can("model:read");
  const canWrite = can("model:write");
  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const urlState = useUrlQueryState();
  const listPage = urlState.getNumber("page", 1);
  const selectedName = urlState.get("model");
  const setListPage = (next: number) => urlState.set("page", next > 1 ? next : undefined);
  const setSelectedName = (name: string | null) => urlState.set("model", name ?? undefined);
  const [actionError, setActionError] = useState<string | null>(null);
  const [notice, setNotice] = useState<ActionNotice | null>(null);
  const [routingResult, setRoutingResult] = useState<ModelRoutingView | null>(null);

  const [registerName, setRegisterName] = useState("");
  const [registerVersion, setRegisterVersion] = useState("");
  const [registerGroupKey, setRegisterGroupKey] = useState("");
  const [registerFeatureVersion, setRegisterFeatureVersion] = useState("");
  const [registerChecksum, setRegisterChecksum] = useState("");
  const [registerSignature, setRegisterSignature] = useState("");
  const [registerOwner, setRegisterOwner] = useState("");
  const [registerMetrics, setRegisterMetrics] = useState("{}");

  const [publishVersion, setPublishVersion] = useState("");
  const [publishMode, setPublishMode] = useState<ModelPublishInput["mode"]>("CANARY");
  const [publishGroups, setPublishGroups] = useState("");
  const [publishPercent, setPublishPercent] = useState("");

  const [rollbackVersion, setRollbackVersion] = useState("");
  const [rollbackReason, setRollbackReason] = useState("");

  const [driftVersion, setDriftVersion] = useState("");
  const [driftPsi, setDriftPsi] = useState("");
  const [driftKl, setDriftKl] = useState("");
  const [driftThresholdPsi, setDriftThresholdPsi] = useState("");
  const [driftThresholdKl, setDriftThresholdKl] = useState("");
  const [driftFeatureVersion, setDriftFeatureVersion] = useState("");

  const [routingGroup, setRoutingGroup] = useState("");

  const listQuery = useQuery({
    queryKey: ["governance-models", tenant.id, region.id, role.id, listPage],
    queryFn: () => listGovernanceModels({ ...context, page: listPage, pageSize: PAGE_SIZE }),
    enabled: canRead,
  });

  const models = listQuery.data?.items ?? [];
  const activeName = selectedName ?? models[0]?.name ?? null;

  const detailQuery = useQuery({
    queryKey: ["governance-models", tenant.id, region.id, role.id, "detail", activeName],
    queryFn: () => getGovernanceModel({ ...context, name: activeName as string }),
    enabled: canRead && Boolean(activeName),
  });

  const detail = detailQuery.data;
  const invalidateModels = () => {
    void queryClient.invalidateQueries({
      queryKey: ["governance-models", tenant.id, region.id, role.id],
    });
  };

  const registerMutation = useMutation({
    mutationFn: (input: ModelRegisterInput) =>
      registerGovernanceModel({ ...context, input }),
    onSuccess: (outcome) => {
      setActionError(null);
      setNotice({
        kind: "register",
        modelName: outcome.data.name,
        text: tr("模型版本已注册（写入 model.register 审计）：__p0__，当前版本数 __p1__。", { p0: outcome.data.name, p1: outcome.data.versions.length }),
      });
      setSelectedName(outcome.data.name);
      invalidateModels();
    },
    onError: (error) => setActionError(actionErrorText(error)),
  });

  const publishMutation = useMutation({
    mutationFn: (input: ModelPublishInput) =>
      publishGovernanceModel({ ...context, name: activeName as string, input }),
    onSuccess: (outcome, input) => {
      setActionError(null);
      const routing = outcome.data.routing;
      setNotice({
        kind: "publish",
        modelName: outcome.data.name,
        text: tr("模型发布已完成（写入 model.publish 审计）：__p0__ v__p1__，当前生产版本 __p2__，灰度版本 __p3__。", { p0: input.mode, p1: input.version, p2: routing?.productionVersion ?? "—", p3: routing?.canaryVersion ?? "—" }),
      });
      invalidateModels();
    },
    onError: (error) => setActionError(actionErrorText(error)),
  });

  const rollbackMutation = useMutation({
    mutationFn: (input: { targetVersion?: number; reason?: string }) =>
      rollbackGovernanceModel({ ...context, name: activeName as string, input }),
    onSuccess: (outcome) => {
      setActionError(null);
      setNotice({
        kind: "rollback",
        modelName: outcome.data.name,
        text: tr("模型回滚已完成（写入 model.rollback 审计），当前生产版本 __p0__。", { p0: outcome.data.routing?.productionVersion ?? "—" }),
      });
      invalidateModels();
    },
    onError: (error) => setActionError(actionErrorText(error)),
  });

  const driftMutation = useMutation({
    mutationFn: (input: {
      version: number;
      psi: number;
      kl: number;
      thresholdPsi?: number;
      thresholdKl?: number;
      featureVersion?: string;
    }) => recordGovernanceModelDrift({ ...context, name: activeName as string, input }),
    onSuccess: (outcome: { data: ModelDriftResult; replayed: boolean }) => {
      setActionError(null);
      const record = outcome.data.record;
      setNotice({
        kind: "drift",
        modelName: record.name,
        text: tr("漂移记录已写入（写入 model.drift.record 审计）：v__p0__，psi=__p1__，kl=__p2__，越界=__p3__，处置=__p4__，已回滚=__p5__。", { p0: record.version, p1: record.psi, p2: record.kl, p3: record.breached ? tr("是") : tr("否"), p4: record.action, p5: record.rolledBack ? tr("是") : tr("否") }),
      });
      invalidateModels();
    },
    onError: (error) => setActionError(actionErrorText(error)),
  });

  const routingMutation = useMutation({
    mutationFn: (deviceGroup?: string) =>
      resolveGovernanceModelRouting({ ...context, name: activeName as string, deviceGroup }),
    onSuccess: (view) => {
      setActionError(null);
      setRoutingResult(view);
    },
    onError: (error) => {
      setRoutingResult(null);
      setActionError(actionErrorText(error));
    },
  });

  const handleRegister = () => {
    setActionError(null);
    try {
      const name = registerName.trim();
      if (!MODEL_NAME_PATTERN.test(name)) {
        throw new Error(tr("模型名称必须匹配 ^[a-z][a-z0-9._-]{1,127}$"));
      }
      const version = parsePositiveInteger(registerVersion, tr("注册版本"));
      if (version === null) {
        throw new Error(tr("注册版本不能为空"));
      }
      if (!registerGroupKey.trim()) {
        throw new Error(tr("分组键不能为空"));
      }
      if (!registerFeatureVersion.trim()) {
        throw new Error(tr("特征版本不能为空"));
      }
      const checksum = registerChecksum.trim().toLowerCase();
      if (!CHECKSUM_PATTERN.test(checksum)) {
        throw new Error(tr("校验和必须为 64 位十六进制"));
      }
      if (!registerSignature.trim()) {
        throw new Error(tr("模型签名不能为空"));
      }
      if (!registerOwner.trim()) {
        throw new Error(tr("负责人不能为空"));
      }
      let metrics: Record<string, unknown> = {};
      if (registerMetrics.trim()) {
        const parsed: unknown = JSON.parse(registerMetrics);
        if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
          throw new Error(tr("评估指标必须为 JSON 对象"));
        }
        metrics = parsed as Record<string, unknown>;
      }
      registerMutation.mutate({
        name,
        version,
        groupKey: registerGroupKey.trim(),
        featureVersion: registerFeatureVersion.trim(),
        checksum,
        signature: registerSignature.trim(),
        owner: registerOwner.trim(),
        trainingRange: {},
        metrics,
        modelCard: {},
      });
    } catch (error) {
      setActionError(error instanceof Error ? error.message : tr("注册参数校验失败"));
    }
  };

  const handlePublish = () => {
    if (!activeName) {
      setActionError(tr("请先在模型列表中选择模型。"));
      return;
    }
    setActionError(null);
    try {
      const version = parsePositiveInteger(publishVersion, tr("发布版本"));
      if (version === null) {
        throw new Error(tr("发布版本不能为空"));
      }
      const groups = splitGroups(publishGroups);
      const percentRaw = publishPercent.trim();
      if (publishMode === "CANARY" && groups.length === 0 && !percentRaw) {
        throw new Error(tr("灰度发布必须提供设备组列表或灰度比例"));
      }
      let canaryPercent: number | undefined;
      if (percentRaw) {
        const parsedPercent = parsePositiveInteger(percentRaw, tr("灰度比例"));
        if (parsedPercent === null || parsedPercent < 1 || parsedPercent > 100) {
          throw new Error(tr("灰度比例必须在 1-100 之间"));
        }
        canaryPercent = parsedPercent;
      }
      const input: ModelPublishInput = {
        version,
        mode: publishMode,
        ...(groups.length > 0 ? { deviceGroups: groups } : {}),
        ...(canaryPercent !== undefined ? { canaryPercent } : {}),
      };
      publishMutation.mutate(input);
    } catch (error) {
      setActionError(error instanceof Error ? error.message : tr("发布参数校验失败"));
    }
  };

  const handleRollback = () => {
    if (!activeName) {
      setActionError(tr("请先在模型列表中选择模型。"));
      return;
    }
    setActionError(null);
    try {
      const targetVersion = parsePositiveInteger(rollbackVersion, tr("回滚目标版本"));
      rollbackMutation.mutate({
        ...(targetVersion !== null ? { targetVersion } : {}),
        ...(rollbackReason.trim() ? { reason: rollbackReason.trim() } : {}),
      });
    } catch (error) {
      setActionError(error instanceof Error ? error.message : tr("回滚参数校验失败"));
    }
  };

  const handleDrift = () => {
    if (!activeName) {
      setActionError(tr("请先在模型列表中选择模型。"));
      return;
    }
    setActionError(null);
    try {
      const version = parsePositiveInteger(driftVersion, tr("漂移版本"));
      if (version === null) {
        throw new Error(tr("漂移版本不能为空"));
      }
      const psi = parseNonNegativeNumber(driftPsi, "PSI");
      const kl = parseNonNegativeNumber(driftKl, "KL");
      const thresholdPsi = driftThresholdPsi.trim()
        ? parseNonNegativeNumber(driftThresholdPsi, tr("PSI 阈值"))
        : undefined;
      const thresholdKl = driftThresholdKl.trim()
        ? parseNonNegativeNumber(driftThresholdKl, tr("KL 阈值"))
        : undefined;
      driftMutation.mutate({
        version,
        psi,
        kl,
        ...(thresholdPsi !== undefined ? { thresholdPsi } : {}),
        ...(thresholdKl !== undefined ? { thresholdKl } : {}),
        ...(driftFeatureVersion.trim() ? { featureVersion: driftFeatureVersion.trim() } : {}),
      });
    } catch (error) {
      setActionError(error instanceof Error ? error.message : tr("漂移参数校验失败"));
    }
  };

  const handleRouting = () => {
    if (!activeName) {
      setActionError(tr("请先在模型列表中选择模型。"));
      return;
    }
    setActionError(null);
    routingMutation.mutate(routingGroup.trim() || undefined);
  };

  const listColumns: DataTableColumn<ModelGovernanceSummary>[] = [
    {
      key: "name",
      title: tr("模型名称"),
      width: 200,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text strong>{record.name}</Typography.Text>
          {record.name === activeName ? <Tag color="blue">{tr("当前查看")}</Tag> : null}
        </Space>
      ),
    },
    {
      key: "productionVersion",
      title: tr("生产版本"),
      width: 110,
      render: (record) =>
        record.productionVersion === null || record.productionVersion === undefined
          ? "—"
          : `v${record.productionVersion}`,
    },
    {
      key: "canary",
      title: tr("灰度版本"),
      width: 110,
      render: (record) =>
        record.canaryVersion === null || record.canaryVersion === undefined
          ? "—"
          : `v${record.canaryVersion}`,
    },
    {
      key: "canaryScope",
      title: tr("灰度范围"),
      width: 220,
      render: (record) => {
        const groups = record.canaryDeviceGroups ?? [];
        const parts: string[] = [];
        if (groups.length > 0) {
          parts.push(tr("组：__p0__", { p0: groups.join("、") }));
        }
        if (record.canaryPercent !== null && record.canaryPercent !== undefined) {
          parts.push(tr("比例：__p0__%", { p0: record.canaryPercent }));
        }
        return parts.length > 0 ? parts.join("；") : "—";
      },
    },
    {
      key: "versionCount",
      title: tr("版本数"),
      width: 90,
      render: (record) => record.versionCount,
    },
    {
      key: "updatedAt",
      title: tr("更新时间"),
      render: (record) => (record.updatedAt ? formatDateTime(record.updatedAt) : "—"),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 110,
      render: (record) => (
        <Button size="small" onClick={() => setSelectedName(record.name)}>
          {tr("查看详情")}</Button>
      ),
    },
  ];

  const versionColumns: DataTableColumn<ModelGovernanceVersion>[] = [
    {
      key: "version",
      title: tr("版本"),
      width: 90,
      render: (record) => `v${record.version}`,
    },
    {
      key: "status",
      title: tr("状态"),
      width: 110,
      render: (record) => (
        <Tag color={MODEL_STATUS_COLORS[record.status]}>
          {MODEL_STATUS_LABELS[record.status] ?? record.status}
        </Tag>
      ),
    },
    {
      key: "featureVersion",
      title: tr("特征版本"),
      width: 110,
      render: (record) => record.featureVersion,
    },
    {
      key: "groupKey",
      title: tr("分组键"),
      width: 160,
      render: (record) => <Typography.Text code>{record.groupKey}</Typography.Text>,
    },
    {
      key: "metrics",
      title: tr("离线评估指标"),
      render: (record) => (
        <Typography.Text title={formatJson(record.metrics)}>
          {formatJson(record.metrics)}
        </Typography.Text>
      ),
    },
    {
      key: "checksum",
      title: tr("校验和"),
      width: 160,
      render: (record) => (
        <Typography.Text code title={record.checksum}>
          {truncateHash(record.checksum)}
        </Typography.Text>
      ),
    },
    {
      key: "owner",
      title: tr("负责人"),
      width: 130,
      render: (record) => record.owner,
    },
    {
      key: "createdAt",
      title: tr("创建时间"),
      width: 200,
      render: (record) => formatDateTime(record.createdAt),
    },
  ];

  const driftColumns: DataTableColumn<ModelGovernanceDriftRecord>[] = [
    {
      key: "version",
      title: tr("版本"),
      width: 90,
      render: (record) => `v${record.version}`,
    },
    {
      key: "psi",
      title: "PSI",
      width: 100,
      render: (record) => tr("__p0__（阈值 __p1__）", { p0: record.psi, p1: record.thresholdPsi }),
    },
    {
      key: "kl",
      title: "KL",
      width: 100,
      render: (record) => tr("__p0__（阈值 __p1__）", { p0: record.kl, p1: record.thresholdKl }),
    },
    {
      key: "breached",
      title: tr("是否越界"),
      width: 110,
      render: (record) => (
        <Tag color={record.breached ? "red" : "success"}>{record.breached ? tr("越界") : tr("正常")}</Tag>
      ),
    },
    {
      key: "action",
      title: tr("处置动作"),
      width: 130,
      render: (record) => DRIFT_ACTION_LABELS[record.action] ?? record.action,
    },
    {
      key: "rolledBack",
      title: tr("已回滚"),
      width: 100,
      render: (record) => (record.rolledBack ? tr("是") : tr("否")),
    },
    {
      key: "activeVersion",
      title: tr("生效版本"),
      width: 100,
      render: (record) =>
        record.activeVersion === null || record.activeVersion === undefined
          ? "—"
          : `v${record.activeVersion}`,
    },
    {
      key: "recordedAt",
      title: tr("记录时间"),
      render: (record) => formatDateTime(record.recordedAt),
    },
  ];

  const routing = detail?.routing;
  const versions = detail?.versions ?? [];
  const driftRecords = detail?.driftRecords ?? [];

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.models"
        description={tr("行为基线模型的不可覆盖版本注册、按设备组/比例灰度、生产发布、回滚、PSI/KL 漂移与路由解析；模型异常默认仅告警/回滚模型版本，不直接阻断终端。当前数据范围：__p0__ / __p1__。", { p0: tenant.name, p1: region.name })}
        extra={
          <Button
            onClick={() => {
              invalidateModels();
              void detailQuery.refetch();
            }}
            disabled={!canRead}
          >
            {tr("刷新模型")}</Button>
        }
      />

      <InfoNotice title={tr("模型治理边界")}>
        <Space orientation="vertical" size={2}>
          <span>
            {tr("页面仅展示模型版本元数据、离线评估指标、路由与脱敏漂移记录，不包含训练明细与 L3 明文；写操作携带 Idempotency-Key 并写入 model.register/model.publish/model.rollback/model.drift.record 审计。")}</span>
          <span>
            {tr("发布与回滚受发布冻结约束；漂移越界时按路由状态自动回滚灰度或生产版本，否则仅告警。")}</span>
        </Space>
      </InfoNotice>

      {!canWrite ? (
        <Alert
          type="warning"
          showIcon
          title={tr("当前角色只读")}
          description={tr("当前角色仅可查看模型版本、路由与漂移记录；注册、发布、回滚与漂移记录需要 model:write（仅 ADMIN）。")}
        />
      ) : null}

      <AsyncPage
        loading={canRead && listQuery.isLoading}
        error={listQuery.error}
        forbidden={!canRead}
        forbiddenTitle={tr("无权限访问模型治理")}
        loadingLabel={tr("正在加载模型治理数据…")}
        empty={Boolean(listQuery.data && listQuery.data.items.length === 0)}
        emptyTitle={tr("当前数据范围暂无模型版本")}
        emptyDescription={tr("注册模型版本后可在此查看版本、路由、灰度与漂移记录。")}
        partial={false}
        failedRegions={[]}
        onRetry={() => {
          void listQuery.refetch();
          void detailQuery.refetch();
        }}
      >
        <Card size="small" title={tr("模型列表")}>
          <DataTable
            caption={tr("模型治理列表")}
            columns={listColumns}
            rows={models}
            rowKey={(record) => record.name}
            page={listQuery.data?.page ?? listPage}
            pageSize={listQuery.data?.pageSize ?? PAGE_SIZE}
            total={listQuery.data?.total ?? models.length}
            onPageChange={(next) => setListPage(next)}
          />
        </Card>

        {actionError ? (
          <Alert
            type="error"
            showIcon
            title={tr("模型治理操作失败")}
            description={actionError}
            closable
            onClose={() => setActionError(null)}
          />
        ) : null}

        {notice ? (
          <Alert
            type={notice.kind === "drift" && notice.text.includes(tr("越界=是")) ? "warning" : "success"}
            showIcon
            title={notice.text}
            description={
              <Link
                to={`/audit?action=${
                  notice.kind === "register"
                    ? "model.register"
                    : notice.kind === "publish"
                      ? "model.publish"
                      : notice.kind === "rollback"
                        ? "model.rollback"
                        : "model.drift.record"
                }&resource=${encodeURIComponent(`model:${notice.modelName}`)}`}
              >
                {tr("查看模型治理审计记录")}</Link>
            }
          />
        ) : null}

        {activeName ? (
          <Card
            size="small"
            title={tr("模型详情：__p0__", { p0: activeName })}
            extra={
              detailQuery.isLoading ? (
                <Typography.Text type="secondary">{tr("正在加载模型详情…")}</Typography.Text>
              ) : null
            }
          >
            {detailQuery.error ? (
              <ApiErrorNotice
                type="warning"
                error={detailQuery.error}
                title={tr("模型详情加载失败")}
                messageOverride={tr("__p0__；模型列表仍可查看，可重试加载详情。", { p0: actionErrorText(detailQuery.error) })}
                onRetry={() => void detailQuery.refetch()}
              />
            ) : detail ? (
              <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
                <Descriptions
                  size="small"
                  column={{ xs: 1, sm: 2, md: 4 }}
                  bordered
                  items={[
                    {
                      key: "productionVersion",
                      label: tr("生产版本"),
                      children: routing?.productionVersion
                        ? `v${routing.productionVersion}`
                        : tr("未发布"),
                    },
                    {
                      key: "previousProductionVersion",
                      label: tr("上一稳定版本"),
                      children: routing?.previousProductionVersion
                        ? `v${routing.previousProductionVersion}`
                        : "—",
                    },
                    {
                      key: "canaryVersion",
                      label: tr("灰度版本"),
                      children: routing?.canaryVersion ? `v${routing.canaryVersion}` : "—",
                    },
                    {
                      key: "canaryGroups",
                      label: tr("灰度设备组"),
                      children:
                        routing && routing.canaryDeviceGroups.length > 0
                          ? routing.canaryDeviceGroups.join("、")
                          : "—",
                    },
                    {
                      key: "canaryPercent",
                      label: tr("灰度比例"),
                      children: routing?.canaryPercent ? `${routing.canaryPercent}%` : "—",
                    },
                    {
                      key: "routingUpdatedBy",
                      label: tr("路由更新人"),
                      children: routing?.updatedBy ?? "—",
                    },
                    {
                      key: "routingUpdatedAt",
                      label: tr("路由更新时间"),
                      children: routing ? formatDateTime(routing.updatedAt) : "—",
                    },
                    {
                      key: "versionCount",
                      label: tr("版本数"),
                      children: versions.length,
                    },
                  ]}
                />

                <Card size="small" title={tr("模型版本")}>
                  <DataTable
                    caption={tr("模型版本列表")}
                    columns={versionColumns}
                    rows={versions}
                    rowKey={(record) => record.id}
                    page={1}
                    pageSize={Math.max(versions.length, 10)}
                    total={versions.length}
                    onPageChange={() => undefined}
                  />
                </Card>

                <Card size="small" title={tr("漂移记录")}>
                  {driftRecords.length > 0 ? (
                    <DataTable
                      caption={tr("模型漂移记录")}
                      columns={driftColumns}
                      rows={driftRecords}
                      rowKey={(record) => record.id}
                      page={1}
                      pageSize={Math.max(driftRecords.length, 10)}
                      total={driftRecords.length}
                      onPageChange={() => undefined}
                    />
                  ) : (
                    <Typography.Text type="secondary">{tr("暂无漂移记录。")}</Typography.Text>
                  )}
                </Card>
              </Space>
            ) : null}
          </Card>
        ) : null}

        <Card size="small" title={tr("模型操作")}>
          <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
            <Card size="small" type="inner" title={tr("注册模型版本")}>
              <Space wrap size={12} align="end">
                <Space orientation="vertical" size={2}>
                  <label htmlFor="model-register-name">{tr("模型名称")}</label>
                  <Input
                    id="model-register-name"
                    aria-label={tr("模型名称")}
                    value={registerName}
                    onChange={(event) => setRegisterName(event.target.value)}
                    placeholder="behavior-baseline"
                    disabled={!canWrite}
                    style={{ width: 190 }}
                  />
                </Space>
                <Space orientation="vertical" size={2}>
                  <label htmlFor="model-register-version">{tr("注册版本")}</label>
                  <Input
                    id="model-register-version"
                    aria-label={tr("注册版本")}
                    inputMode="numeric"
                    value={registerVersion}
                    onChange={(event) => setRegisterVersion(event.target.value)}
                    placeholder="1"
                    disabled={!canWrite}
                    style={{ width: 110 }}
                  />
                </Space>
                <Space orientation="vertical" size={2}>
                  <label htmlFor="model-register-group">{tr("分组键")}</label>
                  <Input
                    id="model-register-group"
                    aria-label={tr("分组键")}
                    value={registerGroupKey}
                    onChange={(event) => setRegisterGroupKey(event.target.value)}
                    placeholder="group-a"
                    disabled={!canWrite}
                    style={{ width: 150 }}
                  />
                </Space>
                <Space orientation="vertical" size={2}>
                  <label htmlFor="model-register-feature">{tr("特征版本")}</label>
                  <Input
                    id="model-register-feature"
                    aria-label={tr("特征版本")}
                    value={registerFeatureVersion}
                    onChange={(event) => setRegisterFeatureVersion(event.target.value)}
                    placeholder="features-v1"
                    disabled={!canWrite}
                    style={{ width: 140 }}
                  />
                </Space>
                <Space orientation="vertical" size={2}>
                  <label htmlFor="model-register-checksum">{tr("校验和（64 位十六进制）")}</label>
                  <Input
                    id="model-register-checksum"
                    aria-label={tr("校验和")}
                    value={registerChecksum}
                    onChange={(event) => setRegisterChecksum(event.target.value)}
                    placeholder={tr("64 位十六进制")}
                    disabled={!canWrite}
                    style={{ width: 260 }}
                  />
                </Space>
                <Space orientation="vertical" size={2}>
                  <label htmlFor="model-register-signature">{tr("模型签名")}</label>
                  <Input
                    id="model-register-signature"
                    aria-label={tr("模型签名")}
                    value={registerSignature}
                    onChange={(event) => setRegisterSignature(event.target.value)}
                    placeholder={tr("签名")}
                    disabled={!canWrite}
                    style={{ width: 190 }}
                  />
                </Space>
                <Space orientation="vertical" size={2}>
                  <label htmlFor="model-register-owner">{tr("负责人")}</label>
                  <Input
                    id="model-register-owner"
                    aria-label={tr("负责人")}
                    value={registerOwner}
                    onChange={(event) => setRegisterOwner(event.target.value)}
                    placeholder="team-ml"
                    disabled={!canWrite}
                    style={{ width: 140 }}
                  />
                </Space>
                <Space orientation="vertical" size={2}>
                  <label htmlFor="model-register-metrics">{tr("评估指标（JSON，可选）")}</label>
                  <Input
                    id="model-register-metrics"
                    aria-label={tr("评估指标")}
                    value={registerMetrics}
                    onChange={(event) => setRegisterMetrics(event.target.value)}
                    placeholder="{}"
                    disabled={!canWrite}
                    style={{ width: 220 }}
                  />
                </Space>
              </Space>
              <Space wrap style={{ marginTop: 12 }}>
                <Button
                  onClick={handleRegister}
                  disabled={!canWrite}
                  loading={registerMutation.isPending}
                >
                  {tr("注册模型版本")}</Button>
                <Typography.Text type="secondary">{tr("不可覆盖注册，需 64 位十六进制校验和与签名。")}</Typography.Text>
              </Space>
            </Card>

            <Card size="small" type="inner" title={tr("发布与回滚（当前模型）")}>
              <Space orientation="vertical" size="small" style={{ width: "100%" }}>
                <Space wrap size={12} align="end">
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-publish-version">{tr("发布版本")}</label>
                    <Input
                      id="model-publish-version"
                      aria-label={tr("发布版本")}
                      inputMode="numeric"
                      value={publishVersion}
                      onChange={(event) => setPublishVersion(event.target.value)}
                      placeholder="1"
                      disabled={!canWrite}
                      style={{ width: 110 }}
                    />
                  </Space>
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-publish-mode">{tr("发布模式")}</label>
                    <select
                      id="model-publish-mode"
                      aria-label={tr("发布模式")}
                      value={publishMode}
                      onChange={(event) =>
                        setPublishMode(event.target.value as ModelPublishInput["mode"])
                      }
                      disabled={!canWrite}
                      style={{ height: 32, padding: "0 8px", minWidth: 150 }}
                    >
                      <option value="CANARY">{tr("灰度发布（CANARY）")}</option>
                      <option value="PRODUCTION">{tr("晋升生产（PRODUCTION）")}</option>
                    </select>
                  </Space>
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-publish-groups">{tr("灰度设备组（逗号分隔）")}</label>
                    <Input
                      id="model-publish-groups"
                      aria-label={tr("灰度设备组")}
                      value={publishGroups}
                      onChange={(event) => setPublishGroups(event.target.value)}
                      placeholder="group-a,group-b"
                      disabled={!canWrite}
                      style={{ width: 200 }}
                    />
                  </Space>
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-publish-percent">{tr("灰度比例（%）")}</label>
                    <Input
                      id="model-publish-percent"
                      aria-label={tr("灰度比例")}
                      inputMode="numeric"
                      value={publishPercent}
                      onChange={(event) => setPublishPercent(event.target.value)}
                      placeholder="10"
                      disabled={!canWrite}
                      style={{ width: 110 }}
                    />
                  </Space>
                </Space>
                <Space wrap>
                  <Button
                    type="primary"
                    onClick={handlePublish}
                    disabled={!canWrite}
                    loading={publishMutation.isPending}
                  >
                    {tr("发布模型")}</Button>
                  <Typography.Text type="secondary">
                    {tr("灰度必须提供设备组列表或灰度比例；晋升生产会退役原生产版本并保留上一稳定版本。")}</Typography.Text>
                </Space>
              </Space>
            </Card>

            <Card size="small" type="inner" title={tr("回滚与漂移")}>
              <Space orientation="vertical" size="small" style={{ width: "100%" }}>
                <Space wrap size={12} align="end">
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-rollback-version">{tr("回滚目标版本（可选）")}</label>
                    <Input
                      id="model-rollback-version"
                      aria-label={tr("回滚目标版本")}
                      inputMode="numeric"
                      value={rollbackVersion}
                      onChange={(event) => setRollbackVersion(event.target.value)}
                      placeholder={tr("留空回滚到上一稳定版本")}
                      disabled={!canWrite}
                      style={{ width: 220 }}
                    />
                  </Space>
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-rollback-reason">{tr("回滚原因")}</label>
                    <Input
                      id="model-rollback-reason"
                      aria-label={tr("回滚原因")}
                      value={rollbackReason}
                      onChange={(event) => setRollbackReason(event.target.value)}
                      placeholder={tr("误报率升高")}
                      disabled={!canWrite}
                      style={{ width: 220 }}
                    />
                  </Space>
                  <Button
                    danger
                    onClick={handleRollback}
                    disabled={!canWrite}
                    loading={rollbackMutation.isPending}
                  >
                    {tr("回滚模型")}</Button>
                </Space>
                <Space wrap size={12} align="end">
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-drift-version">{tr("漂移版本")}</label>
                    <Input
                      id="model-drift-version"
                      aria-label={tr("漂移版本")}
                      inputMode="numeric"
                      value={driftVersion}
                      onChange={(event) => setDriftVersion(event.target.value)}
                      placeholder="1"
                      disabled={!canWrite}
                      style={{ width: 110 }}
                    />
                  </Space>
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-drift-psi">PSI</label>
                    <Input
                      id="model-drift-psi"
                      aria-label="PSI"
                      value={driftPsi}
                      onChange={(event) => setDriftPsi(event.target.value)}
                      placeholder="0.30"
                      disabled={!canWrite}
                      style={{ width: 100 }}
                    />
                  </Space>
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-drift-kl">KL</label>
                    <Input
                      id="model-drift-kl"
                      aria-label="KL"
                      value={driftKl}
                      onChange={(event) => setDriftKl(event.target.value)}
                      placeholder="0.10"
                      disabled={!canWrite}
                      style={{ width: 100 }}
                    />
                  </Space>
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-drift-threshold-psi">{tr("PSI 阈值（可选）")}</label>
                    <Input
                      id="model-drift-threshold-psi"
                      aria-label={tr("PSI 阈值")}
                      value={driftThresholdPsi}
                      onChange={(event) => setDriftThresholdPsi(event.target.value)}
                      placeholder="0.25"
                      disabled={!canWrite}
                      style={{ width: 130 }}
                    />
                  </Space>
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-drift-threshold-kl">{tr("KL 阈值（可选）")}</label>
                    <Input
                      id="model-drift-threshold-kl"
                      aria-label={tr("KL 阈值")}
                      value={driftThresholdKl}
                      onChange={(event) => setDriftThresholdKl(event.target.value)}
                      placeholder="0.20"
                      disabled={!canWrite}
                      style={{ width: 130 }}
                    />
                  </Space>
                  <Space orientation="vertical" size={2}>
                    <label htmlFor="model-drift-feature">{tr("特征版本（可选）")}</label>
                    <Input
                      id="model-drift-feature"
                      aria-label={tr("漂移特征版本")}
                      value={driftFeatureVersion}
                      onChange={(event) => setDriftFeatureVersion(event.target.value)}
                      placeholder="features-v2"
                      disabled={!canWrite}
                      style={{ width: 150 }}
                    />
                  </Space>
                  <Button
                    onClick={handleDrift}
                    disabled={!canWrite}
                    loading={driftMutation.isPending}
                  >
                    {tr("记录漂移")}</Button>
                </Space>
              </Space>
            </Card>

            <Card size="small" type="inner" title={tr("路由解析（只读）")}>
              <Space wrap size={12} align="end">
                <Space orientation="vertical" size={2}>
                  <label htmlFor="model-routing-group">{tr("设备组（可选）")}</label>
                  <Input
                    id="model-routing-group"
                    aria-label={tr("路由设备组")}
                    value={routingGroup}
                    onChange={(event) => setRoutingGroup(event.target.value)}
                    placeholder="group-a"
                    disabled={!canRead || !activeName}
                    style={{ width: 200 }}
                  />
                </Space>
                <Button
                  onClick={handleRouting}
                  disabled={!canRead || !activeName}
                  loading={routingMutation.isPending}
                >
                  {tr("解析路由")}</Button>
              </Space>
              {routingResult ? (
                <Descriptions
                  size="small"
                  column={{ xs: 1, sm: 2, md: 4 }}
                  bordered
                  style={{ marginTop: 12 }}
                  items={[
                    { key: "name", label: tr("模型"), children: routingResult.name },
                    {
                      key: "group",
                      label: tr("设备组"),
                      children: routingResult.deviceGroup ?? "—",
                    },
                    {
                      key: "version",
                      label: tr("生效版本"),
                      children: routingResult.version ? `v${routingResult.version}` : "—",
                    },
                    {
                      key: "status",
                      label: tr("版本状态"),
                      children: routingResult.status ?? "—",
                    },
                    {
                      key: "production",
                      label: tr("生产版本"),
                      children: routingResult.productionVersion
                        ? `v${routingResult.productionVersion}`
                        : "—",
                    },
                    {
                      key: "canary",
                      label: tr("灰度版本"),
                      children: routingResult.canaryVersion
                        ? `v${routingResult.canaryVersion}`
                        : "—",
                    },
                    {
                      key: "groups",
                      label: tr("灰度设备组"),
                      children:
                        routingResult.canaryDeviceGroups.length > 0
                          ? routingResult.canaryDeviceGroups.join("、")
                          : "—",
                    },
                    {
                      key: "percent",
                      label: tr("灰度比例"),
                      children: routingResult.canaryPercent
                        ? `${routingResult.canaryPercent}%`
                        : "—",
                    },
                  ]}
                />
              ) : (
                <Typography.Paragraph type="secondary" style={{ marginTop: 8, marginBottom: 0 }}>
                  {tr("选择或输入设备组后解析当前生效模型版本；同一设备组仅解析到一个结果。")}</Typography.Paragraph>
              )}
            </Card>
          </Space>
        </Card>
      </AsyncPage>
    </Space>
  );
}
