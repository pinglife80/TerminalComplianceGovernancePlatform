import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Card, Input, Modal, Space, Tag, Typography, message } from "antd";
import { useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import {
  ackRule,
  approveRule,
  getRuleDesiredState,
  getRuleDiff,
  impactRule,
  isRuleValidationResponse,
  listRuleReleases,
  releaseRule,
  rollbackRule,
  validateRule,
  type RolloutMode,
  type RuleImpactReport,
  type RuleImpactSample,
  type RuleRelease,
  type RuleReleaseDiff,
  type RuleReleaseStatus,
  type RuleValidationResponse,
} from "../../shared/api/bffClient";
import { AsyncPage, PageLoading } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { PageHeader } from "../../shared/components/PageHeader";
import { formatDateTime, truncateHash } from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const SAMPLE_RULE = `{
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
}`;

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
  ACTIVE: "green",
  PAUSED: "blue",
  FAILED: "red",
  ROLLED_BACK: "default",
};

const ROLLOUT_MODE_OPTIONS = [
  { value: "INCREMENTAL", label: "增量（INCREMENTAL）" },
  { value: "CANARY", label: "灰度（CANARY）" },
  { value: "SCHEDULED", label: "定时（SCHEDULED）" },
] as const;

function formatReleaseWindow(
  effectiveFrom?: string | null,
  effectiveUntil?: string | null,
): string {
  if (!effectiveFrom && !effectiveUntil) {
    return "—";
  }
  const from = effectiveFrom ? formatDateTime(effectiveFrom) : "立即";
  const until = effectiveUntil ? formatDateTime(effectiveUntil) : "长期";
  return `${from} 至 ${until}`;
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
        <PageLoading label={`正在加载${title}…`} />
      ) : query.error ? (
        <Alert
          type="error"
          showIcon
          message={`${title}加载失败`}
          description={errorText(query.error, "请稍后重试")}
          action={
            <Button size="small" onClick={onRetry}>
              重试
            </Button>
          }
        />
      ) : (
        children
      )}
    </Card>
  );
}

