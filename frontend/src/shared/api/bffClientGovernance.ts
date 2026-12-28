import { tr } from "../portal/text";
import type { components as AuditComponents } from "../../api/generated/audit";
import type { components as ListComponents } from "../../api/generated/lists";
import type { ListRecord, ListEntry, ListImportReport, ListUnblockResult, ListRevokeResult, ListRotateDekResult, ListReclaimResult, PolicyRecord, PolicyPage, PolicyVersion, PolicyDiff, FederationAggregate, AutonomyStatus, AutonomyReport, AutonomyConflictItem, ComplianceReportPage, RegionComparison, ReportExportResult, ReportSubscription, ReportSubscriptionListResult, ReportSubscriptionRun, ReportSubscriptionRunListResult, PortalRequestContext, MutationOutcome, AuditEvent, AuditListResult, AuditChainSegment, AuditChainVerification, AuditArchiveItem, AuditArchiveList, AuditArchiveRunResult, AuditArchiveVerifyResult, AuditDeletionProofRecord, RegionAuditAnchorStatus, AuditArchiveDeleteResult, AuditExportRequest, AuditExportResult, AuditArchiveScope, BackendAuditRecord, BackendAuditPage, BackendAuditVerification, ListAuditEventsParams, VerifyAuditChainParams, DeleteExpiredAuditArchivesParams, ExportAuditRecordsParams, RolloutMode, RuleValidationResponse, RuleRelease, RuleReleaseApproval, RuleDesiredState, RuleReleaseDiff, RuleImpactReport, RuleImpactSample, RuleContext, ExtractRuleSamplesParams, RuleSampleExtractResult, ListListsParams, ListEntriesParams, CreateListParams, ImportListEntriesParams, UnblockListEntryParams, RevokeListEntriesParams, RotateListDekParams, ExportListEntriesParams, QueryRegionFederationParams, FederationDevicePage, QueryRegionFederationDevicesParams, RegionAutonomyParams, ListPoliciesParams, CreatePolicyParams, UpdatePolicyParams, AddPolicyBindingParams, ListPolicyVersionsParams, RollbackPolicyParams, ReportQueryParams, RegionComparisonParams, ExportReportParams, ListReportSubscriptionsParams, CreateReportSubscriptionParams, UpdateReportSubscriptionParams, RunReportSubscriptionParams, ListReportSubscriptionRunsParams } from "./bffClientTypes";
import { fetchPage, requestJsonDetailed, requestJson, requestText, subscriptionBody } from "./bffClientCore";

const NEGATIVE_DECISIONS = new Set(["DENY", "FAIL", "OUT_OF_SYNC", "PENDING_APPROVAL"]);

function mapAuditRecord(record: BackendAuditRecord): AuditEvent {
  const stateChange =
    record.beforeState && record.afterState
      ? `${record.beforeState} → ${record.afterState}`
      : null;
  const changed = Array.isArray(record.changedFields) && record.changedFields.length > 0
    ? tr("变更字段：__p0__", { p0: record.changedFields.join("、") })
    : null;
  const session = record.sessionId ? tr("会话：__p0__", { p0: record.sessionId }) : null;
  return {
    eventId: record.id,
    occurredAt: record.at,
    actor: record.actor,
    action: record.action,
    resource: record.resource ?? "—",
    outcome: NEGATIVE_DECISIONS.has(record.decision) ? "FAILURE" : "SUCCESS",
    decision: record.decision,
    chainSequence: record.seqNo,
    chainScope: record.chainScope,
    hash: record.hash,
    detail: [record.reason, stateChange, changed, session].filter(Boolean).join(" · ") || "—",
  };
}

