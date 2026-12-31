INSERT INTO settings (key, value, "group", is_public) VALUES
('comment_require_login', 'true', 'basic', TRUE),
('uptime_kuma_url', '', 'basic', FALSE)
ON CONFLICT ("group", key) DO NOTHING;
