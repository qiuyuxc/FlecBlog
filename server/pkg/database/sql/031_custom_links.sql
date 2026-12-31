-- 自定义页面和跳转链接共用 path 的唯一约束，暂停期间也保留路径。
ALTER TABLE custom_pages
    ADD COLUMN IF NOT EXISTS target_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS redirect_count BIGINT NOT NULL DEFAULT 0;
