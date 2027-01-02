INSERT INTO settings (key, value, "group", is_public) VALUES
('enabled', 'false', 'epay', TRUE),
('gateway', '', 'epay', FALSE),
('pid', '', 'epay', FALSE),
('merchant_key', '', 'epay', FALSE),
('pay_type', '', 'epay', FALSE)
ON CONFLICT ("group", key) DO NOTHING;

CREATE TABLE IF NOT EXISTS epay_orders (
    order_no VARCHAR(32) PRIMARY KEY,
    article_id BIGINT REFERENCES articles(id) ON DELETE SET NULL,
    pid VARCHAR(64) NOT NULL,
    pay_type VARCHAR(32) NOT NULL,
    amount_cents INTEGER NOT NULL CHECK (amount_cents > 0),
    trade_no VARCHAR(96),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    paid_at TIMESTAMPTZ,
    UNIQUE (pid, trade_no)
);
