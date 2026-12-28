import type { components as ActionComponents } from "../../api/generated/actions";
import type { components as AlertComponents } from "../../api/generated/alerts";
import type { components as AuditComponents } from "../../api/generated/audit";
import type { components as AuthComponents } from "../../api/generated/auth";
import type { components as AutonomyComponents } from "../../api/generated/autonomy";
import type { components as ComplianceComponents } from "../../api/generated/compliance-results";
import type { components as ConfigComponents } from "../../api/generated/configs";
import type { components as ControlComponents } from "../../api/generated/control";
import type { components as DeviceComponents } from "../../api/generated/devices";
import type { components as FalsePositiveComponents } from "../../api/generated/false-positives";
import type { components as FederationComponents } from "../../api/generated/federation";
import type { components as FingerprintComponents } from "../../api/generated/fingerprints";
import type { components as GovernanceComponents } from "../../api/generated/governance";
import type { components as IngestComponents } from "../../api/generated/ingest";
import type { components as ListComponents } from "../../api/generated/lists";
import type { components as ModelComponents } from "../../api/generated/models";
import type { components as OperationComponents } from "../../api/generated/operations";
import type { components as PoliciesComponents } from "../../api/generated/policies";
import type { components as PortalComponents } from "../../api/generated/portal";
import type { components as ReportComponents } from "../../api/generated/reports";
import type { components as RuleComponents } from "../../api/generated/rules";
import type { RoleId } from "../portal/catalog";
import { PortalApiDetail } from "./errors";

export type Action = ActionComponents["schemas"]["Action"];

export type ActionState = ActionComponents["schemas"]["ActionState"];

export type ActionType = ActionComponents["schemas"]["ActionType"];

export type ActionApprovalRecord = ActionComponents["schemas"]["ActionApprovalRecord"];

export type ActionListResult = ActionComponents["schemas"]["ActionPage"];

export type Alert = AlertComponents["schemas"]["Alert"];

export type AlertEvent = AlertComponents["schemas"]["AlertEvent"];

export type AlertEventType = AlertComponents["schemas"]["AlertEventType"];

export type AlertLevel = AlertComponents["schemas"]["AlertLevel"];

export type AlertSource = AlertComponents["schemas"]["AlertSource"];

export type AlertState = AlertComponents["schemas"]["AlertState"];

export type AlertListResult = AlertComponents["schemas"]["AlertPage"];

export type AlertMaintenanceWindow = AlertComponents["schemas"]["MaintenanceWindow"];

export type AlertMaintenanceWindowPage = AlertComponents["schemas"]["MaintenanceWindowPage"];

export type AlertSuppressionRule = AlertComponents["schemas"]["SuppressionRule"];

export type AlertSuppressionRulePage = AlertComponents["schemas"]["SuppressionRulePage"];

export type PortalSession = AuthComponents["schemas"]["SessionResponse"];

export type AccessOverview = AuthComponents["schemas"]["AccessOverviewResponse"];

export type PortalLogoutResponse = AuthComponents["schemas"]["LogoutResponse"];

export type ComplianceResult = ComplianceComponents["schemas"]["ComplianceResult"];

export type ComplianceResultListResult = ComplianceComponents["schemas"]["ComplianceResultPage"];

export type RiskLevel = ComplianceComponents["schemas"]["RiskLevel"];

export type Verdict = ComplianceComponents["schemas"]["Verdict"];

export type FalsePositiveCategory = FalsePositiveComponents["schemas"]["FalsePositiveCategory"];

export type FalsePositiveReview = FalsePositiveComponents["schemas"]["FalsePositiveReview"];

export type RuleSample = FalsePositiveComponents["schemas"]["RuleSample"];

export type ImprovementItem = FalsePositiveComponents["schemas"]["ImprovementItem"];

export type ImprovementStatus = FalsePositiveComponents["schemas"]["ImprovementStatus"];

export type FalsePositiveMarkResponse = FalsePositiveComponents["schemas"]["FalsePositiveMarkResponse"];

export type DeviceStatus = DeviceComponents["schemas"]["DeviceStatus"];

export type DeviceSummary = DeviceComponents["schemas"]["DeviceSummary"];

export type DeviceListResult = DeviceComponents["schemas"]["DevicePage"];

export type DeviceIdentityBinding = DeviceComponents["schemas"]["DeviceIdentityBinding"];

export type DeviceIdentityBindingList =
  DeviceComponents["schemas"]["DeviceIdentityBindingList"];

export type IdentityConflict = DeviceComponents["schemas"]["IdentityConflict"];

