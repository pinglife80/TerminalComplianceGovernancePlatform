-- M3-04 名单高级能力：名单定义、条目、版本 DEK 区域封装与导入回执。
-- 设计依据：系统设计 §5.6、§7.2、§8.3；STD-DATA-001 §4/§5/§9；STD-BE-001 §7。
--
-- 敏感字段约定：
--   list_entry.value_cipher 为 L3 条目值的 AES-256-GCM 密文（区域 DEK 加密，明文不落库）；
--   list_entry.value_hmac   为按 KDF(租户主密钥, region_id) 派生盐计算的 HMAC-SHA256 索引（32 字节）；
--   list_version_key.wrapped_dek 仅保存按目标区域 KEK 封装的 DEK 密文，禁止保存 DEK 明文；
--   所有条目明文只在区域进程内存解封后用于匹配，不写日志、不写中间存储。
--
-- 行级安全：应用连接必须在事务内设置 tcgp.tenant_id 与 tcgp.region_id；
-- 迁移账号为表 owner 默认绕过 RLS，生产应用账号不得使用 owner；未设置会话变量时策略默认拒绝。
--
-- 回滚：按 list_import_report -> list_version_key -> list_entry -> list 顺序删除；
-- 删除前须确认审计留存（180 天热数据 + 归档策略）与区域退出密钥废止流程已完成。
-- 保留策略：条目按 expire_at/state 回收（状态置 EXPIRED 后按租户保留策略归档或清理）；
-- 导入回执随名单审计留存，不保存任何 L3 明文。

