import type { Action, ActionListResult, Alert, AlertListResult, AlertMaintenanceWindow, AlertMaintenanceWindowPage, AlertSuppressionRule, AlertSuppressionRulePage, ComplianceResult, ComplianceResultListResult, FalsePositiveReview, RuleSample, ImprovementItem, FalsePositiveMarkResponse, DeviceSummary, DeviceListResult, DeviceIdentityBindingList, IdentityConflict, IdentityConflictList, IPPool, IPPoolList, DeviceMergeOperation, DeviceMergeHistoryPage, DeviceConfigSnapshot, DeviceConfigSnapshotList, DeviceConfigSnapshotDiff, DeviceConfigSnapshotRestoreResult, FingerprintRule, FingerprintRuleList, FingerprintReview, FingerprintReviewList, FingerprintAccuracy, PortalRequestContext, BffPage, MutationOutcome, ListDevicesParams, ListIdentityConflictsParams, ResolveIdentityConflictParams, CreateIPPoolParams, MergeDeviceParams, SplitDeviceParams, CaptureDeviceConfigSnapshotParams, DiffDeviceConfigSnapshotParams, RestoreDeviceConfigSnapshotParams, UpsertFingerprintParams, ListFingerprintReviewsParams, ResolveFingerprintReviewParams, ListComplianceResultsParams, MarkFalsePositiveParams, ListFalsePositivesParams, ListFalsePositiveSamplesParams, ListImprovementItemsParams, ListActionsParams, ApproveActionParams, ListAlertsParams, GetAlertParams, TransitionAlertParams, CreateAlertMaintenanceWindowParams, DeleteAlertMaintenanceWindowParams, CreateAlertSuppressionRuleParams, DeleteAlertSuppressionRuleParams, SensitiveRevealResult, RevealDeviceSensitiveParams } from "./bffClientTypes";
import { fetchPage, requestJsonDetailed, requestJson } from "./bffClientCore";

export async function listDevices(params: ListDevicesParams): Promise<DeviceListResult> {
  const { tenantId, regionId, role, status, keyword, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    regionId,
    page: String(page),
    pageSize: String(pageSize),
  });
  if (status) {
    query.set("status", status);
  }
  if (keyword?.trim()) {
    query.set("keyword", keyword.trim());
  }
  return fetchPage<DeviceSummary>("/api/v1/devices", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function listDeviceIdentities(
  params: PortalRequestContext & { deviceIdHash: string },
): Promise<DeviceIdentityBindingList> {
  const { tenantId, regionId, role, deviceIdHash } = params;
  return requestJson<DeviceIdentityBindingList>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/identities`,
    undefined,
    { tenantId, regionId, role },
  );
}

export async function listIdentityConflicts(
  params: ListIdentityConflictsParams,
): Promise<IdentityConflictList> {
  const { tenantId, regionId, role, status } = params;
  const query = status ? new URLSearchParams({ status }) : undefined;
  return requestJson<IdentityConflictList>("/api/v1/identity-conflicts", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function resolveIdentityConflict(
  params: ResolveIdentityConflictParams,
): Promise<MutationOutcome<IdentityConflict>> {
  const { tenantId, regionId, role, conflictId, decision, note, idempotencyKey } = params;
  const body: Record<string, unknown> = { decision };
  if (note?.trim()) body.note = note.trim();
  return requestJsonDetailed<IdentityConflict>(
    `/api/v1/identity-conflicts/${encodeURIComponent(conflictId)}/resolve`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listIPPools(context: PortalRequestContext): Promise<IPPoolList> {
  const { tenantId, regionId, role } = context;
  return requestJson<IPPoolList>("/api/v1/ip-pools", undefined, {
    tenantId,
    regionId,
    role,
  });
}

export async function createIPPool(
  params: CreateIPPoolParams,
): Promise<MutationOutcome<IPPool>> {
  const { tenantId, regionId, role, pool, idempotencyKey } = params;
  const body: Record<string, unknown> = {
    name: pool.name.trim(),
    cidr: pool.cidr.trim(),
  };
  if (pool.vlan?.trim()) body.vlan = pool.vlan.trim();
  if (pool.description?.trim()) body.description = pool.description.trim();
  return requestJsonDetailed<IPPool>(
    "/api/v1/ip-pools",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listDeviceMerges(
  params: PortalRequestContext & { targetDeviceIdHash: string },
): Promise<DeviceMergeHistoryPage> {
  const { tenantId, regionId, role, targetDeviceIdHash } = params;
  return requestJson<DeviceMergeHistoryPage>(
    `/api/v1/devices/${encodeURIComponent(targetDeviceIdHash)}/merges`,
    undefined,
    { tenantId, regionId, role },
  );
}

export async function mergeDevice(
  params: MergeDeviceParams,
): Promise<MutationOutcome<DeviceMergeOperation>> {
  const { tenantId, regionId, role, targetDeviceIdHash, sourceDeviceIdHash, reason, idempotencyKey } =
    params;
  const body: Record<string, unknown> = { sourceDeviceIdHash: sourceDeviceIdHash.trim() };
  if (reason?.trim()) body.reason = reason.trim();
  return requestJsonDetailed<DeviceMergeOperation>(
    `/api/v1/devices/${encodeURIComponent(targetDeviceIdHash)}/merge`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function splitDevice(
  params: SplitDeviceParams,
): Promise<MutationOutcome<DeviceMergeOperation>> {
  const {
    tenantId,
    regionId,
    role,
    targetDeviceIdHash,
    mergeId,
    sourceDeviceIdHash,
    reason,
    idempotencyKey,
  } = params;
  const body: Record<string, unknown> = {};
  if (mergeId?.trim()) body.mergeId = mergeId.trim();
  if (sourceDeviceIdHash?.trim()) body.sourceDeviceIdHash = sourceDeviceIdHash.trim();
  if (reason?.trim()) body.reason = reason.trim();
  return requestJsonDetailed<DeviceMergeOperation>(
    `/api/v1/devices/${encodeURIComponent(targetDeviceIdHash)}/split`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listDeviceConfigSnapshots(
  params: PortalRequestContext & { deviceIdHash: string },
): Promise<DeviceConfigSnapshotList> {
  const { tenantId, regionId, role, deviceIdHash } = params;
  return requestJson<DeviceConfigSnapshotList>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/config-snapshots`,
    undefined,
    { tenantId, regionId, role },
  );
}