export type IdentityConflictList = DeviceComponents["schemas"]["IdentityConflictList"];

export type IdentityConflictStatus = IdentityConflict["status"];

export type IPPool = DeviceComponents["schemas"]["IPPool"];

export type IPPoolList = DeviceComponents["schemas"]["IPPoolList"];

export type IPPoolCreateInput = DeviceComponents["schemas"]["IPPoolCreateRequest"];

export type DeviceMergeOperation = DeviceComponents["schemas"]["DeviceMergeOperation"];

export type DeviceMergeHistoryPage = DeviceComponents["schemas"]["DeviceMergeHistoryPage"];

export type ACLConfigEntry = DeviceComponents["schemas"]["ACLConfigEntry"];

export type DeviceConfigSnapshot = DeviceComponents["schemas"]["DeviceConfigSnapshot"];

export type DeviceConfigSnapshotList = DeviceComponents["schemas"]["DeviceConfigSnapshotList"];

export type DeviceConfigSnapshotDiff = DeviceComponents["schemas"]["DeviceConfigSnapshotDiff"];

export type DeviceConfigSnapshotRestoreResult =
  DeviceComponents["schemas"]["DeviceConfigSnapshotRestoreResult"];

export type FingerprintSignalType = FingerprintComponents["schemas"]["FingerprintSignalType"];

export type FingerprintMatchType = FingerprintComponents["schemas"]["FingerprintMatchType"];

export type FingerprintRule = FingerprintComponents["schemas"]["FingerprintRule"];

export type FingerprintRuleList = FingerprintComponents["schemas"]["FingerprintRuleList"];

export type FingerprintReviewStatus = FingerprintComponents["schemas"]["FingerprintReviewStatus"];

export type FingerprintReview = FingerprintComponents["schemas"]["FingerprintReview"];

export type FingerprintReviewList = FingerprintComponents["schemas"]["FingerprintReviewList"];

export type FingerprintAccuracy = FingerprintComponents["schemas"]["FingerprintAccuracy"];

export type ListRecord = ListComponents["schemas"]["ListResponse"];

export type ListEntry = ListComponents["schemas"]["EntryResponse"];

export type ListImportReport = ListComponents["schemas"]["ImportReport"];

export type ListRowError = ListComponents["schemas"]["RowError"];

export type ListUnblockResult = ListComponents["schemas"]["UnblockResult"];

export type ListRevokeResult = ListComponents["schemas"]["RevokeEntriesResult"];

export type ListRotateDekResult = ListComponents["schemas"]["RotateDEKResult"];

export type ListReclaimResult = ListComponents["schemas"]["ReclaimResult"];

export type ListFormat = ListComponents["schemas"]["ImportFormat"];

export type ListImportMode = ListComponents["schemas"]["ImportMode"];

export type ListMatchType = ListComponents["schemas"]["MatchType"];

export type ListState = ListComponents["schemas"]["ListState"];

export type ListEntryState = ListComponents["schemas"]["EntryState"];

export type PolicyActionType = PoliciesComponents["schemas"]["PolicyActionType"];

export type PolicyBinding = PoliciesComponents["schemas"]["PolicyBinding"];

export type PolicyRolloutMode = PoliciesComponents["schemas"]["PolicyRolloutMode"];

export type PolicyRecord = PoliciesComponents["schemas"]["Policy"];

export type PolicyPage = PoliciesComponents["schemas"]["PolicyPage"];

export type PolicyVersion = PoliciesComponents["schemas"]["PolicyVersion"];

export type PolicyDiff = PoliciesComponents["schemas"]["PolicyDiff"];

export type FederationAggregate = FederationComponents["schemas"]["FederationAggregate"];

export type AutonomyStatus = AutonomyComponents["schemas"]["AutonomyStatus"];

export type AutonomyReport = AutonomyComponents["schemas"]["AutonomyReport"];

export type AutonomyDiff = AutonomyComponents["schemas"]["Diff"];

export type AutonomyConflictItem = AutonomyComponents["schemas"]["ConflictItem"];

export type ComplianceReportPage = ReportComponents["schemas"]["ComplianceReportPage"];

export type ReportMetrics = ReportComponents["schemas"]["ReportMetrics"];

export type RuleReport = ReportComponents["schemas"]["RuleReport"];

export type RegionComparison = ReportComponents["schemas"]["RegionComparison"];

export type RegionReportSnapshot = ReportComponents["schemas"]["RegionReportSnapshot"];

export type ReportExportResult = ReportComponents["schemas"]["ReportExportResult"];