export async function listAuditEvents(params: ListAuditEventsParams): Promise<AuditListResult> {
  const {
    tenantId,
    regionId,
    role,
    from,
    to,
    actor,
    action,
    resource,
    decision,
    keyword,
    traceId,
    deviceIdHash,
    page = 1,
    pageSize = 20,
  } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  if (from) {
    query.set("from", `${from}T00:00:00Z`);
  }
  if (to) {
    query.set("to", `${to}T23:59:59Z`);
  }
  if (actor?.trim()) {
    query.set("actor", actor.trim());
  }
  if (action) {
    query.set("action", action);
  }
  if (resource?.trim()) {
    query.set("resource", resource.trim());
  }
  if (decision?.trim()) {
    query.set("decision", decision.trim());
  }
  if (keyword?.trim()) {
    query.set("keyword", keyword.trim());
  }
  if (traceId?.trim()) {
    query.set("traceId", traceId.trim());
  }
  if (deviceIdHash?.trim()) {
    query.set("deviceIdHash", deviceIdHash.trim());
  }
  const body = await requestJson<BackendAuditPage>("/api/v1/audit", query, {
    tenantId,
    regionId,
    role,
  });
  return {
    items: body.records.map(mapAuditRecord),
    page: body.page ?? page,
    pageSize: body.pageSize ?? pageSize,
    total: body.total ?? body.records.length,
    partial: false,
    failedRegions: [],
  };
}

export async function verifyAuditChain(
  params: VerifyAuditChainParams,
): Promise<AuditChainVerification> {
  const { tenantId, regionId, role } = params;
  const body = await requestJson<BackendAuditVerification>(
    "/api/v1/audit:verify",
    undefined,
    { tenantId, regionId, role },
  );
  const chainScope = `region:${regionId}`;
  const hasSource = body.chains.some((item) => Boolean(item.source));
  const regionChain = body.chains.find((item) =>
    hasSource
      ? item.source === "data-plane" && item.chainScope === chainScope
      : item.chainScope === chainScope,
  );
  const controlChain = body.chains.find(
    (item) => item.source === "control-plane" && item.chainScope === chainScope,
  );
  const checkedAt = new Date().toISOString();
  const segment = (
    item: (typeof body.chains)[number] | undefined,
  ): AuditChainSegment => ({
    valid: item ? item.valid : true,
    recordCount: item?.length ?? 0,
    rootHash: item?.rootHash ?? null,
    problems: item?.problems ?? [],
  });
  const region = segment(regionChain);
  const controlPlane = segment(controlChain);
  const recordCount = region.recordCount;
  const problems = [...controlPlane.problems, ...region.problems];
  const valid = body.valid && body.chains.every((item) => item.valid);
  return {
    valid,
    chainScope: regionChain?.chainScope ?? controlChain?.chainScope ?? chainScope,
    fromSequence: recordCount > 0 ? 1 : 0,
    toSequence: recordCount,
    recordCount,
    rootHash: region.rootHash,
    checkedAt,
    failureReason: valid ? null : problems.join("; ") || tr("审计链校验未通过"),
    controlPlane,
    region,
  };
}

export async function listAuditArchives(context: AuditArchiveScope): Promise<AuditArchiveList> {
  const body = await requestJson<AuditComponents["schemas"]["AuditArchiveListResponse"]>(
    "/api/v1/audit:archives",
    undefined,
    context,
  );
  return { items: (body.items ?? []) as unknown as AuditArchiveItem[] };
}

export async function runAuditArchive(
  context: AuditArchiveScope,
): Promise<MutationOutcome<AuditArchiveRunResult>> {
  const outcome = await requestJsonDetailed<AuditArchiveRunResult>(
    "/api/v1/audit:archives:run",
    undefined,
    context,
    { method: "POST" },
  );
  return { data: outcome.data, replayed: outcome.replayed };
}

export async function verifyAuditArchives(
  context: AuditArchiveScope,
): Promise<AuditArchiveVerifyResult> {
  const body = await requestJson<AuditArchiveVerifyResult>(
    "/api/v1/audit:archives:verify",
    undefined,
    context,
  );
  return {
    ...body,
    archives: body.archives ?? [],
    anchors: body.anchors ?? [],
    deletionProofs: body.deletionProofs ?? [],
    problems: body.problems ?? [],
  };
}

