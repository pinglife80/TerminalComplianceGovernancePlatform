import { localized, tr } from "../../shared/portal/text";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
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
} from "antd";
import { useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import {
  approveAction,
  generateIdempotencyKey,
  listActions,
  type Action,
  type ActionApprovalRecord,
  type ActionState,
} from "../../shared/api/bffClient";
import {
  PortalConflictError,
  PortalForbiddenError,
  PortalTimeoutError,
  PortalUnauthorizedError,
  PortalUnavailableError,
  PortalValidationError,
  type PortalApiError,
} from "../../shared/api/errors";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { PageHeader } from "../../shared/components/PageHeader";
import {
  ACTION_STATE_COLORS,
  ACTION_STATE_LABELS,
  ACTION_TYPE_LABELS,
  formatDateTime,
  truncateHash,
} from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const PAGE_SIZE = 20;

const ACTION_STATE_OPTIONS = localized((Object.keys(ACTION_STATE_LABELS) as ActionState[]).map((value) => ({
  value,
  label: ACTION_STATE_LABELS[value],
})));

const APPROVAL_STATE_LABELS: Record<NonNullable<Action["approvalState"]>, string> = localized({
  NOT_REQUIRED: "无需审批",
  PENDING: "待审批",
  APPROVED: "审批通过",
  REJECTED: "已拒绝",
  EXPIRED: "审批逾期",
});

const APPROVAL_STATE_COLORS: Record<NonNullable<Action["approvalState"]>, string> = {
  NOT_REQUIRED: "default",
  PENDING: "blue",
  APPROVED: "green",
  REJECTED: "red",
  EXPIRED: "red",
};

const DECISION_LABELS: Record<ActionApprovalRecord["decision"], string> = localized({
  APPROVED: "通过",
  REJECTED: "拒绝",
});

interface ApprovalFailure {
  title: string;
  description: string;
  traceId?: string;
}

function approvalFailureOf(error: unknown): ApprovalFailure {
  if (error instanceof PortalConflictError) {
    return {
      title: tr("状态冲突（409）"),
      description: tr("__p0__。动作可能已被其他审批人处理、审批已逾期或当前状态不允许该决定，请刷新后重试。", { p0: error.message }),
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalValidationError) {
    return {
      title: tr("参数校验失败（422）"),
      description: error.message,
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalForbiddenError) {
    return {
      title: tr("无权限（403）"),
      description: tr("__p0__。需要 enforcement:execute 权限，且 OIDC 会话写请求需携带有效 CSRF 令牌。", { p0: error.message }),
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalUnauthorizedError) {
    return {
      title: tr("会话已过期（401）"),
      description: tr("__p0__，请重新登录后重试。", { p0: error.message }),
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalUnavailableError) {
    return {
      title: tr("依赖暂时不可用（503）"),
      description: tr("__p0__；可使用相同幂等键安全重试。", { p0: error.message }),
      traceId: error.traceId,
    };
  }
  if (error instanceof PortalTimeoutError) {
    return {
      title: tr("请求超时"),
      description: tr("BFF 在约定时限内未返回；可使用相同幂等键安全重试，避免重复审批。"),
    };
  }
  const apiError = error as PortalApiError | undefined;
  return {
    title: tr("审批操作失败"),
    description: error instanceof Error ? error.message : tr("请稍后重试。"),
    traceId: apiError?.traceId,
  };
}

function approvedCount(action: Action): number {
  return (action.approvals ?? []).filter((item) => item.decision === "APPROVED").length;
}

function isExpired(isoValue: string | undefined): boolean {
  if (!isoValue) {
    return false;
  }
  return new Date(isoValue).getTime() <= Date.now();
}

function localToIso(value: string): string | undefined {
  if (!value.trim()) {
    return undefined;
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return undefined;
  }
  return date.toISOString();
}

export default function ActionStatusPage() {
  const { tenant, region, role, can } = usePortal();
  const queryClient = useQueryClient();
  const [searchParams, setSearchParams] = useSearchParams();

  const actionState = (searchParams.get("actionState") as ActionState | null) ?? undefined;
  const pendingOnly = searchParams.get("pending") === "1";
  const page = Number(searchParams.get("page") ?? "1") || 1;
  const canRead = can("enforcement:read");
  const canApprove = can("enforcement:execute");

  const [selectedAction, setSelectedAction] = useState<Action | null>(null);
  const [decision, setDecision] = useState<"approve" | "reject" | null>(null);
  const [note, setNote] = useState("");
  const [changeTicket, setChangeTicket] = useState("");
  const [validUntilInput, setValidUntilInput] = useState("");
  const [formError, setFormError] = useState<string | null>(null);
  const [outcomeNotice, setOutcomeNotice] = useState<string | null>(null);
  const [replayedOutcome, setReplayedOutcome] = useState(false);
  const attemptRef = useRef<{ fingerprint: string; key: string } | null>(null);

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

  const apiState: ActionState | undefined = pendingOnly ? "CREATED" : actionState;

  const query = useQuery({
    queryKey: ["actions", tenant.id, region.id, role.id, apiState, pendingOnly, page],
    queryFn: () =>
      listActions({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        actionState: apiState,
        page,
        pageSize: PAGE_SIZE,
      }),
    enabled: canRead,
  });

  const visibleActions = (query.data?.items ?? []).filter((item) =>
    pendingOnly ? item.approvalState === "PENDING" : true,
  );

  const approvalMutation = useMutation({
    mutationFn: (params: {
      action: Action;
      approved: boolean;
      note: string;
      changeTicket?: string;
      validUntil?: string;
      idempotencyKey: string;
    }) =>
      approveAction({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        actionId: params.action.actionId,
        approved: params.approved,
        note: params.note,
        changeTicket: params.changeTicket,
        validUntil: params.validUntil,
        idempotencyKey: params.idempotencyKey,
      }),
    onSuccess: (outcome, variables) => {
      setSelectedAction(outcome.data);
      setDecision(null);
      setFormError(null);
      attemptRef.current = null;
      setReplayedOutcome(outcome.replayed);
      const action = outcome.data;
      const required = action.requiredApprovals ?? 2;
      if (!variables.approved) {
        setOutcomeNotice(tr("已拒绝动作 __p0__，动作状态 __p1__。", { p0: action.actionId, p1: action.state }));
      } else if (action.approvalState === "PENDING" && approvedCount(action) < required) {
        setOutcomeNotice(
          tr("已记录第 __p0__/__p1__ 次通过，仍需另一位不同审批人复核。", { p0: approvedCount(action), p1: required }),
        );
      } else {
        setOutcomeNotice(
          tr("审批已通过（审批人 __p0__/__p1__）。__p2__", { p0: approvedCount(action), p1: required, p2: action.effectiveUntil ? tr("生效窗口截止 __p0__。", { p0: formatDateTime(action.effectiveUntil) }) : "" }),
        );
      }
      void queryClient.invalidateQueries({ queryKey: ["actions"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
  });

  const closeModal = () => {
    setSelectedAction(null);
    setDecision(null);
    setFormError(null);
    setOutcomeNotice(null);
    setReplayedOutcome(false);
    setNote("");
    setChangeTicket("");
    setValidUntilInput("");
    attemptRef.current = null;
    approvalMutation.reset();
  };

  const openDetail = (action: Action) => {
    setSelectedAction(action);
    setDecision(null);
    setFormError(null);
    setOutcomeNotice(null);
    setReplayedOutcome(false);
    setNote("");
    setChangeTicket("");
    setValidUntilInput("");
    attemptRef.current = null;
    approvalMutation.reset();
  };

  const requiredApprovals = selectedAction?.requiredApprovals ?? 2;
  const singleOperator = requiredApprovals === 1;

  const submitDecision = (approved: boolean) => {
    if (!selectedAction) {
      return;
    }
    const trimmedNote = note.trim();
    const trimmedTicket = changeTicket.trim();
    if (!trimmedNote) {
      setFormError(tr("请填写审批意见（不能为空，最多 500 字符）。"));
      return;
    }
    if (trimmedNote.length > 500) {
      setFormError(tr("审批意见不能超过 500 字符。"));
      return;
    }
    if (approved && singleOperator && !trimmedTicket) {
      setFormError(tr("单人替代双人复核必须填写变更单号（changeTicket）。"));
      return;
    }
    if (trimmedTicket.length > 128) {
      setFormError(tr("变更单号不能超过 128 字符。"));
      return;
    }
    let validUntil: string | undefined;
    if (approved && validUntilInput.trim()) {
      validUntil = localToIso(validUntilInput);
      if (!validUntil) {
        setFormError(tr("生效窗口截止时间格式非法。"));
        return;
      }
      if (new Date(validUntil).getTime() <= Date.now()) {
        setFormError(tr("生效窗口截止时间必须晚于当前时间。"));
        return;
      }
    }
    setFormError(null);
    const fingerprint = JSON.stringify({
      actionId: selectedAction.actionId,
      approved,
      note: trimmedNote,
      changeTicket: trimmedTicket,
      validUntil: validUntil ?? "",
    });
    if (!attemptRef.current || attemptRef.current.fingerprint !== fingerprint) {
      attemptRef.current = { fingerprint, key: generateIdempotencyKey() };
    }
    approvalMutation.mutate({
      action: selectedAction,
      approved,
      note: trimmedNote,
      changeTicket: trimmedTicket || undefined,
      validUntil,
      idempotencyKey: attemptRef.current.key,
    });
  };

  const columns: DataTableColumn<Action>[] = [
    {
      key: "actionId",
      title: tr("处置指令"),
      width: 220,
      render: (record) => (
        <Typography.Text code title={record.actionId}>
          {record.actionId}
        </Typography.Text>
      ),
    },
    {
      key: "deviceIdHash",
      title: tr("设备摘要"),
      width: 200,
      render: (record) => (
        <Typography.Text code title={record.deviceIdHash}>
          {truncateHash(record.deviceIdHash)}
        </Typography.Text>
      ),
    },
    {
      key: "actionType",
      title: tr("动作"),
      width: 130,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text>{ACTION_TYPE_LABELS[record.actionType]}</Typography.Text>
          {record.target ? (
            <Typography.Text type="secondary">{tr("目标：")}{record.target}</Typography.Text>
          ) : null}
        </Space>
      ),
    },
    {
      key: "state",
      title: tr("状态"),
      width: 140,
      render: (record) => (
        <Tag color={ACTION_STATE_COLORS[record.state]}>{ACTION_STATE_LABELS[record.state]}</Tag>
      ),
    },
    {
      key: "approval",
      title: tr("审批状态"),
      width: 220,
      render: (record) => {
        if (!record.requireApproval && !record.approvalState) {
          return "—";
        }
        const approvalState = record.approvalState ?? "NOT_REQUIRED";
        const expired =
          approvalState === "PENDING" && isExpired(record.approvalExpiresAt);
        return (
          <Space direction="vertical" size={0}>
            <Space size={4} wrap>
              <Tag color={APPROVAL_STATE_COLORS[approvalState]}>
                {APPROVAL_STATE_LABELS[approvalState]}
              </Tag>
              {expired ? <Tag color="red">{tr("已逾期")}</Tag> : null}
            </Space>
            {approvalState !== "NOT_REQUIRED" && record.requiredApprovals ? (
              <Typography.Text type="secondary">
                {tr("已通过 ")}{approvedCount(record)}/{record.requiredApprovals}
                {record.requiredApprovals === 1 ? tr("（单人替代）") : tr("（双人复核）")}
              </Typography.Text>
            ) : null}
            {record.approvalExpiresAt ? (
              <Typography.Text type="secondary">
                {tr("决策截止：")}{formatDateTime(record.approvalExpiresAt)}
              </Typography.Text>
            ) : null}
          </Space>
        );
      },
    },
    {
      key: "commandId",
      title: tr("命令 ID"),
      width: 200,
      render: (record) => (
        <Typography.Text code title={record.commandId}>
          {truncateHash(record.commandId)}
        </Typography.Text>
      ),
    },
    {
      key: "ruleVersion",
      title: tr("规则版本"),
      width: 100,
      render: (record) => record.ruleVersion,
    },
    {
      key: "rollbackState",
      title: tr("回滚状态"),
      width: 140,
      render: (record) => record.rollbackState ?? "—",
    },
    {
      key: "createdAt",
      title: tr("创建时间"),
      width: 210,
      render: (record) => formatDateTime(record.createdAt),
    },
    {
      key: "updatedAt",
      title: tr("更新时间"),
      width: 210,
      render: (record) => formatDateTime(record.updatedAt),
    },
    {
      key: "actions",
      title: tr("操作"),
      width: 140,
      render: (record) => (
        <Button
          size="small"
          type={record.approvalState === "PENDING" ? "primary" : "default"}
          onClick={() => openDetail(record)}
        >
          {record.approvalState === "PENDING" ? tr("详情与审批") : tr("查看详情")}
        </Button>
      ),
    },
  ];

  const approvalRecords = selectedAction?.approvals ?? [];
  const dialogsOpen = selectedAction !== null;
  const approvalFailure = approvalMutation.isError
    ? approvalFailureOf(approvalMutation.error)
    : null;
  const auditLink = selectedAction
    ? `/audit?resource=${encodeURIComponent(`action:${selectedAction.actionId}`)}&action=action.approve`
    : "/audit";

  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.actions"
        description={tr("跟踪异步处置指令状态机与审批流程：待审批动作、双人复核/单人替代、生效窗口与逾期状态。当前区域：__p0__。", { p0: region.name })}
        extra={
          <Button onClick={() => void query.refetch()} disabled={!canRead}>
            {tr("刷新")}</Button>
        }
      />

      <Card size="small">
        <Space wrap size={12}>
          <FilterSelect
            ariaLabel={tr("按处置状态筛选")}
            placeholder={tr("全部处置状态")}
            value={actionState}
            options={ACTION_STATE_OPTIONS}
            onChange={(value) => updateParam("actionState", value)}
            width={200}
          />
          <Checkbox
            checked={pendingOnly}
            onChange={(event) => updateParam("pending", event.target.checked ? "1" : undefined)}
          >
            {tr("仅看待审批（approvalState=PENDING）")}</Checkbox>
        </Space>
      </Card>

      {pendingOnly ? (
        <Alert
          type="info"
          showIcon
          message={tr("待审批视图")}
          description={tr("待审批动作以状态 CREATED 查询并在当前页按 approvalState=PENDING 过滤；审批通过或拒绝后请刷新列表。")}
        />
      ) : null}

      <AsyncPage
        loading={query.isLoading}
        error={query.error}
        forbidden={!canRead}
        forbiddenTitle={tr("无权限访问处置状态")}
        loadingLabel={tr("正在加载处置状态…")}
        empty={query.data ? visibleActions.length === 0 : false}
        emptyTitle={
          pendingOnly
            ? tr("当前页暂无待审批动作")
            : actionState
              ? tr("没有符合筛选条件的处置指令")
              : tr("当前数据范围暂无处置指令")
        }
        emptyDescription={
          pendingOnly
            ? tr("请取消待审批筛选、刷新或前往其他分页查看。")
            : actionState
              ? tr("请调整处置状态筛选后重试。")
              : tr("__p0__ / __p1__ 尚未产生处置指令。", { p0: tenant.name, p1: region.name })
        }
        partial={query.data?.partial ?? false}
        failedRegions={query.data?.failedRegions ?? []}
        onRetry={() => void query.refetch()}
      >
        <DataTable<Action>
          caption={tr("处置状态列表")}
          columns={columns}
          rows={visibleActions}
          rowKey={(record) => record.actionId}
          page={page}
          pageSize={PAGE_SIZE}
          total={pendingOnly ? visibleActions.length : (query.data?.total ?? 0)}
          onPageChange={(nextPage) => updateParam("page", String(nextPage))}
        />
      </AsyncPage>

      <Modal
        title={selectedAction ? tr("动作审批 · __p0__", { p0: selectedAction.actionId }) : tr("动作审批")}
        open={dialogsOpen}
        onCancel={closeModal}
        width={820}
        footer={null}
        destroyOnHidden
      >
        {selectedAction ? (
          <Space direction="vertical" size="middle" style={{ width: "100%" }}>
            {outcomeNotice ? (
              <Alert
                type="success"
                showIcon
                message={replayedOutcome ? tr("审批已处理（幂等重放）") : tr("审批操作已完成")}
                description={
                  <Space direction="vertical" size={2}>
                    <span>{outcomeNotice}</span>
                    <span>
                      {tr("操作已写入控制面审计（action.approve，含操作人、时间、决定、意见与变更单号）。")}</span>
                    <Link to={auditLink}>{tr("查看对应审计记录")}</Link>
                  </Space>
                }
              />
            ) : null}

            {approvalFailure ? (
              <Alert
                type="error"
                showIcon
                message={approvalFailure.title}
                description={
                  <Space direction="vertical" size={2}>
                    <span>{approvalFailure.description}</span>
                    {approvalFailure.traceId ? (
                      <Typography.Text code>traceId: {approvalFailure.traceId}</Typography.Text>
                    ) : null}
                  </Space>
                }
              />
            ) : null}

            <Descriptions size="small" column={2} bordered>
              <Descriptions.Item label={tr("处置状态")}>
                <Tag color={ACTION_STATE_COLORS[selectedAction.state]}>
                  {ACTION_STATE_LABELS[selectedAction.state]}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label={tr("审批状态")}>
                <Tag
                  color={
                    APPROVAL_STATE_COLORS[
                      selectedAction.approvalState ?? "NOT_REQUIRED"
                    ]
                  }
                >
                  {APPROVAL_STATE_LABELS[selectedAction.approvalState ?? "NOT_REQUIRED"]}
                </Tag>
                {selectedAction.approvalState === "PENDING" &&
                isExpired(selectedAction.approvalExpiresAt) ? (
                  <Tag color="red">{tr("已逾期")}</Tag>
                ) : null}
              </Descriptions.Item>
              <Descriptions.Item label={tr("动作类型")}>
                {ACTION_TYPE_LABELS[selectedAction.actionType]}
                {selectedAction.target ? ` → ${selectedAction.target}` : ""}
              </Descriptions.Item>
              <Descriptions.Item label={tr("设备摘要（已脱敏哈希）")}>
                <Typography.Text code title={selectedAction.deviceIdHash}>
                  {truncateHash(selectedAction.deviceIdHash)}
                </Typography.Text>
              </Descriptions.Item>
              <Descriptions.Item label={tr("审批模式")}>
                {selectedAction.requireApproval === false
                  ? tr("无需审批")
                  : requiredApprovals === 1
                    ? tr("单人替代双人复核（变更单号必填）")
                    : tr("双人复核（需 2 名不同审批人）")}
              </Descriptions.Item>
              <Descriptions.Item label={tr("审批进度")}>
                {selectedAction.approvalState === "NOT_REQUIRED" ||
                selectedAction.requireApproval === false
                  ? "—"
                  : tr("已通过 __p0__/__p1__", { p0: approvedCount(selectedAction), p1: requiredApprovals })}
              </Descriptions.Item>
              <Descriptions.Item label={tr("决策截止时间")}>
                {selectedAction.approvalExpiresAt
                  ? formatDateTime(selectedAction.approvalExpiresAt)
                  : "—"}
              </Descriptions.Item>
              <Descriptions.Item label={tr("审批人")}>
                {selectedAction.approvedBy ?? "—"}
              </Descriptions.Item>
              <Descriptions.Item label={tr("生效窗口")}>
                {selectedAction.effectiveFrom || selectedAction.effectiveUntil
                  ? tr("__p0__ 至 __p1__", { p0: selectedAction.effectiveFrom ? formatDateTime(selectedAction.effectiveFrom) : "—", p1: selectedAction.effectiveUntil
                        ? formatDateTime(selectedAction.effectiveUntil)
                        : "—" })
                  : tr("未进入生效窗口")}
              </Descriptions.Item>
              <Descriptions.Item label={tr("审批意见")}>
                {selectedAction.approvalNote ?? "—"}
              </Descriptions.Item>
              <Descriptions.Item label={tr("命令 ID")} span={2}>
                <Typography.Text code title={selectedAction.commandId}>
                  {truncateHash(selectedAction.commandId)}
                </Typography.Text>
              </Descriptions.Item>
            </Descriptions>

            <Card size="small" title={tr("复核记录")}>
              {approvalRecords.length === 0 ? (
                <Typography.Text type="secondary">{tr("暂无审批复核记录。")}</Typography.Text>
              ) : (
                <ul style={{ margin: 0, paddingLeft: 20 }}>
                  {approvalRecords.map((record) => (
                    <li key={`${record.approver}-${record.decidedAt}`}>
                      <Space wrap size={6}>
                        <Tag color={record.decision === "APPROVED" ? "green" : "red"}>
                          {DECISION_LABELS[record.decision]}
                        </Tag>
                        <Typography.Text strong>{record.approver}</Typography.Text>
                        <Typography.Text type="secondary">
                          {formatDateTime(record.decidedAt)}
                        </Typography.Text>
                        {record.singleOperator ? <Tag color="blue">{tr("单人替代")}</Tag> : null}
                        {record.changeTicket ? (
                          <Tag color="blue">{tr("变更单：")}{record.changeTicket}</Tag>
                        ) : null}
                      </Space>
                      <Typography.Paragraph style={{ margin: "2px 0 8px" }}>
                        {tr("意见：")}{record.note}
                      </Typography.Paragraph>
                    </li>
                  ))}
                </ul>
              )}
            </Card>

            {selectedAction.approvalState === "PENDING" ? (
              <Card size="small" title={tr("审批决定")}>
                <Space direction="vertical" size="small" style={{ width: "100%" }}>
                  <Typography.Text type="secondary">
                    {tr("审批决定、意见与变更单号将写入审批记录与控制面审计链；未审批通过不会显示为已生效。")}</Typography.Text>
                  {decision ? (
                    <>
                      <Space wrap size={12}>
                        <Tag color={decision === "approve" ? "green" : "red"}>
                          {decision === "approve" ? tr("准备通过") : tr("准备拒绝")}
                        </Tag>
                        <Button size="small" onClick={() => setDecision(null)}>
                          {tr("返回")}</Button>
                      </Space>
                      <label htmlFor="approval-note">{tr("审批意见（必填，最多 500 字符）")}</label>
                      <Input.TextArea
                        id="approval-note"
                        value={note}
                        maxLength={500}
                        showCount
                        rows={3}
                        aria-label={tr("审批意见")}
                        onChange={(event) => setNote(event.target.value)}
                      />
                      {decision === "approve" && singleOperator ? (
                        <>
                          <label htmlFor="approval-change-ticket">
                            {tr("变更单号（单人替代双人复核必填，最多 128 字符）")}</label>
                          <Input
                            id="approval-change-ticket"
                            value={changeTicket}
                            maxLength={128}
                            aria-label={tr("变更单号")}
                            onChange={(event) => setChangeTicket(event.target.value)}
                          />
                        </>
                      ) : null}
                      {decision === "approve" ? (
                        <>
                          <label htmlFor="approval-valid-until">
                            {tr("生效窗口截止时间（可选，默认使用服务端窗口）")}</label>
                          <Input
                            id="approval-valid-until"
                            type="datetime-local"
                            aria-label={tr("生效窗口截止时间")}
                            value={validUntilInput}
                            onChange={(event) => setValidUntilInput(event.target.value)}
                            style={{ maxWidth: 280 }}
                          />
                        </>
                      ) : null}
                      {formError ? (
                        <Alert type="warning" showIcon message={formError} />
                      ) : null}
                      <Space>
                        <Button
                          type={decision === "approve" ? "primary" : "default"}
                          danger={decision === "reject"}
                          disabled={!canApprove}
                          loading={approvalMutation.isPending}
                          onClick={() => submitDecision(decision === "approve")}
                        >
                          {decision === "approve" ? tr("确认通过") : tr("确认拒绝")}
                        </Button>
                        {approvalMutation.isError ? (
                          <Typography.Text type="secondary">
                            {tr("可使用同一幂等键重试，避免重复审批。")}</Typography.Text>
                        ) : null}
                      </Space>
                    </>
                  ) : (
                    <Space wrap>
                      <Button
                        type="primary"
                        disabled={!canApprove}
                        title={canApprove ? undefined : tr("需要 enforcement:execute 权限")}
                        onClick={() => {
                          setDecision("approve");
                          setFormError(null);
                        }}
                      >
                        {tr("通过审批")}</Button>
                      <Button
                        danger
                        disabled={!canApprove}
                        title={canApprove ? undefined : tr("需要 enforcement:execute 权限")}
                        onClick={() => {
                          setDecision("reject");
                          setFormError(null);
                        }}
                      >
                        {tr("拒绝审批")}</Button>
                      {!canApprove ? (
                        <Typography.Text type="secondary">
                          {tr("当前角色缺少 enforcement:execute，仅可查看审批详情。")}</Typography.Text>
                      ) : null}
                    </Space>
                  )}
                </Space>
              </Card>
            ) : (
              <Alert
                type="info"
                showIcon
                message={
                  selectedAction.approvalState === "EXPIRED"
                    ? tr("审批已逾期，动作不可执行。")
                    : tr("该动作当前无需审批操作。")
                }
              />
            )}
          </Space>
        ) : null}
      </Modal>
    </Space>
  );
}
