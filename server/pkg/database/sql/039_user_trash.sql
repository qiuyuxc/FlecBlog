-- 仅新移入回收站的账号保留邮箱。旧版本删除时已释放邮箱并追加四位随机后缀。
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_reserved BOOLEAN NOT NULL DEFAULT FALSE;
UPDATE users
SET email = regexp_replace(email, '_[a-z0-9]{4}$', ''),
    has_password = FALSE, email_verified = FALSE, token_version = token_version + 1
WHERE deleted_at IS NOT NULL AND NOT is_enabled AND password = ''
    AND email ~ '@[^@]+_[a-z0-9]{4}$';

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_reserved_email ON users (email)
    WHERE deleted_at IS NULL OR email_reserved;
