CREATE TABLE IF NOT EXISTS lotteries (
    id BIGSERIAL PRIMARY KEY,
    title VARCHAR(100) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    prize VARCHAR(160) NOT NULL,
    winner_count INTEGER NOT NULL CHECK (winner_count BETWEEN 1 AND 100),
    is_publish BOOLEAN NOT NULL DEFAULT FALSE,
    draw_at TIMESTAMPTZ,
    drawn_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_lotteries_due ON lotteries (draw_at)
    WHERE is_publish AND drawn_at IS NULL AND draw_at IS NOT NULL;

CREATE TABLE IF NOT EXISTS lottery_entries (
    id BIGSERIAL PRIMARY KEY,
    lottery_id BIGINT NOT NULL REFERENCES lotteries(id) ON DELETE CASCADE,
    user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    is_winner BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE (lottery_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_lottery_entries_results ON lottery_entries (lottery_id, is_winner DESC, id);
