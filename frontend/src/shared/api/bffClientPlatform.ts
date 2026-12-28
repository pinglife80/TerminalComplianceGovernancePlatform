import type { ModelGovernancePage, ModelGovernanceDetail, ModelRoutingView, ModelDriftResult, EmergencyStopStatus, EmergencyModeStatus, RegionView, TenantView, TenantPage, ConfigVersion, ConfigVersionPage, DatasourceModel, DatasourcePage, DatasourceTestResult, CollectionTask, TaskPage, TaskRun, TaskRunPage, DeadLetterList, DeadLetterReplayResult, PortalRequestContext, MutationOutcome, RuleContext, RuntimeOverview, DemoJourneyReport, SwitchEmergencyStopParams, SwitchEmergencyModeParams, CreateTenantGovernanceParams, UpdateRegionGovernanceParams, ListConfigsParams, CreateConfigParams, PublishConfigParams, RollbackConfigParams, ListDatasourcesParams, CreateDatasourceParams, UpdateDatasourceParams, TestDatasourceParams, ListDatasourceTasksParams, CreateTaskParams, UpdateTaskParams, RunTaskParams, ListTaskRunsParams, RetryTaskRunParams, ListDeadLettersParams, ReplayDeadLetterParams, PortalConfig, PortalConfigVersion, PortalConfigPreview, SavePortalConfigParams, ListGovernanceModelsParams, GetGovernanceModelParams, RegisterGovernanceModelParams, PublishGovernanceModelParams, RollbackGovernanceModelParams, RecordGovernanceModelDriftParams, ResolveGovernanceModelRoutingParams } from "./bffClientTypes";
import { buildIdentityHeaders, observedFetch, apiErrorFromResponse, requestJsonDetailed, requestJson } from "./bffClientCore";



export async function getRuntimeOverview(params: RuleContext): Promise<RuntimeOverview> {
  return requestJson<RuntimeOverview>("/api/v1/bff/runtime", undefined, params);
}

export async function runDemoJourney(
  params: RuleContext & { failure?: string },
): Promise<DemoJourneyReport> {
  const { failure, ...context } = params;
  const query = new URLSearchParams();
  if (failure) {
    query.set("failure", failure);
  }
  return requestJson<DemoJourneyReport>("/api/v1/demo/journey", query, context, {
    method: "POST",
  });
}

export async function getEmergencyStopStatus(
  context: RuleContext,
): Promise<EmergencyStopStatus> {
  return requestJson<EmergencyStopStatus>(
    "/api/v1/control/emergency-stop",
    undefined,
    context,
  );
}

export async function switchEmergencyStop(
  params: SwitchEmergencyStopParams,
): Promise<MutationOutcome<EmergencyStopStatus>> {
  const {
    tenantId,
    regionId,
    role,
    scope,
    deviceGroup,
    enabled,
    reason,
    approvalId,
    secondApprover,
  } = params;
  const body: Record<string, unknown> = {
    scope,
    enabled,
    reason: reason.trim(),
    approvalId: approvalId.trim(),
    secondApprover: secondApprover.trim(),
  };
  if (scope === "DEVICE_GROUP" && deviceGroup?.trim()) {
    body.deviceGroup = deviceGroup.trim();
  }
  return requestJsonDetailed<EmergencyStopStatus>(
    "/api/v1/control/emergency-stop",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body },
  );
}

export async function switchEmergencyMode(
  params: SwitchEmergencyModeParams,
): Promise<MutationOutcome<EmergencyModeStatus>> {
  const { tenantId, regionId, role, mode, scope, enabled, reason, approvalId, secondApprover } =
    params;
  const path = mode === "READ_ONLY" ? "/api/v1/control/read-only" : "/api/v1/control/region-shed";
  return requestJsonDetailed<EmergencyModeStatus>(
    path,
    undefined,
    { tenantId, regionId, role },
    {
      method: "POST",
      body: {
        scope,
        enabled,
        reason: reason.trim(),
        approvalId: approvalId.trim(),
        secondApprover: secondApprover.trim(),
      },
    },
  );
}

export async function getTenantGovernance(params: PortalRequestContext): Promise<TenantPage> {
  const query = new URLSearchParams({ page: "1", pageSize: "20" });
  return requestJson<TenantPage>("/api/v1/tenants", query, params);
}

