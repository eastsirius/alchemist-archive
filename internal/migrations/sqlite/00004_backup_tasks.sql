-- +goose Up
CREATE TABLE backup_tasks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 1,
    trigger_type TEXT NOT NULL,
    interval_minutes INTEGER NOT NULL DEFAULT 0,
    start_at DATETIME,
    time_of_day TEXT NOT NULL DEFAULT '',
    weekdays TEXT NOT NULL DEFAULT '[]',
    month_days TEXT NOT NULL DEFAULT '[]',
    next_run_at DATETIME,
    last_run_at DATETIME,
    created_by INTEGER NOT NULL DEFAULT 0,
    updated_by INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE UNIQUE INDEX idx_backup_tasks_name ON backup_tasks (name);
CREATE INDEX idx_backup_tasks_next_run ON backup_tasks (enabled, next_run_at);

CREATE TABLE backup_task_archives (
    task_id INTEGER NOT NULL,
    archive_id INTEGER NOT NULL,
    PRIMARY KEY (task_id, archive_id)
);

CREATE INDEX idx_backup_task_archives_archive ON backup_task_archives (archive_id);

CREATE TABLE backup_task_stages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id INTEGER NOT NULL,
    position INTEGER NOT NULL,
    duration_days INTEGER NOT NULL,
    interval_days INTEGER NOT NULL DEFAULT 0
);

CREATE UNIQUE INDEX idx_backup_task_stages_pos ON backup_task_stages (task_id, position);
CREATE INDEX idx_backup_task_stages_task ON backup_task_stages (task_id);

-- +goose Down
DROP TABLE IF EXISTS backup_task_stages;
DROP TABLE IF EXISTS backup_task_archives;
DROP TABLE IF EXISTS backup_tasks;