export type ReportSubscription = ReportComponents["schemas"]["ReportSubscription"];

export type ReportSubscriptionListResult = ReportComponents["schemas"]["ReportSubscriptionPage"];

export type ReportSubscriptionRun = ReportComponents["schemas"]["ReportSubscriptionRun"];

export type ReportSubscriptionRunListResult = ReportComponents["schemas"]["ReportSubscriptionRunPage"];

export type ModelGovernancePage = ModelComponents["schemas"]["ModelGovernancePage"];

export type ModelGovernanceSummary = ModelComponents["schemas"]["ModelGovernanceSummary"];

export type ModelGovernanceDetail = ModelComponents["schemas"]["ModelGovernanceDetail"];

export type ModelGovernanceVersion = ModelComponents["schemas"]["ModelGovernanceVersion"];

export type ModelGovernanceRouting = ModelComponents["schemas"]["ModelGovernanceRouting"];

export type ModelGovernanceDriftRecord = ModelComponents["schemas"]["ModelGovernanceDriftRecord"];

export type ModelRoutingView = ModelComponents["schemas"]["ModelRoutingView"];

export type ModelDriftResult = ModelComponents["schemas"]["ModelDriftResult"];

export type ModelRegisterInput = ModelComponents["schemas"]["ModelRegisterRequest"];

export type ModelPublishInput = ModelComponents["schemas"]["ModelPublishRequest"];

export type ModelRollbackInput = ModelComponents["schemas"]["ModelRollbackRequest"];

export type ModelDriftInput = ModelComponents["schemas"]["ModelDriftRequest"];

export type EmergencyStopScope = ControlComponents["schemas"]["EmergencyStopScope"];

export type EmergencyStopView = ControlComponents["schemas"]["EmergencyStopView"];

export type EmergencyStopStatus = ControlComponents["schemas"]["EmergencyStopStatus"];

export type EmergencyMode = ControlComponents["schemas"]["EmergencyMode"];

export type EmergencyModeStatus = ControlComponents["schemas"]["EmergencyModeStatus"];

export type GovernanceStatus = GovernanceComponents["schemas"]["GovernanceStatus"];

export type CrossBorderPolicy = GovernanceComponents["schemas"]["CrossBorderPolicy"];

export type RegionView = GovernanceComponents["schemas"]["RegionView"];

export type TenantView = GovernanceComponents["schemas"]["TenantView"];

export type TenantPage = GovernanceComponents["schemas"]["TenantPage"];

export type ConfigVersion = ConfigComponents["schemas"]["ConfigVersion"];

export type ConfigVersionPage = ConfigComponents["schemas"]["ConfigVersionPage"];

export type ConfigRolloutMode = ConfigComponents["schemas"]["ConfigRolloutMode"];

export type ConfigVersionStatus = ConfigComponents["schemas"]["ConfigVersionStatus"];

export type DatasourceModel = IngestComponents["schemas"]["Datasource"];

export type DatasourceProtocol = IngestComponents["schemas"]["DatasourceProtocol"];

export type DatasourceMode = IngestComponents["schemas"]["DatasourceMode"];

export type DatasourcePage = IngestComponents["schemas"]["DatasourcePage"];

export type DatasourceTestResult = IngestComponents["schemas"]["DatasourceTestResult"];

export type CollectionTask = IngestComponents["schemas"]["CollectionTask"];

export type TaskPage = IngestComponents["schemas"]["TaskPage"];

export type TaskRun = IngestComponents["schemas"]["TaskRun"];

export type TaskRunPage = IngestComponents["schemas"]["TaskRunPage"];

export type DeadLetter = IngestComponents["schemas"]["DeadLetter"];

export type DeadLetterList = IngestComponents["schemas"]["DeadLetterList"];

export type DeadLetterReplayResult = IngestComponents["schemas"]["DeadLetterReplayResult"];

export type PortalAuthMode = "dev-headers" | "oidc";

export interface AuthRuntimeConfig {
  mode: PortalAuthMode;
  csrfToken?: string;
}

export interface PortalRequestContext {
  tenantId: string;
  regionId: string;
  role: RoleId;
}

export interface BffPage<T> {
  items: T[];
  page: number;
  pageSize: number;
  total: number;
  partial?: boolean;
  failedRegions?: string[];
}

export interface MutationOutcome<T> {
  data: T;
  replayed: boolean;
}

export interface ApiErrorBody {
  code?: string;
  message?: string;
  details?: PortalApiDetail[];
  errors?: { message?: string }[];
  traceId?: string;
  retryable?: boolean;
}

