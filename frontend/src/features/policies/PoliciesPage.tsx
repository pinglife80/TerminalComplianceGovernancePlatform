import { localized, tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App,
  Alert,
  Button,
  Card,
  Checkbox,
  Descriptions,
  Input,
  Modal,
  Space,
  Tag,
  Typography,
  message,
 } from "antd";
import { useState } from "react";
import { Link } from "react-router-dom";
import {
  addPolicyBinding,
  createPolicy,
  getPolicyDiff,
  listPolicies,
  listPolicyVersions,
  rollbackPolicy,
  updatePolicy,
  type PolicyActionType,
  type PolicyDiff,
  type PolicyRecord,
  type PolicyRolloutMode,
  type PolicyVersion,
  type RiskLevel,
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
import { ApiErrorNotice } from "../../shared/components/ApiErrorNotice";
import { AuditHint } from "../../shared/components/AuditHint";
import { confirmDanger } from "../../shared/components/DangerConfirm";
import { DiffView } from "../../shared/components/DiffView";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { useUnsavedChanges } from "../../shared/hooks/useUnsavedChanges";
import { useUrlQueryState } from "../../shared/hooks/useUrlQueryState";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { InfoNotice } from "../../shared/components/InfoNotice";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const PAGE_SIZE = 20;

const ACTION_TYPE_LABELS: Record<PolicyActionType, string> = localized({
  INHERIT: "继承规则动作",
  ALLOW: "不处置（放行）",
  BLOCK: "阻断（BLOCK）",
  QUARANTINE: "隔离（QUARANTINE）",
  RATE_LIMIT: "限速（RATE_LIMIT）",
  PORT_ISOLATE: "端口隔离（PORT_ISOLATE）",
  VLAN_MOVE: "VLAN 迁移（VLAN_MOVE）",
});

const ACTION_TYPE_OPTIONS = localized((Object.keys(ACTION_TYPE_LABELS) as PolicyActionType[]).map((value) => ({
  value,
  label: `${ACTION_TYPE_LABELS[value]}（${value}）`,
})));

const RISK_OPTIONS: { value: RiskLevel; label: string }[] = localized([
  { value: "LOW", label: "低风险（LOW）" },
  { value: "MEDIUM", label: "中风险（MEDIUM）" },
  { value: "HIGH", label: "高风险（HIGH）" },
  { value: "CRITICAL", label: "严重（CRITICAL）" },
]);

const STATUS_OPTIONS = localized([
  { value: "ACTIVE", label: "生效中（ACTIVE）" },
  { value: "DISABLED", label: "已禁用（DISABLED）" },
]);

const ROLLOUT_MODE_OPTIONS: { value: PolicyRolloutMode; label: string }[] = localized([
  { value: "FULL", label: "全量生效（FULL）" },
  { value: "INCREMENTAL", label: "增量生效（INCREMENTAL）" },
  { value: "CANARY", label: "灰度生效（CANARY）" },
  { value: "SCHEDULED", label: "定时生效（SCHEDULED）" },
]);

type ApprovalMode = "INHERIT" | "REQUIRE" | "SKIP";

interface PolicyFormState {
  name: string;
  description: string;
  priority: string;
  actionType: PolicyActionType;
  actionTarget: string;
  approvalMode: ApprovalMode;
  ruleIds: string;
  riskLevels: RiskLevel[];
  status: "ACTIVE" | "DISABLED";
  rolloutMode: PolicyRolloutMode;
  canaryPercent: string;
  scheduledFrom: string;
}

interface BindingFormState {
  deviceGroup: string;
  effectiveFrom: string;
  effectiveUntil: string;
}

function initialForm(): PolicyFormState {
  return {
    name: "",
    description: "",
    priority: "100",
    actionType: "INHERIT",
    actionTarget: "",
    approvalMode: "INHERIT",
    ruleIds: "",
    riskLevels: [],
    status: "ACTIVE",
    rolloutMode: "FULL",
    canaryPercent: "",
    scheduledFrom: "",
  };
}

function formFromPolicy(policy: PolicyRecord): PolicyFormState {
  return {
    name: policy.name,
    description: policy.description,
    priority: String(policy.priority),
    actionType: policy.actionType,
    actionTarget: policy.actionTarget,
    approvalMode:
      policy.requireApproval === null
        ? "INHERIT"
        : policy.requireApproval
          ? "REQUIRE"
          : "SKIP",
    ruleIds: policy.matchRuleIds.join(", "),
    riskLevels: [...policy.matchRiskLevels],
    status: policy.status,
    rolloutMode: policy.rolloutMode ?? "FULL",
    canaryPercent:
      policy.canaryPercent === null || policy.canaryPercent === undefined
        ? ""
        : String(policy.canaryPercent),
    scheduledFrom: "",
  };
}

function isCanaryMode(mode: PolicyRolloutMode): boolean {
  return mode === "CANARY" || mode === "INCREMENTAL";
}

function rolloutSummary(policy: Pick<PolicyRecord, "rolloutMode" | "canaryPercent">): string {
  if (isCanaryMode(policy.rolloutMode)) {
    return tr("按设备摘要灰度 __p0__%", { p0: policy.canaryPercent ?? 0 });
  }
  if (policy.rolloutMode === "SCHEDULED") {
    return tr("按生效窗口定时生效");
  }
  return tr("全量生效");
}

function approvalValue(mode: ApprovalMode): boolean | null {
  if (mode === "REQUIRE") {
    return true;
  }
  if (mode === "SKIP") {
    return false;
  }
  return null;
}

function parseRuleIds(raw: string): string[] {
  return raw
    .split(/[,，\s]+/)
    .map((item) => item.trim())
    .filter(Boolean);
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
    return tr("策略服务暂不可用（503）：__p0__", { p0: error.message });
  }
  if (error instanceof PortalTimeoutError) {
    return tr("策略请求超时（504），请稍后重试。");
  }
  return errorMessage(error, fallback);
}