export async function deleteExpiredAuditArchives(
  params: DeleteExpiredAuditArchivesParams,
): Promise<MutationOutcome<AuditArchiveDeleteResult>> {
  const { tenantId, regionId, role, approvalId, purpose } = params;
  const outcome = await requestJsonDetailed<AuditArchiveDeleteResult>(
    "/api/v1/audit:archives:delete",
    undefined,
    { tenantId, regionId, role },
    {
      method: "POST",
      body: { approvalId: approvalId.trim(), purpose: purpose.trim() },
    },
  );
  return { data: outcome.data, replayed: outcome.replayed };
}

export async function listAuditDeletionProofs(
  context: AuditArchiveScope,
): Promise<{ items: AuditDeletionProofRecord[] }> {
  const body = await requestJson<{
    items?: AuditDeletionProofRecord[];
  }>("/api/v1/audit:deletion-proofs", undefined, context);
  return { items: body.items ?? [] };
}

export async function getRegionAuditAnchors(
  context: AuditArchiveScope,
): Promise<RegionAuditAnchorStatus> {
  const body = await requestJson<RegionAuditAnchorStatus>(
    "/api/v1/audit:region-anchors",
    undefined,
    context,
  );
  return {
    ...body,
    anchors: body.anchors ?? [],
    problems: body.problems ?? [],
  };
}

export async function exportAuditRecords(
  params: ExportAuditRecordsParams,
): Promise<MutationOutcome<AuditExportResult>> {
  const {
    tenantId,
    regionId,
    role,
    approvalId,
    purpose,
    from,
    to,
    actor,
    action,
    resource,
    decision,
    keyword,
  } = params;
  const body: AuditExportRequest = {
    approvalId: approvalId.trim(),
    purpose: purpose.trim(),
    from: from ? `${from}T00:00:00Z` : null,
    to: to ? `${to}T23:59:59Z` : null,
    actor: actor?.trim() || null,
    action: action || null,
    resource: resource?.trim() || null,
    decision: decision?.trim() || null,
    keyword: keyword?.trim() || null,
  };
  const outcome = await requestJsonDetailed<AuditExportResult>(
    "/api/v1/audit:export",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body },
  );
  return { data: outcome.data, replayed: outcome.replayed };
}

export function isRuleValidationResponse(value: unknown): value is RuleValidationResponse {
  return (
    typeof value === "object" &&
    value !== null &&
    "valid" in value &&
    "errors" in value &&
    Array.isArray((value as { errors?: unknown }).errors)
  );
}

export async function listRuleReleases(params: RuleContext): Promise<RuleRelease[]> {
  return requestJson<RuleRelease[]>("/api/v1/rules:releases", undefined, params);
}

export async function getRuleDesiredState(params: RuleContext): Promise<RuleDesiredState> {
  return requestJson<RuleDesiredState>("/api/v1/rules:desired-state", undefined, params);
}

export async function getRuleDiff(params: RuleContext): Promise<RuleReleaseDiff[]> {
  return requestJson<RuleReleaseDiff[]>("/api/v1/rules:diff", undefined, params);
}

export async function validateRule(
  params: RuleContext & { rule: unknown },
): Promise<RuleValidationResponse> {
  const { rule, ...context } = params;
  return requestJson<RuleValidationResponse>("/api/v1/rules:validate", undefined, context, {
    method: "POST",
    body: rule,
    acceptStatuses: [422],
  });
}

