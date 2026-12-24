-- M3-08 独立误报标记闭环（UC-05）：误报复核记录、规则样例库反馈与改进项。
-- 设计依据：系统设计 §3.4 UC-05、§5.7 报表与误报口径、FR-RPT-01/02、规则DSL运营规范。
--
-- 语义：
--   分析员对 FAIL 检测结果标记误报后：
--   1) 在 compliance_result 上落独立误报标记字段（保留原始 verdict，不篡改检测证据）；
--   2) 写入 false_positive_review 复核记录（同一结果仅允许一次独立标记）；
--   3) 若指定名单条目误命中，由数据面动态解封并记录原因（本表保存解封结果）；
--   4) 反馈一条 rule_sample 样例（expected_verdict=PASS，仅脱敏证据，禁止 L3 明文）；
--   5) 生成一条 improvement_item 改进项（OPEN），供规则/名单运营跟踪。
--   报表误报率口径以本表独立标记为准：falsePositiveRate = 标记误报的 FAIL 数 / FAIL 总数。
--
-- 行级安全：三张新表均启用 RLS，策略要求会话 tcgp.tenant_id 与 tcgp.region_id 匹配；
-- compliance_result 既有 RLS 策略继续生效，仅新增列不改变数据域。
--
-- 回滚：按 improvement_item -> rule_sample -> false_positive_review 顺序删除，
-- 再删除 compliance_result 新增列；回退前须确认报表已切回旧口径。

ALTER TABLE compliance_result
    ADD COLUMN false_positive boolean NOT NULL DEFAULT false,
    ADD COLUMN false_positive_marked_at timestamptz,
    ADD COLUMN false_positive_marked_by varchar(128),
    ADD COLUMN false_positive_reason varchar(500),
    ADD COLUMN false_positive_category varchar(32),
    ADD COLUMN false_positive_review_id varchar(128),
    ADD CONSTRAINT ck_compliance_result_fp_category CHECK (
        false_positive_category IS NULL
        OR false_positive_category IN ('RULE', 'LIST', 'EVIDENCE', 'OTHER')
    ),
    ADD CONSTRAINT ck_compliance_result_fp_mark CHECK (
        NOT false_positive
        OR (false_positive_marked_at IS NOT NULL
            AND false_positive_marked_by IS NOT NULL
            AND false_positive_reason IS NOT NULL
            AND false_positive_review_id IS NOT NULL)
    );

CREATE INDEX idx_compliance_result_false_positive
    ON compliance_result (tenant_id, region_id, false_positive, rule_id, evaluated_at DESC);

COMMENT ON COLUMN compliance_result.false_positive IS '独立误报标记（UC-05），不修改原始 verdict 与证据';
COMMENT ON COLUMN compliance_result.false_positive_marked_at IS '误报标记时间（UTC）';
COMMENT ON COLUMN compliance_result.false_positive_marked_by IS '误报标记人（分析员）';
COMMENT ON COLUMN compliance_result.false_positive_reason IS '误报原因摘要，禁止包含 L3 明文/凭证';
COMMENT ON COLUMN compliance_result.false_positive_category IS '误报分类 RULE/LIST/EVIDENCE/OTHER';
COMMENT ON COLUMN compliance_result.false_positive_review_id IS '关联 false_positive_review.review_id';

CREATE TABLE false_positive_review (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    review_id varchar(128) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    result_id varchar(128) NOT NULL,
    rule_id varchar(128) NOT NULL,
    rule_version varchar(64) NOT NULL,
    device_id_hash bytea NOT NULL,
    category varchar(32) NOT NULL
        CHECK (category IN ('RULE', 'LIST', 'EVIDENCE', 'OTHER')),
    reason varchar(500) NOT NULL,
    list_unblock_requested boolean NOT NULL DEFAULT false,
    list_id varchar(128),
    entry_id varchar(128),
    list_unblocked boolean NOT NULL DEFAULT false,
    list_unblock_count integer NOT NULL DEFAULT 0 CHECK (list_unblock_count >= 0),
    sample_id varchar(128) NOT NULL,
    improvement_id varchar(128) NOT NULL,
    marked_by varchar(128) NOT NULL,
    marked_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ck_false_positive_review_device_hmac_len CHECK (octet_length(device_id_hash) = 32),
    CONSTRAINT ck_false_positive_review_unblock CHECK (
        NOT list_unblock_requested
        OR (list_id IS NOT NULL AND entry_id IS NOT NULL)
    )
);

