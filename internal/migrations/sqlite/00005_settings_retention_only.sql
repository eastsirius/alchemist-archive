-- +goose Up
DELETE FROM app_settings WHERE key IN ('app_name', 'archive_root');

-- +goose Down
INSERT OR IGNORE INTO app_settings (key, value, updated_by, updated_at)
VALUES ('app_name', '炼金术师的档案室', 0, CURRENT_TIMESTAMP);