export async function captureDeviceConfigSnapshot(
  params: CaptureDeviceConfigSnapshotParams,
): Promise<MutationOutcome<DeviceConfigSnapshot>> {
  const { tenantId, regionId, role, deviceIdHash, label, reason, idempotencyKey } = params;
  const body: Record<string, unknown> = {};
  if (label?.trim()) body.label = label.trim();
  if (reason?.trim()) body.reason = reason.trim();
  return requestJsonDetailed<DeviceConfigSnapshot>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/config-snapshots`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function diffDeviceConfigSnapshot(
  params: DiffDeviceConfigSnapshotParams,
): Promise<DeviceConfigSnapshotDiff> {
  const { tenantId, regionId, role, deviceIdHash, snapshotId, against } = params;
  const query = against?.trim() ? new URLSearchParams({ against: against.trim() }) : undefined;
  return requestJson<DeviceConfigSnapshotDiff>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/config-snapshots/${encodeURIComponent(snapshotId)}/diff`,
    query,
    { tenantId, regionId, role },
  );
}

export async function restoreDeviceConfigSnapshot(
  params: RestoreDeviceConfigSnapshotParams,
): Promise<MutationOutcome<DeviceConfigSnapshotRestoreResult>> {
  const { tenantId, regionId, role, deviceIdHash, snapshotId, reason, idempotencyKey } = params;
  const body: Record<string, unknown> = {};
  if (reason?.trim()) body.reason = reason.trim();
  return requestJsonDetailed<DeviceConfigSnapshotRestoreResult>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/config-snapshots/${encodeURIComponent(snapshotId)}/restore`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listFingerprints(
  context: PortalRequestContext,
): Promise<FingerprintRuleList> {
  const { tenantId, regionId, role } = context;
  return requestJson<FingerprintRuleList>("/api/v1/fingerprints", undefined, {
    tenantId,
    regionId,
    role,
  });
}

export async function upsertFingerprint(
  params: UpsertFingerprintParams,
): Promise<MutationOutcome<FingerprintRule>> {
  const { tenantId, regionId, role, rule, idempotencyKey } = params;
  const body: Record<string, unknown> = {
    name: rule.name.trim(),
    signalType: rule.signalType,
    matchType: rule.matchType,
    pattern: rule.pattern.trim(),
    deviceType: rule.deviceType.trim(),
    confidence: rule.confidence,
  };
  if (rule.fingerprintId?.trim()) body.fingerprintId = rule.fingerprintId.trim();
  if (rule.vendor?.trim()) body.vendor = rule.vendor.trim();
  if (rule.model?.trim()) body.model = rule.model.trim();
  if (rule.osType?.trim()) body.osType = rule.osType.trim();
  if (rule.priority !== undefined) body.priority = rule.priority;
  if (rule.enabled !== undefined) body.enabled = rule.enabled;
  return requestJsonDetailed<FingerprintRule>(
    "/api/v1/fingerprints",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function getFingerprintAccuracy(
  context: PortalRequestContext,
): Promise<FingerprintAccuracy> {
  const { tenantId, regionId, role } = context;
  return requestJson<FingerprintAccuracy>("/api/v1/fingerprints/accuracy", undefined, {
    tenantId,
    regionId,
    role,
  });
}

export async function listFingerprintReviews(
  params: ListFingerprintReviewsParams,
): Promise<FingerprintReviewList> {
  const { tenantId, regionId, role, status } = params;
  const query = status ? new URLSearchParams({ status }) : undefined;
  return requestJson<FingerprintReviewList>("/api/v1/fingerprint-reviews", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function resolveFingerprintReview(
  params: ResolveFingerprintReviewParams,
): Promise<MutationOutcome<FingerprintReview>> {
  const { tenantId, regionId, role, reviewId, decision, deviceType, note, idempotencyKey } =
    params;
  const body: Record<string, unknown> = { decision };
  if (deviceType?.trim()) body.deviceType = deviceType.trim();
  if (note?.trim()) body.note = note.trim();
  return requestJsonDetailed<FingerprintReview>(
    `/api/v1/fingerprint-reviews/${encodeURIComponent(reviewId)}/resolve`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listComplianceResults(
  params: ListComplianceResultsParams,
): Promise<ComplianceResultListResult> {
  const { tenantId, regionId, role, verdict, riskLevel, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    regionId,
    page: String(page),
    pageSize: String(pageSize),
  });
  if (verdict) {
    query.set("verdict", verdict);
  }
  if (riskLevel) {
    query.set("riskLevel", riskLevel);
  }
  return fetchPage<ComplianceResult>("/api/v1/compliance-results", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function markFalsePositive(
  params: MarkFalsePositiveParams,
): Promise<MutationOutcome<FalsePositiveMarkResponse>> {
  const { tenantId, regionId, role, resultId, reason, category, listId, entryId, idempotencyKey } =
    params;
  const body: Record<string, unknown> = { resultId: resultId.trim(), reason: reason.trim() };
  if (category) {
    body.category = category;
  }
  if (listId?.trim() && entryId?.trim()) {
    body.listId = listId.trim();
    body.entryId = entryId.trim();
  }
  return requestJsonDetailed<FalsePositiveMarkResponse>(
    "/api/v1/false-positives",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function listFalsePositives(
  params: ListFalsePositivesParams,
): Promise<Required<BffPage<FalsePositiveReview>>> {
  const { tenantId, regionId, role, resultId, ruleId, category, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (resultId?.trim()) {
    query.set("resultId", resultId.trim());
  }
  if (ruleId?.trim()) {
    query.set("ruleId", ruleId.trim());
  }
  if (category) {
    query.set("category", category);
  }
  return fetchPage<FalsePositiveReview>("/api/v1/false-positives", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function listFalsePositiveSamples(
  params: ListFalsePositiveSamplesParams,
): Promise<Required<BffPage<RuleSample>>> {
  const { tenantId, regionId, role, ruleId, resultId, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (ruleId?.trim()) {
    query.set("ruleId", ruleId.trim());
  }
  if (resultId?.trim()) {
    query.set("resultId", resultId.trim());
  }
  return fetchPage<RuleSample>("/api/v1/false-positive-samples", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function listImprovementItems(
  params: ListImprovementItemsParams,
): Promise<Required<BffPage<ImprovementItem>>> {
  const { tenantId, regionId, role, ruleId, status, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (ruleId?.trim()) {
    query.set("ruleId", ruleId.trim());
  }
  if (status) {
    query.set("status", status);
  }
  return fetchPage<ImprovementItem>("/api/v1/improvement-items", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function listActions(params: ListActionsParams): Promise<ActionListResult> {
  const { tenantId, regionId, role, actionState, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    regionId,
    page: String(page),
    pageSize: String(pageSize),
  });
  if (actionState) {
    query.set("state", actionState);
  }
  return fetchPage<Action>("/api/v1/actions", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function approveAction(
  params: ApproveActionParams,
): Promise<MutationOutcome<Action>> {
  const { actionId, approved, note, validUntil, changeTicket, idempotencyKey, ...context } =
    params;
  const body: Record<string, unknown> = { approved, note };
  if (validUntil?.trim()) {
    body.validUntil = validUntil.trim();
  }
  if (changeTicket?.trim()) {
    body.changeTicket = changeTicket.trim();
  }
  return requestJsonDetailed<Action>(
    `/api/v1/actions/${encodeURIComponent(actionId)}:approve`,
    undefined,
    context,
    { method: "POST", body, idempotencyKey },
  );
}

export async function listAlerts(params: ListAlertsParams): Promise<AlertListResult> {
  const { tenantId, regionId, role, state, level, source, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  if (state) {
    query.set("state", state);
  }
  if (level) {
    query.set("level", level);
  }
  if (source) {
    query.set("source", source);
  }
  return fetchPage<Alert>("/api/v1/alerts", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function getAlert(params: GetAlertParams): Promise<Alert> {
  const { alertId, ...context } = params;
  return requestJson<Alert>(
    `/api/v1/alerts/${encodeURIComponent(alertId)}`,
    undefined,
    context,
  );
}

export async function transitionAlert(
  params: TransitionAlertParams,
): Promise<MutationOutcome<Alert>> {
  const { alertId, action, note, idempotencyKey, ...context } = params;
  return requestJsonDetailed<Alert>(
    `/api/v1/alerts/${encodeURIComponent(alertId)}:${action}`,
    undefined,
    context,
    { method: "POST", body: { note }, idempotencyKey },
  );
}

export async function listAlertMaintenanceWindows(
  context: PortalRequestContext,
): Promise<AlertMaintenanceWindowPage> {
  return requestJson<AlertMaintenanceWindowPage>(
    "/api/v1/alert-maintenance-windows",
    undefined,
    context,
  );
}

export async function createAlertMaintenanceWindow(
  params: CreateAlertMaintenanceWindowParams,
): Promise<MutationOutcome<AlertMaintenanceWindow>> {
  const { tenantId, regionId, role, idempotencyKey, ...fields } = params;
  const body: Record<string, unknown> = {
    name: fields.name.trim(),
    startsAt: fields.startsAt.trim(),
    endsAt: fields.endsAt.trim(),
  };
  if (fields.sources?.length) body.sources = fields.sources;
  if (fields.levels?.length) body.levels = fields.levels;
  if (fields.kinds?.length) body.kinds = fields.kinds;
  if (fields.note?.trim()) body.note = fields.note.trim();
  return requestJsonDetailed<AlertMaintenanceWindow>(
    "/api/v1/alert-maintenance-windows",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function deleteAlertMaintenanceWindow(
  params: DeleteAlertMaintenanceWindowParams,
): Promise<MutationOutcome<{ deleted: boolean; windowId: string }>> {
  const { tenantId, regionId, role, windowId } = params;
  return requestJsonDetailed<{ deleted: boolean; windowId: string }>(
    `/api/v1/alert-maintenance-windows/${encodeURIComponent(windowId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "DELETE" },
  );
}

