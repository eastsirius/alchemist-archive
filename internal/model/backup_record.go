package model

import "time"

const (
	BackupRunStatusRunning       = "running"
	BackupRunStatusSuccess       = "success"
	BackupRunStatusPartialFailed = "partial_failed"
	BackupRunStatusFailed        = "failed"

	BackupRunArchiveStatusPending = "pending"
	BackupRunArchiveStatusSuccess = "success"
	BackupRunArchiveStatusFailed  = "failed"
	BackupRunArchiveStatusSkipped = "skipped"

	BackupRecordActionCreate = "backup_create"
	BackupRecordActionDelete = "backup_delete"
)

// BackupRun 是一次备份任务执行记录。
type BackupRun struct {
	ID           int64      `gorm:"primaryKey" json:"id"`
	TaskID       int64      `gorm:"not null;default:0" json:"task_id"`
	TaskName     string     `gorm:"size:64;not null;default:''" json:"task_name"`
	Status       string     `gorm:"size:16;not null" json:"status"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	ErrorMessage string     `gorm:"size:1024;not null;default:''" json:"error_message"`
	CreatedAt    time.Time  `json:"created_at"`
}

// BackupRunArchive 是一次任务执行中关联档案库的执行记录。
type BackupRunArchive struct {
	ID           int64  `gorm:"primaryKey" json:"id"`
	RunID        int64  `gorm:"not null;index" json:"run_id"`
	ArchiveID    int64  `gorm:"not null;index" json:"archive_id"`
	ArchiveName  string `gorm:"size:64;not null;default:''" json:"archive_name"`
	Position     int    `gorm:"not null;default:0" json:"position"`
	Status       string `gorm:"size:16;not null;default:'pending'" json:"status"`
	ErrorMessage string `gorm:"size:1024;not null;default:''" json:"error_message"`
}

// BackupRunArchiveRecord 是任务执行记录下关联的档案库备份记录快照。
type BackupRunArchiveRecord struct {
	ID             int64     `gorm:"primaryKey" json:"id"`
	RunID          int64     `gorm:"not null;index" json:"run_id"`
	ArchiveID      int64     `gorm:"not null;index" json:"archive_id"`
	OperationLogID int64     `gorm:"not null;default:0" json:"operation_log_id"`
	Action         string    `gorm:"size:32;not null" json:"action"`
	Status         string    `gorm:"size:16;not null" json:"status"`
	TriggerType    string    `gorm:"size:16;not null;default:'scheduled'" json:"trigger_type"`
	VersionNo      *int64    `json:"version_no"`
	VersionsJSON   string    `gorm:"not null;default:'[]'" json:"versions_json"`
	OperatorID     int64     `gorm:"not null;default:0" json:"operator_id"`
	OperatorName   string    `gorm:"size:128;not null;default:''" json:"operator_name"`
	DetailJSON     string    `gorm:"not null;default:'{}'" json:"detail_json"`
	ErrorMessage   string    `gorm:"size:1024;not null;default:''" json:"error_message"`
	CreatedAt      time.Time `json:"created_at"`
}
