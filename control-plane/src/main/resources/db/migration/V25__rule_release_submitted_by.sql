-- G2-32 / Task 29 规则发布审批分离：记录规则发布提交人，用于发布人≠审批人校验。
SET lock_timeout = '5s';
SET statement_timeout = '30s';

ALTER TABLE rule_release ADD COLUMN IF NOT EXISTS submitted_by varchar(256);

COMMENT ON COLUMN rule_release.submitted_by IS
    '规则发布提交人（X-User-Id）；用于发布后审批的发布人与审批人分离校验';
