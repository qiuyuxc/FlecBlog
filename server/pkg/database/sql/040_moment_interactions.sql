-- 019 将目标收窄为文章和页面。旧版动态页留言保留原目标，新评论使用动态 ID。
ALTER TABLE comments DROP CONSTRAINT IF EXISTS chk_comments_target_type;
ALTER TABLE comments ADD CONSTRAINT chk_comments_target_type
    CHECK (target_type IN ('article', 'page', 'moment'));

CREATE TABLE IF NOT EXISTS moment_likes (
    moment_id BIGINT NOT NULL REFERENCES moments(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (moment_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_moment_likes_user ON moment_likes (user_id);
