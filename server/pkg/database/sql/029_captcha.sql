INSERT INTO settings (key, value, "group", is_public) VALUES
('provider', 'off', 'captcha', TRUE),
('aliyun.region', 'cn', 'captcha', FALSE),
('aliyun.prefix', '', 'captcha', FALSE),
('aliyun.scene_id', '', 'captcha', FALSE),
('aliyun.access_key_id', '', 'captcha', FALSE),
('aliyun.access_key_secret', '', 'captcha', FALSE),
('cap.endpoint', '', 'captcha', FALSE),
('cap.secret', '', 'captcha', FALSE),
('geetest.captcha_id', '', 'captcha', FALSE),
('geetest.captcha_key', '', 'captcha', FALSE)
ON CONFLICT ("group", key) DO NOTHING;

CREATE TABLE IF NOT EXISTS captcha_tickets (
    digest BYTEA PRIMARY KEY,
    provider VARCHAR(20) NOT NULL,
    ip VARCHAR(45) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_captcha_expires ON captcha_tickets (expires_at);
