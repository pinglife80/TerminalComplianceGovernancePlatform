-- M3-04 名单 PostgreSQL 持久化：跨区域读取与写入 RLS 策略调整。
-- 设计依据：系统设计 §5.6、§8.3；STD-DATA-001 §4/§5；STD-BE-001 §7。
--
-- 语义：
--   list / list_import_report 为租户级元数据（不含 L3 明文；条目值仅以密文与 HMAC 存于 list_entry）。
--   读取按租户隔离：同一租户内目标区域依据 target_regions 判断作用域，非目标区域仍由业务层返回 403；
--   写入仍要求 region_id 与会话 tcgp.region_id 一致，确保只有归属区域可创建/更新名单与导入回执。
--   list_entry / list_version_key 维持 V12 的严格 (tenant_id, region_id) 隔离：Store 对每个目标区域
--   副本在事务内设置对应 tcgp.region_id 后写入/读取，非目标区域不可见且不可解封。
--
-- 回滚：先恢复 V12 原策略（list 与 list_import_report USING 同时要求 region_id = 当前区域），
-- 再回退应用版本；回退前须确认无跨域读取依赖且名单写入已回滚为单区域副本模式。

DROP POLICY IF EXISTS rls_list_tenant_region ON list;
CREATE POLICY rls_list_tenant_region ON list
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );

DROP POLICY IF EXISTS rls_list_import_report_tenant_region ON list_import_report;
CREATE POLICY rls_list_import_report_tenant_region ON list_import_report
    USING (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
        AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid
    );
