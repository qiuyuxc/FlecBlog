-- 酷狗概念版独立保存一份站长授权，切换播放器来源时可分别撤销。
CREATE TABLE IF NOT EXISTS kugou_authorizations (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    owner_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    revision VARCHAR(64) NOT NULL,
    credential TEXT NOT NULL,
    connected BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ,
    CHECK (connected = (expires_at IS NULL))
);
