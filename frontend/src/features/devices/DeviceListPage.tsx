import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Alert,
  App as AntdApp,
  Button,
  Card,
  Divider,
  Input,
  Modal,
  Space,
  Tag,
  Typography,
} from "antd";
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import {
  captureDeviceConfigSnapshot,
  createIPPool,
  diffDeviceConfigSnapshot,
  getFingerprintAccuracy,
  listDeviceConfigSnapshots,
  listDeviceIdentities,
  listIdentityConflicts,
  listDeviceMerges,
  listDevices,
  listFingerprintReviews,
  listFingerprints,
  listIPPools,
  mergeDevice,
  resolveFingerprintReview,
  resolveIdentityConflict,
  restoreDeviceConfigSnapshot,
  revealDeviceSensitive,
  splitDevice,
  upsertFingerprint,
  type DeviceConfigSnapshotDiff,
  type DeviceStatus,
  type DeviceSummary,
  type FingerprintMatchType,
  type FingerprintReviewStatus,
  type FingerprintSignalType,
  type IdentityConflictStatus,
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
  { value: "STALE", label: "失联" },
  { value: "OFFLINE", label: "离线" },
  { value: "ARCHIVED", label: "已归档" },
  { value: "QUARANTINED", label: "隔离中" },
  { value: "BLOCKED", label: "已阻断" },
];

const IDENTITY_FIELD_LABELS: Record<string, string> = {
  mac: "MAC",
  ip: "IP",
  hostname: "主机名",
};

const IDENTITY_CONFLICT_STATUS_LABELS: Record<string, string> = {
  OPEN: "待确认",
  CONFIRMED: "已确认",
  DISMISSED: "已忽略",
};

const IDENTITY_CONFLICT_STATUS_OPTIONS: readonly { value: string; label: string }[] = [
  { value: "OPEN", label: "待确认" },
  { value: "CONFIRMED", label: "已确认" },
  { value: "DISMISSED", label: "已忽略" },
];

const SNAPSHOT_SOURCE_LABELS: Record<string, string> = {
  MANUAL: "人工",
  PRE_COMMAND: "下发前",
  PRE_RESTORE: "恢复前",
};

const FINGERPRINT_SIGNAL_OPTIONS: readonly { value: FingerprintSignalType; label: string }[] = [
  { value: "UA", label: "UA（User-Agent）" },
  { value: "JA3", label: "TLS JA3" },
  { value: "DHCP_OPTION55", label: "DHCP Option 55" },
  { value: "SNMP_DESC", label: "SNMP 描述" },
];

const FINGERPRINT_MATCH_OPTIONS: readonly { value: FingerprintMatchType; label: string }[] = [
  { value: "EXACT", label: "精确匹配" },
  { value: "PREFIX", label: "前缀匹配" },
  { value: "CONTAINS", label: "包含匹配" },
];

const FINGERPRINT_REVIEW_STATUS_LABELS: Record<string, string> = {
  OPEN: "待复核",
  CONFIRMED: "已确认",
  CORRECTED: "已纠正",
  DISMISSED: "已忽略",
};

const FINGERPRINT_REVIEW_STATUS_OPTIONS: readonly { value: string; label: string }[] = [
  { value: "OPEN", label: "待复核" },
  { value: "CONFIRMED", label: "已确认" },
  { value: "CORRECTED", label: "已纠正" },
  { value: "DISMISSED", label: "已忽略" },
];

function identityErrorText(error: unknown, fallback: string): string {
  if (error instanceof PortalConflictError) {
    return `状态冲突（409）：${error.message}`;
  }
  if (error instanceof PortalForbiddenError) {
    return `无权限或超出区域作用域（403）：${error.message}`;
  }
  if (error instanceof PortalValidationError) {
    return `参数校验失败（422）：${error.message}`;
  }
  if (error instanceof PortalUnavailableError) {
    return `区域设备服务暂不可用（503）：${error.message}`;
  }
  if (error instanceof PortalTimeoutError) {
    return "设备治理请求超时（504），请稍后重试。";
  }
  return errorMessage(error, fallback);
}

