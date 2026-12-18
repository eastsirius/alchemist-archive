-- +goose Up
CREATE TABLE archives (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    data_dir TEXT NOT NULL,
    backup_dir TEXT NOT NULL,
    last_version INTEGER NOT NULL DEFAULT 0,
    last_backup_at DATETIME,
    last_backup_status TEXT NOT NULL DEFAULT '',
    last_backup_error TEXT NOT NULL DEFAULT '',
    created_by INTEGER NOT NULL DEFAULT 0,
    updated_by INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE UNIQUE INDEX idx_archives_name ON archives (name);
CREATE UNIQUE INDEX idx_archives_backup_dir ON archives (backup_dir);

-- +goose Down
DROP TABLE IF EXISTS archives;
