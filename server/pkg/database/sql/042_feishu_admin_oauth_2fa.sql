-- 飞书身份限定在企业和应用内，与旧版通知机器人的 OpenID 分开保存。
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS feishu_id VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS two_factor_secret TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS two_factor_recovery TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS two_factor_step BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS two_factor_failures INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS two_factor_retry_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_feishu_id ON users (feishu_id)
    WHERE feishu_id <> '' AND deleted_at IS NULL;

INSERT INTO settings (key, value, "group", is_public) VALUES
('feishu.enabled', 'false', 'oauth', TRUE),
('feishu.app_id', '', 'oauth', FALSE),
('feishu.app_secret', '', 'oauth', FALSE),
('feishu.tenant_key', '', 'oauth', FALSE),
('feishu.redirect_url', '', 'oauth', FALSE),
('admin_providers', 'feishu', 'oauth', FALSE)
ON CONFLICT ("group", key) DO NOTHING;
