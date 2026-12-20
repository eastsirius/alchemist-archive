-- +goose Up
DROP INDEX IF EXISTS idx_archives_backup_dir;
ALTER TABLE archives DROP COLUMN backup_dir;
DELETE FROM app_settings WHERE key = 'archive_root';

-- +goose Down
ALTER TABLE archives ADD COLUMN backup_dir TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_archives_backup_dir ON archives (backup_dir);