export default function DeviceListPage() {
  const { tenant, region, role, can } = usePortal();
  const queryClient = useQueryClient();
  const [searchParams, setSearchParams] = useSearchParams();
  const [auditNotice, setAuditNotice] = useState<string | null>(null);
  const [mergeTarget, setMergeTarget] = useState<DeviceSummary | null>(null);
  const [sourceHash, setSourceHash] = useState("");
  const [mergeReason, setMergeReason] = useState("");
  const [splitReason, setSplitReason] = useState("");
  const [identityError, setIdentityError] = useState<string | null>(null);
  const [snapshotTarget, setSnapshotTarget] = useState<DeviceSummary | null>(null);
  const [snapshotLabel, setSnapshotLabel] = useState("");
  const [snapshotReason, setSnapshotReason] = useState("");
  const [restoreReason, setRestoreReason] = useState("");
  const [snapshotDiff, setSnapshotDiff] = useState<DeviceConfigSnapshotDiff | null>(null);
  const [snapshotError, setSnapshotError] = useState<string | null>(null);
  const [fingerprintOpen, setFingerprintOpen] = useState(false);
  const [fpEditId, setFpEditId] = useState<string | null>(null);
  const [fpName, setFpName] = useState("");
  const [fpSignalType, setFpSignalType] = useState<FingerprintSignalType>("UA");
  const [fpMatchType, setFpMatchType] = useState<FingerprintMatchType>("CONTAINS");
  const [fpPattern, setFpPattern] = useState("");
  const [fpDeviceType, setFpDeviceType] = useState("");
  const [fpVendor, setFpVendor] = useState("");
  const [fpConfidence, setFpConfidence] = useState("0.8");
  const [fpPriority, setFpPriority] = useState("50");
  const [fpReviewStatus, setFpReviewStatus] = useState<string>("");
  const [reviewTypes, setReviewTypes] = useState<Record<string, string>>({});
  const [reviewNotes, setReviewNotes] = useState<Record<string, string>>({});
  const [fpError, setFpError] = useState<string | null>(null);
  const [identityTarget, setIdentityTarget] = useState<DeviceSummary | null>(null);
  const [ipPoolOpen, setIpPoolOpen] = useState(false);
  const [ipPoolName, setIpPoolName] = useState("");
  const [ipPoolCidr, setIpPoolCidr] = useState("");
  const [ipPoolVlan, setIpPoolVlan] = useState("");
  const [ipPoolDescription, setIpPoolDescription] = useState("");
  const [ipPoolError, setIpPoolError] = useState<string | null>(null);
  const [conflictOpen, setConflictOpen] = useState(false);
  const [conflictStatusFilter, setConflictStatusFilter] = useState("");
  const [conflictNotes, setConflictNotes] = useState<Record<string, string>>({});
  const [conflictError, setConflictError] = useState<string | null>(null);

  const status = (searchParams.get("status") as DeviceStatus | null) ?? undefined;
  const keyword = searchParams.get("keyword") ?? "";
  const page = Number(searchParams.get("page") ?? "1") || 1;
  const canRead = can("device:read");
  const canRevealSensitive = can("device:sensitive:read");
  const canWrite = can("device:write");
  const canReadEnforcement = can("enforcement:read");
  const canExecuteEnforcement = can("enforcement:execute");

  const context = { tenantId: tenant.id, regionId: region.id, role: role.id };

  const mergesQuery = useQuery({
    queryKey: ["device-merges", tenant.id, region.id, role.id, mergeTarget?.deviceIdHash],
    queryFn: () =>
      listDeviceMerges({
        ...context,
        targetDeviceIdHash: mergeTarget?.deviceIdHash ?? "",
      }),
    enabled: Boolean(mergeTarget) && canRead,
  });
  const activeMerges = (mergesQuery.data?.items ?? []).filter((item) => item.status === "MERGED");

  const mergeMutation = useMutation({
    mutationFn: () =>
      mergeDevice({
        ...context,
        targetDeviceIdHash: mergeTarget?.deviceIdHash ?? "",
        sourceDeviceIdHash: sourceHash,
        reason: mergeReason,
      }),
    onSuccess: (outcome) => {
      const operation = outcome.data;
      setSourceHash("");
      setMergeReason("");
      setIdentityError(null);
      setAuditNotice(
        `设备 ${truncateHash(operation.targetDeviceIdHash)} 已合并来源 ${truncateHash(operation.sourceDeviceIdHash)}（mergeId ${operation.mergeId}，移动身份历史 ${operation.movedHistoryCount} 条、检测结果 ${operation.movedResultCount} 条）；已写入 device.merge 审计。`,
      );
      void queryClient.invalidateQueries({ queryKey: ["devices"] });
      void queryClient.invalidateQueries({ queryKey: ["device-merges"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) => {
      setIdentityError(identityErrorText(error, "设备合并失败"));
    },
  });

  const splitMutation = useMutation({
    mutationFn: (mergeId: string) =>
      splitDevice({
        ...context,
        targetDeviceIdHash: mergeTarget?.deviceIdHash ?? "",
        mergeId,
        reason: splitReason,
      }),
    onSuccess: (outcome) => {
      const operation = outcome.data;
      setSplitReason("");
      setIdentityError(null);
      setAuditNotice(
        `设备 ${truncateHash(operation.targetDeviceIdHash)} 已拆分来源 ${truncateHash(operation.sourceDeviceIdHash)}（mergeId ${operation.mergeId}，回迁身份历史 ${operation.movedHistoryCount} 条、检测结果 ${operation.movedResultCount} 条）；已写入 device.split 审计。`,
      );
      void queryClient.invalidateQueries({ queryKey: ["devices"] });
      void queryClient.invalidateQueries({ queryKey: ["device-merges"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) => {
      setIdentityError(identityErrorText(error, "设备拆分失败"));
    },
  });

  const snapshotsQuery = useQuery({
    queryKey: ["device-snapshots", tenant.id, region.id, role.id, snapshotTarget?.deviceIdHash],
    queryFn: () =>
      listDeviceConfigSnapshots({
        ...context,
        deviceIdHash: snapshotTarget?.deviceIdHash ?? "",
      }),
    enabled: Boolean(snapshotTarget) && canReadEnforcement,
  });
  const snapshots = snapshotsQuery.data?.items ?? [];

  const captureSnapshotMutation = useMutation({
    mutationFn: () =>
      captureDeviceConfigSnapshot({
        ...context,
        deviceIdHash: snapshotTarget?.deviceIdHash ?? "",
        label: snapshotLabel,
        reason: snapshotReason,
      }),
    onSuccess: (outcome) => {
      const snapshot = outcome.data;
      setSnapshotLabel("");
      setSnapshotReason("");
      setSnapshotError(null);
      setAuditNotice(
        `已抓取配置快照 ${snapshot.snapshotId}（${snapshot.entryCount} 条配置，checksum ${snapshot.checksum.slice(0, 12)}…）；已写入 device.config_snapshot.create 审计。`,
      );
      void queryClient.invalidateQueries({ queryKey: ["device-snapshots"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) => {
      setSnapshotError(identityErrorText(error, "配置快照抓取失败"));
    },
  });

  const diffSnapshotMutation = useMutation({
    mutationFn: (snapshotId: string) =>
      diffDeviceConfigSnapshot({
        ...context,
        deviceIdHash: snapshotTarget?.deviceIdHash ?? "",
        snapshotId,
        against: "current",
      }),
    onSuccess: (diff) => {
      setSnapshotError(null);
      setSnapshotDiff(diff);
    },
    onError: (error) => {
      setSnapshotError(identityErrorText(error, "配置快照差异比对失败"));
    },
  });

  const restoreSnapshotMutation = useMutation({
    mutationFn: (snapshotId: string) =>
      restoreDeviceConfigSnapshot({
        ...context,
        deviceIdHash: snapshotTarget?.deviceIdHash ?? "",
        snapshotId,
        reason: restoreReason,
      }),
    onSuccess: (outcome) => {
      const result = outcome.data;
      setRestoreReason("");
      setSnapshotError(null);
      setSnapshotDiff(null);
      setAuditNotice(
        `已恢复配置快照 ${result.snapshotId}（${result.entryCount} 条配置，回读校验${result.verified ? "通过" : "未通过"}，恢复前快照 ${result.preRestoreSnapshotId}）；已写入 device.config_snapshot.restore 审计。`,
      );
      void queryClient.invalidateQueries({ queryKey: ["device-snapshots"] });
      void queryClient.invalidateQueries({ queryKey: ["devices"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) => {
      setSnapshotError(identityErrorText(error, "配置快照恢复失败"));
    },
  });

  const openSnapshotModal = (record: DeviceSummary) => {
    setSnapshotTarget(record);
    setSnapshotLabel("");
    setSnapshotReason("");
    setRestoreReason("");
    setSnapshotDiff(null);
    setSnapshotError(null);
  };

  const fingerprintsQuery = useQuery({
    queryKey: ["fingerprints", tenant.id, region.id, role.id],
    queryFn: () => listFingerprints(context),
    enabled: fingerprintOpen && canRead,
  });
  const fingerprintAccuracyQuery = useQuery({
    queryKey: ["fingerprint-accuracy", tenant.id, region.id, role.id],
    queryFn: () => getFingerprintAccuracy(context),
    enabled: fingerprintOpen && canRead,
  });
  const fingerprintReviewsQuery = useQuery({
    queryKey: ["fingerprint-reviews", tenant.id, region.id, role.id, fpReviewStatus],
    queryFn: () =>
      listFingerprintReviews({
        ...context,
        status: fpReviewStatus ? (fpReviewStatus as FingerprintReviewStatus) : undefined,
      }),
    enabled: fingerprintOpen && canRead,
  });
  const fingerprints = fingerprintsQuery.data?.items ?? [];
  const fingerprintAccuracy = fingerprintAccuracyQuery.data;
  const fingerprintReviews = fingerprintReviewsQuery.data?.items ?? [];

  const resetFingerprintForm = () => {
    setFpEditId(null);
    setFpName("");
    setFpSignalType("UA");
    setFpMatchType("CONTAINS");
    setFpPattern("");
    setFpDeviceType("");
    setFpVendor("");
    setFpConfidence("0.8");
    setFpPriority("50");
  };

  const upsertFingerprintMutation = useMutation({
    mutationFn: (rule: Parameters<typeof upsertFingerprint>[0]["rule"]) =>
      upsertFingerprint({ ...context, rule }),
    onSuccess: (outcome) => {
      const rule = outcome.data;
      resetFingerprintForm();
      setFpError(null);
      setAuditNotice(
        `指纹规则 ${rule.fingerprintId} 已保存（${rule.signalType} → ${rule.deviceType}，置信度 ${rule.confidence}，v${rule.version}）；已写入 fingerprint.upsert 审计。`,
      );
      void queryClient.invalidateQueries({ queryKey: ["fingerprints"] });
      void queryClient.invalidateQueries({ queryKey: ["fingerprint-accuracy"] });
      void queryClient.invalidateQueries({ queryKey: ["fingerprint-reviews"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) => {
      setFpError(identityErrorText(error, "指纹规则保存失败"));
    },
  });

  const resolveReviewMutation = useMutation({
    mutationFn: (input: {
      reviewId: string;
      decision: "CONFIRMED" | "CORRECTED" | "DISMISSED";
    }) =>
      resolveFingerprintReview({
        ...context,
        reviewId: input.reviewId,
        decision: input.decision,
        deviceType: reviewTypes[input.reviewId],
        note: reviewNotes[input.reviewId],
      }),
    onSuccess: (outcome) => {
      const review = outcome.data;
      setFpError(null);
      setReviewTypes((previous) => ({ ...previous, [review.reviewId]: "" }));
      setReviewNotes((previous) => ({ ...previous, [review.reviewId]: "" }));
      setAuditNotice(
        `指纹复核 ${review.reviewId} 已处理（${review.status}，类型 ${review.reviewedType || review.observedType}）；已写入 fingerprint.review.resolve 审计。`,
      );
      void queryClient.invalidateQueries({ queryKey: ["fingerprint-reviews"] });
      void queryClient.invalidateQueries({ queryKey: ["fingerprint-accuracy"] });
      void queryClient.invalidateQueries({ queryKey: ["devices"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) => {
      setFpError(identityErrorText(error, "指纹复核处理失败"));
    },
  });

  const openFingerprintModal = () => {
    setFpError(null);
    resetFingerprintForm();
    setFingerprintOpen(true);
  };

  const identityHistoryQuery = useQuery({
    queryKey: ["device-identities", tenant.id, region.id, role.id, identityTarget?.deviceIdHash],
    queryFn: () =>
      listDeviceIdentities({
        ...context,
        deviceIdHash: identityTarget?.deviceIdHash ?? "",
      }),
    enabled: Boolean(identityTarget) && canRead,
  });
  const identityBindings = identityHistoryQuery.data?.items ?? [];

  const ipPoolsQuery = useQuery({
    queryKey: ["ip-pools", tenant.id, region.id, role.id],
    queryFn: () => listIPPools(context),
    enabled: ipPoolOpen && canRead,
  });
  const ipPools = ipPoolsQuery.data?.items ?? [];

  const resetIPPoolForm = () => {
    setIpPoolName("");
    setIpPoolCidr("");
    setIpPoolVlan("");
    setIpPoolDescription("");
  };

  const createIPPoolMutation = useMutation({
    mutationFn: () =>
      createIPPool({
        ...context,
        pool: {
          name: ipPoolName,
          cidr: ipPoolCidr,
          vlan: ipPoolVlan,
          description: ipPoolDescription,
        },
      }),
    onSuccess: (outcome) => {
      const pool = outcome.data;
      resetIPPoolForm();
      setIpPoolError(null);
      setAuditNotice(
        `IP 池 ${pool.name}（${pool.cidr}，VLAN ${pool.vlan || "未指定"}）已创建；可用 ${pool.totalAddresses}，已用 ${pool.usedAddresses}，利用率 ${(pool.utilization * 100).toFixed(2)}%；已写入 ip_pool.create 审计。`,
      );
      void queryClient.invalidateQueries({ queryKey: ["ip-pools"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
    },
    onError: (error) => {
      setIpPoolError(identityErrorText(error, "IP 池创建失败"));
    },
  });

  const openIPPoolModal = () => {
    setIpPoolError(null);
    resetIPPoolForm();
    setIpPoolOpen(true);
  };

  const submitIPPool = () => {
    if (!ipPoolName.trim() || !ipPoolCidr.trim()) {
      setIpPoolError("IP 池名称与 IPv4 CIDR 必填。");
      return;
    }
    const cidr = ipPoolCidr.trim();
    const match = /^(\d{1,3}(?:\.\d{1,3}){3})\/(\d{1,2})$/.exec(cidr);
    const prefix = match ? Number(match[2]) : Number.NaN;
    if (!match || prefix < 8 || prefix > 32) {
      setIpPoolError("CIDR 必须为 IPv4 网段且前缀为 /8 到 /32。");
      return;
    }
    const octetsValid = match[1].split(".").every((octet) => Number(octet) <= 255);
    if (!octetsValid) {
      setIpPoolError("CIDR 必须为合法 IPv4 地址段。");
      return;
    }
    if (ipPoolVlan.trim()) {
      const vlan = Number(ipPoolVlan.trim());
      if (!Number.isInteger(vlan) || vlan < 1 || vlan > 4094) {
        setIpPoolError("VLAN 必须为 1-4094 的整数。");
        return;
      }
    }
    setIpPoolError(null);
    createIPPoolMutation.mutate();
  };

  const identityConflictsQuery = useQuery({
    queryKey: ["identity-conflicts", tenant.id, region.id, role.id, conflictStatusFilter],
    queryFn: () =>
      listIdentityConflicts({
        ...context,
        status: conflictStatusFilter
          ? (conflictStatusFilter as IdentityConflictStatus)
          : undefined,
      }),
    enabled: conflictOpen && canRead,
  });
  const identityConflicts = identityConflictsQuery.data?.items ?? [];

  const resolveConflictMutation = useMutation({
    mutationFn: (input: { conflictId: string; decision: "CONFIRMED" | "DISMISSED" }) =>
      resolveIdentityConflict({
        ...context,
        conflictId: input.conflictId,
        decision: input.decision,
        note: conflictNotes[input.conflictId],
      }),
    onSuccess: (outcome) => {
      const conflict = outcome.data;
      setConflictError(null);
      setConflictNotes((previous) => ({ ...previous, [conflict.conflictId]: "" }));
      setAuditNotice(
        `身份冲突 ${conflict.conflictId.slice(0, 8)}… 已处理（${IDENTITY_CONFLICT_STATUS_LABELS[conflict.status] ?? conflict.status}，字段 ${IDENTITY_FIELD_LABELS[conflict.field] ?? conflict.field}）；已写入 identity.conflict.resolve 审计。`,
      );
      void queryClient.invalidateQueries({ queryKey: ["identity-conflicts"] });
      void queryClient.invalidateQueries({ queryKey: ["audit-events"] });
      void queryClient.invalidateQueries({ queryKey: ["devices"] });
    },
    onError: (error) => {
      setConflictError(identityErrorText(error, "身份冲突处理失败"));
    },
  });

  const openConflictModal = () => {
    setConflictError(null);
    setConflictNotes({});
    setConflictOpen(true);
  };

  const submitFingerprintRule = () => {
    if (!fpName.trim() || !fpPattern.trim() || !fpDeviceType.trim()) {
      setFpError("规则名称、匹配模式与设备类型必填。");
      return;
    }
    const confidence = Number(fpConfidence);
    if (!Number.isFinite(confidence) || confidence < 0 || confidence > 1) {
      setFpError("置信度必须为 0 到 1 之间的数字。");
      return;
    }
    const priority = Number(fpPriority);
    if (!Number.isInteger(priority) || priority < 0 || priority > 1000) {
      setFpError("优先级必须为 0 到 1000 之间的整数。");
      return;
    }
    setFpError(null);
    upsertFingerprintMutation.mutate({
      fingerprintId: fpEditId ?? undefined,
      name: fpName,
      signalType: fpSignalType,
      matchType: fpMatchType,
      pattern: fpPattern,
      deviceType: fpDeviceType,
      vendor: fpVendor,
      confidence,
      priority,
    });
  };

  const submitReviewResolution = (
    reviewId: string,
    decision: "CONFIRMED" | "CORRECTED" | "DISMISSED",
  ) => {
    if (decision === "CORRECTED" && !(reviewTypes[reviewId] ?? "").trim()) {
      setFpError("纠正复核时必须填写纠正后的设备类型。");
      return;
    }
    setFpError(null);
    resolveReviewMutation.mutate({ reviewId, decision });
  };

  const openMergeModal = (record: DeviceSummary) => {
    setMergeTarget(record);
    setSourceHash("");
    setMergeReason("");
    setSplitReason("");
    setIdentityError(null);
  };

  const submitMerge = () => {
    if (!mergeTarget) {
      return;
    }
    const normalized = sourceHash.trim().toLowerCase();
    if (!/^[0-9a-f]{64}$/.test(normalized)) {
      setIdentityError("请填写 64 位十六进制的来源设备摘要（sourceDeviceIdHash）。");
      return;
    }
    if (normalized === mergeTarget.deviceIdHash) {
      setIdentityError("来源设备不能与当前目标设备相同。");
      return;
    }
    setIdentityError(null);
    mergeMutation.mutate();
  };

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
    queryKey: ["devices", tenant.id, region.id, role.id, status, keyword, page],
    queryFn: () =>
      listDevices({
        tenantId: tenant.id,
        regionId: region.id,
        role: role.id,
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
          onReveal={() =>
            revealDeviceSensitive({
              tenantId: tenant.id,
              regionId: region.id,
              role: role.id,
              deviceIdHash: record.deviceIdHash,
              field: "hostname",
            })
          }
          onNotice={setAuditNotice}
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
          onReveal={() =>
            revealDeviceSensitive({
              tenantId: tenant.id,
              regionId: region.id,
              role: role.id,
              deviceIdHash: record.deviceIdHash,
              field: "ip",
            })
          }
          onNotice={setAuditNotice}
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
      key: "profile",
      title: "设备画像",
      width: 280,
      render: (record) => {
        const hardware = [record.vendor, record.model].filter(Boolean).join(" ");
        const os = [record.osType, record.osVersion].filter(Boolean).join(" ");
        const summary = [record.deviceType, hardware, os].filter(Boolean).join(" · ") || "未识别";
        const ports = record.openPorts ?? [];
        const portText =
          ports.length > 0
            ? `开放端口：${ports.slice(0, 6).join(", ")}${ports.length > 6 ? ` 等 ${ports.length} 个` : ""}`
            : "开放端口：未观测";
        return (
          <Space direction="vertical" size={0}>
            <Typography.Text>{summary}</Typography.Text>
            <Typography.Text type="secondary">{portText}</Typography.Text>
          </Space>
        );
      },
    },
    {
      key: "lastSeenAt",
      title: "最近上报",
      width: 210,
      render: (record) => formatDateTime(record.lastSeenAt),
    },
    {
      key: "identity",
      title: "身份治理",
      width: 210,
      render: (record) => (
        <Space size="small" wrap>
          <Button size="small" disabled={!canRead} onClick={() => setIdentityTarget(record)}>
            绑定历史
          </Button>
          <Button size="small" disabled={!canWrite} onClick={() => openMergeModal(record)}>
            合并/拆分
          </Button>
        </Space>
      ),
    },
    {
      key: "configSnapshot",
      title: "配置快照",
      width: 130,
      render: (record) => (
        <Button size="small" disabled={!canReadEnforcement} onClick={() => openSnapshotModal(record)}>
          快照/恢复
        </Button>
      ),
    },
  ];

  const hasFilter = Boolean(status || keyword);

  return (
    <AntdApp>
      <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <PageHeader
        titleKey="page.devices"
        description={`设备列表按当前租户与区域收敛，L3 字段默认脱敏。当前区域：${region.name}。`}
        extra={
          <Space wrap>
            <Button disabled={!canRead} onClick={openConflictModal}>
              身份冲突
            </Button>
            <Button disabled={!canRead} onClick={openIPPoolModal}>
              IP 池
            </Button>
            <Button
              disabled={!canRead}
              onClick={() => {
                openFingerprintModal();
              }}
            >
              指纹库
            </Button>
            <Button onClick={() => void query.refetch()} disabled={!canRead}>
              刷新
            </Button>
          </Space>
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

      <Modal
        title="跨设备身份冲突待确认队列"
        open={conflictOpen}
        onCancel={() => setConflictOpen(false)}
        footer={null}
        width={900}
        destroyOnHidden
      >
        <Space direction="vertical" size="middle" style={{ width: "100%" }}>
          <Alert
            type="info"
            showIcon
            message="身份字段按来源可信度（控制器 1.0 / DHCP 0.95 / SNMP 0.85 / RADIUS 0.8 / DNS 0.7 / NetFlow 0.6）与 24 小时半衰期融合；同一字段归属多个设备时进入待确认队列，仅展示 L3 掩码值。"
          />
          <Space wrap>
            <Typography.Text strong>身份冲突列表</Typography.Text>
            <FilterSelect
              ariaLabel="冲突状态筛选"
              placeholder="全部状态"
              value={conflictStatusFilter || undefined}
              options={IDENTITY_CONFLICT_STATUS_OPTIONS}
              onChange={(value) => setConflictStatusFilter(value ?? "")}
              width={140}
            />
          </Space>
          {identityConflictsQuery.isPending ? (
            <Typography.Text type="secondary">正在加载身份冲突…</Typography.Text>
          ) : identityConflicts.length === 0 ? (
            <Typography.Text type="secondary">暂无身份冲突记录。</Typography.Text>
          ) : (
            <Space direction="vertical" size="small" style={{ width: "100%" }}>
              {identityConflicts.map((item) => (
                <Space key={item.conflictId} direction="vertical" size={2} style={{ width: "100%" }}>
                  <Space wrap>
                    <Typography.Text code title={item.conflictId}>
                      {item.conflictId.slice(0, 8)}…
                    </Typography.Text>
                    <Tag>{IDENTITY_FIELD_LABELS[item.field] ?? item.field}</Tag>
                    <Typography.Text code>{item.valueMasked}</Typography.Text>
                    <Tag>
                      {IDENTITY_CONFLICT_STATUS_LABELS[item.status] ?? item.status}
                    </Tag>
                    <Typography.Text type="secondary">
                      新归属设备 {truncateHash(item.deviceIdHash)} ↔ 冲突设备{" "}
                      {truncateHash(item.conflictingDeviceIdHash)}
                    </Typography.Text>
                    <Typography.Text type="secondary">
                      来源 {item.source} · 权重 {item.weight} · {formatDateTime(item.observedAt)}
                    </Typography.Text>
                  </Space>
                  {item.status === "OPEN" ? (
                    <Space wrap align="end">
                      <div>
                        <label htmlFor={`identity-conflict-note-${item.conflictId}`}>处理备注</label>
                        <Input
                          id={`identity-conflict-note-${item.conflictId}`}
                          value={conflictNotes[item.conflictId] ?? ""}
                          maxLength={512}
                          placeholder="例如：确认归属新设备"
                          onChange={(event) =>
                            setConflictNotes((previous) => ({
                              ...previous,
                              [item.conflictId]: event.target.value,
                            }))
                          }
                        />
                      </div>
                      <Button
                        size="small"
                        disabled={!canWrite || resolveConflictMutation.isPending}
                        onClick={() =>
                          resolveConflictMutation.mutate({
                            conflictId: item.conflictId,
                            decision: "CONFIRMED",
                          })
                        }
                      >
                        确认新归属
                      </Button>
                      <Button
                        size="small"
                        disabled={!canWrite || resolveConflictMutation.isPending}
                        onClick={() =>
                          resolveConflictMutation.mutate({
                            conflictId: item.conflictId,
                            decision: "DISMISSED",
                          })
                        }
                      >
                        忽略
                      </Button>
                    </Space>
                  ) : item.note || item.resolvedBy ? (
                    <Typography.Text type="secondary">
                      处理结果：{item.resolvedBy || "—"}
                      {item.note ? ` · ${item.note}` : ""}
                    </Typography.Text>
                  ) : null}
                </Space>
              ))}
            </Space>
          )}
          {conflictError ? <Alert type="error" showIcon message={conflictError} /> : null}
        </Space>
      </Modal>

      <Modal
        title={`设备绑定历史：${identityTarget ? truncateHash(identityTarget.deviceIdHash) : ""}`}
        open={Boolean(identityTarget)}
        onCancel={() => setIdentityTarget(null)}
        footer={null}
        width={760}
        destroyOnHidden
      >
        <Space direction="vertical" size="middle" style={{ width: "100%" }}>
          <Alert
            type="info"
            showIcon
            message="展示 IP/MAC/主机名绑定变化的观测时间、来源与权重；L3 字段仅返回掩码值，不展示明文。"
          />
          {identityHistoryQuery.isPending ? (
            <Typography.Text type="secondary">正在加载绑定历史…</Typography.Text>
          ) : identityBindings.length === 0 ? (
            <Typography.Text type="secondary">暂无绑定历史记录。</Typography.Text>
          ) : (
            <Space direction="vertical" size="small" style={{ width: "100%" }}>
              {identityBindings.map((item, index) => (
                <Space key={`${item.field}-${item.observedAt}-${index}`} wrap>
                  <Tag>{IDENTITY_FIELD_LABELS[item.field] ?? item.field}</Tag>
                  <Typography.Text code>{item.valueMasked}</Typography.Text>
                  <Typography.Text type="secondary">
                    来源 {item.source} · 权重 {item.weight} · {formatDateTime(item.observedAt)}
                  </Typography.Text>
                </Space>
              ))}
            </Space>
          )}
        </Space>
      </Modal>

      <Modal
        title="区域 IP 池与利用率"
        open={ipPoolOpen}
        onCancel={() => setIpPoolOpen(false)}
        footer={null}
        width={820}
        destroyOnHidden
      >
        <Space direction="vertical" size="middle" style={{ width: "100%" }}>
          <Alert
            type="info"
            showIcon
            message="IP 池按 IPv4 CIDR 管理，利用率依据设备当前 IP 去重统计；仅返回网段与统计结果。"
          />
          <Typography.Text strong>IP 池列表</Typography.Text>
          {ipPoolsQuery.isPending ? (
            <Typography.Text type="secondary">正在加载 IP 池…</Typography.Text>
          ) : ipPools.length === 0 ? (
            <Typography.Text type="secondary">当前区域暂无 IP 池。</Typography.Text>
          ) : (
            <Space direction="vertical" size="small" style={{ width: "100%" }}>
              {ipPools.map((pool) => (
                <Space key={pool.poolId} wrap>
                  <Typography.Text code title={pool.poolId}>
                    {pool.poolId}
                  </Typography.Text>
                  <Typography.Text strong>{pool.name}</Typography.Text>
                  <Tag>{pool.cidr}</Tag>
                  {pool.vlan ? <Tag>VLAN {pool.vlan}</Tag> : null}
                  <Typography.Text type="secondary">
                    可用 {pool.totalAddresses} · 已用 {pool.usedAddresses} · 利用率{" "}
                    {(pool.utilization * 100).toFixed(2)}%
                    {pool.description ? ` · ${pool.description}` : ""}
                  </Typography.Text>
                </Space>
              ))}
            </Space>
          )}
          <Divider style={{ margin: "8px 0" }} />
          <Typography.Text strong>创建 IP 池</Typography.Text>
          <Space wrap align="end">
            <div>
              <label htmlFor="ip-pool-name">名称</label>
              <Input
                id="ip-pool-name"
                value={ipPoolName}
                maxLength={128}
                disabled={!canWrite}
                placeholder="例如：办公网段"
                onChange={(event) => setIpPoolName(event.target.value)}
              />
            </div>
            <div>
              <label htmlFor="ip-pool-cidr">IPv4 CIDR</label>
              <Input
                id="ip-pool-cidr"
                value={ipPoolCidr}
                maxLength={64}
                disabled={!canWrite}
                placeholder="例如：192.0.2.0/24"
                onChange={(event) => setIpPoolCidr(event.target.value)}
              />
            </div>
            <div>
              <label htmlFor="ip-pool-vlan">VLAN（可选）</label>
              <Input
                id="ip-pool-vlan"
                value={ipPoolVlan}
                maxLength={32}
                disabled={!canWrite}
                placeholder="1-4094"
                onChange={(event) => setIpPoolVlan(event.target.value)}
              />
            </div>
            <div>
              <label htmlFor="ip-pool-description">描述（可选）</label>
              <Input
                id="ip-pool-description"
                value={ipPoolDescription}
                maxLength={256}
                disabled={!canWrite}
                placeholder="例如：办公终端地址池"
                onChange={(event) => setIpPoolDescription(event.target.value)}
              />
            </div>
            <Button
              type="primary"
              disabled={!canWrite || createIPPoolMutation.isPending}
              loading={createIPPoolMutation.isPending}
              onClick={submitIPPool}
            >
              创建 IP 池
            </Button>
          </Space>
          {ipPoolError ? <Alert type="error" showIcon message={ipPoolError} /> : null}
        </Space>
      </Modal>

      <Modal
        title={`设备合并/拆分：${mergeTarget ? truncateHash(mergeTarget.deviceIdHash) : ""}`}
        open={Boolean(mergeTarget)}
        onCancel={() => setMergeTarget(null)}
        onOk={submitMerge}
        okText="合并到当前设备"
        confirmLoading={mergeMutation.isPending}
        destroyOnHidden
      >
        <Space direction="vertical" size="middle" style={{ width: "100%" }}>
          <Alert
            type="info"
            showIcon
            message="人工合并会把来源设备的身份历史与检测结果迁移到当前目标设备，来源设备软删除并保留可逆快照；拆分可按合并记录恢复。"
          />
          <div>
            <label htmlFor="device-merge-source">来源设备摘要（sourceDeviceIdHash）</label>
            <Input
              id="device-merge-source"
              value={sourceHash}
              placeholder="64 位十六进制 deviceIdHash"
              onChange={(event) => setSourceHash(event.target.value)}
            />
          </div>
          <div>
            <label htmlFor="device-merge-reason">合并原因</label>
            <Input
              id="device-merge-reason"
              value={mergeReason}
              maxLength={512}
              placeholder="例如：同一终端因缺少 MAC 产生重复资产"
              onChange={(event) => setMergeReason(event.target.value)}
            />
          </div>
          <Divider style={{ margin: "8px 0" }} />
          <Typography.Text strong>已合并来源（可拆分）</Typography.Text>
          {mergesQuery.isPending ? (
            <Typography.Text type="secondary">正在加载合并记录…</Typography.Text>
          ) : activeMerges.length === 0 ? (
            <Typography.Text type="secondary">暂无生效的合并记录。</Typography.Text>
          ) : (
            <Space direction="vertical" size="small" style={{ width: "100%" }}>
              <div>
                <label htmlFor="device-split-reason">拆分原因</label>
                <Input
                  id="device-split-reason"
                  value={splitReason}
                  maxLength={512}
                  placeholder="例如：确认不是同一终端"
                  onChange={(event) => setSplitReason(event.target.value)}
                />
              </div>
              {activeMerges.map((item) => (
                <Space key={item.mergeId} wrap>
                  <Typography.Text code>{truncateHash(item.sourceDeviceIdHash)}</Typography.Text>
                  <Typography.Text type="secondary">
                    mergeId {item.mergeId} · 历史 {item.movedHistoryCount} · 结果 {item.movedResultCount}
                  </Typography.Text>
                  <Button
                    size="small"
                    disabled={!canWrite || splitMutation.isPending}
                    onClick={() => splitMutation.mutate(item.mergeId)}
                  >
                    拆分
                  </Button>
                </Space>
              ))}
            </Space>
          )}
          {identityError ? <Alert type="error" showIcon message={identityError} /> : null}
        </Space>
      </Modal>

      <Modal
        title={`设备配置快照：${snapshotTarget ? truncateHash(snapshotTarget.deviceIdHash) : ""}`}
        open={Boolean(snapshotTarget)}
        onCancel={() => setSnapshotTarget(null)}
        footer={null}
        destroyOnHidden
      >
        <Space direction="vertical" size="middle" style={{ width: "100%" }}>
          <Alert
            type="info"
            showIcon
            message="快照保存设备当前受限 ACL 配置（不含明文凭据）；一键恢复前会自动保存当前状态快照，恢复后回读校验。"
          />
          <div>
            <label htmlFor="device-snapshot-label">快照标签（可选）</label>
            <Input
              id="device-snapshot-label"
              value={snapshotLabel}
              maxLength={128}
              placeholder="例如：变更前基线"
              onChange={(event) => setSnapshotLabel(event.target.value)}
            />
          </div>
          <div>
            <label htmlFor="device-snapshot-reason">快照原因（可选）</label>
            <Input
              id="device-snapshot-reason"
              value={snapshotReason}
              maxLength={512}
              placeholder="例如：变更前手工留档"
              onChange={(event) => setSnapshotReason(event.target.value)}
            />
          </div>
          <Button
            type="primary"
            disabled={!canExecuteEnforcement || captureSnapshotMutation.isPending}
            loading={captureSnapshotMutation.isPending}
            onClick={() => captureSnapshotMutation.mutate()}
          >
            抓取当前配置快照
          </Button>
          <Divider style={{ margin: "8px 0" }} />
          <div>
            <label htmlFor="device-snapshot-restore-reason">恢复原因（可选）</label>
            <Input
              id="device-snapshot-restore-reason"
              value={restoreReason}
              maxLength={512}
              placeholder="例如：回退误配置"
              onChange={(event) => setRestoreReason(event.target.value)}
            />
          </div>
          <Typography.Text strong>配置快照列表</Typography.Text>
          {snapshotsQuery.isPending ? (
            <Typography.Text type="secondary">正在加载配置快照…</Typography.Text>
          ) : snapshots.length === 0 ? (
            <Typography.Text type="secondary">暂无配置快照。</Typography.Text>
          ) : (
            <Space direction="vertical" size="small" style={{ width: "100%" }}>
              {snapshots.map((item) => (
                <Space key={item.snapshotId} wrap>
                  <Typography.Text code title={item.snapshotId}>
                    {item.snapshotId}
                  </Typography.Text>
                  <Tag>{SNAPSHOT_SOURCE_LABELS[item.source] ?? item.source}</Tag>
                  <Typography.Text type="secondary">
                    {item.entryCount} 条 · {formatDateTime(item.capturedAt)}
                  </Typography.Text>
                  <Button
                    size="small"
                    loading={diffSnapshotMutation.isPending}
                    onClick={() => diffSnapshotMutation.mutate(item.snapshotId)}
                  >
                    比对当前
                  </Button>
                  <Button
                    size="small"
                    danger
                    disabled={!canExecuteEnforcement || restoreSnapshotMutation.isPending}
                    loading={restoreSnapshotMutation.isPending}
                    onClick={() => restoreSnapshotMutation.mutate(item.snapshotId)}
                  >
                    一键恢复
                  </Button>
                </Space>
              ))}
            </Space>
          )}
          {snapshotDiff ? (
            <Alert
              type={snapshotDiff.identical ? "success" : "warning"}
              showIcon
              message={
                snapshotDiff.identical
                  ? `与 ${snapshotDiff.against} 比对：无差异`
                  : `与 ${snapshotDiff.against} 比对：新增 ${snapshotDiff.added.length} 项、移除 ${snapshotDiff.removed.length} 项`
              }
              description={
                <Space direction="vertical" size={2}>
                  {snapshotDiff.added.map((entry, index) => (
                    <Typography.Text key={`added-${index}`}>
                      + {entry.action} {entry.value}
                    </Typography.Text>
                  ))}
                  {snapshotDiff.removed.map((entry, index) => (
                    <Typography.Text key={`removed-${index}`}>
                      - {entry.action} {entry.value}
                    </Typography.Text>
                  ))}
                </Space>
              }
            />
          ) : null}
          {snapshotError ? <Alert type="error" showIcon message={snapshotError} /> : null}
        </Space>
      </Modal>

      <Modal
        title="设备指纹库运营"
        open={fingerprintOpen}
        onCancel={() => setFingerprintOpen(false)}
        footer={null}
        width={900}
        destroyOnHidden
      >
        <Space direction="vertical" size="middle" style={{ width: "100%" }}>
          <Alert
            type="info"
            showIcon
            message="从 UA、TLS JA3、DHCP Option 55、SNMP 描述提取被动指纹并匹配设备类型；置信度低于 0.6 自动进入人工复核并影响准确率统计。"
          />
          <Typography.Text strong>准确率统计</Typography.Text>
          {fingerprintAccuracy ? (
            <Space direction="vertical" size={2}>
              <Space wrap size="large">
                <Typography.Text>
                  规则 {fingerprintAccuracy.ruleCount}（启用 {fingerprintAccuracy.enabledRuleCount}）
                </Typography.Text>
                <Typography.Text>待复核 {fingerprintAccuracy.openReviewCount}</Typography.Text>
                <Typography.Text>已确认 {fingerprintAccuracy.confirmedCount}</Typography.Text>
                <Typography.Text>已纠正 {fingerprintAccuracy.correctedCount}</Typography.Text>
                <Typography.Text>已忽略 {fingerprintAccuracy.dismissedCount}</Typography.Text>
                <Typography.Text strong>
                  复核准确率 {(fingerprintAccuracy.accuracy * 100).toFixed(1)}%
                </Typography.Text>
              </Space>
              {fingerprintAccuracy.byDeviceType.map((item) => (
                <Typography.Text key={item.deviceType} type="secondary">
                  {item.deviceType}：准确率 {(item.accuracy * 100).toFixed(1)}%（确认 {item.confirmed} /
                  纠正 {item.corrected} / 待复核 {item.open}）
                </Typography.Text>
              ))}
            </Space>
          ) : fingerprintAccuracyQuery.isPending ? (
            <Typography.Text type="secondary">正在加载准确率统计…</Typography.Text>
          ) : (
            <Typography.Text type="secondary">暂无准确率数据。</Typography.Text>
          )}
          <Divider style={{ margin: "8px 0" }} />
          <Typography.Text strong>{fpEditId ? `编辑指纹规则：${fpEditId}` : "新增指纹规则"}</Typography.Text>
          <Space wrap align="end">
            <div>
              <label htmlFor="fingerprint-name">规则名称</label>
              <Input
                id="fingerprint-name"
                value={fpName}
                maxLength={128}
                placeholder="例如：Windows 10 工作站"
                onChange={(event) => setFpName(event.target.value)}
              />
            </div>
            <div>
              <label htmlFor="fingerprint-signal">信号类型</label>
              <select
                id="fingerprint-signal"
                value={fpSignalType}
                onChange={(event) => setFpSignalType(event.target.value as FingerprintSignalType)}
                style={{ height: 32, padding: "0 8px" }}
              >
                {FINGERPRINT_SIGNAL_OPTIONS.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor="fingerprint-match">匹配模式</label>
              <select
                id="fingerprint-match"
                value={fpMatchType}
                onChange={(event) => setFpMatchType(event.target.value as FingerprintMatchType)}
                style={{ height: 32, padding: "0 8px" }}
              >
                {FINGERPRINT_MATCH_OPTIONS.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </select>
            </div>
          </Space>
          <Space wrap align="end">
            <div>
              <label htmlFor="fingerprint-pattern">匹配模式值</label>
              <Input
                id="fingerprint-pattern"
                value={fpPattern}
                maxLength={256}
                placeholder="例如：Windows NT 10.0"
                onChange={(event) => setFpPattern(event.target.value)}
              />
            </div>
            <div>
              <label htmlFor="fingerprint-device-type">设备类型</label>
              <Input
                id="fingerprint-device-type"
                value={fpDeviceType}
                maxLength={64}
                placeholder="例如：WORKSTATION"
                onChange={(event) => setFpDeviceType(event.target.value)}
              />
            </div>
            <div>
              <label htmlFor="fingerprint-vendor">厂商（可选）</label>
              <Input
                id="fingerprint-vendor"
                value={fpVendor}
                maxLength={64}
                placeholder="例如：Microsoft"
                onChange={(event) => setFpVendor(event.target.value)}
              />
            </div>
            <div>
              <label htmlFor="fingerprint-confidence">置信度</label>
              <Input
                id="fingerprint-confidence"
                value={fpConfidence}
                style={{ width: 90 }}
                onChange={(event) => setFpConfidence(event.target.value)}
              />
            </div>
            <div>
              <label htmlFor="fingerprint-priority">优先级</label>
              <Input
                id="fingerprint-priority"
                value={fpPriority}
                style={{ width: 90 }}
                onChange={(event) => setFpPriority(event.target.value)}
              />
            </div>
            <Button
              type="primary"
              disabled={!canWrite || upsertFingerprintMutation.isPending}
              loading={upsertFingerprintMutation.isPending}
              onClick={submitFingerprintRule}
            >
              {fpEditId ? "更新指纹规则" : "新增指纹规则"}
            </Button>
            {fpEditId ? (
              <Button onClick={resetFingerprintForm} disabled={upsertFingerprintMutation.isPending}>
                取消编辑
              </Button>
            ) : null}
          </Space>
          <Typography.Text strong>指纹规则列表</Typography.Text>
          {fingerprintsQuery.isPending ? (
            <Typography.Text type="secondary">正在加载指纹规则…</Typography.Text>
          ) : fingerprints.length === 0 ? (
            <Typography.Text type="secondary">暂无指纹规则。</Typography.Text>
          ) : (
            <Space direction="vertical" size="small" style={{ width: "100%" }}>
              {fingerprints.map((item) => (
                <Space key={item.fingerprintId} wrap>
                  <Typography.Text code title={item.fingerprintId}>
                    {item.fingerprintId}
                  </Typography.Text>
                  <Tag>{item.signalType}</Tag>
                  <Typography.Text>
                    {item.name} · {item.matchType} {item.pattern} → {item.deviceType}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    置信度 {item.confidence} · 优先级 {item.priority} · v{item.version}
                    {item.enabled ? "" : " · 已停用"}
                  </Typography.Text>
                  <Button
                    size="small"
                    disabled={!canWrite}
                    onClick={() => {
                      setFpEditId(item.fingerprintId);
                      setFpName(item.name);
                      setFpSignalType(item.signalType);
                      setFpMatchType(item.matchType);
                      setFpPattern(item.pattern);
                      setFpDeviceType(item.deviceType);
                      setFpVendor(item.vendor ?? "");
                      setFpConfidence(String(item.confidence));
                      setFpPriority(String(item.priority));
                    }}
                  >
                    编辑
                  </Button>
                </Space>
              ))}
            </Space>
          )}
          <Divider style={{ margin: "8px 0" }} />
          <Space wrap>
            <Typography.Text strong>误识别 / 低置信度复核</Typography.Text>
            <FilterSelect
              ariaLabel="复核状态筛选"
              placeholder="全部状态"
              value={fpReviewStatus || undefined}
              options={FINGERPRINT_REVIEW_STATUS_OPTIONS}
              onChange={(value) => setFpReviewStatus(value ?? "")}
              width={140}
            />
          </Space>
          {fingerprintReviewsQuery.isPending ? (
            <Typography.Text type="secondary">正在加载复核记录…</Typography.Text>
          ) : fingerprintReviews.length === 0 ? (
            <Typography.Text type="secondary">暂无复核记录。</Typography.Text>
          ) : (
            <Space direction="vertical" size="small" style={{ width: "100%" }}>
              {fingerprintReviews.map((item) => (
                <Space key={item.reviewId} direction="vertical" size={2} style={{ width: "100%" }}>
                  <Space wrap>
                    <Typography.Text code title={item.reviewId}>
                      {item.reviewId.slice(0, 8)}…
                    </Typography.Text>
                    <Tag>{FINGERPRINT_REVIEW_STATUS_LABELS[item.status] ?? item.status}</Tag>
                    <Typography.Text>
                      {item.observedType}（置信度 {item.observedConfidence}，信号 {item.signalType || "—"}）
                    </Typography.Text>
                    <Typography.Text type="secondary">
                      设备 {truncateHash(item.deviceIdHash)}
                    </Typography.Text>
                    {item.reviewedType ? (
                      <Typography.Text type="secondary">
                        复核类型 {item.reviewedType}
                      </Typography.Text>
                    ) : null}
                  </Space>
                  {item.status === "OPEN" ? (
                    <Space wrap align="end">
                      <div>
                        <label htmlFor={`fingerprint-review-type-${item.reviewId}`}>纠正设备类型</label>
                        <Input
                          id={`fingerprint-review-type-${item.reviewId}`}
                          value={reviewTypes[item.reviewId] ?? ""}
                          maxLength={64}
                          placeholder="例如：LAPTOP"
                          onChange={(event) =>
                            setReviewTypes((previous) => ({
                              ...previous,
                              [item.reviewId]: event.target.value,
                            }))
                          }
                        />
                      </div>
                      <div>
                        <label htmlFor={`fingerprint-review-note-${item.reviewId}`}>复核备注</label>
                        <Input
                          id={`fingerprint-review-note-${item.reviewId}`}
                          value={reviewNotes[item.reviewId] ?? ""}
                          maxLength={512}
                          placeholder="例如：人工复核为笔记本"
                          onChange={(event) =>
                            setReviewNotes((previous) => ({
                              ...previous,
                              [item.reviewId]: event.target.value,
                            }))
                          }
                        />
                      </div>
                      <Button
                        size="small"
                        disabled={!canWrite || resolveReviewMutation.isPending}
                        onClick={() => submitReviewResolution(item.reviewId, "CONFIRMED")}
                      >
                        确认
                      </Button>
                      <Button
                        size="small"
                        disabled={!canWrite || resolveReviewMutation.isPending}
                        onClick={() => submitReviewResolution(item.reviewId, "CORRECTED")}
                      >
                        纠正
                      </Button>
                      <Button
                        size="small"
                        disabled={!canWrite || resolveReviewMutation.isPending}
                        onClick={() => submitReviewResolution(item.reviewId, "DISMISSED")}
                      >
                        忽略
                      </Button>
                    </Space>
                  ) : null}
                </Space>
              ))}
            </Space>
          )}
          {fpError ? <Alert type="error" showIcon message={fpError} /> : null}
        </Space>
      </Modal>
      </Space>
    </AntdApp>
  );
}