function actionSummary(policy: PolicyRecord): string {
  if (policy.actionType === "INHERIT") {
    return tr("继承规则动作");
  }
  if (policy.actionType === "ALLOW") {
    return tr("不处置（ALLOW）");
  }
  return policy.actionTarget
    ? `${policy.actionType} → ${policy.actionTarget}`
    : policy.actionType;
}

export default function PoliciesPage() {
  const { tenant, region, regions, role, can } = usePortal();
  const { modal } = App.useApp();
  const queryClient = useQueryClient();
  const canRead = can("policy:read");
  const canWrite = can("policy:write");

  const urlState = useUrlQueryState();
  const page = urlState.getNumber("page", 1);
  const statusFilter = (urlState.get("status") as "ACTIVE" | "DISABLED" | undefined) ?? undefined;
  const setPage = (next: number) => urlState.set("page", next > 1 ? next : undefined);
  const setStatusFilter = (next: "ACTIVE" | "DISABLED" | undefined) =>
    urlState.setMany({ status: next, page: undefined });
  const [selectedPolicy, setSelectedPolicy] = useState<PolicyRecord | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<PolicyRecord | null>(null);
  const [form, setForm] = useState<PolicyFormState>(() => initialForm());
  const [formError, setFormError] = useState<unknown | null>(null);

  const [bindingOpen, setBindingOpen] = useState(false);
  const [bindingForm, setBindingForm] = useState<BindingFormState>({
    deviceGroup: "*",
    effectiveFrom: "",
    effectiveUntil: "",
  });
  const [bindingError, setBindingError] = useState<unknown | null>(null);
  useUnsavedChanges(formOpen || bindingOpen);

  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const policiesQuery = useQuery({
    queryKey: ["policies", tenant.id, region.id, role.id, page, statusFilter],
    queryFn: () =>
      listPolicies({
        ...context,
        page,
        pageSize: PAGE_SIZE,
        status: statusFilter,
      }),
    enabled: canRead,
  });

  const versionsQuery = useQuery({
    queryKey: ["policy-versions", tenant.id, region.id, role.id, selectedPolicy?.policyId],
    queryFn: () =>
      listPolicyVersions({ ...context, policyId: selectedPolicy?.policyId ?? "" }),
    enabled: canRead && !!selectedPolicy,
  });

  const diffQuery = useQuery({
    queryKey: ["policy-diff", tenant.id, region.id, role.id],
    queryFn: () => getPolicyDiff(context),
    enabled: canRead,
  });

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ["policies"] });
    void queryClient.invalidateQueries({ queryKey: ["policy-versions"] });
    void queryClient.invalidateQueries({ queryKey: ["policy-diff"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
  };

  const rolloutPayload = () => ({
    rolloutMode: form.rolloutMode,
    canaryPercent: isCanaryMode(form.rolloutMode) ? Number(form.canaryPercent) : null,
  });

  const createMutation = useMutation({
    mutationFn: () =>
      createPolicy({
        ...context,
        name: form.name.trim(),
        description: form.description.trim(),
        priority: Number(form.priority),
        actionType: form.actionType,
        actionTarget: form.actionTarget.trim(),
        requireApproval: approvalValue(form.approvalMode),
        matchRuleIds: parseRuleIds(form.ruleIds),
        matchRiskLevels: form.riskLevels,
        status: form.status,
        ...rolloutPayload(),
        bindings:
          form.rolloutMode === "SCHEDULED"
            ? [{ deviceGroup: "*", effectiveFrom: form.scheduledFrom.trim() }]
            : undefined,
      }),
    onSuccess: (outcome) => {
      setFormOpen(false);
      setFormError(null);
      setSelectedPolicy(outcome.data);
      setNotice(
        tr("策略 __p0__（__p1__）已创建，版本 v__p2__，绑定区域 __p3__ 个；变更已写入审计并可随期望状态下发数据面。", { p0: outcome.data.name, p1: outcome.data.priority, p2: outcome.data.version, p3: outcome.data.bindings.length }),
      );
      message.success(tr("策略已创建"));
      invalidateAll();
    },
    onError: (error) => {
      setFormError(error);
      message.error(errorText(error, tr("策略创建失败")));
    },
  });

  const updateMutation = useMutation({
    mutationFn: () =>
      updatePolicy({
        ...context,
        policyId: editing?.policyId ?? "",
        name: form.name.trim(),
        description: form.description.trim(),
        priority: Number(form.priority),
        actionType: form.actionType,
        actionTarget: form.actionTarget.trim(),
        requireApproval: approvalValue(form.approvalMode),
        matchRuleIds: parseRuleIds(form.ruleIds),
        matchRiskLevels: form.riskLevels,
        status: form.status,
        ...rolloutPayload(),
      }),
    onSuccess: (outcome) => {
      setFormOpen(false);
      setEditing(null);
      setFormError(null);
      setSelectedPolicy(outcome.data);
      setNotice(
        tr("策略 __p0__ 已更新到 v__p1__，状态 __p2__。", { p0: outcome.data.name, p1: outcome.data.version, p2: outcome.data.status }),
      );
      message.success(tr("策略已更新"));
      invalidateAll();
    },
    onError: (error) => {
      setFormError(error);
      message.error(errorText(error, tr("策略更新失败")));
    },
  });

  const toggleMutation = useMutation({
    mutationFn: (target: PolicyRecord) =>
      updatePolicy({
        ...context,
        policyId: target.policyId,
        name: target.name,
        description: target.description,
        priority: target.priority,
        actionType: target.actionType,
        actionTarget: target.actionTarget,
        requireApproval: target.requireApproval,
        matchRuleIds: target.matchRuleIds,
        matchRiskLevels: target.matchRiskLevels,
        status: target.status === "ACTIVE" ? "DISABLED" : "ACTIVE",
        rolloutMode: target.rolloutMode,
        canaryPercent: target.canaryPercent,
      }),
    onSuccess: (outcome) => {
      setSelectedPolicy(outcome.data);
      setNotice(
        tr("策略 __p0__ 已__p1__（v__p2__）。", { p0: outcome.data.name, p1: outcome.data.status === "ACTIVE" ? tr("启用") : tr("禁用"), p2: outcome.data.version }),
      );
      message.success(outcome.data.status === "ACTIVE" ? tr("策略已启用") : tr("策略已禁用"));
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, tr("策略状态更新失败"))),
  });

  const bindingMutation = useMutation({
    mutationFn: () =>
      addPolicyBinding({
        ...context,
        policyId: selectedPolicy?.policyId ?? "",
        deviceGroup: bindingForm.deviceGroup.trim() || "*",
        effectiveFrom: bindingForm.effectiveFrom.trim(),
        effectiveUntil: bindingForm.effectiveUntil.trim(),
      }),
    onSuccess: (outcome) => {
      setBindingOpen(false);
      setBindingError(null);
      setSelectedPolicy(outcome.data);
      setNotice(
        tr("策略 __p0__ 已绑定设备组 __p1__（当前区域 __p2__），版本 v__p3__。", { p0: outcome.data.name, p1: bindingForm.deviceGroup.trim() || "*", p2: region.name, p3: outcome.data.version }),
      );
      message.success(tr("策略绑定已保存"));
      invalidateAll();
    },
    onError: (error) => {
      setBindingError(error);
      message.error(errorText(error, tr("策略绑定失败")));
    },
  });

  const rollbackMutation = useMutation({
    mutationFn: (targetVersion: number) =>
      rollbackPolicy({
        ...context,
        policyId: selectedPolicy?.policyId ?? "",
        version: targetVersion,
      }),
    onSuccess: (outcome, targetVersion) => {
      setSelectedPolicy(outcome.data);
      setNotice(
        tr("策略 __p0__ 已回滚到 v__p1__（生成新版本 v__p2__）。", { p0: outcome.data.name, p1: targetVersion, p2: outcome.data.version }),
      );
      message.success(tr("策略已回滚"));
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, tr("策略回滚失败"))),
  });

  const openCreate = () => {
    setEditing(null);
    setForm(initialForm());
    setFormError(null);
    setFormOpen(true);
  };

  const openEdit = (policy: PolicyRecord) => {
    setEditing(policy);
    setForm(formFromPolicy(policy));
    setFormError(null);
    setFormOpen(true);
  };

  const submitForm = () => {
    if (!form.name.trim()) {
      setFormError(tr("请填写策略名称（1-128 字符）。"));
      return;
    }
    const priority = Number(form.priority);
    if (!Number.isInteger(priority) || priority < 1 || priority > 1000) {
      setFormError(tr("优先级必须为 1-1000 的整数（数值小者优先）。"));
      return;
    }
    if (form.actionType === "VLAN_MOVE" && !form.actionTarget.trim()) {
      setFormError(tr("VLAN_MOVE 策略必须填写目标 VLAN。"));
      return;
    }
    if (form.actionType === "ALLOW" && form.approvalMode === "REQUIRE") {
      setFormError(tr("ALLOW 策略不得要求审批。"));
      return;
    }
    if (isCanaryMode(form.rolloutMode)) {
      const percent = Number(form.canaryPercent);
      if (!Number.isInteger(percent) || percent < 1 || percent > 100) {
        setFormError(tr("灰度/增量发布模式必须填写 1-100 的灰度比例。"));
        return;
      }
    }
    if (form.rolloutMode === "SCHEDULED") {
      if (editing) {
        if (editing.bindings.some((binding) => !binding.effectiveFrom)) {
          setFormError(tr("定时发布要求所有绑定填写生效开始时间，请先通过“添加绑定”设置生效开始时间。"));
          return;
        }
      } else if (!form.scheduledFrom.trim() || Number.isNaN(Date.parse(form.scheduledFrom.trim()))) {
        setFormError(tr("定时发布必须填写合法的生效开始时间（RFC3339）。"));
        return;
      }
    }
    for (const [field, label] of [
      [bindingForm.effectiveFrom, tr("生效开始时间")],
      [bindingForm.effectiveUntil, tr("生效结束时间")],
    ] as const) {
      if (field.trim() && Number.isNaN(Date.parse(field.trim()))) {
        setFormError(tr("__p0__ 必须为合法 RFC3339 时间。", { p0: label }));
        return;
      }
    }
    setFormError(null);
    if (editing) {
      updateMutation.mutate();
    } else {
      createMutation.mutate();
    }
  };

  const submitBinding = () => {
    if (
      bindingForm.effectiveFrom.trim() &&
      bindingForm.effectiveUntil.trim() &&
      Date.parse(bindingForm.effectiveFrom.trim()) >= Date.parse(bindingForm.effectiveUntil.trim())
    ) {
      setBindingError(tr("生效结束时间必须晚于开始时间。"));
      return;
    }
    setBindingError(null);
    bindingMutation.mutate();
  };

  const regionName = (regionId: string) =>
    regions.find((item) => item.id === regionId)?.name ?? regionId;

  const columns: DataTableColumn<PolicyRecord>[] = [
    {
      key: "name",
      title: tr("策略名称"),
      width: 220,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text strong>{record.name}</Typography.Text>
          <Typography.Text type="secondary">{record.description || "—"}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "priority",
      title: tr("优先级"),
      width: 90,
      render: (record) => <Tag color="blue">{record.priority}</Tag>,
    },
    {
      key: "action",
      title: tr("动作与审批"),
      width: 200,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <span>{actionSummary(record)}</span>
          <Typography.Text type="secondary">
            {record.requireApproval === null
              ? tr("审批：继承规则")
              : record.requireApproval
                ? tr("审批：要求")
                : tr("审批：不要求")}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "match",
      title: tr("匹配规则 / 风险"),
      render: (record) => (
        <Space wrap size={[4, 4]}>
          {record.matchRuleIds.length === 0 ? <Tag>{tr("全部规则")}</Tag> : null}
          {record.matchRuleIds.map((ruleId) => (
            <Tag key={ruleId}>{ruleId}</Tag>
          ))}
          {record.matchRiskLevels.length === 0 ? <Tag>{tr("全部风险")}</Tag> : null}
          {record.matchRiskLevels.map((level) => (
            <Tag key={level} color={level === "CRITICAL" || level === "HIGH" ? "red" : "orange"}>
              {level}
            </Tag>
          ))}
        </Space>
      ),
    },
    {
      key: "status",
      title: tr("状态"),
      width: 100,
      render: (record) => (
        <Tag color={record.status === "ACTIVE" ? "success" : "default"}>
          {record.status === "ACTIVE" ? tr("生效中") : tr("已禁用")}
        </Tag>
      ),
    },
    {
      key: "rollout",
      title: tr("发布模式"),
      width: 150,
      render: (record) => <Tag color={record.rolloutMode === "FULL" ? "default" : "geekblue"}>{rolloutSummary(record)}</Tag>,
    },
    {
      key: "bindings",
      title: tr("绑定"),
      width: 80,
      render: (record) => record.bindings.length,
    },
    {
      key: "updated",
      title: tr("版本 / 更新时间"),
      width: 190,
      render: (record) => (
        <Space orientation="vertical" size={2}>
          <span>v{record.version}</span>
          <Typography.Text type="secondary">{formatDateTime(record.updatedAt)}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 110,
      render: (record) => (
        <Button
          size="small"
          disabled={!canRead}
          onClick={() => {
            setSelectedPolicy(record);
            setNotice(null);
          }}
        >
          {tr("查看/编辑")}</Button>
      ),
    },
  ];

  const bindingColumns: DataTableColumn<PolicyRecord["bindings"][number]>[] = [
    {
      key: "region",
      title: tr("区域"),
      render: (record) => `${regionName(record.regionId)}（${record.regionId}）`,
    },
    {
      key: "deviceGroup",
      title: tr("设备组"),
      width: 140,
      render: (record) => (
        <Tag color={record.deviceGroup === "*" ? "default" : "purple"}>
          {record.deviceGroup === "*" ? tr("全部设备（*）") : record.deviceGroup}
        </Tag>
      ),
    },
    {
      key: "effectiveFrom",
      title: tr("生效开始"),
      render: (record) => (record.effectiveFrom ? formatDateTime(record.effectiveFrom) : "—"),
    },
    {
      key: "effectiveUntil",
      title: tr("生效结束"),
      render: (record) => (record.effectiveUntil ? formatDateTime(record.effectiveUntil) : "—"),
    },
  ];

  const versionColumns: DataTableColumn<PolicyVersion>[] = [
    {
      key: "version",
      title: tr("版本"),
      width: 100,
      render: (record) => (
        <Space size={4}>
          <span>v{record.version}</span>
          {selectedPolicy?.version === record.version ? <Tag color="success">{tr("当前版本")}</Tag> : null}
        </Space>
      ),
    },
    {
      key: "name",
      title: tr("策略名称"),
      render: (record) => record.name,
    },
    {
      key: "action",
      title: tr("动作"),
      width: 160,
      render: (record) => record.actionType,
    },
    {
      key: "rollout",
      title: tr("发布模式"),
      width: 150,
      render: (record) => rolloutSummary(record),
    },
    {
      key: "status",
      title: tr("状态"),
      width: 100,
      render: (record) => record.status,
    },
    {
      key: "created",
      title: tr("创建时间"),
      width: 180,
      render: (record) => formatDateTime(record.createdAt),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 130,
      render: (record) => (
        <Button
          size="small"
          disabled={!canWrite || record.version === selectedPolicy?.version}
          loading={rollbackMutation.isPending}
          onClick={() =>
            confirmDanger(modal, {
              title: tr("确认回滚策略到 v__p0__？", { p0: record.version }),
              impact: tr("将生成新的策略版本并把区域期望状态回退到所选版本；历史版本保留，操作会写入审计链。"),
              auditAction: "policy.rollback",
              okText: tr("确认回滚"),
              reasonRequired: true,
              irreversible: true,
              onConfirm: async () => {
                await rollbackMutation.mutateAsync(record.version);
              },
            })
          }
        >
          {tr("回滚到此版本")}</Button>
      ),
    },
  ];

  const diffColumns: DataTableColumn<PolicyDiff>[] = [
    {
      key: "policy",
      title: tr("策略"),
      render: (record) => (
        <Space orientation="vertical" size={0}>
          <span>{record.name}</span>
          <Typography.Text type="secondary">{record.policyId}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "deviceGroup",
      title: tr("设备组"),
      width: 140,
      render: (record) => record.deviceGroup,
    },
    {
      key: "desired",
      title: tr("期望版本"),
      width: 100,
      render: (record) => `v${record.desiredVersion}`,
    },
    {
      key: "actual",
      title: tr("区域实际版本"),
      width: 120,
      render: (record) =>
        record.actualVersion === null ? tr("未上报") : `v${record.actualVersion}`,
    },
    {
      key: "sync",
      title: tr("对账状态"),
      width: 110,
      render: (record) => (
        <Tag color={record.inSync ? "success" : "orange"}>
          {record.inSync ? tr("一致") : tr("待同步")}
        </Tag>
      ),
    },
    {
      key: "status",
      title: tr("状态"),
      width: 100,
      render: (record) => record.status,
    },
  ];

  const versions = versionsQuery.data ?? [];
  const diffs = diffQuery.data ?? [];
  const policies = policiesQuery.data?.items ?? [];
  const total = policiesQuery.data?.total ?? 0;
  const loading = policiesQuery.isLoading;
  const error = policiesQuery.error;
  const empty = !loading && !error && total === 0;

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.policies"
        description={tr("策略定义对谁、在哪个区域、命中哪些规则/风险后执行什么动作与审批约束；按优先级数值小者优先、冲突时拒绝优先于放行。当前区域：__p0__。", { p0: region.name })}
        extra={
          <Space wrap>
            <Button
              disabled={!canRead}
              onClick={() => void policiesQuery.refetch()}
            >
              {tr("刷新")}</Button>
            <Button type="primary" disabled={!canWrite} onClick={openCreate}>
              {tr("新建策略")}</Button>
          </Space>
        }
      />

      <InfoNotice title={tr("策略边界与冲突语义")}>
        <Space orientation="vertical" size={2}>
          <span>
            {tr("策略增删改与绑定写入控制面审计（policy.create / policy.update / policy.binding.add）， 并以期望状态下发至区域数据面热生效；数据面只消费当前租户/区域的 ACTIVE 策略，按设备组与生效窗口匹配。")}</span>
          <span>
            {tr("冲突裁决：优先级数值小者优先；同优先级拒绝（非 ALLOW）优先于放行（ALLOW）；再按最后修改时间新者优先。 INHERIT 继承规则动作，ALLOW 不生成处置动作，其余动作覆盖规则动作与审批要求。")}</span>
          <Link to="/audit?action=policy.create">{tr("在审计查询中查看 policy.* 记录")}</Link>
        </Space>
      </InfoNotice>

      {!canWrite && canRead ? (
        <Alert
          type="warning"
          showIcon
          title={tr("当前角色只读")}
          description={tr("创建、更新、启停策略与添加绑定需要 policy:write（仅中心管理员 ADMIN）。")}
        />
      ) : null}

      {notice ? (
        <Alert
          type="success"
          showIcon
          closable
          title={tr("最近一次策略操作")}
          description={notice}
          onClose={() => setNotice(null)}
        />
      ) : null}

      <Card size="small" title={tr("策略列表与筛选")}>
        <Space wrap size={12} style={{ marginBottom: 12 }}>
          <Space orientation="vertical" size={2}>
            <span>{tr("状态筛选")}</span>
            <FilterSelect
              ariaLabel={tr("策略状态筛选")}
              placeholder={tr("全部状态")}
              value={statusFilter}
              options={STATUS_OPTIONS}
              onChange={(value) => {
                setStatusFilter(value as "ACTIVE" | "DISABLED" | undefined);
                setPage(1);
              }}
              width={180}
            />
          </Space>
        </Space>
        <AsyncPage
          loading={loading}
          error={error}
          forbidden={!canRead}
          forbiddenTitle={tr("无权限访问策略管理")}
          loadingLabel={tr("正在加载策略列表…")}
          empty={empty}
          emptyTitle={tr("当前区域暂无策略")}
          emptyDescription={tr("__p0__ / __p1__ 尚未创建策略；可点击“新建策略”创建并绑定设备组。", { p0: tenant.name, p1: region.name })}
          partial={Boolean((policiesQuery.data as { partial?: boolean } | undefined)?.partial)}
          failedRegions={((
            policiesQuery.data as { failedRegions?: string[] } | undefined
          )?.failedRegions) ?? []}
          onRetry={() => void policiesQuery.refetch()}
        >
          <DataTable<PolicyRecord>
            caption={tr("策略列表")}
            columns={columns}
            rows={policies}
            rowKey={(record) => record.policyId}
            page={page}
            pageSize={PAGE_SIZE}
            total={total}
            onPageChange={setPage}
          />
        </AsyncPage>
      </Card>

      {selectedPolicy ? (
        <Card
          size="small"
          title={tr("策略详情：__p0__", { p0: selectedPolicy.name })}
          extra={
            <Space wrap>
              <Button size="small" disabled={!canWrite} onClick={() => openEdit(selectedPolicy)}>
                {tr("编辑策略")}</Button>
              <Button
                size="small"
                disabled={!canWrite}
                loading={toggleMutation.isPending}
                onClick={() => toggleMutation.mutate(selectedPolicy)}
              >
                {selectedPolicy.status === "ACTIVE" ? tr("禁用策略") : tr("启用策略")}
              </Button>
              <Button
                size="small"
                disabled={!canWrite}
                onClick={() => {
                  setBindingForm({ deviceGroup: "*", effectiveFrom: "", effectiveUntil: "" });
                  setBindingError(null);
                  setBindingOpen(true);
                }}
              >
                {tr("添加绑定")}</Button>
            </Space>
          }
        >
          <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
            <Descriptions size="small" column={{ xs: 1, sm: 2, md: 3 }} bordered>
              <Descriptions.Item label={tr("策略 ID")}>
                <Typography.Text code>{selectedPolicy.policyId}</Typography.Text>
              </Descriptions.Item>
              <Descriptions.Item label={tr("优先级")}>{selectedPolicy.priority}</Descriptions.Item>
              <Descriptions.Item label={tr("状态")}>
                <Tag color={selectedPolicy.status === "ACTIVE" ? "success" : "default"}>
                  {selectedPolicy.status}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label={tr("动作")}>
                {actionSummary(selectedPolicy)}
              </Descriptions.Item>
              <Descriptions.Item label={tr("审批要求")}>
                {selectedPolicy.requireApproval === null
                  ? tr("继承规则")
                  : selectedPolicy.requireApproval
                    ? tr("要求审批")
                    : tr("不要求审批")}
              </Descriptions.Item>
              <Descriptions.Item label={tr("版本")}>
                v{selectedPolicy.version}
              </Descriptions.Item>
              <Descriptions.Item label={tr("发布模式")}>
                {rolloutSummary(selectedPolicy)}
              </Descriptions.Item>
              <Descriptions.Item label={tr("匹配规则")} span={2}>
                {selectedPolicy.matchRuleIds.length
                  ? selectedPolicy.matchRuleIds.join("、")
                  : tr("全部规则")}
              </Descriptions.Item>
              <Descriptions.Item label={tr("匹配风险")}>
                {selectedPolicy.matchRiskLevels.length
                  ? selectedPolicy.matchRiskLevels.join("、")
                  : tr("全部风险")}
              </Descriptions.Item>
              <Descriptions.Item label={tr("描述")} span={2}>
                {selectedPolicy.description || "—"}
              </Descriptions.Item>
            </Descriptions>
            <DataTable
              caption={tr("策略区域与设备组绑定")}
              columns={bindingColumns}
              rows={selectedPolicy.bindings}
              rowKey={(record) => `${record.regionId}:${record.deviceGroup}`}
              page={1}
              pageSize={Math.max(selectedPolicy.bindings.length, 1)}
              total={selectedPolicy.bindings.length}
              onPageChange={() => undefined}
            />
            <Card
              size="small"
              title={tr("策略版本历史与回滚")}
              extra={
                <Button
                  size="small"
                  disabled={!canRead}
                  onClick={() => void versionsQuery.refetch()}
                >
                  {tr("刷新版本")}</Button>
              }
            >
              <Typography.Paragraph type="secondary">
                {tr("每次创建、更新、绑定与回滚都会生成不可变版本快照；回滚会基于历史版本生成新版本并写入 policy.rollback 审计。")}
              </Typography.Paragraph>
              {versionsQuery.isLoading ? (
                <Typography.Text type="secondary">{tr("正在加载策略版本历史…")}</Typography.Text>
              ) : versionsQuery.error ? (
                <Alert
                  type="error"
                  showIcon
                  title={errorMessage(versionsQuery.error, tr("策略版本历史加载失败"))}
                />
              ) : versions.length === 0 ? (
                <Typography.Text type="secondary">{tr("暂无历史版本快照。")}</Typography.Text>
              ) : (
                <DataTable
                  caption={tr("策略版本历史")}
                  columns={versionColumns}
                  rows={versions}
                  rowKey={(record) => `${record.policyId}:${record.version}`}
                  page={1}
                  pageSize={Math.max(versions.length, 1)}
                  total={versions.length}
                  onPageChange={() => undefined}
                />
              )}
            </Card>
          </Space>
        </Card>
      ) : null}

      <Card
        size="small"
        title={tr("策略区域对账")}
        extra={
          <Button
            size="small"
            disabled={!canRead}
            onClick={() => void diffQuery.refetch()}
          >
            {tr("刷新对账")}</Button>
        }
      >
        <Typography.Paragraph type="secondary">
          {tr("期望版本来自控制面策略版本，区域实际版本由数据面 ACK 上报；不一致表示待同步或灰度尚未完成。")}
        </Typography.Paragraph>
        {diffQuery.isLoading ? (
          <Typography.Text type="secondary">{tr("正在加载策略对账…")}</Typography.Text>
        ) : diffQuery.error ? (
          <Alert
            type="error"
            showIcon
            title={errorMessage(diffQuery.error, tr("策略对账查询失败"))}
          />
        ) : diffs.length === 0 ? (
          <Typography.Text type="secondary">{tr("当前区域暂无需要核对的生效策略。")}</Typography.Text>
        ) : (
          <DataTable
            caption={tr("策略区域对账列表")}
            columns={diffColumns}
            rows={diffs}
            rowKey={(record) => `${record.policyId}:${record.deviceGroup}`}
            page={1}
            pageSize={Math.max(diffs.length, 1)}
            total={diffs.length}
            onPageChange={() => undefined}
          />
        )}
      </Card>

      <Modal
        title={editing ? tr("编辑策略：__p0__", { p0: editing.name }) : tr("新建策略")}
        open={formOpen}
        onCancel={() => setFormOpen(false)}
        onOk={submitForm}
        okText={editing ? tr("保存策略") : tr("创建策略")}
        cancelText={tr("取消")}
        confirmLoading={createMutation.isPending || updateMutation.isPending}
      >
        <Space orientation="vertical" size="small" style={{ width: "100%" }}>
          {formError ? (<ApiErrorNotice error={formError} title={tr("策略保存失败")} messageOverride={typeof formError === "string" ? formError : errorText(formError, tr("策略保存失败"))} compact />) : null}
          <AuditHint action={editing ? "policy.update" : "policy.create"} />
          {editing ? <DiffView before={editing as unknown as Record<string, unknown>} after={form as unknown as Record<string, unknown>} title={tr("变更前后差异")} /> : null}
          <label>
            <span>{tr("策略名称")}</span>
            <Input
              aria-label={tr("策略名称")}
              value={form.name}
              maxLength={128}
              onChange={(event) => setForm({ ...form, name: event.target.value })}
              placeholder={tr("例如：办公区 USB 隔离策略")}
            />
          </label>
          <label>
            <span>{tr("描述")}</span>
            <Input
              aria-label={tr("策略描述")}
              value={form.description}
              maxLength={512}
              onChange={(event) => setForm({ ...form, description: event.target.value })}
            />
          </label>
          <label>
            <span>{tr("优先级（1-1000，数值小者优先）")}</span>
            <Input
              aria-label={tr("优先级")}
              type="number"
              min={1}
              max={1000}
              value={form.priority}
              onChange={(event) => setForm({ ...form, priority: event.target.value })}
            />
          </label>
          <label>
            <span>{tr("动作类型")}</span>
            <select
              aria-label={tr("动作类型")}
              value={form.actionType}
              onChange={(event) =>
                setForm({ ...form, actionType: event.target.value as PolicyActionType })
              }
              style={{ width: "100%", height: 32 }}
            >
              {ACTION_TYPE_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </label>
          <label>
            <span>{tr("动作目标（INHERIT/ALLOW 留空；VLAN_MOVE 填 VLAN 等）")}</span>
            <Input
              aria-label={tr("动作目标")}
              value={form.actionTarget}
              maxLength={128}
              disabled={form.actionType === "INHERIT" || form.actionType === "ALLOW"}
              onChange={(event) => setForm({ ...form, actionTarget: event.target.value })}
            />
          </label>
          <label>
            <span>{tr("审批要求")}</span>
            <select
              aria-label={tr("审批要求")}
              value={form.approvalMode}
              onChange={(event) =>
                setForm({ ...form, approvalMode: event.target.value as ApprovalMode })
              }
              style={{ width: "100%", height: 32 }}
            >
              <option value="INHERIT">{tr("继承规则审批要求")}</option>
              <option value="REQUIRE">{tr("强制要求审批")}</option>
              <option value="SKIP">{tr("不要求审批")}</option>
            </select>
          </label>
          <label>
            <span>{tr("匹配规则 ID（逗号分隔，留空表示全部规则）")}</span>
            <Input
              aria-label={tr("匹配规则 ID")}
              value={form.ruleIds}
              placeholder="R-DEMO-001, R-USB-001"
              onChange={(event) => setForm({ ...form, ruleIds: event.target.value })}
            />
          </label>
          <div>
            <span>{tr("匹配风险级别（不选表示全部风险）")}</span>
            <div>
              {RISK_OPTIONS.map((option) => (
                <Checkbox
                  key={option.value}
                  checked={form.riskLevels.includes(option.value)}
                  onChange={(event) => {
                    const next = event.target.checked
                      ? [...form.riskLevels, option.value]
                      : form.riskLevels.filter((item) => item !== option.value);
                    setForm({ ...form, riskLevels: next });
                  }}
                >
                  {option.label}
                </Checkbox>
              ))}
            </div>
          </div>
          <label>
            <span>{tr("发布模式")}</span>
            <select
              aria-label={tr("发布模式")}
              value={form.rolloutMode}
              onChange={(event) =>
                setForm({ ...form, rolloutMode: event.target.value as PolicyRolloutMode })
              }
              style={{ width: "100%", height: 32 }}
            >
              {ROLLOUT_MODE_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </label>
          {isCanaryMode(form.rolloutMode) ? (
            <label>
              <span>{tr("灰度比例（1-100%）")}</span>
              <Input
                aria-label={tr("灰度比例")}
                type="number"
                min={1}
                max={100}
                value={form.canaryPercent}
                onChange={(event) => setForm({ ...form, canaryPercent: event.target.value })}
              />
            </label>
          ) : null}
          {form.rolloutMode === "SCHEDULED" && !editing ? (
            <label>
              <span>{tr("定时生效开始时间（RFC3339）")}</span>
              <Input
                aria-label={tr("定时生效开始时间")}
                value={form.scheduledFrom}
                placeholder="2026-12-24T00:00:00Z"
                onChange={(event) => setForm({ ...form, scheduledFrom: event.target.value })}
              />
            </label>
          ) : null}
          {form.rolloutMode === "SCHEDULED" && editing ? (
            <Alert
              type="info"
              showIcon
              title={tr("定时发布依赖每个绑定的生效开始时间；请确保所有绑定已设置生效开始时间。")}
            />
          ) : null}
          {editing ? (
            <label>
              <span>{tr("状态")}</span>
              <select
                aria-label={tr("策略状态")}
                value={form.status}
                onChange={(event) =>
                  setForm({ ...form, status: event.target.value as "ACTIVE" | "DISABLED" })
                }
                style={{ width: "100%", height: 32 }}
              >
                <option value="ACTIVE">{tr("生效中（ACTIVE）")}</option>
                <option value="DISABLED">{tr("已禁用（DISABLED）")}</option>
              </select>
            </label>
          ) : (
            <Alert
              type="info"
              showIcon
              title={tr("创建后默认绑定当前区域全部设备组（*），可在详情中追加设备组与生效窗口。")}
            />
          )}
        </Space>
      </Modal>

      <Modal
        title={tr("添加策略绑定__p0__", { p0: selectedPolicy ? `：${selectedPolicy.name}` : "" })}
        open={bindingOpen}
        onCancel={() => setBindingOpen(false)}
        onOk={submitBinding}
        okText={tr("保存绑定")}
        cancelText={tr("取消")}
        confirmLoading={bindingMutation.isPending}
      >
        <Space orientation="vertical" size="small" style={{ width: "100%" }}>
          {bindingError ? (<ApiErrorNotice error={bindingError} title={tr("策略绑定失败")} messageOverride={typeof bindingError === "string" ? bindingError : errorText(bindingError, tr("策略绑定失败"))} compact />) : null}
          <AuditHint action="policy.binding.add" />
          <Alert type="info" showIcon title={tr("绑定区域固定为当前区域：__p0__", { p0: regionName(region.id) })} />
          <label>
            <span>{tr("设备组（* 表示全部设备）")}</span>
            <Input
              aria-label={tr("设备组")}
              value={bindingForm.deviceGroup}
              maxLength={64}
              onChange={(event) => setBindingForm({ ...bindingForm, deviceGroup: event.target.value })}
            />
          </label>
          <label>
            <span>{tr("生效开始时间（可选，RFC3339）")}</span>
            <Input
              aria-label={tr("生效开始时间")}
              value={bindingForm.effectiveFrom}
              placeholder="2026-12-24T00:00:00Z"
              onChange={(event) =>
                setBindingForm({ ...bindingForm, effectiveFrom: event.target.value })
              }
            />
          </label>
          <label>
            <span>{tr("生效结束时间（可选，RFC3339）")}</span>
            <Input
              aria-label={tr("生效结束时间")}
              value={bindingForm.effectiveUntil}
              placeholder="2027-12-24T00:00:00Z"
              onChange={(event) =>
                setBindingForm({ ...bindingForm, effectiveUntil: event.target.value })
              }
            />
          </label>
        </Space>
      </Modal>
    </Space>
  );
}
