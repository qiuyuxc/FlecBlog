-- 保留下单时的文章标题。旧订单没有登录信息时仍可按订单号对账。
ALTER TABLE epay_orders ADD COLUMN IF NOT EXISTS article_title TEXT NOT NULL DEFAULT '';
ALTER TABLE epay_orders ADD COLUMN IF NOT EXISTS user_id BIGINT REFERENCES users(id) ON DELETE SET NULL;
UPDATE epay_orders o SET article_title = a.title FROM articles a
WHERE o.article_id = a.id AND o.article_title = '';
CREATE INDEX IF NOT EXISTS idx_epay_orders_created ON epay_orders (created_at DESC, order_no);
