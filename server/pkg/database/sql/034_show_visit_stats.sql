INSERT INTO settings (key, value, "group", is_public) VALUES
('show_visit_stats', 'true', 'basic', TRUE)
ON CONFLICT ("group", key) DO NOTHING;
