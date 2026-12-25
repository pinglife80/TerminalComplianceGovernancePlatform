-- M3-08 报表订阅投递通道扩展：支持 EMAIL（SMTP 聚合摘要邮件）与 IM（签名 Webhook）。
ALTER TABLE report_subscription
    DROP CONSTRAINT IF EXISTS ck_report_subscription_target;

ALTER TABLE report_subscription
    ADD CONSTRAINT ck_report_subscription_target CHECK (
        (channel = 'LOG' AND target IS NULL)
        OR (channel IN ('WEBHOOK', 'IM') AND target IS NOT NULL AND length(target) > 0)
        OR (channel = 'EMAIL' AND target IS NOT NULL AND length(target) > 0)
    );

COMMENT ON COLUMN report_subscription.channel IS
    '投递通道：LOG 仅写日志摘要；WEBHOOK/IM 投递聚合 JSON（HMAC 签名）；EMAIL 发送聚合摘要邮件';
COMMENT ON COLUMN report_subscription.target IS
    'WEBHOOK/IM 地址或 EMAIL 收件人列表；LOG 通道为空；禁止写入凭证明文';