export async function extractRuleSamples(
  params: ExtractRuleSamplesParams,
): Promise<RuleSampleExtractResult> {
  const { tenantId, regionId, role, ruleId, verdict, limit, idempotencyKey } = params;
  const body: Record<string, unknown> = { ruleId: ruleId.trim() };
  if (verdict) body.verdict = verdict;
  if (typeof limit === "number" && Number.isFinite(limit)) body.limit = limit;
  return requestJson<RuleSampleExtractResult>(
    "/api/v1/rule-samples:extract",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function impactRule(
  params: RuleContext & {
    rule: unknown;
    samples: RuleImpactSample[];
    totalDevices?: number;
  },
): Promise<RuleImpactReport | RuleValidationResponse> {
  const { rule, samples, totalDevices, ...context } = params;
  const body: Record<string, unknown> = { rule, samples };
  if (typeof totalDevices === "number" && Number.isFinite(totalDevices)) {
    body.totalDevices = totalDevices;
  }
  return requestJson<RuleImpactReport | RuleValidationResponse>(
    "/api/v1/rules:impact",
    undefined,
    context,
    { method: "POST", body, acceptStatuses: [422] },
  );
}

export async function releaseRule(
  params: RuleContext & {
    rule: unknown;
    approvalId?: string;
    rolloutMode?: RolloutMode;
    canaryPercent?: number;
    effectiveFrom?: string;
    effectiveUntil?: string;
  },
): Promise<RuleRelease | RuleValidationResponse> {
  const {
    rule,
    approvalId,
    rolloutMode,
    canaryPercent,
    effectiveFrom,
    effectiveUntil,
    ...context
  } = params;
  const body: Record<string, unknown> = { rule };
  if (approvalId?.trim()) {
    body.approvalId = approvalId.trim();
  }
  if (rolloutMode) {
    body.rolloutMode = rolloutMode;
  }
  if (typeof canaryPercent === "number" && Number.isFinite(canaryPercent)) {
    body.canaryPercent = canaryPercent;
  }
  if (effectiveFrom?.trim()) {
    body.effectiveFrom = effectiveFrom.trim();
  }
  if (effectiveUntil?.trim()) {
    body.effectiveUntil = effectiveUntil.trim();
  }
  return requestJson<RuleRelease | RuleValidationResponse>(
    "/api/v1/rules:release",
    undefined,
    context,
    { method: "POST", body, acceptStatuses: [422] },
  );
}

export async function approveRule(
  params: RuleContext & { releaseId: string; comment?: string },
): Promise<RuleRelease | RuleValidationResponse> {
  const { releaseId, comment, ...context } = params;
  const body: Record<string, unknown> = { releaseId };
  if (comment?.trim()) {
    body.comment = comment.trim();
  }
  return requestJson<RuleRelease | RuleValidationResponse>(
    "/api/v1/rules:approve",
    undefined,
    context,
    { method: "POST", body, acceptStatuses: [422] },
  );
}

export async function listRuleReleaseApprovals(
  params: RuleContext & { releaseId: string },
): Promise<RuleReleaseApproval[]> {
  const { releaseId, ...context } = params;
  return requestJson<RuleReleaseApproval[]>(
    `/api/v1/rules:releases/${encodeURIComponent(releaseId)}/approvals`,
    undefined,
    context,
  );
}

export async function ackRule(
  params: RuleContext & {
    ruleId: string;
    desiredVersion: number;
    actualVersion: number;
    outcome: string;
  },
): Promise<RuleRelease | RuleValidationResponse> {
  const { ruleId, desiredVersion, actualVersion, outcome, ...context } = params;
  return requestJson<RuleRelease | RuleValidationResponse>("/api/v1/rules:ack", undefined, context, {
    method: "POST",
    body: { ruleId, desiredVersion, actualVersion, outcome },
    acceptStatuses: [422],
  });
}

export async function disableRule(
  params: RuleContext & { ruleId: string },
): Promise<RuleRelease | RuleValidationResponse> {
  const { ruleId, ...context } = params;
  return requestJson<RuleRelease | RuleValidationResponse>(
    "/api/v1/rules:disable",
    undefined,
    context,
    { method: "POST", body: { ruleId }, acceptStatuses: [422] },
  );
}

export async function rollbackRule(
  params: RuleContext & { ruleId: string; targetVersion?: number },
): Promise<RuleRelease | RuleValidationResponse> {
  const { ruleId, targetVersion, ...context } = params;
  const body: Record<string, unknown> = { ruleId };
  if (typeof targetVersion === "number" && Number.isFinite(targetVersion)) {
    body.targetVersion = targetVersion;
  }
  return requestJson<RuleRelease | RuleValidationResponse>(
    "/api/v1/rules:rollback",
    undefined,
    context,
    { method: "POST", body, acceptStatuses: [422] },
  );
}

export async function listLists(
  params: ListListsParams,
): Promise<ListComponents["schemas"]["ListPage"]> {
  const { tenantId, regionId, role, state, name, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  if (state) {
    query.set("state", state);
  }
  if (name?.trim()) {
    query.set("name", name.trim());
  }
  return fetchPage<ListRecord>("/api/v1/lists", query, { tenantId, regionId, role });
}

export async function listListEntries(
  params: ListEntriesParams,
): Promise<ListComponents["schemas"]["EntryPage"]> {
  const { tenantId, regionId, role, listId, state, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  if (state) {
    query.set("state", state);
  }
  return fetchPage<ListEntry>(
    `/api/v1/lists/${encodeURIComponent(listId)}/entries`,
    query,
    { tenantId, regionId, role },
  );
}

export async function createList(params: CreateListParams): Promise<MutationOutcome<ListRecord>> {
  const {
    tenantId,
    regionId,
    role,
    idempotencyKey,
    name,
    matchType,
    targetRegions,
    source,
    description,
    effectiveFrom,
    effectiveUntil,
    expireAt,
  } = params;
  const body: Record<string, unknown> = { name: name.trim(), matchType };
  if (targetRegions?.length) {
    body.targetRegions = targetRegions;
  }
  if (source?.trim()) {
    body.source = source.trim();
  }
  if (description?.trim()) {
    body.description = description.trim();
  }
  if (effectiveFrom?.trim()) {
    body.effectiveFrom = effectiveFrom.trim();
  }
  if (effectiveUntil?.trim()) {
    body.effectiveUntil = effectiveUntil.trim();
  }
  if (expireAt?.trim()) {
    body.expireAt = expireAt.trim();
  }
  return requestJsonDetailed<ListRecord>("/api/v1/lists", undefined, {
    tenantId,
    regionId,
    role,
  }, { method: "POST", body, idempotencyKey });
}

export async function importListEntries(
  params: ImportListEntriesParams,
): Promise<MutationOutcome<ListImportReport>> {
  const { tenantId, regionId, role, listId, format, mode, content, idempotencyKey } = params;
  return requestJsonDetailed<ListImportReport>(
    `/api/v1/lists/${encodeURIComponent(listId)}/entries:import`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: { format, mode, content }, idempotencyKey },
  );
}

export async function unblockListEntry(
  params: UnblockListEntryParams,
): Promise<MutationOutcome<ListUnblockResult>> {
  const { tenantId, regionId, role, listId, entryId, value, reason, idempotencyKey } = params;
  const body: Record<string, unknown> = { reason: reason.trim() };
  if (entryId?.trim()) {
    body.entryId = entryId.trim();
  }
  if (value?.trim()) {
    body.value = value.trim();
  }
  return requestJsonDetailed<ListUnblockResult>(
    `/api/v1/lists/${encodeURIComponent(listId)}/entries:unblock`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function revokeListEntries(
  params: RevokeListEntriesParams,
): Promise<MutationOutcome<ListRevokeResult>> {
  const { tenantId, regionId, role, listId, all, entryIds, reason, idempotencyKey } = params;
  const body: Record<string, unknown> = { reason: reason.trim() };
  if (all) {
    body.all = true;
  } else if (entryIds?.length) {
    body.entryIds = entryIds;
  }
  return requestJsonDetailed<ListRevokeResult>(
    `/api/v1/lists/${encodeURIComponent(listId)}/entries:revoke`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function exportListEntries(params: ExportListEntriesParams): Promise<string> {
  const { tenantId, regionId, role, listId, state } = params;
  const query = new URLSearchParams();
  if (state) {
    query.set("state", state);
  }
  return requestText(
    `/api/v1/lists/${encodeURIComponent(listId)}/export`,
    query.toString() ? query : undefined,
    { tenantId, regionId, role },
  );
}

export async function rotateListDek(
  params: RotateListDekParams,
): Promise<MutationOutcome<ListRotateDekResult>> {
  const { tenantId, regionId, role, listId, idempotencyKey } = params;
  return requestJsonDetailed<ListRotateDekResult>(
    `/api/v1/lists/${encodeURIComponent(listId)}/dek:rotate`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function reclaimLists(
  params: PortalRequestContext & { idempotencyKey?: string },
): Promise<MutationOutcome<ListReclaimResult>> {
  const { tenantId, regionId, role, idempotencyKey } = params;
  return requestJsonDetailed<ListReclaimResult>(
    "/api/v1/lists:reclaim",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function queryRegionFederationDevices(
  params: QueryRegionFederationDevicesParams,
): Promise<FederationDevicePage> {
  const {
    tenantId,
    regionId,
    role,
    targetRegionId,
    verdict,
    riskLevel,
    ruleId,
    deviceGroup,
    startTime,
    endTime,
    cursor,
    pageSize,
    fields,
    idempotencyKey,
  } = params;
  const body: Record<string, unknown> = {};
  if (verdict) {
    body.verdict = verdict;
  }
  if (riskLevel) {
    body.riskLevel = riskLevel;
  }
  if (ruleId?.trim()) {
    body.ruleId = ruleId.trim();
  }
  if (deviceGroup?.trim()) {
    body.deviceGroup = deviceGroup.trim();
  }
  if (startTime?.trim()) {
    body.startTime = startTime.trim();
  }
  if (endTime?.trim()) {
    body.endTime = endTime.trim();
  }
  if (cursor?.trim()) {
    body.cursor = cursor.trim();
  }
  if (pageSize) {
    body.pageSize = pageSize;
  }
  if (fields && fields.length > 0) {
    body.fields = fields;
  }
  const outcome = await requestJsonDetailed<FederationDevicePage>(
    `/api/v1/regions/${encodeURIComponent(targetRegionId)}/devices`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
  return outcome.data;
}

export async function queryRegionFederation(
  params: QueryRegionFederationParams,
): Promise<FederationAggregate> {
  const {
    tenantId,
    regionId,
    role,
    targetRegionId,
    verdict,
    riskLevel,
    ruleId,
    startTime,
    endTime,
    idempotencyKey,
  } = params;
  const body: Record<string, unknown> = {};
  if (verdict) {
    body.verdict = verdict;
  }
  if (riskLevel) {
    body.riskLevel = riskLevel;
  }
  if (ruleId?.trim()) {
    body.ruleId = ruleId.trim();
  }
  if (startTime?.trim()) {
    body.startTime = startTime.trim();
  }
  if (endTime?.trim()) {
    body.endTime = endTime.trim();
  }
  const outcome = await requestJsonDetailed<FederationAggregate>(
    `/api/v1/regions/${encodeURIComponent(targetRegionId)}/query`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
  return outcome.data;
}

export async function getAutonomyStatus(
  params: RegionAutonomyParams,
): Promise<AutonomyStatus> {
  const { tenantId, regionId, role } = params;
  return requestJson<AutonomyStatus>(
    `/api/v1/regions/${encodeURIComponent(regionId)}/autonomy/status`,
    undefined,
    { tenantId, regionId, role },
  );
}

export async function reconcileAutonomy(
  params: RegionAutonomyParams & { idempotencyKey?: string },
): Promise<MutationOutcome<AutonomyReport>> {
  const { tenantId, regionId, role, idempotencyKey } = params;
  return requestJsonDetailed<AutonomyReport>(
    `/api/v1/regions/${encodeURIComponent(regionId)}/autonomy/reconcile`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function confirmAutonomyConflict(
  params: RegionAutonomyParams & { ruleId: string; idempotencyKey?: string },
): Promise<MutationOutcome<AutonomyConflictItem>> {
  const { tenantId, regionId, role, ruleId, idempotencyKey } = params;
  return requestJsonDetailed<AutonomyConflictItem>(
    `/api/v1/regions/${encodeURIComponent(regionId)}/autonomy/conflicts/${encodeURIComponent(ruleId)}:confirm`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function exportAutonomyDiff(params: RegionAutonomyParams): Promise<string> {
  const { tenantId, regionId, role } = params;
  return requestText(
    `/api/v1/regions/${encodeURIComponent(regionId)}/autonomy/diff`,
    undefined,
    { tenantId, regionId, role },
  );
}

export async function listPolicies(params: ListPoliciesParams): Promise<PolicyPage> {
  const { tenantId, regionId, role, page = 1, pageSize = 20, status } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (status) {
    query.set("status", status);
  }
  return fetchPage<PolicyRecord>("/api/v1/policies", query, { tenantId, regionId, role });
}

export async function createPolicy(
  params: CreatePolicyParams,
): Promise<MutationOutcome<PolicyRecord>> {
  const { tenantId, regionId, role, idempotencyKey, bindings, ...fields } = params;
  const body: Record<string, unknown> = {
    name: fields.name.trim(),
    priority: fields.priority,
    actionType: fields.actionType,
    status: fields.status ?? "ACTIVE",
  };
  if (fields.description?.trim()) body.description = fields.description.trim();
  if (fields.actionTarget?.trim()) body.actionTarget = fields.actionTarget.trim();
  if (fields.requireApproval !== undefined) body.requireApproval = fields.requireApproval;
  if (fields.matchRuleIds?.length) body.matchRuleIds = fields.matchRuleIds;
  if (fields.matchRiskLevels?.length) body.matchRiskLevels = fields.matchRiskLevels;
  if (fields.rolloutMode) body.rolloutMode = fields.rolloutMode;
  if (fields.canaryPercent !== undefined && fields.canaryPercent !== null) {
    body.canaryPercent = fields.canaryPercent;
  }
  if (bindings?.length) body.bindings = bindings;
  return requestJsonDetailed<PolicyRecord>(
    "/api/v1/policies",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function updatePolicy(
  params: UpdatePolicyParams,
): Promise<MutationOutcome<PolicyRecord>> {
  const { tenantId, regionId, role, policyId, idempotencyKey, ...fields } = params;
  const body: Record<string, unknown> = {
    name: fields.name.trim(),
    priority: fields.priority,
    actionType: fields.actionType,
    status: fields.status ?? "ACTIVE",
  };
  if (fields.description !== undefined) body.description = fields.description.trim();
  if (fields.actionTarget !== undefined) body.actionTarget = fields.actionTarget.trim();
  if (fields.requireApproval !== undefined) body.requireApproval = fields.requireApproval;
  body.matchRuleIds = fields.matchRuleIds ?? [];
  body.matchRiskLevels = fields.matchRiskLevels ?? [];
  if (fields.rolloutMode) body.rolloutMode = fields.rolloutMode;
  if (fields.canaryPercent !== undefined) body.canaryPercent = fields.canaryPercent;
  return requestJsonDetailed<PolicyRecord>(
    `/api/v1/policies/${encodeURIComponent(policyId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "PUT", body, idempotencyKey },
  );
}

export async function addPolicyBinding(
  params: AddPolicyBindingParams,
): Promise<MutationOutcome<PolicyRecord>> {
  const { tenantId, regionId, role, policyId, deviceGroup, effectiveFrom, effectiveUntil, idempotencyKey } =
    params;
  const body: Record<string, unknown> = { regionId };
  if (deviceGroup?.trim()) body.deviceGroup = deviceGroup.trim();
  if (effectiveFrom?.trim()) body.effectiveFrom = effectiveFrom.trim();
  if (effectiveUntil?.trim()) body.effectiveUntil = effectiveUntil.trim();
  return requestJsonDetailed<PolicyRecord>(
    `/api/v1/policies/${encodeURIComponent(policyId)}/bindings`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listPolicyVersions(
  params: ListPolicyVersionsParams,
): Promise<PolicyVersion[]> {
  const { tenantId, regionId, role, policyId } = params;
  return requestJson<PolicyVersion[]>(
    `/api/v1/policies/${encodeURIComponent(policyId)}/versions`,
    undefined,
    { tenantId, regionId, role },
  );
}

export async function rollbackPolicy(
  params: RollbackPolicyParams,
): Promise<MutationOutcome<PolicyRecord>> {
  const { tenantId, regionId, role, policyId, version, note, idempotencyKey } = params;
  const body: Record<string, unknown> = { version };
  if (note?.trim()) body.note = note.trim();
  return requestJsonDetailed<PolicyRecord>(
    `/api/v1/policies/${encodeURIComponent(policyId)}/rollback`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function getPolicyDiff(params: PortalRequestContext): Promise<PolicyDiff[]> {
  const { tenantId, regionId, role } = params;
  return requestJson<PolicyDiff[]>("/api/v1/policies:diff", undefined, {
    tenantId,
    regionId,
    role,
  });
}

export async function getComplianceReport(
  params: ReportQueryParams,
): Promise<ComplianceReportPage> {
  const { tenantId, regionId, role, from, to, timezone, ruleId, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  if (from?.trim()) {
    query.set("from", from.trim());
  }
  if (to?.trim()) {
    query.set("to", to.trim());
  }
  if (timezone?.trim()) {
    query.set("timezone", timezone.trim());
  }
  if (ruleId?.trim()) {
    query.set("ruleId", ruleId.trim());
  }
  return requestJson<ComplianceReportPage>("/api/v1/reports/compliance", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function getRegionReportComparison(
  params: RegionComparisonParams,
): Promise<RegionComparison> {
  const { tenantId, regionId, role, from, to, timezone } = params;
  const query = new URLSearchParams();
  if (from?.trim()) {
    query.set("from", from.trim());
  }
  if (to?.trim()) {
    query.set("to", to.trim());
  }
  if (timezone?.trim()) {
    query.set("timezone", timezone.trim());
  }
  return requestJson<RegionComparison>("/api/v1/reports/regions", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function exportReport(
  params: ExportReportParams,
): Promise<MutationOutcome<ReportExportResult>> {
  const { tenantId, regionId, role, approvalId, purpose, from, to, timezone, ruleId, idempotencyKey } =
    params;
  const body: Record<string, unknown> = {
    approvalId: approvalId.trim(),
    purpose: purpose.trim(),
  };
  if (from?.trim()) {
    body.from = from.trim();
  }
  if (to?.trim()) {
    body.to = to.trim();
  }
  if (timezone?.trim()) {
    body.timezone = timezone.trim();
  }
  if (ruleId?.trim()) {
    body.ruleId = ruleId.trim();
  }
  return requestJsonDetailed<ReportExportResult>(
    "/api/v1/reports/export",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listReportSubscriptions(
  params: ListReportSubscriptionsParams,
): Promise<ReportSubscriptionListResult> {
  const { tenantId, regionId, role, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  return requestJson<ReportSubscriptionListResult>(
    "/api/v1/reports/subscriptions",
    query,
    { tenantId, regionId, role },
  );
}

export async function createReportSubscription(
  params: CreateReportSubscriptionParams,
): Promise<MutationOutcome<ReportSubscription>> {
  const { tenantId, regionId, role, subscription, idempotencyKey } = params;
  return requestJsonDetailed<ReportSubscription>(
    "/api/v1/reports/subscriptions",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: subscriptionBody(subscription), idempotencyKey },
  );
}

export async function updateReportSubscription(
  params: UpdateReportSubscriptionParams,
): Promise<MutationOutcome<ReportSubscription>> {
  const { tenantId, regionId, role, subscriptionId, subscription, idempotencyKey } = params;
  return requestJsonDetailed<ReportSubscription>(
    `/api/v1/reports/subscriptions/${encodeURIComponent(subscriptionId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "PUT", body: subscriptionBody(subscription), idempotencyKey },
  );
}

export async function runReportSubscription(
  params: RunReportSubscriptionParams,
): Promise<MutationOutcome<ReportSubscriptionRun>> {
  const { tenantId, regionId, role, subscriptionId, idempotencyKey } = params;
  return requestJsonDetailed<ReportSubscriptionRun>(
    `/api/v1/reports/subscriptions/${encodeURIComponent(subscriptionId)}:run`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function listReportSubscriptionRuns(
  params: ListReportSubscriptionRunsParams,
): Promise<ReportSubscriptionRunListResult> {
  const { tenantId, regionId, role, subscriptionId, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  return requestJson<ReportSubscriptionRunListResult>(
    `/api/v1/reports/subscriptions/${encodeURIComponent(subscriptionId)}/runs`,
    query,
    { tenantId, regionId, role },
  );
}