export async function listAlertSuppressionRules(
  context: PortalRequestContext,
): Promise<AlertSuppressionRulePage> {
  return requestJson<AlertSuppressionRulePage>(
    "/api/v1/alert-suppression-rules",
    undefined,
    context,
  );
}

export async function createAlertSuppressionRule(
  params: CreateAlertSuppressionRuleParams,
): Promise<MutationOutcome<AlertSuppressionRule>> {
  const { tenantId, regionId, role, idempotencyKey, ...fields } = params;
  const body: Record<string, unknown> = {
    name: fields.name.trim(),
  };
  if (fields.deviceIdHash?.trim()) body.deviceIdHash = fields.deviceIdHash.trim().toLowerCase();
  if (fields.ruleId?.trim()) body.ruleId = fields.ruleId.trim();
  if (fields.actionType?.trim()) body.actionType = fields.actionType.trim().toUpperCase();
  if (fields.startsAt?.trim()) body.startsAt = fields.startsAt.trim();
  if (fields.endsAt?.trim()) body.endsAt = fields.endsAt.trim();
  if (fields.note?.trim()) body.note = fields.note.trim();
  return requestJsonDetailed<AlertSuppressionRule>(
    "/api/v1/alert-suppression-rules",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function deleteAlertSuppressionRule(
  params: DeleteAlertSuppressionRuleParams,
): Promise<MutationOutcome<{ deleted: boolean; suppressionId: string }>> {
  const { tenantId, regionId, role, suppressionId } = params;
  return requestJsonDetailed<{ deleted: boolean; suppressionId: string }>(
    `/api/v1/alert-suppression-rules/${encodeURIComponent(suppressionId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "DELETE" },
  );
}

export async function revealDeviceSensitive(
  params: RevealDeviceSensitiveParams,
): Promise<SensitiveRevealResult> {
  const { tenantId, regionId, role, deviceIdHash, field } = params;
  return requestJson<SensitiveRevealResult>(
    `/api/v1/devices/${encodeURIComponent(deviceIdHash)}/sensitive`,
    new URLSearchParams({ field }),
    { tenantId, regionId, role },
  );
}