export interface ObservedFetchMeta {
  route: string;
  method?: string;
  recordAbort?: boolean;
}

export interface RequestOptions {
  method?: string;
  body?: unknown;
  acceptStatuses?: number[];
  idempotencyKey?: string;
  csrfToken?: string;
}

export interface ListDevicesParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  status?: DeviceStatus;
  keyword?: string;
  page?: number;
  pageSize?: number;
}

export interface ListIdentityConflictsParams extends PortalRequestContext {
  status?: IdentityConflictStatus;
}

export interface ResolveIdentityConflictParams extends PortalRequestContext {
  conflictId: string;
  decision: "CONFIRMED" | "DISMISSED";
  note?: string;
  idempotencyKey?: string;
}

export interface CreateIPPoolParams extends PortalRequestContext {
  pool: IPPoolCreateInput;
  idempotencyKey?: string;
}

export interface MergeDeviceParams extends PortalRequestContext {
  targetDeviceIdHash: string;
  sourceDeviceIdHash: string;
  reason?: string;
  idempotencyKey?: string;
}

export interface SplitDeviceParams extends PortalRequestContext {
  targetDeviceIdHash: string;
  mergeId?: string;
  sourceDeviceIdHash?: string;
  reason?: string;
  idempotencyKey?: string;
}

export interface CaptureDeviceConfigSnapshotParams extends PortalRequestContext {
  deviceIdHash: string;
  label?: string;
  reason?: string;
  idempotencyKey?: string;
}

export interface DiffDeviceConfigSnapshotParams extends PortalRequestContext {
  deviceIdHash: string;
  snapshotId: string;
  against?: string;
}

export interface RestoreDeviceConfigSnapshotParams extends PortalRequestContext {
  deviceIdHash: string;
  snapshotId: string;
  reason?: string;
  idempotencyKey?: string;
}

export interface FingerprintRuleInput {
  fingerprintId?: string;
  name: string;
  signalType: FingerprintSignalType;
  matchType: FingerprintMatchType;
  pattern: string;
  deviceType: string;
  vendor?: string;
  model?: string;
  osType?: string;
  confidence: number;
  priority?: number;
  enabled?: boolean;
}

export interface UpsertFingerprintParams extends PortalRequestContext {
  rule: FingerprintRuleInput;
  idempotencyKey?: string;
}

export interface ListFingerprintReviewsParams extends PortalRequestContext {
  status?: FingerprintReviewStatus;
}

export interface ResolveFingerprintReviewParams extends PortalRequestContext {
  reviewId: string;
  decision: "CONFIRMED" | "CORRECTED" | "DISMISSED";
  deviceType?: string;
  note?: string;
  idempotencyKey?: string;
}

export interface ListComplianceResultsParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  verdict?: Verdict;
  riskLevel?: RiskLevel;
  page?: number;
  pageSize?: number;
}

export interface MarkFalsePositiveParams extends PortalRequestContext {
  resultId: string;
  reason: string;
  category?: FalsePositiveCategory;
  listId?: string;
  entryId?: string;
  idempotencyKey?: string;
}

export interface ListFalsePositivesParams extends PortalRequestContext {
  resultId?: string;
  ruleId?: string;
  category?: FalsePositiveCategory;
  page?: number;
  pageSize?: number;
}

export interface ListFalsePositiveSamplesParams extends PortalRequestContext {
  ruleId?: string;
  resultId?: string;
  page?: number;
  pageSize?: number;
}

export interface ListImprovementItemsParams extends PortalRequestContext {
  ruleId?: string;
  status?: ImprovementStatus;
  page?: number;
  pageSize?: number;
}

export interface ListActionsParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  actionState?: ActionState;
  page?: number;
  pageSize?: number;
}

export interface ApproveActionParams extends PortalRequestContext {
  actionId: string;
  approved: boolean;
  note: string;
  validUntil?: string;
  changeTicket?: string;
  idempotencyKey?: string;
}

export interface ListAlertsParams extends PortalRequestContext {
  state?: AlertState;
  level?: AlertLevel;
  source?: AlertSource;
  page?: number;
  pageSize?: number;
}

export interface GetAlertParams extends PortalRequestContext {
  alertId: string;
}

export type AlertTransitionAction = "ack" | "escalate" | "resolve" | "close";

export interface TransitionAlertParams extends PortalRequestContext {
  alertId: string;
  action: AlertTransitionAction;
  note: string;
  idempotencyKey?: string;
}