CREATE TABLE list (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    list_id varchar(128) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    name varchar(128) NOT NULL,
    match_type varchar(16) NOT NULL
        CHECK (match_type IN ('EXACT', 'WILDCARD', 'REGEX', 'CIDR')),
    target_regions uuid[] NOT NULL DEFAULT '{}'::uuid[],
    state varchar(16) NOT NULL DEFAULT 'ACTIVE'
        CHECK (state IN ('ACTIVE', 'EXPIRED', 'DISABLED')),
    source varchar(64) NOT NULL DEFAULT 'MANUAL',
    description varchar(500),
    effective_from timestamptz,
    effective_until timestamptz,
    expire_at timestamptz,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    current_dek_version integer NOT NULL DEFAULT 1 CHECK (current_dek_version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by varchar(128) NOT NULL DEFAULT 'system',
    updated_by varchar(128) NOT NULL DEFAULT 'system',
    deleted_at timestamptz,
    CONSTRAINT ck_list_window CHECK (
        effective_from IS NULL OR effective_until IS NULL OR effective_from < effective_until
    ),
    CONSTRAINT ck_list_target_regions CHECK (array_length(target_regions, 1) IS NOT NULL)
);

CREATE UNIQUE INDEX uk_list_list ON list (tenant_id, list_id);
CREATE UNIQUE INDEX uk_list_tenant_name ON list (tenant_id, name) WHERE deleted_at IS NULL;
CREATE INDEX idx_list_region_state ON list (tenant_id, region_id, state, updated_at DESC);
CREATE INDEX idx_list_target_regions ON list USING gin (target_regions);

COMMENT ON TABLE list IS '名单定义；归属 region_id 管理，target_regions 决定跨域生效目标区域';
COMMENT ON COLUMN list.list_id IS '业务名单 ID，租户内唯一';
COMMENT ON COLUMN list.region_id IS '名单归属管理区域，RLS 数据域字段';
COMMENT ON COLUMN list.target_regions IS '目标生效区域列表；DEK 按这些区域的 KEK 分别封装';
COMMENT ON COLUMN list.match_type IS '默认匹配类型 EXACT/WILDCARD/REGEX/CIDR';
COMMENT ON COLUMN list.state IS 'ACTIVE/EXPIRED/DISABLED，到期回收任务更新';
COMMENT ON COLUMN list.source IS '来源标记（人工/导入/自动拉黑/临时放行等），用于审计';
COMMENT ON COLUMN list.effective_from IS '生效窗口起点，空表示立即生效';
COMMENT ON COLUMN list.effective_until IS '生效窗口终点（不含），空表示长期';
COMMENT ON COLUMN list.expire_at IS '到期时间（不含），到期后条目不再命中并可回收';
COMMENT ON COLUMN list.version IS '配置/内容单调版本，用于布隆过滤器与区域缓存失效联动';
COMMENT ON COLUMN list.current_dek_version IS '当前写入条目使用的 DEK 版本；历史版本保留用于读取旧条目';
COMMENT ON COLUMN list.deleted_at IS '软删除时间';

CREATE TABLE list_entry (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    entry_id varchar(128) NOT NULL,
    list_id uuid NOT NULL REFERENCES list (id) ON DELETE CASCADE,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    match_type varchar(16) NOT NULL
        CHECK (match_type IN ('EXACT', 'WILDCARD', 'REGEX', 'CIDR')),
    value_cipher bytea NOT NULL,
    value_hmac bytea NOT NULL,
    source varchar(64) NOT NULL DEFAULT 'MANUAL',
    state varchar(16) NOT NULL DEFAULT 'ACTIVE'
        CHECK (state IN ('ACTIVE', 'EXPIRED', 'DISABLED')),
    reason varchar(500),
    expire_at timestamptz,
    effective_from timestamptz,
    effective_until timestamptz,
    list_version bigint NOT NULL DEFAULT 1,
    dek_version integer NOT NULL DEFAULT 1 CHECK (dek_version > 0),
    expired_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by varchar(128) NOT NULL DEFAULT 'system',
    updated_by varchar(128) NOT NULL DEFAULT 'system',
    CONSTRAINT ck_list_entry_hmac_len CHECK (octet_length(value_hmac) = 32),
    CONSTRAINT ck_list_entry_cipher_len CHECK (octet_length(value_cipher) > 0),
    CONSTRAINT ck_list_entry_window CHECK (
        effective_from IS NULL OR effective_until IS NULL OR effective_from < effective_until
    )
);

CREATE UNIQUE INDEX uk_list_entry_entry
    ON list_entry (tenant_id, region_id, list_id, entry_id);
CREATE UNIQUE INDEX uk_list_entry_value
    ON list_entry (tenant_id, region_id, list_id, match_type, value_hmac);
CREATE INDEX idx_list_entry_expire
    ON list_entry (tenant_id, region_id, list_id, state, expire_at);
CREATE INDEX idx_list_entry_effective_until
    ON list_entry (tenant_id, region_id, state, effective_until);
CREATE INDEX idx_list_entry_hmac
    ON list_entry (tenant_id, region_id, match_type, value_hmac);

COMMENT ON TABLE list_entry IS '名单条目区域内副本；明文仅在区域内存解封匹配，库中只存密文与 HMAC';
COMMENT ON COLUMN list_entry.entry_id IS '业务条目 ID，同一逻辑条目在各目标区域副本一致';
COMMENT ON COLUMN list_entry.list_id IS '所属名单 UUID 外键';
COMMENT ON COLUMN list_entry.tenant_id IS '租户数据域字段，RLS 强制';
COMMENT ON COLUMN list_entry.region_id IS '目标区域数据域字段，RLS 强制；非目标区域不存在条目';
COMMENT ON COLUMN list_entry.value_cipher IS 'L3 条目值 AES-256-GCM 密文（区域 DEK + 区域 AAD），禁止明文';
COMMENT ON COLUMN list_entry.value_hmac IS 'L3 条目值确定性 HMAC-SHA256 索引（32 字节），仅用于关联/唯一约束，不等同机密性保护';
COMMENT ON COLUMN list_entry.source IS '来源（自动拉黑/人工/导入/临时放行等），用于审计与动态解封';
COMMENT ON COLUMN list_entry.state IS 'ACTIVE/EXPIRED/DISABLED；到期或解封后不再命中';
COMMENT ON COLUMN list_entry.reason IS '解封/临时放行原因，脱敏摘要，禁止 L3 明文与凭证';
COMMENT ON COLUMN list_entry.expire_at IS '条目到期时间（不含）；到期后不再命中并由回收任务置 EXPIRED';
COMMENT ON COLUMN list_entry.effective_from IS '条目生效窗口起点';
COMMENT ON COLUMN list_entry.effective_until IS '条目生效窗口终点（不含）';
COMMENT ON COLUMN list_entry.dek_version IS '加密该条目的名单 DEK 版本，支持 DEK 轮换后历史条目读取';
COMMENT ON COLUMN list_entry.expired_at IS '到期回收执行时间';

CREATE TABLE list_version_key (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    list_id uuid NOT NULL REFERENCES list (id) ON DELETE CASCADE,
    list_version bigint NOT NULL,
    dek_version integer NOT NULL CHECK (dek_version > 0),
    region_id uuid NOT NULL,
    key_id varchar(256) NOT NULL,
    kms_version varchar(64) NOT NULL,
    wrapped_dek bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ck_list_version_key_wrapped_len CHECK (octet_length(wrapped_dek) > 0)
);

CREATE UNIQUE INDEX uk_list_version_key
    ON list_version_key (tenant_id, list_id, dek_version, region_id);
CREATE INDEX idx_list_version_key_region
    ON list_version_key (tenant_id, region_id, kms_version);

COMMENT ON TABLE list_version_key IS '名单 DEK 按目标区域 KEK 封装的版本记录；DEK 与明文均不落盘';
COMMENT ON COLUMN list_version_key.list_version IS '创建该 DEK 时对应名单版本';
COMMENT ON COLUMN list_version_key.dek_version IS '名单 DEK 版本；轮换后保留旧版本供历史条目读取';
COMMENT ON COLUMN list_version_key.region_id IS '目标区域 KEK 隔离域，非目标区域无记录且无法解封';
COMMENT ON COLUMN list_version_key.key_id IS 'KMS 中区域 KEK 的密钥域 ID';
COMMENT ON COLUMN list_version_key.kms_version IS '封装时 KEK 版本，支持 KEK 轮换后的历史解封';
COMMENT ON COLUMN list_version_key.wrapped_dek IS 'KMS 返回的封装 DEK 密文，禁止写入 DEK 明文';

CREATE TABLE list_import_report (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id varchar(128) NOT NULL,
    tenant_id uuid NOT NULL,
    region_id uuid NOT NULL,
    list_id uuid NOT NULL REFERENCES list (id) ON DELETE CASCADE,
    format varchar(16) NOT NULL CHECK (format IN ('CSV', 'TSV', 'JSON', 'XLSX')),
    mode varchar(16) NOT NULL CHECK (mode IN ('CREATE', 'UPDATE', 'SKIP')),
    total integer NOT NULL DEFAULT 0 CHECK (total >= 0),
    created_count integer NOT NULL DEFAULT 0 CHECK (created_count >= 0),
    updated_count integer NOT NULL DEFAULT 0 CHECK (updated_count >= 0),
    skipped_count integer NOT NULL DEFAULT 0 CHECK (skipped_count >= 0),
    failed_count integer NOT NULL DEFAULT 0 CHECK (failed_count >= 0),
    errors jsonb NOT NULL DEFAULT '[]'::jsonb,
    imported_by varchar(128) NOT NULL,
    imported_at timestamptz NOT NULL DEFAULT now(),
    list_version bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX uk_list_import_report
    ON list_import_report (tenant_id, list_id, report_id);
CREATE INDEX idx_list_import_report_time
    ON list_import_report (tenant_id, region_id, imported_at DESC);

COMMENT ON TABLE list_import_report IS '名单批量导入结果回执，逐行错误仅记录行号/字段/原因，不含 L3 明文';
COMMENT ON COLUMN list_import_report.errors IS '导入错误回执 JSON 数组 [{row,field,reason}]，敏感值必须脱敏';
COMMENT ON COLUMN list_import_report.imported_by IS '导入操作者，用于审计关联';
COMMENT ON COLUMN list_import_report.list_version IS '导入完成后名单版本';

ALTER TABLE list ENABLE ROW LEVEL SECURITY;
CREATE POLICY rls_list_tenant_region ON list
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE list_entry ENABLE ROW LEVEL SECURITY;
CREATE POLICY rls_list_entry_tenant_region ON list_entry
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE list_version_key ENABLE ROW LEVEL SECURITY;
CREATE POLICY rls_list_version_key_tenant_region ON list_version_key
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

ALTER TABLE list_import_report ENABLE ROW LEVEL SECURITY;
CREATE POLICY rls_list_import_report_tenant_region ON list_import_report
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );
