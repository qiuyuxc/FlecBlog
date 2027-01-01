-- 单个站点只有一份播放器授权，扫码中的记录和已授权记录互斥。
CREATE TABLE IF NOT EXISTS netease_authorizations (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    owner_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    revision VARCHAR(64) NOT NULL,
    credential TEXT NOT NULL,
    connected BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ,
    CHECK (connected = (expires_at IS NULL))
);