export interface CreateAlertMaintenanceWindowParams extends PortalRequestContext {
  name: string;
  startsAt: string;
  endsAt: string;
  sources?: string[];
  levels?: string[];
  kinds?: string[];
  note?: string;
  idempotencyKey?: string;
}

export interface DeleteAlertMaintenanceWindowParams extends PortalRequestContext {
  windowId: string;
}

export interface CreateAlertSuppressionRuleParams extends PortalRequestContext {
  name: string;
  deviceIdHash?: string;
  ruleId?: string;
  actionType?: string;
  startsAt?: string;
  endsAt?: string;
  note?: string;
  idempotencyKey?: string;
}

export interface DeleteAlertSuppressionRuleParams extends PortalRequestContext {
  suppressionId: string;
}

export type SensitiveRevealResult = DeviceComponents["schemas"]["SensitiveReveal"];

export interface RevealDeviceSensitiveParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  deviceIdHash: string;
  field: "hostname" | "ip";
}

export type AuditOutcome = "SUCCESS" | "FAILURE";

export interface AuditEvent {
  eventId: string;
  occurredAt: string;
  actor: string;
  action: string;
  resource: string;
  outcome: AuditOutcome;
  decision: string;
  chainSequence: number;
  chainScope: string;
  hash: string;
  detail: string;
  sessionId?: string | null;
  changedFields?: string[];
}

export interface AuditListResult {
  items: AuditEvent[];
  page: number;
  pageSize: number;
  total: number;
  partial: boolean;
  failedRegions: string[];
}

export interface AuditChainSegment {
  valid: boolean;
  recordCount: number;
  rootHash: string | null;
  problems: string[];
}

export interface AuditChainVerification {
  valid: boolean;
  chainScope: string;
  fromSequence: number;
  toSequence: number;
  recordCount: number;
  rootHash: string | null;
  checkedAt: string;
  failureReason: string | null;
  controlPlane: AuditChainSegment;
  region: AuditChainSegment;
}

export interface AuditArchiveItem {
  archiveId: string;
  tenantId: string;
  regionId: string;
  chainScope: string;
  archiveDate: string;
  fromSeq: number;
  toSeq: number;
  recordCount: number;
  prevHash: string;
  rootHash: string;
  objectKey: string;
  objectChecksum: string;
  objectSize: number;
  format: string;
  hotRetentionDays: number;
  retentionYears: number;
  deleteAfter: string;
  watermark: string;
  archivedAt: string;
  deletedAt?: string | null;
  deletionProofId?: string | null;
}

export interface AuditArchiveList {
  items: AuditArchiveItem[];
}

export interface AuditArchiveRunResult {
  archived: AuditArchiveItem[];
  anchor: Record<string, unknown> | null;
  pending: number;
  dropped: number;
  executedAt: string;
}

export interface AuditArchiveChainCheck {
  valid: boolean;
  chainScope: string;
  length: number;
  rootHash: string;
  problems: string[];
}

export interface AuditArchiveVerifyItem {
  archiveId: string;
  objectKey: string;
  deleted: boolean;
  deletionProofId?: string | null;
  checksumValid: boolean;
  chainValid: boolean;
  valid: boolean;
  problems: string[];
}

export interface AuditAnchorVerifyItem {
  anchorDate: string;
  chainLength: number;
  rootHash: string;
  checksumValid: boolean;
  chainMatch: boolean;
  valid: boolean;
  problems: string[];
}

export interface AuditDeletionProofVerifyItem {
  proofId: string;
  objectKey: string;
  checksumValid: boolean;
  contentValid: boolean;
  valid: boolean;
  problems: string[];
}

export interface AuditArchiveVerifyResult {
  valid: boolean;
  chain: AuditArchiveChainCheck;
  archives: AuditArchiveVerifyItem[];
  anchors: AuditAnchorVerifyItem[];
  deletionProofs: AuditDeletionProofVerifyItem[];
  problems: string[];
  checkedAt: string;
}

export type AuditDeletionProofRecord = AuditComponents["schemas"]["AuditDeletionProofRecord"];

export type RegionAuditAnchorStatus = AuditComponents["schemas"]["RegionAuditAnchorStatus"];

export type AuditArchiveDeleteResult = AuditComponents["schemas"]["AuditArchiveDeleteResponse"];

export type AuditExportRequest = AuditComponents["schemas"]["AuditExportRequest"];

export type AuditExportResult = AuditComponents["schemas"]["AuditExportResult"];

export interface AuditArchiveScope {
  tenantId: string;
  regionId: string;
  role: RoleId;
}

export type BackendAuditRecord = AuditComponents["schemas"]["AuditRecord"];

