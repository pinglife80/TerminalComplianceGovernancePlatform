import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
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
import { useSearchParams } from "react-router-dom";
import {
  listComplianceResults,
  listFalsePositiveSamples,
  listFalsePositives,
  listImprovementItems,
  markFalsePositive,
  type ComplianceResult,
  type FalsePositiveCategory,
  type FalsePositiveReview,
  type ImprovementItem,
  type ImprovementStatus,
  type RiskLevel,
  type RuleSample,
  type Verdict,
} from "../../shared/api/bffClient";
import {
  PortalForbiddenError,
  PortalTimeoutError,
  PortalUnavailableError,
  PortalValidationError,
  errorMessage,
} from "../../shared/api/errors";
import { AsyncPage } from "../../shared/components/AsyncStates";
import { DataTable, type DataTableColumn } from "../../shared/components/DataTable";
import { FilterSelect } from "../../shared/components/FilterSelect";
import { PageHeader } from "../../shared/components/PageHeader";
import {
  RISK_LEVEL_COLORS,
  RISK_LEVEL_LABELS,
  VERDICT_COLORS,
  VERDICT_LABELS,
  formatDateTime,
  truncateHash,
} from "../../shared/format";
import { usePortal } from "../../shared/portal/PortalContext";

const PAGE_SIZE = 20;
const REVIEW_PAGE_SIZE = 10;

const VERDICT_OPTIONS: readonly { value: Verdict; label: string }[] = [
  { value: "PASS", label: "通过" },
  { value: "FAIL", label: "不合规" },
  { value: "UNKNOWN", label: "未知" },
];

const RISK_OPTIONS: readonly { value: RiskLevel; label: string }[] = [
  { value: "LOW", label: "低" },
  { value: "MEDIUM", label: "中" },
  { value: "HIGH", label: "高" },
  { value: "CRITICAL", label: "严重" },
];

const CATEGORY_LABELS: Record<FalsePositiveCategory, string> = {
  RULE: "规则误命中",
  LIST: "名单误命中",
  EVIDENCE: "证据不足",
  OTHER: "其他",
};

const CATEGORY_OPTIONS: readonly { value: FalsePositiveCategory; label: string }[] = (
  Object.keys(CATEGORY_LABELS) as FalsePositiveCategory[]
).map((value) => ({ value, label: CATEGORY_LABELS[value] }));

const IMPROVEMENT_STATUS_LABELS: Record<ImprovementStatus, string> = {
  OPEN: "待处理",
  IN_PROGRESS: "处理中",
  CLOSED: "已关闭",
};

function markFailure(error: unknown): string {
  if (error instanceof PortalForbiddenError) {
    return "无权限执行误报标记与名单解封";
  }
  if (error instanceof PortalValidationError) {
    return error.details[0]?.reason ?? error.message;
  }
  if (error instanceof PortalTimeoutError) {
    return "误报复核请求超时，请稍后重试";
  }
  if (error instanceof PortalUnavailableError) {
    return "误报复核服务暂不可用，请稍后重试";
  }
  return errorMessage(error, "标记误报失败");
}

