CREATE TABLE IF NOT EXISTS announcements (
    id BIGSERIAL PRIMARY KEY,
    title VARCHAR(120) NOT NULL DEFAULT '',
    content TEXT NOT NULL,
    is_publish BOOLEAN NOT NULL DEFAULT FALSE,
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 同一事务中取走旧配置，升级重试时不会重复创建公告。
WITH previous AS (
    DELETE FROM theme_configs WHERE key = 'announcement'
    RETURNING value, created_at, updated_at
)
INSERT INTO announcements (content, is_publish, published_at, created_at, updated_at)
SELECT value, TRUE, updated_at, created_at, updated_at
FROM previous WHERE btrim(value) <> '';