export type BackendAuditPage = AuditComponents["schemas"]["AuditPage"];

export type BackendAuditVerification = AuditComponents["schemas"]["AuditVerification"];

export interface ListAuditEventsParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
  from?: string;
  to?: string;
  actor?: string;
  action?: string;
  resource?: string;
  decision?: string;
  keyword?: string;
  traceId?: string;
  deviceIdHash?: string;
  page?: number;
  pageSize?: number;
}

export interface VerifyAuditChainParams {
  tenantId: string;
  regionId: string;
  role: RoleId;
}

export interface DeleteExpiredAuditArchivesParams extends AuditArchiveScope {
  approvalId: string;
  purpose: string;
}

export interface ExportAuditRecordsParams extends AuditArchiveScope {
  approvalId: string;
  purpose: string;
  from?: string;
  to?: string;
  actor?: string;
  action?: string;
  resource?: string;
  decision?: string;
  keyword?: string;
}

export type RuleReleaseStatus = RuleComponents["schemas"]["RuleReleaseStatus"];

export type RolloutMode = RuleComponents["schemas"]["RolloutMode"];

export type RuleValidationError = RuleComponents["schemas"]["RuleValidationError"];

export type RuleValidationResponse = RuleComponents["schemas"]["RuleValidationResponse"];

export type RuleRelease = RuleComponents["schemas"]["RuleRelease"];

export type DesiredRuleRelease = RuleComponents["schemas"]["DesiredRuleRelease"];

export type RuleDesiredState = RuleComponents["schemas"]["RuleDesiredState"];

export type RuleReleaseDiff = RuleComponents["schemas"]["RuleReleaseDiff"];

export type RuleReleaseApproval = RuleComponents["schemas"]["RuleReleaseApproval"];

export type RuleImpactReport = RuleComponents["schemas"]["ImpactReport"];

export type RuleExtractSample = RuleComponents["schemas"]["RuleSample"];

export type RuleSampleExtractResult = RuleComponents["schemas"]["RuleSampleExtractResponse"];

export interface RuleImpactSample {
  deviceId: string;
  event: unknown;
  history?: unknown[];
}

export type RuleValidationResult = RuleValidationResponse;

export interface RuleContext {
  tenantId: string;
  regionId: string;
  role: RoleId;
}

export interface ListListsParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
  state?: ListState;
  name?: string;
}

export interface ListEntriesParams extends PortalRequestContext {
  listId: string;
  page?: number;
  pageSize?: number;
  state?: ListEntryState;
}

export interface CreateListParams extends PortalRequestContext {
  name: string;
  matchType: ListMatchType;
  targetRegions?: string[];
  source?: string;
  description?: string;
  effectiveFrom?: string;
  effectiveUntil?: string;
  expireAt?: string;
  idempotencyKey?: string;
}

export interface ImportListEntriesParams extends PortalRequestContext {
  listId: string;
  format: ListFormat;
  mode: ListImportMode;
  content: string;
  idempotencyKey?: string;
}

export interface UnblockListEntryParams extends PortalRequestContext {
  listId: string;
  entryId?: string;
  value?: string;
  reason: string;
  idempotencyKey?: string;
}

export interface RevokeListEntriesParams extends PortalRequestContext {
  listId: string;
  all?: boolean;
  entryIds?: string[];
  reason: string;
  idempotencyKey?: string;
}

export interface RotateListDekParams extends PortalRequestContext {
  listId: string;
  idempotencyKey?: string;
}

export interface ExportListEntriesParams extends PortalRequestContext {
  listId: string;
  state?: ListEntryState;
}

export interface QueryRegionFederationParams extends PortalRequestContext {
  targetRegionId: string;
  verdict?: Verdict;
  riskLevel?: RiskLevel;
  ruleId?: string;
  startTime?: string;
  endTime?: string;
  idempotencyKey?: string;
}

export interface FederationDevice {
  deviceIdHash: string;
  hostnameMasked?: string;
  ipMasked?: string;
  macMasked?: string;
  accountMasked?: string;
  deviceGroup?: string;
  status?: string;
  riskLevel?: string;
  lastSeenAt?: string;
  latestResultId?: string;
  latestVerdict?: Verdict;
  latestEvaluatedAt?: string;
}

export interface FederationDevicePage {
  items: FederationDevice[];
  page: number;
  pageSize: number;
  total: number;
  nextCursor?: string;
}