export default function RulesPage() {
  const { tenant, region, role, can } = usePortal();
  const queryClient = useQueryClient();
  const canRead = can("rule:read");
  const canWrite = can("rule:write");
  const [editorValue, setEditorValue] = useState(SAMPLE_RULE);
  const [validation, setValidation] = useState<RuleValidationResponse | null>(null);
  const [lastMessage, setLastMessage] = useState<string | null>(null);
  const [impactSamplesValue, setImpactSamplesValue] = useState(SAMPLE_IMPACT_SAMPLES);
  const [impactTotalDevices, setImpactTotalDevices] = useState("");
  const [impactReport, setImpactReport] = useState<RuleImpactReport | null>(null);
  const [rolloutMode, setRolloutMode] = useState<RolloutMode>("FULL");
  const [canaryPercent, setCanaryPercent] = useState("");
  const [effectiveFrom, setEffectiveFrom] = useState("");
  const [effectiveUntil, setEffectiveUntil] = useState("");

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

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ["rule-releases"] });
    void queryClient.invalidateQueries({ queryKey: ["rule-desired"] });
    void queryClient.invalidateQueries({ queryKey: ["rule-diff"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    void queryClient.invalidateQueries({ queryKey: ["audit-chain"] });
  };

  const parseEditor = (): unknown | null => {
    try {
      return JSON.parse(editorValue) as unknown;
    } catch (error) {
      message.error(`JSON 解析失败：${errorText(error, "格式无效")}`);
      return null;
    }
  };

  const validateMutation = useMutation({
    mutationFn: (rule: unknown) => validateRule({ ...context, rule }),
    onSuccess: (result) => {
      setValidation(result);
      if (result.valid) {
        setLastMessage("DSL 校验通过，可继续发布。");
      }
    },
    onError: (error) => message.error(errorText(error, "规则校验失败")),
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
        message.error("影响面评估校验未通过");
        return;
      }
      setValidation(null);
      setImpactReport(result);
      setLastMessage(
        `影响面评估：样本 ${result.sampleSize} 条 / ${result.sampledDevices} 台设备，命中 ${result.matchedSamples} 条 / ${result.matchedDevices} 台，命中率 ${(result.hitRate * 100).toFixed(2)}%，预计命中设备数 ${result.estimatedDeviceCount}。`,
      );
    },
    onError: (error) => message.error(errorText(error, "影响面评估失败")),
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
        message.error("规则校验未通过，未发布");
        return;
      }
      setValidation(null);
      setLastMessage(
        `规则 ${result.ruleId} v${result.ruleVersion} 已提交发布，状态 ${result.status}，期望版本 ${result.desiredVersion}。`,
      );
      message.success(`规则已发布：${result.status}`);
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, "规则发布失败")),
  });

  const approveMutation = useMutation({
    mutationFn: (releaseId: string) => approveRule({ ...context, releaseId }),
    onSuccess: (result) => {
      if (isRuleValidationResponse(result)) {
        setValidation(result);
        return;
      }
      setValidation(null);
      setLastMessage(`发布 ${result.releaseId} 已审批，状态 ${result.status}。`);
      message.success("审批完成");
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, "审批失败")),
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
        `规则 ${variables.ruleId} ACK 已上报（outcome=${variables.outcome}），当前状态 ${result.status}。`,
      );
      message.success("ACK 已上报");
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, "ACK 上报失败")),
  });

  const rollbackMutation = useMutation({
    mutationFn: (ruleId: string) => rollbackRule({ ...context, ruleId }),
    onSuccess: (result) => {
      if (isRuleValidationResponse(result)) {
        setValidation(result);
        message.error(result.errors.map((item) => item.message).join("；") || "回滚失败");
        return;
      }
      setValidation(null);
      setLastMessage(
        `规则 ${result.ruleId} 已回滚到 v${result.ruleVersion}，生成期望版本 ${result.desiredVersion}（${result.status}）。`,
      );
      message.success("回滚已提交");
      invalidateAll();
    },
    onError: (error) => message.error(errorText(error, "回滚失败")),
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
      message.error(`样本 JSON 解析失败：${errorText(error, "格式无效")}`);
      return;
    }
    if (!Array.isArray(parsedSamples) || parsedSamples.length === 0) {
      message.error("影响面样本必须为非空 JSON 数组");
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
      message.error("每条影响面样本必须包含非空 deviceId 与 event 对象");
      return;
    }
    let totalDevices: number | undefined;
    if (impactTotalDevices.trim()) {
      const parsed = Number(impactTotalDevices);
      if (!Number.isInteger(parsed) || parsed < 0) {
        message.error("影响面设备总数必须为非负整数");
        return;
      }
      totalDevices = parsed;
    }
    impactMutation.mutate({ rule, samples, totalDevices });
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
        message.error("灰度或增量下发必须填写 1-100 的整数灰度比例");
        return;
      }
      percent = parsed;
    }
    if (rolloutMode === "SCHEDULED" && !effectiveFrom.trim()) {
      message.error("定时下发必须填写生效开始时间（RFC3339）");
      return;
    }
    const fromText = effectiveFrom.trim();
    const untilText = effectiveUntil.trim();
    if (fromText || untilText) {
      const fromMs = fromText ? Date.parse(fromText) : null;
      const untilMs = untilText ? Date.parse(untilText) : null;
      if ((fromText && Number.isNaN(fromMs)) || (untilText && Number.isNaN(untilMs))) {
        message.error("生效窗口时间必须为合法 RFC3339 格式");
        return;
      }
      if (fromMs !== null && untilMs !== null && fromMs >= untilMs) {
        message.error("生效开始时间必须早于结束时间");
        return;
      }
    }
    releaseMutation.mutate({
      rule,
      rolloutMode,
      canaryPercent: percent,
      effectiveFrom: fromText || undefined,
      effectiveUntil: untilText || undefined,
    });
  };

  const handleRollback = (record: RuleRelease) => {
    Modal.confirm({
      title: `确认回滚规则 ${record.ruleId}？`,
      content: `将回滚到上一不可变版本，并生成新的 DISTRIBUTING 期望版本。该操作会写入审计链。`,
      okText: "确认回滚",
      okButtonProps: { danger: true },
      cancelText: "取消",
      onOk: () => rollbackMutation.mutateAsync(record.ruleId),
    });
  };

  const releaseColumns: DataTableColumn<RuleRelease>[] = [
    {
      key: "ruleId",
      title: "规则 ID",
      width: 140,
      render: (record) => <Typography.Text code>{record.ruleId}</Typography.Text>,
    },
    {
      key: "ruleVersion",
      title: "规则版本",
      width: 90,
      render: (record) => `v${record.ruleVersion}`,
    },
    {
      key: "desiredVersion",
      title: "期望版本",
      width: 90,
      render: (record) => record.desiredVersion,
    },
    {
      key: "status",
      title: "状态",
      width: 130,
      render: (record) => (
        <Tag color={RELEASE_STATUS_COLORS[record.status]}>{record.status}</Tag>
      ),
    },
    {
      key: "rollout",
      title: "下发模式/比例",
      width: 160,
      render: (record) => rolloutLabel(record.rolloutMode, record.canaryPercent),
    },
    {
      key: "effectiveWindow",
      title: "生效窗口",
      width: 230,
      render: (record) => formatReleaseWindow(record.effectiveFrom, record.effectiveUntil),
    },
    {
      key: "requiresApproval",
      title: "需审批",
      width: 80,
      render: (record) => (record.requiresApproval ? "是" : "否"),
    },
    {
      key: "approvedBy",
      title: "审批人",
      width: 110,
      render: (record) => record.approvedBy ?? "—",
    },
    {
      key: "updatedAt",
      title: "更新时间",
      width: 190,
      render: (record) => formatDateTime(record.updatedAt),
    },
    {
      key: "actions",
      title: "操作",
      width: 170,
      render: (record) => (
        <Space size={4}>
          {record.status === "VALIDATED" ? (
            <Button
              size="small"
              type="primary"
              disabled={!canWrite}
              loading={approveMutation.isPending}
              onClick={() => approveMutation.mutate(record.releaseId)}
            >
              审批
            </Button>
          ) : null}
          <Button
            size="small"
            danger
            disabled={!canWrite || record.status === "VALIDATED"}
            loading={rollbackMutation.isPending}
            onClick={() => handleRollback(record)}
          >
            回滚
          </Button>
        </Space>
      ),
    },
  ];

  const diffColumns: DataTableColumn<RuleReleaseDiff>[] = [
    {
      key: "ruleId",
      title: "规则 ID",
      width: 140,
      render: (record) => <Typography.Text code>{record.ruleId}</Typography.Text>,
    },
    {
      key: "desiredVersion",
      title: "期望版本号",
      width: 100,
      render: (record) => record.desiredVersion,
    },
    {
      key: "desiredRuleVersion",
      title: "期望规则版本",
      width: 110,
      render: (record) => `v${record.desiredRuleVersion}`,
    },
    {
      key: "actualVersion",
      title: "区域实际版本",
      width: 110,
      render: (record) => (record.actualVersion == null ? "—" : `v${record.actualVersion}`),
    },
    {
      key: "inSync",
      title: "对账结果",
      width: 100,
      render: (record) => (
        <Tag color={record.inSync ? "green" : "red"}>{record.inSync ? "已同步" : "未同步"}</Tag>
      ),
    },
    {
      key: "status",
      title: "发布状态",
      width: 120,
      render: (record) => (
        <Tag color={RELEASE_STATUS_COLORS[record.status]}>{record.status}</Tag>
      ),
    },
    {
      key: "rollout",
      title: "下发模式/比例",
      width: 150,
      render: (record) => rolloutLabel(record.rolloutMode, record.canaryPercent),
    },
    {
      key: "effectiveWindow",
      title: "生效窗口",
      width: 220,
      render: (record) => formatReleaseWindow(record.effectiveFrom, record.effectiveUntil),
    },
    {
      key: "actions",
      title: "区域上报",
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
            ACK 生效
          </Button>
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
            上报失败
          </Button>
        </Space>
      ),
    },
  ];

  const desiredColumns: DataTableColumn<
    NonNullable<typeof desiredQuery.data>["releases"][number]
  >[] = [
    {
      key: "ruleId",
      title: "规则 ID",
      width: 140,
      render: (record) => <Typography.Text code>{record.ruleId}</Typography.Text>,
    },
    {
      key: "ruleVersion",
      title: "规则版本",
      width: 100,
      render: (record) => `v${record.ruleVersion}`,
    },
    {
      key: "desiredVersion",
      title: "期望版本号",
      width: 110,
      render: (record) => record.desiredVersion,
    },
    {
      key: "status",
      title: "状态",
      width: 130,
      render: (record) => (
        <Tag color={RELEASE_STATUS_COLORS[record.status]}>{record.status}</Tag>
      ),
    },
    {
      key: "checksum",
      title: "内容校验和",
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
    releasesQuery.error ? "发布记录" : null,
    desiredQuery.error ? "期望状态" : null,
    diffQuery.error ? "版本差异" : null,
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
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.rules"
        description={`规则 DSL 校验、发布审批、灰度/定时下发、生效窗口、期望状态对账、区域 ACK 与版本回滚。当前区域：${region.name}。`}
        extra={
          <Button onClick={onRetry} disabled={!canRead}>
            刷新
          </Button>
        }
      />

      <Alert
        type="info"
        showIcon
        message="操作审计提示"
        description="规则校验、发布（含灰度/定时与生效窗口）、审批、ACK、自动暂停与回滚都会写入控制面审计哈希链，可在“审计查询”页面按 rule.release.* 动作筛选验证。"
      />

      {!canWrite && canRead ? (
        <Alert
          type="warning"
          showIcon
          message="当前角色只读"
          description="发布、审批、ACK 与回滚需要 rule:write 权限（对应 ADMIN 角色），请切换到“中心管理员”后操作。"
        />
      ) : null}

      {releases.some((release) => release.status === "PAUSED") ? (
        <Alert
          type="warning"
          showIcon
          message="存在自动暂停的发布（PAUSED）"
          description="灰度或增量下发收到 FAILED ACK 后会自动暂停；暂停后晚到的成功 ACK 不会自动恢复，需人工回滚或重新发布。相关审计动作：rule.release.paused。"
          action={<Link to="/audit?action=rule.release.paused">查看暂停审计</Link>}
        />
      ) : null}

      {partial ? (
        <Alert
          type="warning"
          showIcon
          message="部分规则模块加载失败"
          description={`${failedModules.join("、")}请求失败，已成功加载的模块继续保留。`}
          action={
            <Button size="small" onClick={onRetry}>
              重试
            </Button>
          }
        />
      ) : null}

      <AsyncPage
        loading={loading}
        error={error}
        forbidden={!canRead}
        forbiddenTitle="无权限访问规则治理"
        loadingLabel="正在加载规则发布、期望状态与差异…"
        empty={false}
        emptyTitle="当前数据范围暂无规则发布"
        emptyDescription={`${tenant.name} / ${region.name} 尚未发布任何规则。`}
        partial={false}
        failedRegions={[]}
        onRetry={onRetry}
      >
        {empty ? (
          <Alert
            type="info"
            showIcon
            message="当前数据范围暂无规则发布"
            description={`${tenant.name} / ${region.name} 尚未发布任何规则，可在下方编辑器校验并发布示例规则。`}
          />
        ) : null}
        <Card
          size="small"
          title="规则 DSL 校验与发布"
          extra={
            <Space>
              <Button
                onClick={handleValidate}
                disabled={!canWrite}
                loading={validateMutation.isPending}
              >
                校验 DSL
              </Button>
              <Button
                onClick={handleImpact}
                disabled={!canWrite}
                loading={impactMutation.isPending}
              >
                影响面评估
              </Button>
              <Button
                type="primary"
                onClick={handleRelease}
                disabled={!canWrite}
                loading={releaseMutation.isPending}
              >
                发布规则
              </Button>
            </Space>
          }
        >
          <Space direction="vertical" size="small" style={{ width: "100%" }}>
            <Typography.Text type="secondary">
              修改规则内容（例如名称追加 v2）并将版本号改为 2 可发布新版本，用于验证审批、ACK 与回滚流程。
              灰度/增量下发需填写比例，定时下发需填写生效开始时间（RFC3339 UTC，例如 2026-12-24T00:00:00Z）。
            </Typography.Text>
            <Space wrap size={12} align="end">
              <Space direction="vertical" size={2}>
                <span>下发模式</span>
                <FilterSelect
                  ariaLabel="下发模式"
                  placeholder="全量（FULL）"
                  value={rolloutMode === "FULL" ? undefined : rolloutMode}
                  options={ROLLOUT_MODE_OPTIONS}
                  onChange={(value) => setRolloutMode((value as RolloutMode | undefined) ?? "FULL")}
                  width={190}
                />
              </Space>
              <Space direction="vertical" size={2}>
                <span>灰度比例（%）</span>
                <Input
                  aria-label="灰度比例（%）"
                  value={canaryPercent}
                  disabled={rolloutMode !== "CANARY" && rolloutMode !== "INCREMENTAL"}
                  onChange={(event) => setCanaryPercent(event.target.value)}
                  placeholder="1-100"
                  style={{ width: 120 }}
                />
              </Space>
              <Space direction="vertical" size={2}>
                <span>生效开始时间（RFC3339）</span>
                <Input
                  aria-label="生效开始时间（RFC3339）"
                  value={effectiveFrom}
                  onChange={(event) => setEffectiveFrom(event.target.value)}
                  placeholder="2026-12-24T00:00:00Z"
                  style={{ width: 230 }}
                />
              </Space>
              <Space direction="vertical" size={2}>
                <span>生效结束时间（RFC3339）</span>
                <Input
                  aria-label="生效结束时间（RFC3339）"
                  value={effectiveUntil}
                  onChange={(event) => setEffectiveUntil(event.target.value)}
                  placeholder="2026-12-25T00:00:00Z"
                  style={{ width: 230 }}
                />
              </Space>
            </Space>
            <Input.TextArea
              aria-label="规则 DSL JSON"
              value={editorValue}
              onChange={(event) => setEditorValue(event.target.value)}
              autoSize={{ minRows: 12, maxRows: 24 }}
              spellCheck={false}
            />
            <Typography.Text type="secondary">
              影响面评估样本（脱敏 JSON 数组，每条包含 deviceId 与 device/event 事件对象；可选填写目标设备总数按样本命中率外推）。
            </Typography.Text>
            <Space wrap size={12} align="end">
              <Space direction="vertical" size={2}>
                <span>影响面设备总数（可选）</span>
                <Input
                  aria-label="影响面设备总数（可选）"
                  value={impactTotalDevices}
                  onChange={(event) => setImpactTotalDevices(event.target.value)}
                  placeholder="例如 300"
                  style={{ width: 160 }}
                />
              </Space>
            </Space>
            <Input.TextArea
              aria-label="影响面样本 JSON"
              value={impactSamplesValue}
              onChange={(event) => setImpactSamplesValue(event.target.value)}
              autoSize={{ minRows: 6, maxRows: 16 }}
              spellCheck={false}
            />
            {impactReport ? (
              <Alert
                type="info"
                showIcon
                message={`影响面评估结果：预计命中设备数 ${impactReport.estimatedDeviceCount}`}
                description={`样本 ${impactReport.sampleSize} 条 / ${impactReport.sampledDevices} 台设备；命中 ${impactReport.matchedSamples} 条 / ${impactReport.matchedDevices} 台；命中率 ${(impactReport.hitRate * 100).toFixed(2)}%${impactReport.totalDevices == null ? "；未提供目标设备总数，按样本命中设备数展示" : `；目标设备总数 ${impactReport.totalDevices}`}。`}
              />
            ) : null}
            {validation ? (
              validation.valid ? (
                <Alert type="success" showIcon message="DSL 校验通过" />
              ) : (
                <Alert
                  type="error"
                  showIcon
                  message="DSL 校验未通过"
                  description={
                    <Space direction="vertical" size={2}>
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
            {lastMessage ? <Alert type="info" showIcon message={lastMessage} /> : null}
          </Space>
        </Card>

        <RuleQueryCard
          title="发布记录（含待审批）"
          query={releasesQuery}
          onRetry={() => void releasesQuery.refetch()}
        >
          <DataTable<RuleRelease>
            caption="规则发布记录"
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
          title="区域期望状态与实际对账"
          query={diffQuery}
          onRetry={() => void diffQuery.refetch()}
        >
          <DataTable<RuleReleaseDiff>
            caption="规则发布差异"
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
          title="期望状态（仅已审批可下发版本）"
          query={desiredQuery}
          onRetry={() => void desiredQuery.refetch()}
        >
          <DataTable<(typeof desired)[number]>
            caption="规则期望状态"
            columns={desiredColumns}
            rows={desired}
            rowKey={(record) => record.ruleId}
            page={1}
            pageSize={Math.max(desired.length, 10)}
            total={desired.length}
            onPageChange={() => undefined}
          />
        </RuleQueryCard>
      </AsyncPage>
    </Space>
  );
}
