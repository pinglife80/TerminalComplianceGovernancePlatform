import { useQuery } from "@tanstack/react-query";
import { Button, Card, Space, Tag, Typography } from "antd";
import { useSearchParams } from "react-router-dom";
import {
  listComplianceResults,
  parsePageState,
  type ComplianceResult,
  type RiskLevel,
  type Verdict,
} from "../../shared/api/bffClient";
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

export default function ComplianceResultsPage() {
  const { tenant, region, role, can } = usePortal();
  const [searchParams, setSearchParams] = useSearchParams();

  const state = parsePageState(searchParams.get("state"));
  const verdict = (searchParams.get("verdict") as Verdict | null) ?? undefined;
  const riskLevel = (searchParams.get("riskLevel") as RiskLevel | null) ?? undefined;
  const page = Number(searchParams.get("page") ?? "1") || 1;
  const canRead = can("device:read");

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
    queryKey: ["compliance-results", tenant.id, region.id, role.id, state, verdict, riskLevel, page],
    queryFn: () =>
      listComplianceResults({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
        state,
        verdict,
        riskLevel,
        page,
        pageSize: PAGE_SIZE,
      }),
    enabled: canRead,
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
      width: 110,
      render: (record) => (
        <Tag color={RISK_LEVEL_COLORS[record.riskLevel]}>
          {RISK_LEVEL_LABELS[record.riskLevel]}
        </Tag>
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
      title: "评估时间",
      width: 210,
      render: (record) => formatDateTime(record.evaluatedAt),
    },
  ];

  const hasFilter = Boolean(verdict || riskLevel);

  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        title="检测结果"
        description={`检测结果按区域隔离展示，证据字段已在服务端脱敏。当前区域：${region.name}。`}
        extra={
          <Button onClick={() => void query.refetch()} disabled={!canRead}>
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
    </Space>
  );
}