export interface QueryRegionFederationDevicesParams extends PortalRequestContext {
  targetRegionId: string;
  verdict?: Verdict;
  riskLevel?: RiskLevel;
  ruleId?: string;
  deviceGroup?: string;
  startTime?: string;
  endTime?: string;
  cursor?: string;
  pageSize?: number;
  fields?: string[];
  idempotencyKey?: string;
}

export interface RegionAutonomyParams extends PortalRequestContext {
  regionId: string;
}

export interface ListPoliciesParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
  status?: "ACTIVE" | "DISABLED";
}

export interface PolicyFieldsInput {
  name: string;
  description?: string;
  priority: number;
  actionType: PolicyActionType;
  actionTarget?: string;
  requireApproval?: boolean | null;
  matchRuleIds?: string[];
  matchRiskLevels?: RiskLevel[];
  status?: "ACTIVE" | "DISABLED";
  rolloutMode?: PolicyRolloutMode;
  canaryPercent?: number | null;
}

export interface CreatePolicyParams extends PortalRequestContext, PolicyFieldsInput {
  bindings?: Array<{
    deviceGroup?: string;
    effectiveFrom?: string;
    effectiveUntil?: string;
  }>;
  idempotencyKey?: string;
}

export interface UpdatePolicyParams extends PortalRequestContext, PolicyFieldsInput {
  policyId: string;
  idempotencyKey?: string;
}

export interface AddPolicyBindingParams extends PortalRequestContext {
  policyId: string;
  deviceGroup?: string;
  effectiveFrom?: string;
  effectiveUntil?: string;
  idempotencyKey?: string;
}

export interface ListPolicyVersionsParams extends PortalRequestContext {
  policyId: string;
}

export interface RollbackPolicyParams extends PortalRequestContext {
  policyId: string;
  version: number;
  note?: string;
  idempotencyKey?: string;
}

export interface ReportQueryParams extends PortalRequestContext {
  from?: string;
  to?: string;
  timezone?: string;
  ruleId?: string;
  page?: number;
  pageSize?: number;
}

export interface RegionComparisonParams extends PortalRequestContext {
  from?: string;
  to?: string;
  timezone?: string;
}

export interface ExportReportParams extends PortalRequestContext {
  approvalId: string;
  purpose: string;
  from?: string;
  to?: string;
  timezone?: string;
  ruleId?: string;
  idempotencyKey?: string;
}

export interface ListReportSubscriptionsParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
}

export interface ReportSubscriptionInput {
  name: string;
  schedule: "HOURLY" | "DAILY" | "WEEKLY";
  timezone?: string;
  ruleId?: string;
  channel: "LOG" | "WEBHOOK" | "EMAIL" | "IM";
  target?: string;
  enabled?: boolean;
}

export interface CreateReportSubscriptionParams extends PortalRequestContext {
  subscription: ReportSubscriptionInput;
  idempotencyKey?: string;
}

export interface UpdateReportSubscriptionParams extends PortalRequestContext {
  subscriptionId: string;
  subscription: ReportSubscriptionInput;
  idempotencyKey?: string;
}

export interface RunReportSubscriptionParams extends PortalRequestContext {
  subscriptionId: string;
  idempotencyKey?: string;
}

export interface ListReportSubscriptionRunsParams extends PortalRequestContext {
  subscriptionId: string;
  page?: number;
  pageSize?: number;
}

export type RuntimeOverview = OperationComponents["schemas"]["RuntimeOverview"];

export type DemoJourneyStep = OperationComponents["schemas"]["DemoJourneyStep"];

export type DemoJourneyReport = OperationComponents["schemas"]["DemoJourneyReport"];

export interface SwitchEmergencyStopParams extends RuleContext {
  scope: EmergencyStopScope;
  deviceGroup?: string;
  enabled: boolean;
  reason: string;
  approvalId: string;
  secondApprover: string;
}

export interface SwitchEmergencyModeParams extends RuleContext {
  mode: EmergencyMode;
  scope: "GLOBAL" | "REGION";
  enabled: boolean;
  reason: string;
  approvalId: string;
  secondApprover: string;
}

export interface CreatorContext extends PortalRequestContext {
  idempotencyKey?: string;
}

export interface CreateTenantGovernanceParams extends CreatorContext {
  name: string;
  regionName?: string;
  timezone?: string;
  dataRetentionDays?: number;
  crossBorderPolicy?: CrossBorderPolicy;
}

export interface UpdateRegionGovernanceParams extends CreatorContext {
  targetRegionId?: string;
  name?: string;
  timezone?: string;
  dataRetentionDays?: number;
  crossBorderPolicy?: CrossBorderPolicy;
  status?: GovernanceStatus;
}

