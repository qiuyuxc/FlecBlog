INSERT INTO settings (key, value, "group", is_public) VALUES
('allow_email_registration', 'true', 'basic', TRUE),
('allow_oauth_registration', 'true', 'basic', TRUE),
('require_email_verification', 'true', 'basic', TRUE)
ON CONFLICT ("group", key) DO NOTHING;

ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified BOOLEAN NOT NULL DEFAULT FALSE;

-- 历史验证码仅用于找回密码。每个邮箱只保留一条注册验证码，存储其 bcrypt 摘要。
ALTER TABLE verifications ADD COLUMN IF NOT EXISTS purpose VARCHAR(20) NOT NULL DEFAULT 'password_reset';
ALTER TABLE verifications ALTER COLUMN code TYPE VARCHAR(64);
CREATE UNIQUE INDEX IF NOT EXISTS idx_registration_email ON verifications (email) WHERE purpose = 'registration';