CREATE UNIQUE INDEX uk_false_positive_review_id
    ON false_positive_review (tenant_id, review_id);
CREATE UNIQUE INDEX uk_false_positive_review_result
    ON false_positive_review (tenant_id, region_id, result_id);
CREATE INDEX idx_false_positive_review_time
    ON false_positive_review (tenant_id, region_id, marked_at DESC, review_id);
CREATE INDEX idx_false_positive_review_rule
    ON false_positive_review (tenant_id, region_id, rule_id, rule_version, marked_at DESC);

COMMENT ON TABLE false_positive_review IS '检测结果误报复核记录（UC-05）；同一结果仅允许一次独立误报标记';
COMMENT ON COLUMN false_positive_review.review_id IS '误报复核业务 ID';
COMMENT ON COLUMN false_positive_review.reason IS '误报原因摘要，禁止 L3 明文与凭证';
COMMENT ON COLUMN false_positive_review.list_unblocked IS '是否已完成名单误命中动态解封';
COMMENT ON COLUMN false_positive_review.list_unblock_count IS '动态解封更新的名单条目数（多目标区域副本）';
COMMENT ON COLUMN false_positive_review.sample_id IS '反馈至样例库的样例 ID';
COMMENT ON COLUMN false_positive_review.improvement_id IS '生成的改进项 ID';

CREATE TABLE rule_sample (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    sample_id varchar(128) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    rule_id varchar(128) NOT NULL,
    rule_version varchar(64) NOT NULL,
    result_id varchar(128) NOT NULL,
    event_id varchar(128),
    device_id_hash bytea NOT NULL,
    expected_verdict varchar(16) NOT NULL
        CHECK (expected_verdict IN ('PASS', 'FAIL', 'UNKNOWN')),
    matched_evidence jsonb NOT NULL DEFAULT '[]'::jsonb,
    source varchar(32) NOT NULL DEFAULT 'FALSE_POSITIVE',
    reason varchar(500) NOT NULL,
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ck_rule_sample_device_hmac_len CHECK (octet_length(device_id_hash) = 32),
    CONSTRAINT ck_rule_sample_evidence_array CHECK (jsonb_typeof(matched_evidence) = 'array')
);

CREATE UNIQUE INDEX uk_rule_sample_id
    ON rule_sample (tenant_id, sample_id);
CREATE UNIQUE INDEX uk_rule_sample_result
    ON rule_sample (tenant_id, region_id, result_id);
CREATE INDEX idx_rule_sample_rule
    ON rule_sample (tenant_id, region_id, rule_id, rule_version, created_at DESC);

COMMENT ON TABLE rule_sample IS '规则回归样例库；误报复核反馈的样例 expected_verdict=PASS，仅存脱敏证据';
COMMENT ON COLUMN rule_sample.source IS '样例来源（FALSE_POSITIVE 等）';
COMMENT ON COLUMN rule_sample.matched_evidence IS '脱敏证据摘要数组，禁止 L3 明文';

CREATE TABLE improvement_item (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    improvement_id varchar(128) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    rule_id varchar(128) NOT NULL,
    rule_version varchar(64) NOT NULL,
    category varchar(32) NOT NULL
        CHECK (category IN ('RULE', 'LIST', 'EVIDENCE', 'OTHER')),
    status varchar(16) NOT NULL DEFAULT 'OPEN'
        CHECK (status IN ('OPEN', 'IN_PROGRESS', 'CLOSED')),
    summary varchar(500) NOT NULL,
    source_review_id varchar(128) NOT NULL,
    created_by varchar(128) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX uk_improvement_item_id
    ON improvement_item (tenant_id, improvement_id);
CREATE INDEX idx_improvement_item_status
    ON improvement_item (tenant_id, region_id, status, created_at DESC);

COMMENT ON TABLE improvement_item IS '误报复核生成的规则/名单改进项，供规则运营跟踪闭环';
COMMENT ON COLUMN improvement_item.source_review_id IS '来源 false_positive_review.review_id';

ALTER TABLE false_positive_review ENABLE ROW LEVEL SECURITY;
CREATE POLICY rls_false_positive_review_tenant_region ON false_positive_review
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE rule_sample ENABLE ROW LEVEL SECURITY;
CREATE POLICY rls_rule_sample_tenant_region ON rule_sample
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE improvement_item ENABLE ROW LEVEL SECURITY;
CREATE POLICY rls_improvement_item_tenant_region ON improvement_item
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );
