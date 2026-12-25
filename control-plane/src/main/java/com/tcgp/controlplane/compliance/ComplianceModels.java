package com.tcgp.controlplane.compliance;

import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import tools.jackson.databind.JsonNode;

/**
 * 合规标准库数据模型（FR-GOV-06、系统设计 §5.11）：标准、条款、规则模板映射、
 * 租户区域裁剪 Profile 与版本、发布追踪视图。标准与条款属于 L1 公开目录，不含 L3 明文。
 */
public final class ComplianceModels {

    private ComplianceModels() {
    }

    public record Standard(
            String code,
            String name,
            String version,
            String publisher,
            String description,
            Instant createdAt) {
    }

    public record Clause(
            String standardCode,
            String clauseId,
            String title,
            String controlDomain,
            String requirement,
            String baselineLevel,
            int sortOrder,
            Instant createdAt) {
    }

    public record RuleTemplate(
            UUID id,
            String standardCode,
            String clauseId,
            String templateKey,
            int version,
            String name,
            String description,
            JsonNode ruleDsl,
            JsonNode parameterSchema,
            JsonNode defaultParams,
            String riskLevel,
            String actionType,
            String createdBy,
            Instant createdAt) {
    }

    /** 裁剪项：included=false 时必须填写 reason，用于记录未覆盖边界。 */
    public record TailoringItem(
            String clauseId,
            String templateKey,
            Integer templateVersion,
            Boolean included,
            String reason,
            Map<String, Object> params) {
    }

    /** 已发布规则追溯信息：规则版本、checksum 与最新发布状态。 */
    public record RenderedRule(
            String ruleId,
            String clauseId,
            String templateKey,
            int templateVersion,
            int ruleVersion,
            String checksum,
            UUID releaseId,
            Long desiredVersion,
            String releaseStatus,
            Boolean requiresApproval) {
    }

    public record Profile(
            UUID id,
            UUID tenantId,
            UUID regionId,
            String standardCode,
            String name,
            String description,
            int latestVersion,
            String createdBy,
            Instant createdAt,
            Instant updatedAt) {
    }

    public record ProfileVersion(
            UUID id,
            UUID tenantId,
            UUID regionId,
            UUID profileId,
            int version,
            String standardCode,
            String name,
            String description,
            String status,
            List<TailoringItem> tailoring,
            List<RenderedRule> renderedRules,
            String createdBy,
            String publishedBy,
            Instant publishedAt,
            Instant createdAt,
            Instant updatedAt) {
    }

    public record StandardView(
            Standard standard,
            List<Clause> clauses,
            List<RuleTemplate> templates) {
    }

    public record TemplateDetail(
            RuleTemplate latest,
            List<RuleTemplate> versions) {
    }

    public record ProfileView(
            UUID profileId,
            UUID tenantId,
            UUID regionId,
            String standardCode,
            String name,
            String description,
            int latestVersion,
            int version,
            String status,
            List<TailoringItem> tailoring,
            List<RenderedRule> renderedRules,
            String createdBy,
            String publishedBy,
            Instant publishedAt,
            Instant createdAt,
            Instant updatedAt) {
    }

    public record ProfilePage(
            List<ProfileView> items,
            int page,
            int pageSize,
            long total) {
    }

    public record TraceItem(
            String clauseId,
            String clauseTitle,
            String controlDomain,
            String baselineLevel,
            String requirement,
            boolean included,
            String exclusionReason,
            String templateKey,
            Integer templateVersion,
            String templateName,
            String templateRuleId,
            Map<String, Object> params,
            RenderedRule rule) {
    }

    public record Coverage(
            int totalClauses,
            int includedClauses,
            int excludedClauses,
            int publishedRules,
            List<String> uncoveredClauses) {
    }

    public record TraceView(
            UUID profileId,
            String standardCode,
            String standardName,
            String standardVersion,
            int latestVersion,
            int version,
            String status,
            List<TraceItem> items,
            Coverage coverage,
            Instant generatedAt) {
    }

    public record TemplateCreateRequest(
            String standardCode,
            String clauseId,
            String templateKey,
            String description,
            JsonNode ruleDsl,
            JsonNode parameterSchema,
            JsonNode defaultParams) {
    }

    public record ProfileCreateRequest(
            String standardCode,
            String name,
            String description,
            List<TailoringItem> items) {
    }

    public record ProfileTailorRequest(
            String name,
            String description,
            List<TailoringItem> items) {
    }

    public record ProfilePublishRequest(
            Integer version,
            String rolloutMode,
            Integer canaryPercent,
            Instant effectiveFrom,
            Instant effectiveUntil,
            String approvalId) {
    }

    public record ProfileRollbackRequest(
            Integer targetVersion,
            String reason) {
    }
}