export interface ListConfigsParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
  type?: string;
  scope?: string;
  status?: ConfigVersionStatus;
}

export interface CreateConfigParams extends CreatorContext {
  type: string;
  scope?: string;
  content: Record<string, unknown>;
  rolloutMode?: ConfigRolloutMode;
  canaryPercent?: number;
  effectiveFrom?: string;
  effectiveUntil?: string;
}

export interface PublishConfigParams extends CreatorContext {
  configId: string;
}

export interface RollbackConfigParams extends CreatorContext {
  configId: string;
}

export interface ListDatasourcesParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
  protocol?: DatasourceProtocol;
  mode?: DatasourceMode;
  enabled?: boolean;
  name?: string;
}

export interface DatasourceInput {
  name: string;
  protocol: DatasourceProtocol;
  mode: DatasourceMode;
  endpoint?: string;
  sourceId?: string;
  description?: string;
  ratePerSecond?: number;
  burst?: number;
  maxInFlight?: number;
  config?: Record<string, unknown>;
  enabled?: boolean;
}

export interface CreateDatasourceParams extends PortalRequestContext {
  datasource: DatasourceInput;
  idempotencyKey?: string;
}

export interface UpdateDatasourceParams extends PortalRequestContext {
  datasourceId: string;
  fields: Partial<Omit<DatasourceInput, "name"> & { name: string }>;
  idempotencyKey?: string;
}

export interface TestDatasourceParams extends PortalRequestContext {
  datasourceId: string;
  idempotencyKey?: string;
}

export interface ListDatasourceTasksParams extends PortalRequestContext {
  datasourceId: string;
  page?: number;
  pageSize?: number;
}

export interface TaskInput {
  name: string;
  enabled?: boolean;
  cron: string;
  timezone?: string;
  batchParams?: Record<string, string>;
}

export interface CreateTaskParams extends PortalRequestContext {
  datasourceId: string;
  task: TaskInput;
  idempotencyKey?: string;
}

export interface UpdateTaskParams extends PortalRequestContext {
  taskId: string;
  fields: Partial<TaskInput>;
  idempotencyKey?: string;
}

export interface RunTaskParams extends PortalRequestContext {
  taskId: string;
  idempotencyKey?: string;
}

export interface ListTaskRunsParams extends PortalRequestContext {
  taskId: string;
  page?: number;
  pageSize?: number;
  status?: "SUCCEEDED" | "FAILED";
}

export interface RetryTaskRunParams extends PortalRequestContext {
  taskId: string;
  runId: string;
  idempotencyKey?: string;
}

export interface ListDeadLettersParams extends PortalRequestContext {
  limit?: number;
  offset?: number;
  sourceId?: string;
  replayState?: DeadLetter["replayState"];
}

export interface ReplayDeadLetterParams extends PortalRequestContext {
  eventId: string;
  idempotencyKey?: string;
}

export interface ExtractRuleSamplesParams extends RuleContext {
  ruleId: string;
  verdict?: "PASS" | "FAIL" | "UNKNOWN";
  limit?: number;
  idempotencyKey?: string;
}

export type PortalConfig = PortalComponents["schemas"]["PortalConfig"];

export type PortalConfigUpdateInput = PortalComponents["schemas"]["PortalConfigUpdateRequest"];

export type PortalConfigVersion = PortalComponents["schemas"]["PortalConfigVersion"];

export type PortalConfigPreview = PortalComponents["schemas"]["PortalConfigPreview"];

export interface SavePortalConfigParams extends PortalRequestContext {
  config: PortalConfigUpdateInput;
  idempotencyKey?: string;
}

export interface ListGovernanceModelsParams extends PortalRequestContext {
  page?: number;
  pageSize?: number;
}

export interface GetGovernanceModelParams extends PortalRequestContext {
  name: string;
}

export interface RegisterGovernanceModelParams extends PortalRequestContext {
  input: ModelRegisterInput;
  idempotencyKey?: string;
}

export interface PublishGovernanceModelParams extends PortalRequestContext {
  name: string;
  input: ModelPublishInput;
  idempotencyKey?: string;
}

export interface RollbackGovernanceModelParams extends PortalRequestContext {
  name: string;
  input?: ModelRollbackInput;
  idempotencyKey?: string;
}

export interface RecordGovernanceModelDriftParams extends PortalRequestContext {
  name: string;
  input: ModelDriftInput;
  idempotencyKey?: string;
}

export interface ResolveGovernanceModelRoutingParams extends PortalRequestContext {
  name: string;
  deviceGroup?: string;
}