export default function ComplianceResultsPage() {
  const { tenant, region, role, can } = usePortal();
  const queryClient = useQueryClient();
  const [searchParams, setSearchParams] = useSearchParams();

  const verdict = (searchParams.get("verdict") as Verdict | null) ?? undefined;
  const riskLevel = (searchParams.get("riskLevel") as RiskLevel | null) ?? undefined;
  const page = Number(searchParams.get("page") ?? "1") || 1;
  const canRead = can("device:read");
  const canMark = can("false_positive:write");
  const canReview = can("false_positive:read");

  const [markTarget, setMarkTarget] = useState<ComplianceResult | null>(null);
  const [markReason, setMarkReason] = useState("");
  const [markCategory, setMarkCategory] = useState<FalsePositiveCategory>("RULE");
  const [markListId, setMarkListId] = useState("");
  const [markEntryId, setMarkEntryId] = useState("");
  const [reviewPage, setReviewPage] = useState(1);
  const [samplePage, setSamplePage] = useState(1);
  const [improvementPage, setImprovementPage] = useState(1);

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
    queryKey: ["compliance-results", tenant.id, region.id, role.id, verdict, riskLevel, page],
    queryFn: () =>
      listComplianceResults({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        verdict,
        riskLevel,
        page,
        pageSize: PAGE_SIZE,
      }),
    enabled: canRead,
  });

  const reviewQuery = useQuery({
    queryKey: ["false-positives", tenant.id, region.id, role.id, reviewPage],
    queryFn: () =>
      listFalsePositives({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        page: reviewPage,
        pageSize: REVIEW_PAGE_SIZE,
      }),
    enabled: canRead && canReview,
  });

  const sampleQuery = useQuery({
    queryKey: ["false-positive-samples", tenant.id, region.id, role.id, samplePage],
    queryFn: () =>
      listFalsePositiveSamples({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        page: samplePage,
        pageSize: REVIEW_PAGE_SIZE,
      }),
    enabled: canRead && canReview,
  });

  const improvementQuery = useQuery({
    queryKey: ["improvement-items", tenant.id, region.id, role.id, improvementPage],
    queryFn: () =>
      listImprovementItems({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        page: improvementPage,
        pageSize: REVIEW_PAGE_SIZE,
      }),
    enabled: canRead && canReview,
  });

  const closeMarkModal = () => {
    setMarkTarget(null);
    setMarkReason("");
    setMarkCategory("RULE");
    setMarkListId("");
    setMarkEntryId("");
  };

  const markMutation = useMutation({
    mutationFn: () => {
      if (!markTarget) {
        throw new Error("缺少待标记的检测结果");
      }
      const listId = markListId.trim();
      const entryId = markEntryId.trim();
      return markFalsePositive({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        resultId: markTarget.resultId,
        reason: markReason.trim(),
        category: markCategory,
        listId: listId || undefined,
        entryId: entryId || undefined,
      });
    },
    onSuccess: (outcome) => {
      if (outcome.data.alreadyMarked) {
        message.info("该检测结果已存在独立误报标记，未重复写入");
      } else if (outcome.data.review.listUnblocked) {
        message.success(
          `已标记误报，名单误命中条目已动态解封（${outcome.data.review.listUnblockCount} 条）`,
        );
      } else {
        message.success("已标记误报并反馈样例库、生成改进项");
      }
      closeMarkModal();
      void queryClient.invalidateQueries({ queryKey: ["compliance-results"] });
      void queryClient.invalidateQueries({ queryKey: ["false-positives"] });
      void queryClient.invalidateQueries({ queryKey: ["false-positive-samples"] });
      void queryClient.invalidateQueries({ queryKey: ["improvement-items"] });
    },
    onError: (error) => message.error(markFailure(error)),
  });

  const columns: DataTableColumn<ComplianceResult>[] = [
    {
      key: "resultId",
      title: "结果 ID",
      width: 220,
      render: (record) => (
        <Typography.Text code title={record.resultId}>
          {record.resultId}
        </Typography.Text>
      ),
    },
    {
      key: "deviceIdHash",
      title: "设备摘要",
      width: 200,
      render: (record) => (
        <Typography.Text code title={record.deviceIdHash}>
          {truncateHash(record.deviceIdHash)}
        </Typography.Text>
      ),
    },
    {
      key: "verdict",
      title: "检测结论",
      width: 110,
      render: (record) => (
        <Tag color={VERDICT_COLORS[record.verdict]}>{VERDICT_LABELS[record.verdict]}</Tag>
      ),
    },
    {
      key: "riskLevel",
      title: "风险级别",
      width: 140,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Tag color={RISK_LEVEL_COLORS[record.riskLevel]}>
            {RISK_LEVEL_LABELS[record.riskLevel]}
          </Tag>
          {record.riskScore != null ? (
            <Typography.Text type="secondary">
              风险分 {record.riskScore.toFixed(2)}
            </Typography.Text>
          ) : null}
        </Space>
      ),
    },
    {
      key: "rule",
      title: "命中规则",
      width: 260,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text>{record.ruleId}</Typography.Text>
          <Typography.Text type="secondary">{record.ruleVersion}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "matchedEvidence",
      title: "匹配证据（已脱敏）",
      width: 300,
      render: (record) =>
        record.matchedEvidence && record.matchedEvidence.length > 0
          ? record.matchedEvidence.join("；")
          : "—",
    },
    {
      key: "evaluatedAt",
      title: "评估时间 / 耗时",
      width: 230,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <span>{formatDateTime(record.evaluatedAt)}</span>
          <Typography.Text type="secondary">
            {record.costMs != null ? `规则耗时 ${record.costMs.toFixed(2)} ms` : "规则耗时 —"}
          </Typography.Text>
        </Space>
      ),
    },
    {
      key: "falsePositive",
      title: "误报复核",
      width: 190,
      render: (record) => {
        if (record.falsePositive) {
          return (
            <Space direction="vertical" size={0}>
              <Tag color="orange">已标记误报</Tag>
              <Typography.Text type="secondary" title={record.falsePositiveReason}>
                {record.falsePositiveCategory
                  ? CATEGORY_LABELS[record.falsePositiveCategory]
                  : "误报"}
                {record.falsePositiveReviewId ? ` · ${record.falsePositiveReviewId}` : ""}
              </Typography.Text>
            </Space>
          );
        }
        if (record.verdict === "FAIL" && canMark) {
          return (
            <Button size="small" onClick={() => setMarkTarget(record)}>
              标记误报
            </Button>
          );
        }
        return <Typography.Text type="secondary">—</Typography.Text>;
      },
    },
  ];

  const reviewColumns: DataTableColumn<FalsePositiveReview>[] = [
    {
      key: "reviewId",
      title: "复核 ID",
      width: 180,
      render: (record) => <Typography.Text code>{record.reviewId}</Typography.Text>,
    },
    {
      key: "resultId",
      title: "检测结果",
      width: 180,
      render: (record) => <Typography.Text code>{record.resultId}</Typography.Text>,
    },
    {
      key: "rule",
      title: "规则",
      width: 180,
      render: (record) => `${record.ruleId}@${record.ruleVersion}`,
    },
    {
      key: "category",
      title: "分类",
      width: 110,
      render: (record) => CATEGORY_LABELS[record.category] ?? record.category,
    },
    {
      key: "reason",
      title: "误报原因",
      width: 240,
      render: (record) => record.reason,
    },
    {
      key: "unblock",
      title: "名单解封",
      width: 160,
      render: (record) => {
        if (!record.listUnblockRequested) {
          return <Typography.Text type="secondary">未请求</Typography.Text>;
        }
        return record.listUnblocked ? (
          <Tag color="green">已解封 {record.listUnblockCount} 条</Tag>
        ) : (
          <Tag color="red">解封未完成</Tag>
        );
      },
    },
    {
      key: "closure",
      title: "样例 / 改进项",
      width: 220,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text code>{record.sampleId}</Typography.Text>
          <Typography.Text code>{record.improvementId}</Typography.Text>
        </Space>
      ),
    },
    {
      key: "marked",
      title: "标记人 / 时间",
      width: 190,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text>{record.markedBy}</Typography.Text>
          <Typography.Text type="secondary">{formatDateTime(record.markedAt)}</Typography.Text>
        </Space>
      ),
    },
  ];

  const sampleColumns: DataTableColumn<RuleSample>[] = [
    {
      key: "sampleId",
      title: "样例 ID",
      width: 180,
      render: (record) => <Typography.Text code>{record.sampleId}</Typography.Text>,
    },
    {
      key: "rule",
      title: "规则",
      width: 190,
      render: (record) => `${record.ruleId}@${record.ruleVersion}`,
    },
    {
      key: "resultId",
      title: "来源结果",
      width: 190,
      render: (record) => <Typography.Text code>{record.resultId}</Typography.Text>,
    },
    {
      key: "expectedVerdict",
      title: "期望结论",
      width: 110,
      render: (record) => (
        <Tag color={VERDICT_COLORS[record.expectedVerdict]}>
          {VERDICT_LABELS[record.expectedVerdict]}
        </Tag>
      ),
    },
    {
      key: "evidence",
      title: "样例证据（已脱敏）",
      width: 280,
      render: (record) =>
        record.matchedEvidence.length > 0 ? record.matchedEvidence.join("；") : "—",
    },
    {
      key: "reason",
      title: "反馈原因",
      width: 240,
      render: (record) => record.reason,
    },
    {
      key: "created",
      title: "创建人 / 时间",
      width: 190,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text>{record.createdBy}</Typography.Text>
          <Typography.Text type="secondary">{formatDateTime(record.createdAt)}</Typography.Text>
        </Space>
      ),
    },
  ];

  const improvementColumns: DataTableColumn<ImprovementItem>[] = [
    {
      key: "improvementId",
      title: "改进项 ID",
      width: 180,
      render: (record) => <Typography.Text code>{record.improvementId}</Typography.Text>,
    },
    {
      key: "rule",
      title: "规则",
      width: 190,
      render: (record) => `${record.ruleId}@${record.ruleVersion}`,
    },
    {
      key: "category",
      title: "分类",
      width: 110,
      render: (record) => CATEGORY_LABELS[record.category] ?? record.category,
    },
    {
      key: "status",
      title: "状态",
      width: 100,
      render: (record) => (
        <Tag color={record.status === "CLOSED" ? "green" : record.status === "OPEN" ? "blue" : "cyan"}>
          {IMPROVEMENT_STATUS_LABELS[record.status] ?? record.status}
        </Tag>
      ),
    },
    {
      key: "summary",
      title: "改进摘要",
      width: 320,
      render: (record) => record.summary,
    },
    {
      key: "sourceReviewId",
      title: "来源复核",
      width: 180,
      render: (record) => <Typography.Text code>{record.sourceReviewId}</Typography.Text>,
    },
    {
      key: "created",
      title: "创建人 / 时间",
      width: 190,
      render: (record) => (
        <Space direction="vertical" size={0}>
          <Typography.Text>{record.createdBy}</Typography.Text>
          <Typography.Text type="secondary">{formatDateTime(record.createdAt)}</Typography.Text>
        </Space>
      ),
    },
  ];

  const hasFilter = Boolean(verdict || riskLevel);

  const reviewEmpty = reviewQuery.data ? reviewQuery.data.items.length === 0 : false;
  const sampleEmpty = sampleQuery.data ? sampleQuery.data.items.length === 0 : false;
  const improvementEmpty = improvementQuery.data ? improvementQuery.data.items.length === 0 : false;

  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.compliance-results"
        description={`检测结果按区域隔离展示，证据字段已在服务端脱敏。当前区域：${region.name}。`}
        extra={
          <Button
            onClick={() => {
              void query.refetch();
              void reviewQuery.refetch();
              void sampleQuery.refetch();
              void improvementQuery.refetch();
            }}
            disabled={!canRead}
          >
            刷新
          </Button>
        }
      />

      <Card size="small">
        <Space wrap>
          <FilterSelect
            ariaLabel="按检测结论筛选"
            placeholder="全部结论"
            value={verdict}
            options={VERDICT_OPTIONS}
            onChange={(value) => updateParam("verdict", value)}
          />
          <FilterSelect
            ariaLabel="按风险级别筛选"
            placeholder="全部风险级别"
            value={riskLevel}
            options={RISK_OPTIONS}
            onChange={(value) => updateParam("riskLevel", value)}
            width={180}
          />
        </Space>
      </Card>

      <AsyncPage
        loading={query.isLoading}
        error={query.error}
        forbidden={!canRead}
        forbiddenTitle="无权限访问检测结果"
        loadingLabel="正在加载检测结果…"
        empty={query.data ? query.data.items.length === 0 : false}
        emptyTitle={hasFilter ? "没有符合筛选条件的检测结果" : "当前数据范围暂无检测结果"}
        emptyDescription={
          hasFilter
            ? "请调整结论或风险级别筛选后重试。"
            : `${tenant.name} / ${region.name} 尚未产生检测结果。`
        }
        partial={query.data?.partial ?? false}
        failedRegions={query.data?.failedRegions ?? []}
        onRetry={() => void query.refetch()}
      >
        <DataTable<ComplianceResult>
          caption="检测结果列表"
          columns={columns}
          rows={query.data?.items ?? []}
          rowKey={(record) => record.resultId}
          page={page}
          pageSize={PAGE_SIZE}
          total={query.data?.total ?? 0}
          onPageChange={(nextPage) => updateParam("page", String(nextPage))}
        />
      </AsyncPage>

      {canRead && canReview && query.data ? (
        <>
          <Card size="small" title="误报复核记录（UC-05 闭环）">
            <AsyncPage
              loading={reviewQuery.isLoading}
              error={reviewQuery.error}
              loadingLabel="正在加载误报复核记录…"
              forbidden={false}
              forbiddenTitle="无权限访问误报复核"
              partial={false}
              failedRegions={[]}
              empty={reviewEmpty}
              emptyTitle="当前数据范围暂无误报复核记录"
              emptyDescription="在检测结果对 FAIL 结果标记误报后，将生成复核记录、样例反馈与改进项。"
              onRetry={() => void reviewQuery.refetch()}
            >
              <DataTable<FalsePositiveReview>
                caption="误报复核记录列表"
                columns={reviewColumns}
                rows={reviewQuery.data?.items ?? []}
                rowKey={(record) => record.reviewId}
                page={reviewPage}
                pageSize={REVIEW_PAGE_SIZE}
                total={reviewQuery.data?.total ?? 0}
                onPageChange={setReviewPage}
              />
            </AsyncPage>
          </Card>

          <Card size="small" title="规则样例库反馈">
            <AsyncPage
              loading={sampleQuery.isLoading}
              error={sampleQuery.error}
              loadingLabel="正在加载样例库反馈…"
              forbidden={false}
              forbiddenTitle="无权限访问样例库"
              partial={false}
              failedRegions={[]}
              empty={sampleEmpty}
              emptyTitle="样例库暂无误报反馈样例"
              emptyDescription="误报复核会将脱敏证据反馈为 expected=通过 的回归样例。"
              onRetry={() => void sampleQuery.refetch()}
            >
              <DataTable<RuleSample>
                caption="规则样例库反馈列表"
                columns={sampleColumns}
                rows={sampleQuery.data?.items ?? []}
                rowKey={(record) => record.sampleId}
                page={samplePage}
                pageSize={REVIEW_PAGE_SIZE}
                total={sampleQuery.data?.total ?? 0}
                onPageChange={setSamplePage}
              />
            </AsyncPage>
          </Card>

          <Card size="small" title="改进项跟踪">
            <AsyncPage
              loading={improvementQuery.isLoading}
              error={improvementQuery.error}
              loadingLabel="正在加载改进项…"
              forbidden={false}
              forbiddenTitle="无权限访问改进项"
              partial={false}
              failedRegions={[]}
              empty={improvementEmpty}
              emptyTitle="暂无改进项"
              emptyDescription="每次误报复核会生成一条规则/名单改进项用于复盘。"
              onRetry={() => void improvementQuery.refetch()}
            >
              <DataTable<ImprovementItem>
                caption="误报改进项列表"
                columns={improvementColumns}
                rows={improvementQuery.data?.items ?? []}
                rowKey={(record) => record.improvementId}
                page={improvementPage}
                pageSize={REVIEW_PAGE_SIZE}
                total={improvementQuery.data?.total ?? 0}
                onPageChange={setImprovementPage}
              />
            </AsyncPage>
          </Card>
        </>
      ) : null}

      <Modal
        title="标记误报复核"
        open={markTarget !== null}
        onCancel={closeMarkModal}
        onOk={() => {
          if (!markReason.trim()) {
            message.warning("请填写误报原因");
            return;
          }
          if ((markListId.trim() && !markEntryId.trim()) || (!markListId.trim() && markEntryId.trim())) {
            message.warning("名单误命中解封需同时填写名单 ID 与条目 ID");
            return;
          }
          markMutation.mutate();
        }}
        okText="提交标记"
        cancelText="取消"
        confirmLoading={markMutation.isPending}
        destroyOnHidden
      >
        {markTarget ? (
          <Space direction="vertical" size="middle" style={{ width: "100%" }}>
            <Descriptions
              size="small"
              column={1}
              items={[
                { key: "resultId", label: "结果 ID", children: markTarget.resultId },
                {
                  key: "rule",
                  label: "命中规则",
                  children: `${markTarget.ruleId}@${markTarget.ruleVersion}`,
                },
                {
                  key: "evidence",
                  label: "匹配证据",
                  children:
                    markTarget.matchedEvidence && markTarget.matchedEvidence.length > 0
                      ? markTarget.matchedEvidence.join("；")
                      : "—",
                },
              ]}
            />
            <Space direction="vertical" size={4} style={{ width: "100%" }}>
              <Typography.Text>误报分类</Typography.Text>
              <Select<FalsePositiveCategory>
                aria-label="误报分类"
                value={markCategory}
                options={[...CATEGORY_OPTIONS]}
                onChange={setMarkCategory}
                style={{ width: 220 }}
              />
            </Space>
            <Space direction="vertical" size={4} style={{ width: "100%" }}>
              <Typography.Text>误报原因（必填，禁止填写 L3 明文与凭证）</Typography.Text>
              <Input.TextArea
                aria-label="误报原因"
                rows={3}
                maxLength={500}
                showCount
                value={markReason}
                onChange={(event) => setMarkReason(event.target.value)}
                placeholder="例如：名单误命中供应商设备 / 规则边界条件误判"
              />
            </Space>
            <Space wrap size={12}>
              <Space direction="vertical" size={4}>
                <Typography.Text type="secondary">名单 ID（名单误命中时选填）</Typography.Text>
                <Input
                  aria-label="待解封名单 ID"
                  value={markListId}
                  onChange={(event) => setMarkListId(event.target.value)}
                  style={{ width: 220 }}
                />
              </Space>
              <Space direction="vertical" size={4}>
                <Typography.Text type="secondary">条目 ID（名单误命中时选填）</Typography.Text>
                <Input
                  aria-label="待解封条目 ID"
                  value={markEntryId}
                  onChange={(event) => setMarkEntryId(event.target.value)}
                  style={{ width: 220 }}
                />
              </Space>
            </Space>
            <Typography.Text type="secondary">
              提交后将写入误报复核记录与审计，反馈至规则样例库并生成改进项；若填写名单 ID 与条目 ID，
              数据面将动态解封误命中条目并记录原因。
            </Typography.Text>
          </Space>
        ) : null}
      </Modal>
    </Space>
  );
}
