-- +goose Up
CREATE TABLE backup_runs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id INTEGER NOT NULL DEFAULT 0,
    task_name TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    started_at DATETIME NOT NULL,
    finished_at DATETIME,
    error_message TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL
);

CREATE INDEX idx_backup_runs_started ON backup_runs (started_at);
CREATE INDEX idx_backup_runs_status ON backup_runs (status);

CREATE TABLE backup_run_archives (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id INTEGER NOT NULL,
    archive_id INTEGER NOT NULL,
    archive_name TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'pending',
    error_message TEXT NOT NULL DEFAULT ''
);

CREATE INDEX idx_backup_run_archives_run ON backup_run_archives (run_id);
CREATE INDEX idx_backup_run_archives_archive ON backup_run_archives (archive_id);

CREATE TABLE backup_run_archive_records (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id INTEGER NOT NULL,
    archive_id INTEGER NOT NULL,
    operation_log_id INTEGER NOT NULL DEFAULT 0,
    action TEXT NOT NULL,
    status TEXT NOT NULL,
    trigger_type TEXT NOT NULL DEFAULT 'scheduled',
    version_no INTEGER,
    versions_json TEXT NOT NULL DEFAULT '[]',
    operator_id INTEGER NOT NULL DEFAULT 0,
    operator_name TEXT NOT NULL DEFAULT '',
    detail_json TEXT NOT NULL DEFAULT '{}',
    error_message TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL
);

CREATE INDEX idx_backup_run_archive_records_run ON backup_run_archive_records (run_id);
CREATE INDEX idx_backup_run_archive_records_archive ON backup_run_archive_records (archive_id);
CREATE INDEX idx_backup_run_archive_records_created ON backup_run_archive_records (created_at);

-- +goose Down
DROP TABLE IF EXISTS backup_run_archive_records;
DROP TABLE IF EXISTS backup_run_archives;
DROP TABLE IF EXISTS backup_runs;
