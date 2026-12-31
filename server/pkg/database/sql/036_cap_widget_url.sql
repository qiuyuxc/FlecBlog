-- 升级时保留已启用 Cap 的站点原有的备用源，避免仅提供 API 的实例无法登录。
-- 新安装默认只加载自托管资源。管理员清空后，后续启动不会重新填入。
INSERT INTO settings (key, value, "group", is_public)
SELECT 'cap.widget_url',
       CASE WHEN value = 'cap' THEN 'https://cdn.jsdelivr.net/npm/cap-widget@0.1.71' ELSE '' END,
       'captcha', FALSE
FROM settings WHERE "group" = 'captcha' AND key = 'provider'
ON CONFLICT ("group", key) DO NOTHING;