export async function createTenantGovernance(
  params: CreateTenantGovernanceParams,
): Promise<MutationOutcome<TenantView>> {
  const {
    tenantId,
    regionId,
    role,
    idempotencyKey,
    name,
    regionName,
    timezone,
    dataRetentionDays,
    crossBorderPolicy,
  } = params;
  const body: Record<string, unknown> = { name: name.trim() };
  if (regionName?.trim()) body.regionName = regionName.trim();
  if (timezone?.trim()) body.timezone = timezone.trim();
  if (dataRetentionDays !== undefined) body.dataRetentionDays = dataRetentionDays;
  if (crossBorderPolicy) body.crossBorderPolicy = crossBorderPolicy;
  return requestJsonDetailed<TenantView>(
    "/api/v1/tenants",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function getRegionGovernance(
  params: PortalRequestContext & { targetRegionId?: string },
): Promise<RegionView> {
  const { tenantId, regionId, role, targetRegionId } = params;
  return requestJson<RegionView>(
    `/api/v1/regions/${encodeURIComponent(targetRegionId ?? regionId)}`,
    undefined,
    { tenantId, regionId, role },
  );
}

export async function updateRegionGovernance(
  params: UpdateRegionGovernanceParams,
): Promise<MutationOutcome<RegionView>> {
  const {
    tenantId,
    regionId,
    role,
    targetRegionId,
    idempotencyKey,
    name,
    timezone,
    dataRetentionDays,
    crossBorderPolicy,
    status,
  } = params;
  const body: Record<string, unknown> = {};
  if (name !== undefined) body.name = name.trim();
  if (timezone !== undefined) body.timezone = timezone.trim();
  if (dataRetentionDays !== undefined) body.dataRetentionDays = dataRetentionDays;
  if (crossBorderPolicy !== undefined) body.crossBorderPolicy = crossBorderPolicy;
  if (status !== undefined) body.status = status;
  return requestJsonDetailed<RegionView>(
    `/api/v1/regions/${encodeURIComponent(targetRegionId ?? regionId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "PATCH", body, idempotencyKey },
  );
}

export async function listConfigs(params: ListConfigsParams): Promise<ConfigVersionPage> {
  const { tenantId, regionId, role, page = 1, pageSize = 20, type, scope, status } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (type?.trim()) query.set("type", type.trim());
  if (scope?.trim()) query.set("scope", scope.trim());
  if (status) query.set("status", status);
  return requestJson<ConfigVersionPage>("/api/v1/configs", query, { tenantId, regionId, role });
}

export async function createConfig(
  params: CreateConfigParams,
): Promise<MutationOutcome<ConfigVersion>> {
  const {
    tenantId,
    regionId,
    role,
    idempotencyKey,
    type,
    scope,
    content,
    rolloutMode,
    canaryPercent,
    effectiveFrom,
    effectiveUntil,
  } = params;
  const body: Record<string, unknown> = { type: type.trim(), content };
  if (scope?.trim()) body.scope = scope.trim();
  if (rolloutMode) body.rolloutMode = rolloutMode;
  if (canaryPercent !== undefined) body.canaryPercent = canaryPercent;
  if (effectiveFrom) body.effectiveFrom = effectiveFrom;
  if (effectiveUntil) body.effectiveUntil = effectiveUntil;
  return requestJsonDetailed<ConfigVersion>(
    "/api/v1/configs",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function publishConfig(
  params: PublishConfigParams,
): Promise<MutationOutcome<ConfigVersion>> {
  const { tenantId, regionId, role, configId, idempotencyKey } = params;
  return requestJsonDetailed<ConfigVersion>(
    `/api/v1/configs/${encodeURIComponent(configId)}:publish`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function rollbackConfig(
  params: RollbackConfigParams,
): Promise<MutationOutcome<ConfigVersion>> {
  const { tenantId, regionId, role, configId, idempotencyKey } = params;
  return requestJsonDetailed<ConfigVersion>(
    `/api/v1/configs/${encodeURIComponent(configId)}:rollback`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function listDatasources(params: ListDatasourcesParams): Promise<DatasourcePage> {
  const { tenantId, regionId, role, page = 1, pageSize = 20, protocol, mode, enabled, name } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (protocol) query.set("protocol", protocol);
  if (mode) query.set("mode", mode);
  if (enabled !== undefined) query.set("enabled", String(enabled));
  if (name?.trim()) query.set("name", name.trim());
  return requestJson<DatasourcePage>("/api/v1/datasources", query, { tenantId, regionId, role });
}

export async function createDatasource(
  params: CreateDatasourceParams,
): Promise<MutationOutcome<DatasourceModel>> {
  const { tenantId, regionId, role, datasource, idempotencyKey } = params;
  const body: Record<string, unknown> = {
    name: datasource.name.trim(),
    protocol: datasource.protocol,
    mode: datasource.mode,
  };
  if (datasource.endpoint?.trim()) body.endpoint = datasource.endpoint.trim();
  if (datasource.sourceId?.trim()) body.sourceId = datasource.sourceId.trim();
  if (datasource.description?.trim()) body.description = datasource.description.trim();
  if (datasource.ratePerSecond !== undefined) body.ratePerSecond = datasource.ratePerSecond;
  if (datasource.burst !== undefined) body.burst = datasource.burst;
  if (datasource.maxInFlight !== undefined) body.maxInFlight = datasource.maxInFlight;
  if (datasource.config !== undefined) body.config = datasource.config;
  if (datasource.enabled !== undefined) body.enabled = datasource.enabled;
  return requestJsonDetailed<DatasourceModel>(
    "/api/v1/datasources",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function updateDatasource(
  params: UpdateDatasourceParams,
): Promise<MutationOutcome<DatasourceModel>> {
  const { tenantId, regionId, role, datasourceId, fields, idempotencyKey } = params;
  const body: Record<string, unknown> = {};
  if (fields.name !== undefined) body.name = fields.name.trim();
  if (fields.protocol !== undefined) body.protocol = fields.protocol;
  if (fields.mode !== undefined) body.mode = fields.mode;
  if (fields.endpoint !== undefined) body.endpoint = fields.endpoint.trim();
  if (fields.sourceId !== undefined) body.sourceId = fields.sourceId.trim();
  if (fields.description !== undefined) body.description = fields.description.trim();
  if (fields.ratePerSecond !== undefined) body.ratePerSecond = fields.ratePerSecond;
  if (fields.burst !== undefined) body.burst = fields.burst;
  if (fields.maxInFlight !== undefined) body.maxInFlight = fields.maxInFlight;
  if (fields.config !== undefined) body.config = fields.config;
  if (fields.enabled !== undefined) body.enabled = fields.enabled;
  return requestJsonDetailed<DatasourceModel>(
    `/api/v1/datasources/${encodeURIComponent(datasourceId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "PATCH", body, idempotencyKey },
  );
}

export async function testDatasource(
  params: TestDatasourceParams,
): Promise<MutationOutcome<DatasourceTestResult>> {
  const { tenantId, regionId, role, datasourceId, idempotencyKey } = params;
  return requestJsonDetailed<DatasourceTestResult>(
    `/api/v1/datasources/${encodeURIComponent(datasourceId)}/test`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function listDatasourceTasks(
  params: ListDatasourceTasksParams,
): Promise<TaskPage> {
  const { tenantId, regionId, role, datasourceId, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  return requestJson<TaskPage>(
    `/api/v1/datasources/${encodeURIComponent(datasourceId)}/tasks`,
    query,
    { tenantId, regionId, role },
  );
}

export async function createTask(params: CreateTaskParams): Promise<MutationOutcome<CollectionTask>> {
  const { tenantId, regionId, role, datasourceId, task, idempotencyKey } = params;
  const body: Record<string, unknown> = {
    name: task.name.trim(),
    cron: task.cron.trim(),
  };
  if (task.enabled !== undefined) body.enabled = task.enabled;
  if (task.timezone?.trim()) body.timezone = task.timezone.trim();
  if (task.batchParams && Object.keys(task.batchParams).length > 0) {
    body.batchParams = task.batchParams;
  }
  return requestJsonDetailed<CollectionTask>(
    `/api/v1/datasources/${encodeURIComponent(datasourceId)}/tasks`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body, idempotencyKey },
  );
}

export async function updateTask(params: UpdateTaskParams): Promise<MutationOutcome<CollectionTask>> {
  const { tenantId, regionId, role, taskId, fields, idempotencyKey } = params;
  const body: Record<string, unknown> = {};
  if (fields.name !== undefined) body.name = fields.name.trim();
  if (fields.enabled !== undefined) body.enabled = fields.enabled;
  if (fields.cron !== undefined) body.cron = fields.cron.trim();
  if (fields.timezone !== undefined) body.timezone = fields.timezone.trim();
  if (fields.batchParams !== undefined) body.batchParams = fields.batchParams;
  return requestJsonDetailed<CollectionTask>(
    `/api/v1/tasks/${encodeURIComponent(taskId)}`,
    undefined,
    { tenantId, regionId, role },
    { method: "PATCH", body, idempotencyKey },
  );
}

export async function runTask(params: RunTaskParams): Promise<MutationOutcome<TaskRun>> {
  const { tenantId, regionId, role, taskId, idempotencyKey } = params;
  return requestJsonDetailed<TaskRun>(
    `/api/v1/tasks/${encodeURIComponent(taskId)}:run`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function listTaskRuns(params: ListTaskRunsParams): Promise<TaskRunPage> {
  const { tenantId, regionId, role, taskId, page = 1, pageSize = 20, status } = params;
  const query = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
  if (status) query.set("status", status);
  return requestJson<TaskRunPage>(
    `/api/v1/tasks/${encodeURIComponent(taskId)}/runs`,
    query,
    { tenantId, regionId, role },
  );
}

export async function retryTaskRun(params: RetryTaskRunParams): Promise<MutationOutcome<TaskRun>> {
  const { tenantId, regionId, role, taskId, runId, idempotencyKey } = params;
  return requestJsonDetailed<TaskRun>(
    `/api/v1/tasks/${encodeURIComponent(taskId)}/runs/${encodeURIComponent(runId)}:retry`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function listDeadLetters(params: ListDeadLettersParams): Promise<DeadLetterList> {
  const { tenantId, regionId, role, limit = 50, offset = 0, sourceId, replayState } = params;
  const query = new URLSearchParams({ limit: String(limit), offset: String(offset) });
  if (sourceId?.trim()) query.set("sourceId", sourceId.trim());
  if (replayState) query.set("replayState", replayState);
  return requestJson<DeadLetterList>("/api/v1/ingest/dead-letters", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function replayDeadLetter(
  params: ReplayDeadLetterParams,
): Promise<MutationOutcome<DeadLetterReplayResult>> {
  const { tenantId, regionId, role, eventId, idempotencyKey } = params;
  return requestJsonDetailed<DeadLetterReplayResult>(
    `/api/v1/ingest/dead-letters/${encodeURIComponent(eventId)}:replay`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", idempotencyKey },
  );
}

export async function getPortalConfig(params: PortalRequestContext): Promise<PortalConfig> {
  return requestJson<PortalConfig>("/api/v1/portal/config", undefined, params);
}

export async function listPortalConfigVersions(
  params: PortalRequestContext,
): Promise<PortalConfigVersion[]> {
  return requestJson<PortalConfigVersion[]>("/api/v1/portal/config/versions", undefined, params);
}

export async function getPortalConfigVersion(
  params: PortalRequestContext & { version: number },
): Promise<PortalConfigVersion> {
  const { version, ...context } = params;
  return requestJson<PortalConfigVersion>(
    `/api/v1/portal/config/versions/${version}`,
    undefined,
    context,
  );
}

export async function updatePortalConfig(params: SavePortalConfigParams): Promise<PortalConfig> {
  const { tenantId, regionId, role, config, idempotencyKey } = params;
  return requestJson<PortalConfig>(
    "/api/v1/portal/config",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: config, idempotencyKey },
  );
}

export async function savePortalConfigDraft(
  params: SavePortalConfigParams,
): Promise<PortalConfigVersion> {
  const { tenantId, regionId, role, config, idempotencyKey } = params;
  return requestJson<PortalConfigVersion>(
    "/api/v1/portal/config:draft",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: config, idempotencyKey },
  );
}

export async function previewPortalConfig(
  params: SavePortalConfigParams,
): Promise<PortalConfigPreview> {
  const { tenantId, regionId, role, config } = params;
  return requestJson<PortalConfigPreview>(
    "/api/v1/portal/config:preview",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: config },
  );
}

export async function publishPortalConfigDraft(
  params: PortalRequestContext & { version: number },
): Promise<PortalConfig> {
  const { version, ...context } = params;
  return requestJson<PortalConfig>(
    `/api/v1/portal/config/versions/${version}:publish`,
    undefined,
    context,
    { method: "POST" },
  );
}

export async function rollbackPortalConfig(
  params: PortalRequestContext & { targetVersion: number; reason?: string },
): Promise<PortalConfig> {
  const { targetVersion, reason, ...context } = params;
  return requestJson<PortalConfig>(
    "/api/v1/portal/config:rollback",
    undefined,
    context,
    { method: "POST", body: { targetVersion, reason } },
  );
}

export async function resetPortalConfig(params: PortalRequestContext): Promise<PortalConfig> {
  return requestJson<PortalConfig>(
    "/api/v1/portal/config:reset",
    undefined,
    params,
    { method: "POST" },
  );
}

export async function openPortalEventStream(
  params: PortalRequestContext,
  signal: AbortSignal,
  lastEventId?: string,
): Promise<Response> {
  const headers: Record<string, string> = {
    Accept: "text/event-stream",
    ...buildIdentityHeaders(params),
  };
  if (lastEventId) {
    headers["Last-Event-ID"] = lastEventId;
  }
  const response = await observedFetch(
    "/api/v1/bff/events",
    {
      method: "GET",
      credentials: "include",
      headers,
      signal,
    },
    { route: "/api/v1/bff/events", method: "GET", recordAbort: false },
  );
  if (!response.ok) {
    throw await apiErrorFromResponse(response);
  }
  return response;
}

export async function listGovernanceModels(
  params: ListGovernanceModelsParams,
): Promise<ModelGovernancePage> {
  const { tenantId, regionId, role, page = 1, pageSize = 20 } = params;
  const query = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
  });
  return requestJson<ModelGovernancePage>("/api/v1/models", query, {
    tenantId,
    regionId,
    role,
  });
}

export async function getGovernanceModel(
  params: GetGovernanceModelParams,
): Promise<ModelGovernanceDetail> {
  const { tenantId, regionId, role, name } = params;
  return requestJson<ModelGovernanceDetail>(
    `/api/v1/models/${encodeURIComponent(name)}`,
    undefined,
    { tenantId, regionId, role },
  );
}

export async function registerGovernanceModel(
  params: RegisterGovernanceModelParams,
): Promise<MutationOutcome<ModelGovernanceDetail>> {
  const { tenantId, regionId, role, input, idempotencyKey } = params;
  return requestJsonDetailed<ModelGovernanceDetail>(
    "/api/v1/models",
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: input, idempotencyKey },
  );
}

export async function publishGovernanceModel(
  params: PublishGovernanceModelParams,
): Promise<MutationOutcome<ModelGovernanceDetail>> {
  const { tenantId, regionId, role, name, input, idempotencyKey } = params;
  return requestJsonDetailed<ModelGovernanceDetail>(
    `/api/v1/models/${encodeURIComponent(name)}:publish`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: input, idempotencyKey },
  );
}

export async function rollbackGovernanceModel(
  params: RollbackGovernanceModelParams,
): Promise<MutationOutcome<ModelGovernanceDetail>> {
  const { tenantId, regionId, role, name, input, idempotencyKey } = params;
  return requestJsonDetailed<ModelGovernanceDetail>(
    `/api/v1/models/${encodeURIComponent(name)}:rollback`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: input ?? {}, idempotencyKey },
  );
}

export async function recordGovernanceModelDrift(
  params: RecordGovernanceModelDriftParams,
): Promise<MutationOutcome<ModelDriftResult>> {
  const { tenantId, regionId, role, name, input, idempotencyKey } = params;
  return requestJsonDetailed<ModelDriftResult>(
    `/api/v1/models/${encodeURIComponent(name)}:drift`,
    undefined,
    { tenantId, regionId, role },
    { method: "POST", body: input, idempotencyKey },
  );
}

export async function resolveGovernanceModelRouting(
  params: ResolveGovernanceModelRoutingParams,
): Promise<ModelRoutingView> {
  const { tenantId, regionId, role, name, deviceGroup } = params;
  const query = new URLSearchParams();
  if (deviceGroup?.trim()) {
    query.set("deviceGroup", deviceGroup.trim());
  }
  return requestJson<ModelRoutingView>(
    `/api/v1/models/${encodeURIComponent(name)}:routing`,
    query,
    { tenantId, regionId, role },
  );
}
