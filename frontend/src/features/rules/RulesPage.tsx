import { localized, tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Alert, Button, Card, Input, Modal, Select, Space, Tag, Typography, message } from "antd";
import { useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import {
  ackRule,
  approveRule,
  disableRule,
  extractRuleSamples,
  getRuleDesiredState,
  getRuleDiff,
  impactRule,
  isRuleValidationResponse,
  listRuleReleaseApprovals,
  listRuleReleases,
  releaseRule,
  rollbackRule,
  validateRule,
  type RolloutMode,
  type RuleExtractSample,
  type RuleImpactReport,
  type RuleImpactSample,
  type RuleRelease,
  type RuleReleaseApproval,
  type RuleReleaseDiff,
  type RuleReleaseStatus,
  type RuleSampleExtractResult,
  type RuleValidationResponse,
} from "../../shared/api/bffClient";
import { ApiErrorNotice } from "../../shared/components/ApiErrorNotice";
import { AuditHint } from "../../shared/components/AuditHint";
import { confirmDanger } from "../../shared/components/DangerConfirm";
import { AsyncPage, PageLoading } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { InfoNotice } from "../../shared/components/InfoNotice";
import { PageHeader } from "../../shared/components/PageHeader";
import { useUnsavedChanges } from "../../shared/hooks/useUnsavedChanges";
import { formatDateTime, truncateHash } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const SAMPLE_RULE = localized(`{
  "id": "R-DEMO-001",
  "name": "E2E 演示：未授权 USB 存储接入",
  "version": 1,
  "dslVersion": 1,
  "scope": {
    "tenant": "*",
    "region": "*"
  },
  "when": {
    "all": [
      { "field": "device.type", "op": "eq", "value": "storage" },
      { "field": "device.authorized", "op": "eq", "value": false },
      { "field": "event.type", "op": "eq", "value": "usb.insert" }
    ]
  },
  "risk": "HIGH",
  "action": {
    "type": "BLOCK",
    "target": "device",
    "requireApproval": false
  },
  "window": {
    "cooldown": "10m",
    "effective": {
      "from": "2026-01-01T00:00:00Z",
      "to": "2027-12-31T23:59:59Z"
    }
  }
}`);

const SAMPLE_IMPACT_SAMPLES = `[
  {
    "deviceId": "sample-dev-1",
    "event": { "device": { "type": "storage", "authorized": false }, "event": { "type": "usb.insert" } }
  },
  {
    "deviceId": "sample-dev-2",
    "event": { "device": { "type": "storage", "authorized": true }, "event": { "type": "usb.insert" } }
  },
  {
    "deviceId": "sample-dev-3",
    "event": { "device": { "type": "printer", "authorized": true }, "event": { "type": "usb.insert" } }
  }
]`;

const RELEASE_STATUS_COLORS: Record<RuleReleaseStatus, string> = {
  VALIDATED: "blue",
  DISTRIBUTING: "blue",
  ACKED: "cyan",
  ACTIVE: "success",
  PAUSED: "blue",
  FAILED: "red",
  ROLLED_BACK: "default",
  DISABLED: "default",
};

const ROLLOUT_MODE_OPTIONS = localized([
  { value: "INCREMENTAL", label: "增量（INCREMENTAL）" },
  { value: "CANARY", label: "灰度（CANARY）" },
  { value: "SCHEDULED", label: "定时（SCHEDULED）" },
] as const);

function formatReleaseWindow(
  effectiveFrom?: string | null,
  effectiveUntil?: string | null,
): string {
  if (!effectiveFrom && !effectiveUntil) {
    return "—";
  }
  const from = effectiveFrom ? formatDateTime(effectiveFrom) : tr("立即");
  const until = effectiveUntil ? formatDateTime(effectiveUntil) : tr("长期");
  return tr("__p0__ 至 __p1__", { p0: from, p1: until });
}

function rolloutLabel(mode?: RolloutMode | null, percent?: number | null): string {
  const normalized = mode ?? "FULL";
  return normalized === "CANARY" || normalized === "INCREMENTAL"
    ? `${normalized} ${percent ?? "—"}%`
    : normalized;
}

function errorText(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

function RuleQueryCard({
  title,
  query,
  onRetry,
  children,
}: {
  title: string;
  query: { isLoading: boolean; error: unknown };
  onRetry: () => void;
  children: ReactNode;
}) {
  return (
    <Card size="small" title={title}>
      {query.isLoading ? (
        <PageLoading label={tr("正在加载__p0__…", { p0: title })} />
      ) : query.error ? (
        <ApiErrorNotice
          error={query.error}
          title={tr("__p0__加载失败", { p0: title })}
          messageOverride={errorText(query.error, tr("请稍后重试"))}
          onRetry={onRetry}
        />
      ) : (
        children
      )}
    </Card>
  );
}

export default function RulesPage() {
  const { modal } = App.useApp();
  const { tenant, region, role, can } = usePortal();
  const queryClient = useQueryClient();
  const canRead = can("rule:read");
  const canWrite = can("rule:write");
  const [editorValue, setEditorValue] = useState(SAMPLE_RULE);
  useUnsavedChanges(editorValue !== SAMPLE_RULE);
  const [validation, setValidation] = useState<RuleValidationResponse | null>(null);
  const [lastMessage, setLastMessage] = useState<string | null>(null);
  const [impactSamplesValue, setImpactSamplesValue] = useState(SAMPLE_IMPACT_SAMPLES);
  const [impactTotalDevices, setImpactTotalDevices] = useState("");
  const [impactReport, setImpactReport] = useState<RuleImpactReport | null>(null);
  const [sampleRuleId, setSampleRuleId] = useState("R-USB-001");
  const [sampleVerdict, setSampleVerdict] = useState<"" | "PASS" | "FAIL" | "UNKNOWN">("");
  const [sampleLimit, setSampleLimit] = useState("100");
  const [sampleResult, setSampleResult] = useState<RuleSampleExtractResult | null>(null);
  const [rolloutMode, setRolloutMode] = useState<RolloutMode>("FULL");
  const [canaryPercent, setCanaryPercent] = useState("");
  const [effectiveFrom, setEffectiveFrom] = useState("");
  const [effectiveUntil, setEffectiveUntil] = useState("");
  const [approveTarget, setApproveTarget] = useState<RuleRelease | null>(null);
  const [approveComment, setApproveComment] = useState("");
  const [approvalsTarget, setApprovalsTarget] = useState<RuleRelease | null>(null);

  const context = {
    tenantId: tenant.id,
    regionId: region.id,
    role: role.id,
  };

  const releasesQuery = useQuery({
    queryKey: ["rule-releases", tenant.id, region.id, role.id],
    queryFn: () => listRuleReleases(context),
    enabled: canRead,
  });
  const desiredQuery = useQuery({
    queryKey: ["rule-desired", tenant.id, region.id, role.id],
    queryFn: () => getRuleDesiredState(context),
    enabled: canRead,
  });
  const diffQuery = useQuery({
    queryKey: ["rule-diff", tenant.id, region.id, role.id],
    queryFn: () => getRuleDiff(context),
    enabled: canRead,
  });
  const approvalsQuery = useQuery({
    queryKey: ["rule-approvals", tenant.id, region.id, role.id, approvalsTarget?.releaseId],
    queryFn: () => {
      if (!approvalsTarget) {
        return Promise.resolve([] as RuleReleaseApproval[]);
      }
      return listRuleReleaseApprovals({ ...context, releaseId: approvalsTarget.releaseId });
    },
    enabled: canRead && approvalsTarget !== null,
  });

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ["rule-releases"] });
    void queryClient.invalidateQueries({ queryKey: ["rule-desired"] });
    void queryClient.invalidateQueries({ queryKey: ["rule-diff"] });
    void queryClient.invalidateQueries({ queryKey: ["rule-approvals"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-chain"] });
  };

  const parseEditor = (): unknown | null => {
    try {
      return JSON.parse(editorValue) as unknown;
    } catch (error) {
      message.error(tr("JSON 解析失败：__p0__", { p0: errorText(error, tr("格式无效")) }));
      return null;
    }
  };

  const validateMutation = useMutation({
    mutationFn: (rule: unknown) => validateRule({ ...context, rule }),
    onSuccess: (result) => {
      setValidation(result);
      if (result.valid) {
        setLastMessage(tr("DSL 校验通过，可继续发布。"));
      }
    },
    onError: (error) => message.error(errorText(error, tr("规则校验失败"))),
  });

  const impactMutation = useMutation({
    mutationFn: (params: {
      rule: unknown;
      samples: RuleImpactSample[];
      totalDevices?: number;
    }) => impactRule({ ...context, ...params }),
    onSuccess: (result) => {
      if (isRuleValidationResponse(result)) {
        setImpactReport(null);
        setValidation(result);
        message.error(tr("影响面评估校验未通过"));
        return;
      }
      setValidation(null);
      setImpactReport(result);
      setLastMessage(
        tr("影响面评估：样本 __p0__ 条 / __p1__ 台设备，命中 __p2__ 条 / __p3__ 台，命中率 __p4__%，预计命中设备数 __p5__。", { p0: result.sampleSize, p1: result.sampledDevices, p2: result.matchedSamples, p3: result.matchedDevices, p4: (result.hitRate * 100).toFixed(2), p5: result.estimatedDeviceCount }),
      );
    },
    onError: (error) => message.error(errorText(error, tr("影响面评估失败"))),
  });

  const sampleMutation = useMutation({
    mutationFn: (params: {
      ruleId: string;
      verdict?: "PASS" | "FAIL" | "UNKNOWN";
      limit?: number;
    }) => extractRuleSamples({ ...context, ...params }),
    onSuccess: (result) => {
      setSampleResult(result);
      message.success(tr("样本抽取成功：返回 __p0__ 条脱敏样本。", { p0: result.returned }));
    },
    onError: (error) =>
      message.error(tr("样本抽取失败：__p0__", { p0: errorText(error, tr("请稍后重试")) })),
  });

  const releaseMutation = useMutation({
    mutationFn: (params: {
      rule: unknown;
      rolloutMode: RolloutMode;
      canaryPercent?: number;
      effectiveFrom?: string;
      effectiveUntil?: string;
    }) => releaseRule({ ...context, ...params }),
    onSuccess: (result) => {
      if (isRuleValidationResponse(result)) {
        setValidation(result);
        message.error(tr("规则校验未通过，未发布"));
        return;
      }
      setValidation(null);
      setLastMessage(
        tr("规则 __p0__ v__p1__ 已提交发布，状态 __p2__，期望版本 __p3__。", { p0: result.ruleId, p1: result.ruleVersion, p2: result.status, p3: result.desiredVersion }),
      );
      message.success(tr("规则已发布：__p0__", { p0: result.status }));
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, tr("规则发布失败"))),
  });

  const approveMutation = useMutation({
    mutationFn: (params: { releaseId: string; comment?: string }) =>
      approveRule({ ...context, ...params }),
    onSuccess: (result) => {
      if (isRuleValidationResponse(result)) {
        setValidation(result);
        return;
      }
      setValidation(null);
      setApproveTarget(null);
      setApproveComment("");
      setLastMessage(tr("发布 __p0__ 已审批，状态 __p1__。", { p0: result.releaseId, p1: result.status }));
      message.success(tr("审批完成"));
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, tr("审批失败"))),
  });

  const ackMutation = useMutation({
    mutationFn: (params: {
      ruleId: string;
      desiredVersion: number;
      actualVersion: number;
      outcome: string;
    }) => ackRule({ ...context, ...params }),
    onSuccess: (result, variables) => {
      if (isRuleValidationResponse(result)) {
        setValidation(result);
        return;
      }
      setValidation(null);
      setLastMessage(
        tr("规则 __p0__ ACK 已上报（outcome=__p1__），当前状态 __p2__。", { p0: variables.ruleId, p1: variables.outcome, p2: result.status }),
      );
      message.success(tr("ACK 已上报"));
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, tr("ACK 上报失败"))),
  });

  const disableMutation = useMutation({
    mutationFn: (ruleId: string) => disableRule({ ...context, ruleId }),
    onSuccess: (result) => {
      if (isRuleValidationResponse(result)) {
        setValidation(result);
        message.error(result.errors.map((item) => item.message).join("；") || tr("停用失败"));
        return;
      }
      setValidation(null);
      setLastMessage(
        tr("规则 __p0__ 已停用，状态 __p1__。", { p0: result.ruleId, p1: result.status }),
      );
      message.success(tr("停用已提交"));
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, tr("停用失败"))),
  });

  const rollbackMutation = useMutation({
    mutationFn: (ruleId: string) => rollbackRule({ ...context, ruleId }),
    onSuccess: (result) => {
      if (isRuleValidationResponse(result)) {
        setValidation(result);
        message.error(result.errors.map((item) => item.message).join("；") || tr("回滚失败"));
        return;
      }
      setValidation(null);
      setLastMessage(
        tr("规则 __p0__ 已回滚到 v__p1__，生成期望版本 __p2__（__p3__）。", { p0: result.ruleId, p1: result.ruleVersion, p2: result.desiredVersion, p3: result.status }),
      );
      message.success(tr("回滚已提交"));
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, tr("回滚失败"))),
  });

  const handleValidate = () => {
    const rule = parseEditor();
    if (rule) {
      validateMutation.mutate(rule);
    }
  };

  const handleImpact = () => {
    const rule = parseEditor();
    if (!rule) {
      return;
    }
    let parsedSamples: unknown;
    try {
      parsedSamples = JSON.parse(impactSamplesValue) as unknown;
    } catch (error) {
      message.error(tr("样本 JSON 解析失败：__p0__", { p0: errorText(error, tr("格式无效")) }));
      return;
    }
    if (!Array.isArray(parsedSamples) || parsedSamples.length === 0) {
      message.error(tr("影响面样本必须为非空 JSON 数组"));
      return;
    }
    const samples = parsedSamples as RuleImpactSample[];
    if (
      samples.some(
        (item) =>
          typeof item !== "object" ||
          item === null ||
          typeof item.deviceId !== "string" ||
          !item.deviceId.trim() ||
          typeof item.event !== "object" ||
          item.event === null,
      )
    ) {
      message.error(tr("每条影响面样本必须包含非空 deviceId 与 event 对象"));
      return;
    }
    let totalDevices: number | undefined;
    if (impactTotalDevices.trim()) {
      const parsed = Number(impactTotalDevices);
      if (!Number.isInteger(parsed) || parsed < 0) {
        message.error(tr("影响面设备总数必须为非负整数"));
        return;
      }
      totalDevices = parsed;
    }
    impactMutation.mutate({ rule, samples, totalDevices });
  };

  const handleExtractSamples = () => {
    const ruleId = sampleRuleId.trim();
    if (!ruleId) {
      message.error(tr("请填写规则 ID 后再抽取样本。"));
      return;
    }
    let limit: number | undefined;
    if (sampleLimit.trim()) {
      const parsed = Number(sampleLimit);
      if (!Number.isInteger(parsed) || parsed < 1 || parsed > 1000) {
        message.error(tr("样本条数上限必须为 1 到 1000 的整数"));
        return;
      }
      limit = parsed;
    }
    sampleMutation.mutate({
      ruleId,
      verdict: sampleVerdict || undefined,
      limit,
    });
  };

  const handleRelease = () => {
    const rule = parseEditor();
    if (!rule) {
      return;
    }
    const canaryMode = rolloutMode === "CANARY" || rolloutMode === "INCREMENTAL";
    let percent: number | undefined;
    if (canaryMode) {
      const parsed = Number(canaryPercent);
      if (!canaryPercent.trim() || !Number.isInteger(parsed) || parsed < 1 || parsed > 100) {
        message.error(tr("灰度或增量下发必须填写 1-100 的整数灰度比例"));
        return;
      }
      percent = parsed;
    }
    if (rolloutMode === "SCHEDULED" && !effectiveFrom.trim()) {
      message.error(tr("定时下发必须填写生效开始时间（RFC3339）"));
      return;
    }
    const fromText = effectiveFrom.trim();
    const untilText = effectiveUntil.trim();
    if (fromText || untilText) {
      const fromMs = fromText ? Date.parse(fromText) : null;
      const untilMs = untilText ? Date.parse(untilText) : null;
      if ((fromText && Number.isNaN(fromMs)) || (untilText && Number.isNaN(untilMs))) {
        message.error(tr("生效窗口时间必须为合法 RFC3339 格式"));
        return;
      }
      if (fromMs !== null && untilMs !== null && fromMs >= untilMs) {
        message.error(tr("生效开始时间必须早于结束时间"));
        return;
      }
    }
    confirmDanger(modal, {
      title: tr("确认发布规则 __p0__？", { p0: String((rule as { ruleId?: unknown }).ruleId ?? "—") }),
      impact: tr("发布模式：__p0__；灰度比例：__p1__；生效窗口：__p2__ ~ __p3__。发布将生成新的不可变期望版本并写入审计链。", {
        p0: rolloutMode,
        p1: canaryMode ? `${percent ?? 0}%` : tr("全量"),
        p2: fromText || tr("立即"),
        p3: untilText || tr("长期"),
      }),
      auditAction: "rule.release",
      okText: tr("确认发布"),
      reasonRequired: true,
      onConfirm: async () => {
        await releaseMutation.mutateAsync({
          rule,
          rolloutMode,
          canaryPercent: percent,
          effectiveFrom: fromText || undefined,
          effectiveUntil: untilText || undefined,
        });
      },
    });
  };

  const handleApprove = (record: RuleRelease) => {
    setApproveComment("");
    setApproveTarget(record);
  };

  const submitApprove = () => {
    if (!approveTarget) {
      return;
    }
    const comment = approveComment.trim();
    if (comment.length > 500) {
      message.error(tr("审批意见不能超过 500 字符。"));
      return;
    }
    approveMutation.mutate({
      releaseId: approveTarget.releaseId,
      ...(comment ? { comment } : {}),
    });
  };

  const handleDisable = (record: RuleRelease) => {
    confirmDanger(modal, {
      title: tr("确认停用规则 __p0__？", { p0: record.ruleId }),
      impact: tr("停用后区域将卸载该规则并回报 DISABLED ACK；历史版本与回滚能力保留，操作会写入审计链。"),
      auditAction: "rule.disable",
      okText: tr("确认停用"),
      reasonRequired: true,
      onConfirm: async () => {
        await disableMutation.mutateAsync(record.ruleId);
      },
    });
  };

  const handleRollback = (record: RuleRelease) => {
    confirmDanger(modal, {
      title: tr("确认回滚规则 __p0__？", { p0: record.ruleId }),
      impact: tr("将回滚到上一不可变版本，并生成新的 DISTRIBUTING 期望版本。该操作会写入审计链。"),
      auditAction: "rule.rollback",
      okText: tr("确认回滚"),
      reasonRequired: true,
      onConfirm: async () => {
        await rollbackMutation.mutateAsync(record.ruleId);
      },
    });
  };

  const releaseColumns: DataTableColumn<RuleRelease>[] = [
    {
      key: "ruleId",
      title: tr("规则 ID"),
      width: 140,
      render: (record) => <Typography.Text code>{record.ruleId}</Typography.Text>,
    },
    {
      key: "ruleVersion",
      title: tr("规则版本"),
      width: 90,
      render: (record) => `v${record.ruleVersion}`,
    },
    {
      key: "desiredVersion",
      title: tr("期望版本"),
      width: 90,
      render: (record) => record.desiredVersion,
    },
    {
      key: "status",
      title: tr("状态"),
      width: 130,
      render: (record) => (
        <Tag color={RELEASE_STATUS_COLORS[record.status]}>{record.status}</Tag>
      ),
    },
    {
      key: "rollout",
      title: tr("下发模式/比例"),
      width: 160,
      render: (record) => rolloutLabel(record.rolloutMode, record.canaryPercent),
    },
    {
      key: "effectiveWindow",
      title: tr("生效窗口"),
      width: 230,
      render: (record) => formatReleaseWindow(record.effectiveFrom, record.effectiveUntil),
    },
    {
      key: "requiresApproval",
      title: tr("需审批"),
      width: 80,
      render: (record) => (record.requiresApproval ? tr("是") : tr("否")),
    },
    {
      key: "submittedBy",
      title: tr("提交人"),
      width: 110,
      render: (record) => record.submittedBy ?? "—",
    },
    {
      key: "approvedBy",
      title: tr("审批人"),
      width: 110,
      render: (record) => record.approvedBy ?? "—",
    },
    {
      key: "updatedAt",
      title: tr("更新时间"),
      width: 190,
      render: (record) => formatDateTime(record.updatedAt),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 260,
      render: (record) => (
        <Space size={4}>
          {record.status === "VALIDATED" ? (
            <Button
              size="small"
              type="primary"
              disabled={!canWrite}
              loading={approveMutation.isPending}
              onClick={() => handleApprove(record)}
            >
              {tr("审批")}</Button>
          ) : null}
          <Button
            size="small"
            disabled={!canRead}
            onClick={() => setApprovalsTarget(record)}
          >
            {tr("审批记录")}</Button>
          {record.status !== "VALIDATED" && record.status !== "DISABLED" ? (
            <Button
              size="small"
              disabled={!canWrite}
              loading={disableMutation.isPending}
              onClick={() => handleDisable(record)}
            >
              {tr("停用")}</Button>
          ) : null}
          <Button
            size="small"
            danger
            disabled={!canWrite || record.status === "VALIDATED"}
            loading={rollbackMutation.isPending}
            onClick={() => handleRollback(record)}
          >
            {tr("回滚")}</Button>
        </Space>
      ),
    },
  ];

  const approvalColumns: DataTableColumn<RuleReleaseApproval>[] = [
    {
      key: "decision",
      title: tr("审批决定"),
      width: 110,
      render: (record) => (
        <Tag color={record.decision === "APPROVED" ? "success" : "red"}>{record.decision}</Tag>
      ),
    },
    {
      key: "approver",
      title: tr("审批人"),
      width: 130,
      render: (record) => record.approver,
    },
    {
      key: "approvalId",
      title: tr("外部审批单号"),
      width: 160,
      render: (record) => record.approvalId ?? "—",
    },
    {
      key: "comment",
      title: tr("审批意见"),
      render: (record) => record.comment ?? "—",
    },
    {
      key: "decidedAt",
      title: tr("决定时间"),
      width: 190,
      render: (record) => formatDateTime(record.decidedAt),
    },
  ];

  const diffColumns: DataTableColumn<RuleReleaseDiff>[] = [
    {
      key: "ruleId",
      title: tr("规则 ID"),
      width: 140,
      render: (record) => <Typography.Text code>{record.ruleId}</Typography.Text>,
    },
    {
      key: "desiredVersion",
      title: tr("期望版本号"),
      width: 100,
      render: (record) => record.desiredVersion,
    },
    {
      key: "desiredRuleVersion",
      title: tr("期望规则版本"),
      width: 110,
      render: (record) => `v${record.desiredRuleVersion}`,
    },
    {
      key: "actualVersion",
      title: tr("区域实际版本"),
      width: 110,
      render: (record) => (record.actualVersion == null ? "—" : `v${record.actualVersion}`),
    },
    {
      key: "inSync",
      title: tr("对账结果"),
      width: 100,
      render: (record) => (
        <Tag color={record.inSync ? "success" : "red"}>{record.inSync ? tr("已同步") : tr("未同步")}</Tag>
      ),
    },
    {
      key: "status",
      title: tr("发布状态"),
      width: 120,
      render: (record) => (
        <Tag color={RELEASE_STATUS_COLORS[record.status]}>{record.status}</Tag>
      ),
    },
    {
      key: "rollout",
      title: tr("下发模式/比例"),
      width: 150,
      render: (record) => rolloutLabel(record.rolloutMode, record.canaryPercent),
    },
    {
      key: "effectiveWindow",
      title: tr("生效窗口"),
      width: 220,
      render: (record) => formatReleaseWindow(record.effectiveFrom, record.effectiveUntil),
    },
    {
      key: "actions",
      title: tr("区域上报"),
      width: 200,
      render: (record) => (
        <Space size={4}>
          <Button
            size="small"
            disabled={!canWrite}
            loading={ackMutation.isPending}
            onClick={() =>
              ackMutation.mutate({
                ruleId: record.ruleId,
                desiredVersion: record.desiredVersion,
                actualVersion: record.desiredRuleVersion,
                outcome: "SUCCESS",
              })
            }
          >
            {tr("ACK 生效")}</Button>
          <Button
            size="small"
            danger
            disabled={!canWrite}
            loading={ackMutation.isPending}
            onClick={() =>
              ackMutation.mutate({
                ruleId: record.ruleId,
                desiredVersion: record.desiredVersion,
                actualVersion: record.desiredRuleVersion,
                outcome: "FAILED",
              })
            }
          >
            {tr("上报失败")}</Button>
        </Space>
      ),
    },
  ];

  const desiredColumns: DataTableColumn<
    NonNullable<typeof desiredQuery.data>["releases"][number]
  >[] = [
    {
      key: "ruleId",
      title: tr("规则 ID"),
      width: 140,
      render: (record) => <Typography.Text code>{record.ruleId}</Typography.Text>,
    },
    {
      key: "ruleVersion",
      title: tr("规则版本"),
      width: 100,
      render: (record) => `v${record.ruleVersion}`,
    },
    {
      key: "desiredVersion",
      title: tr("期望版本号"),
      width: 110,
      render: (record) => record.desiredVersion,
    },
    {
      key: "status",
      title: tr("状态"),
      width: 130,
      render: (record) => (
        <Tag color={RELEASE_STATUS_COLORS[record.status]}>{record.status}</Tag>
      ),
    },
    {
      key: "checksum",
      title: tr("内容校验和"),
      width: 200,
      render: (record) => (
        <Typography.Text code title={record.checksum}>
          {truncateHash(record.checksum)}
        </Typography.Text>
      ),
    },
  ];

  const releases = releasesQuery.data ?? [];
  const diffs = diffQuery.data ?? [];
  const desired = desiredQuery.data?.releases ?? [];
  const queries = [releasesQuery, desiredQuery, diffQuery];
  const loading = queries.every((query) => query.isLoading);
  const failedModules = [
    releasesQuery.error ? tr("发布记录") : null,
    desiredQuery.error ? tr("期望状态") : null,
    diffQuery.error ? tr("版本差异") : null,
  ].filter((module): module is string => module !== null);
  const allFailed = failedModules.length === queries.length;
  const error = allFailed
    ? (releasesQuery.error ?? desiredQuery.error ?? diffQuery.error)
    : null;
  const empty =
    !loading &&
    failedModules.length === 0 &&
    releases.length === 0 &&
    diffs.length === 0 &&
    desired.length === 0;
  const partial = !loading && failedModules.length > 0 && !allFailed;

  const onRetry = () => {
    void releasesQuery.refetch();
    void desiredQuery.refetch();
    void diffQuery.refetch();
  };

  return (
    <Space orientation="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.rules"
        description={tr("规则 DSL 校验、发布审批、灰度/定时下发、生效窗口、期望状态对账、区域 ACK 与版本回滚。当前区域：__p0__。", { p0: region.name })}
        extra={
          <Button onClick={onRetry} disabled={!canRead}>
            {tr("刷新")}</Button>
        }
      />

      <InfoNotice title={tr("操作审计提示")}>
        {tr("规则校验、发布（含灰度/定时与生效窗口）、审批、ACK、自动暂停与回滚都会写入控制面审计哈希链，可在“审计查询”页面按 rule.release.* 动作筛选验证。")}
      </InfoNotice>

      {!canWrite && canRead ? (
        <Alert
          type="warning"
          showIcon
          title={tr("当前角色只读")}
          description={tr("发布、审批、ACK 与回滚需要 rule:write 权限（对应 ADMIN 角色），请切换到“中心管理员”后操作。")}
        />
      ) : null}

      {releases.some((release) => release.status === "PAUSED") ? (
        <Alert
          type="warning"
          showIcon
          title={tr("存在自动暂停的发布（PAUSED）")}
          description={tr("灰度或增量下发收到 FAILED ACK 后会自动暂停；暂停后晚到的成功 ACK 不会自动恢复，需人工回滚或重新发布。相关审计动作：rule.release.paused。")}
          action={<Link to="/audit?action=rule.release.paused">{tr("查看暂停审计")}</Link>}
        />
      ) : null}

      {partial ? (
        <Alert
          type="warning"
          showIcon
          title={tr("部分规则模块加载失败")}
          description={tr("__p0__请求失败，已成功加载的模块继续保留。", { p0: failedModules.join("、") })}
          action={
            <Button size="small" onClick={onRetry}>
              {tr("重试")}</Button>
          }
        />
      ) : null}

      <AsyncPage
        loading={loading}
        error={error}
        forbidden={!canRead}
        forbiddenTitle={tr("无权限访问规则治理")}
        loadingLabel={tr("正在加载规则发布、期望状态与差异…")}
        empty={false}
        emptyTitle={tr("当前数据范围暂无规则发布")}
        emptyDescription={tr("__p0__ / __p1__ 尚未发布任何规则。", { p0: tenant.name, p1: region.name })}
        partial={false}
        failedRegions={[]}
        onRetry={onRetry}
      >
        {empty ? (
          <Alert
            type="info"
            showIcon
            title={tr("当前数据范围暂无规则发布")}
            description={tr("__p0__ / __p1__ 尚未发布任何规则，可在下方编辑器校验并发布示例规则。", { p0: tenant.name, p1: region.name })}
          />
        ) : null}
        <Card
          size="small"
          title={tr("规则 DSL 校验与发布")}
          extra={
            <Space>
              <Button
                onClick={handleValidate}
                disabled={!canWrite}
                loading={validateMutation.isPending}
              >
                {tr("校验 DSL")}</Button>
              <Button
                onClick={handleImpact}
                disabled={!canWrite}
                loading={impactMutation.isPending}
              >
                {tr("影响面评估")}</Button>
              <Button
                type="primary"
                onClick={handleRelease}
                disabled={!canWrite}
                loading={releaseMutation.isPending}
              >
                {tr("发布规则")}</Button>
            </Space>
          }
        >
          <Space orientation="vertical" size="small" style={{ width: "100%" }}>
            <Typography.Text type="secondary">
              {tr("修改规则内容（例如名称追加 v2）并将版本号改为 2 可发布新版本，用于验证审批、ACK 与回滚流程。 灰度/增量下发需填写比例，定时下发需填写生效开始时间（RFC3339 UTC，例如 2026-12-24T00:00:00Z）。")}</Typography.Text>
            <Space wrap size={12} align="end">
              <Space orientation="vertical" size={2}>
                <span>{tr("下发模式")}</span>
                <FilterSelect
                  ariaLabel={tr("下发模式")}
                  placeholder={tr("全量（FULL）")}
                  value={rolloutMode === "FULL" ? undefined : rolloutMode}
                  options={ROLLOUT_MODE_OPTIONS}
                  onChange={(value) => setRolloutMode((value as RolloutMode | undefined) ?? "FULL")}
                  width={190}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>{tr("灰度比例（%）")}</span>
                <Input
                  aria-label={tr("灰度比例（%）")}
                  value={canaryPercent}
                  disabled={rolloutMode !== "CANARY" && rolloutMode !== "INCREMENTAL"}
                  onChange={(event) => setCanaryPercent(event.target.value)}
                  placeholder="1-100"
                  style={{ width: 120 }}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>{tr("生效开始时间（RFC3339）")}</span>
                <Input
                  aria-label={tr("生效开始时间（RFC3339）")}
                  value={effectiveFrom}
                  onChange={(event) => setEffectiveFrom(event.target.value)}
                  placeholder="2026-12-24T00:00:00Z"
                  style={{ width: 230 }}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>{tr("生效结束时间（RFC3339）")}</span>
                <Input
                  aria-label={tr("生效结束时间（RFC3339）")}
                  value={effectiveUntil}
                  onChange={(event) => setEffectiveUntil(event.target.value)}
                  placeholder="2026-12-25T00:00:00Z"
                  style={{ width: 230 }}
                />
              </Space>
            </Space>
            <Input.TextArea
              aria-label={tr("规则 DSL JSON")}
              value={editorValue}
              onChange={(event) => setEditorValue(event.target.value)}
              autoSize={{ minRows: 12, maxRows: 24 }}
              spellCheck={false}
            />
            <Typography.Text type="secondary">
              {tr("影响面评估样本（脱敏 JSON 数组，每条包含 deviceId 与 device/event 事件对象；可选填写目标设备总数按样本命中率外推）。")}</Typography.Text>
            <Space wrap size={12} align="end">
              <Space orientation="vertical" size={2}>
                <span>{tr("影响面设备总数（可选）")}</span>
                <Input
                  aria-label={tr("影响面设备总数（可选）")}
                  value={impactTotalDevices}
                  onChange={(event) => setImpactTotalDevices(event.target.value)}
                  placeholder={tr("例如 300")}
                  style={{ width: 160 }}
                />
              </Space>
            </Space>
            <Input.TextArea
              aria-label={tr("影响面样本 JSON")}
              value={impactSamplesValue}
              onChange={(event) => setImpactSamplesValue(event.target.value)}
              autoSize={{ minRows: 6, maxRows: 16 }}
              spellCheck={false}
            />
            {impactReport ? (
              <Alert
                type="info"
                showIcon
                title={tr("影响面评估结果：预计命中设备数 __p0__", { p0: impactReport.estimatedDeviceCount })}
                description={tr("样本 __p0__ 条 / __p1__ 台设备；命中 __p2__ 条 / __p3__ 台；命中率 __p4__%__p5__。", { p0: impactReport.sampleSize, p1: impactReport.sampledDevices, p2: impactReport.matchedSamples, p3: impactReport.matchedDevices, p4: (impactReport.hitRate * 100).toFixed(2), p5: impactReport.totalDevices == null ? tr("；未提供目标设备总数，按样本命中设备数展示") : tr("；目标设备总数 __p0__", { p0: impactReport.totalDevices }) })}
              />
            ) : null}
            <AuditHint action="rule.release" />
            {validation ? (
              validation.valid ? (
                <Alert type="success" showIcon title={tr("DSL 校验通过")} />
              ) : (
                <Alert
                  type="error"
                  showIcon
                  title={tr("DSL 校验未通过")}
                  description={
                    <Space orientation="vertical" size={2}>
                      {validation.errors.map((item, index) => (
                        <Typography.Text key={`${item.path}-${item.code}-${index}`}>
                          <Typography.Text code>{item.path}</Typography.Text> [{item.code}]{""}
                          {item.message}
                        </Typography.Text>
                      ))}
                    </Space>
                  }
                />
              )
            ) : null}
            {lastMessage ? <Alert type="info" showIcon title={lastMessage} /> : null}
          </Space>
        </Card>

        <RuleQueryCard
          title={tr("发布记录（含待审批）")}
          query={releasesQuery}
          onRetry={() => void releasesQuery.refetch()}
        >
          <DataTable<RuleRelease>
            caption={tr("规则发布记录")}
            columns={releaseColumns}
            rows={releases}
            rowKey={(record) => record.releaseId}
            page={1}
            pageSize={Math.max(releases.length, 10)}
            total={releases.length}
            onPageChange={() => undefined}
          />
        </RuleQueryCard>

        <RuleQueryCard
          title={tr("区域期望状态与实际对账")}
          query={diffQuery}
          onRetry={() => void diffQuery.refetch()}
        >
          <DataTable<RuleReleaseDiff>
            caption={tr("规则发布差异")}
            columns={diffColumns}
            rows={diffs}
            rowKey={(record) => record.ruleId}
            page={1}
            pageSize={Math.max(diffs.length, 10)}
            total={diffs.length}
            onPageChange={() => undefined}
          />
        </RuleQueryCard>

        <RuleQueryCard
          title={tr("期望状态（仅已审批可下发版本）")}
          query={desiredQuery}
          onRetry={() => void desiredQuery.refetch()}
        >
          <DataTable<(typeof desired)[number]>
            caption={tr("规则期望状态")}
            columns={desiredColumns}
            rows={desired}
            rowKey={(record) => record.ruleId}
            page={1}
            pageSize={Math.max(desired.length, 10)}
            total={desired.length}
            onPageChange={() => undefined}
          />
        </RuleQueryCard>

        <Card size="small" title={tr("规则样本抽取（脱敏）")}>
          <Space orientation="vertical" size="small" style={{ width: "100%" }}>
            {role.id === "observer" ? (
              <Alert
                type="warning"
                showIcon
                title={tr("当前角色只读：仅可查看规则与样本抽取结果，不可执行抽取。")}
              />
            ) : null}
            <Typography.Text type="secondary">
              {tr("从区域检测结果抽取脱敏证据样本，仅 ADMIN/OPERATOR/AUDITOR 可执行，结果不含 L3 明文。")}
            </Typography.Text>
            <Space wrap size={12} align="end">
              <Space orientation="vertical" size={2}>
                <span>{tr("规则 ID")}</span>
                <Input
                  aria-label={tr("抽取样本规则 ID")}
                  value={sampleRuleId}
                  onChange={(event) => setSampleRuleId(event.target.value)}
                  style={{ width: 180 }}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>{tr("结论（可选）")}</span>
                <Select
                  aria-label={tr("样本结论筛选")}
                  style={{ width: 140 }}
                  value={sampleVerdict}
                  options={[
                    { value: "", label: tr("全部结论") },
                    { value: "PASS", label: "PASS" },
                    { value: "FAIL", label: "FAIL" },
                    { value: "UNKNOWN", label: "UNKNOWN" },
                  ]}
                  onChange={(value) => setSampleVerdict(value as "" | "PASS" | "FAIL" | "UNKNOWN")}
                />
              </Space>
              <Space orientation="vertical" size={2}>
                <span>{tr("样本条数上限")}</span>
                <Input
                  aria-label={tr("样本条数上限")}
                  value={sampleLimit}
                  onChange={(event) => setSampleLimit(event.target.value)}
                  placeholder="1-1000"
                  style={{ width: 120 }}
                />
              </Space>
              <Button
                onClick={handleExtractSamples}
                disabled={!canRead || role.id === "observer" || sampleMutation.isPending}
                loading={sampleMutation.isPending}
              >
                {tr("抽取样本")}</Button>
            </Space>
            {sampleResult ? (
              <Alert
                type="info"
                showIcon
                title={tr("样本抽取结果（共 __p0__ 条，上限 __p1__）", {
                  p0: sampleResult.returned,
                  p1: sampleResult.limit,
                })}
                description={tr("样本抽取仅返回脱敏证据摘要与设备 HMAC，不返回 L3 明文。")}
              />
            ) : null}
            {sampleResult && sampleResult.items.length === 0 ? (
              <Typography.Text type="secondary">{tr("规则样本抽取为空。")}</Typography.Text>
            ) : null}
            {sampleResult && sampleResult.items.length > 0 ? (
              <DataTable<RuleExtractSample>
                caption={tr("规则样本抽取结果")}
                columns={[
                  {
                    key: "resultId",
                    title: tr("结果 ID"),
                    width: 180,
                    render: (record) => <Typography.Text code>{record.resultId}</Typography.Text>,
                  },
                  {
                    key: "rule",
                    title: tr("规则 ID"),
                    width: 160,
                    render: (record) => (
                      <Space orientation="vertical" size={2}>
                        <span>{record.ruleId}</span>
                        <Typography.Text type="secondary">v{record.ruleVersion}</Typography.Text>
                      </Space>
                    ),
                  },
                  {
                    key: "verdict",
                    title: tr("结论"),
                    width: 100,
                    render: (record) => (
                      <Tag color={record.verdict === "FAIL" ? "red" : record.verdict === "PASS" ? "green" : "default"}>
                        {record.verdict}
                      </Tag>
                    ),
                  },
                  {
                    key: "riskLevel",
                    title: tr("风险级别"),
                    width: 100,
                    render: (record) => record.riskLevel,
                  },
                  {
                    key: "evidence",
                    title: tr("脱敏证据"),
                    render: (record) => record.matchedEvidence.join("；") || "—",
                  },
                  {
                    key: "device",
                    title: tr("设备摘要"),
                    width: 160,
                    render: (record) => (
                      <Typography.Text code title={record.deviceIdHash}>
                        {truncateHash(record.deviceIdHash)}
                      </Typography.Text>
                    ),
                  },
                  {
                    key: "evaluatedAt",
                    title: tr("评估时间"),
                    width: 180,
                    render: (record) => formatDateTime(record.evaluatedAt),
                  },
                ]}
                rows={sampleResult.items}
                rowKey={(record) => record.resultId}
                page={1}
                pageSize={Math.max(sampleResult.items.length, 10)}
                total={sampleResult.items.length}
                onPageChange={() => undefined}
              />
            ) : null}
          </Space>
        </Card>
      </AsyncPage>

      <Modal
        title={tr("审批规则发布")}
        open={approveTarget !== null}
        onCancel={() => {
          if (!approveMutation.isPending) {
            setApproveTarget(null);
            setApproveComment("");
          }
        }}
        onOk={submitApprove}
        okText={tr("确认审批")}
        cancelText={tr("取消")}
        confirmLoading={approveMutation.isPending}
        destroyOnHidden
      >
        {approveTarget ? (
          <Space orientation="vertical" size="small" style={{ width: "100%" }}>
            <Typography.Text>
              {tr("规则 __p0__ 版本 v__p1__，发布 __p2__。审批意见可选，最多 500 字符，将写入独立审批记录。", {
                p0: approveTarget.ruleId,
                p1: approveTarget.ruleVersion,
                p2: approveTarget.releaseId,
              })}
            </Typography.Text>
            <Input.TextArea
              aria-label={tr("审批意见（可选）")}
              value={approveComment}
              maxLength={500}
              showCount
              autoSize={{ minRows: 3, maxRows: 8 }}
              placeholder={tr("例如：已复核影响面与回滚方案")}
              onChange={(event) => setApproveComment(event.target.value)}
            />
          </Space>
        ) : null}
      </Modal>

      <Modal
        title={tr("审批记录")}
        open={approvalsTarget !== null}
        onCancel={() => setApprovalsTarget(null)}
        footer={<Button onClick={() => setApprovalsTarget(null)}>{tr("关闭")}</Button>}
        width={780}
        destroyOnHidden
      >
        {approvalsTarget ? (
          <Space orientation="vertical" size="small" style={{ width: "100%" }}>
            <Typography.Text type="secondary">
              {tr("规则 __p0__ 版本 v__p1__ / 发布 __p2__ 的独立审批记录（按决定时间倒序）。", {
                p0: approvalsTarget.ruleId,
                p1: approvalsTarget.ruleVersion,
                p2: approvalsTarget.releaseId,
              })}
            </Typography.Text>
            {approvalsQuery.isLoading ? (
              <PageLoading label={tr("正在加载审批记录…")} />
            ) : approvalsQuery.error ? (
              <ApiErrorNotice
                error={approvalsQuery.error}
                title={tr("审批记录加载失败")}
                messageOverride={errorText(approvalsQuery.error, tr("请稍后重试"))}
                onRetry={() => void approvalsQuery.refetch()}
              />
            ) : (approvalsQuery.data ?? []).length === 0 ? (
              <Alert type="info" showIcon title={tr("暂无审批记录")} />
            ) : (
              <DataTable<RuleReleaseApproval>
                caption={tr("规则发布审批记录")}
                columns={approvalColumns}
                rows={approvalsQuery.data ?? []}
                rowKey={(record) => record.approvalRecordId}
                page={1}
                pageSize={Math.max((approvalsQuery.data ?? []).length, 10)}
                total={(approvalsQuery.data ?? []).length}
                onPageChange={() => undefined}
              />
            )}
          </Space>
        ) : null}
      </Modal>
    </Space>
  );
}
