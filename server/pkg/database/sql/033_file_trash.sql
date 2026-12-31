ALTER TABLE files
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS restored_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_files_trash ON files (deleted_at, id) WHERE deleted_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_files_trash_path ON files (file_path) WHERE deleted_at IS NOT NULL;

INSERT INTO settings (key, value, "group", is_public)
VALUES ('trash_retention_days', '7', 'upload', FALSE)
ON CONFLICT ("group", key) DO NOTHING;
