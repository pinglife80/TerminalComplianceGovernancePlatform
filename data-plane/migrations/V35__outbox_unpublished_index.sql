-- V35: 加速 Outbox 待发布批次读取与同设备顺序检查，避免随已发布历史增长对 outbox 全表/历史扫描（FR-DET-01）。
CREATE INDEX idx_outbox_unpublished_created
    ON outbox (tenant_id, region_id, created_at, id)
    WHERE published_at IS NULL;
