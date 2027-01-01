ALTER TABLE users ADD COLUMN IF NOT EXISTS gitee_id VARCHAR(50) DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_gitee_id ON users (gitee_id)
    WHERE gitee_id <> '' AND deleted_at IS NULL;

INSERT INTO settings (key, value, "group", is_public) VALUES
('gitee.enabled', 'false', 'oauth', TRUE),
('gitee.client_id', '', 'oauth', FALSE),
('gitee.client_secret', '', 'oauth', FALSE),
('gitee.redirect_url', '', 'oauth', FALSE),
('oidc.icon', '', 'oauth', TRUE)
ON CONFLICT ("group", key) DO NOTHING;
