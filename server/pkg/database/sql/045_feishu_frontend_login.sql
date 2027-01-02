-- 企业自建应用默认仅向后台名单开放，博客登录由站长单独开启。
INSERT INTO settings (key, value, "group", is_public) VALUES
('feishu.frontend_enabled', 'false', 'oauth', TRUE),
('feishu.frontend_hint', '', 'oauth', TRUE)
ON CONFLICT ("group", key) DO NOTHING;
