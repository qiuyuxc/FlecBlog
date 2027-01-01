INSERT INTO settings (key, value, "group", is_public) VALUES
('site_url', '', 'indexing', FALSE),
('indexnow.enabled', 'false', 'indexing', FALSE),
('indexnow.key', '', 'indexing', FALSE),
('baidu.enabled', 'false', 'indexing', FALSE),
('baidu.token', '', 'indexing', FALSE)
ON CONFLICT ("group", key) DO NOTHING;

-- 每篇文章、每个渠道只登记一次。处理结束后保留主键，避免编辑或重新发布时重复提交。
CREATE TABLE IF NOT EXISTS article_indexing (
    article_id BIGINT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    attempts SMALLINT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ,
    PRIMARY KEY (article_id, provider)
);
CREATE INDEX IF NOT EXISTS idx_article_indexing_due ON article_indexing (next_attempt_at)
    WHERE next_attempt_at IS NOT NULL;

-- 已经公开的文章跳过推送，定时文章在实际发布时间按当时的设置处理。
INSERT INTO article_indexing (article_id, provider, next_attempt_at)
SELECT a.id, split_part(s.key, '.', 1), CASE WHEN a.publish_time > NOW() THEN NOW() END
FROM articles a CROSS JOIN settings s
WHERE a.is_publish AND s."group" = 'indexing' AND s.key IN ('indexnow.enabled', 'baidu.enabled')
ON CONFLICT DO NOTHING;
