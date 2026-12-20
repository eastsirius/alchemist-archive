package backup

import (
	"encoding/json"
	"time"
)

// 文件变更类型。
const (
	ChangeAdded             = "added"
	ChangeModified          = "modified"
	ChangeDeleted           = "deleted"
	ChangeRenamed           = "renamed"
	ChangePermissionChanged = "permission_changed"
)

// 操作日志类型与状态。
const (
	OpArchiveCreate = "archive.create"
	OpArchiveUpdate = "archive.update"
	OpBackupCreate  = "backup.create"
	OpBackupDelete  = "backup.delete"

	StatusSuccess = "success"
	StatusFailed  = "failed"
)

// 备份触发类型。
const (
	TriggerManual    = "manual"
	TriggerScheduled = "scheduled"
)

// Stats 是某个版本的差异统计。
type Stats struct {
	TotalFiles             int64 `json:"total_files"`
	TotalSize              int64 `json:"total_size"`
	AddedCount             int64 `json:"added_count"`
	ModifiedCount          int64 `json:"modified_count"`
	DeletedCount           int64 `json:"deleted_count"`
	RenamedCount           int64 `json:"renamed_count"`
	PermissionChangedCount int64 `json:"permission_changed_count"`
	UnchangedCount         int64 `json:"unchanged_count"`
}

// Version 是备份数据库中的一个成功版本。
type Version struct {
	VersionNo         int64     `json:"version_no"`
	DirName           string    `json:"dir_name"`
	BackupAtMs        int64     `json:"backup_at_ms"`
	StartedAt         time.Time `json:"started_at"`
	FinishedAt        time.Time `json:"finished_at"`
	TriggerType       string    `json:"trigger_type"`
	OperatorID        int64     `json:"operator_id"`
	OperatorName      string    `json:"operator_name"`
	PhysicalFileCount int64     `json:"physical_file_count"`
	PhysicalFileSize  int64     `json:"physical_file_size"`
	Stats
}

// FileRecord 是 files 表中的一条当前文件记录。
type FileRecord struct {
	ID             int64
	RelPath        string
	Size           int64
	FileHash       string
	BirthTimeNS    int64
	MtimeNS        int64
	Mode           uint32
	ContentVersion int64
	StoragePath    string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// DirEntry 是版本虚拟目录中的一个条目。
type DirEntry struct {
	Name           string
	Path           string
	Type           string // dir / file
	Size           int64
	MtimeNS        int64
	Mode           uint32
	FileHash       string
	ContentVersion int64
}

// FileChange 是 file_changes 表中的一条版本变更记录。
type FileChange struct {
	ID             int64     `json:"id"`
	VersionNo      int64     `json:"version_no"`
	ChangeType     string    `json:"change_type"`
	Path           string    `json:"path"`
	OldPath        string    `json:"old_path"`
	Size           int64     `json:"size"`
	FileHash       string    `json:"file_hash"`
	ContentVersion int64     `json:"content_version"`
	Mode           uint32    `json:"mode"`
	OldMode        uint32    `json:"old_mode"`
	CreatedAt      time.Time `json:"created_at"`
}

// OperationLog 是操作历史记录。
type OperationLog struct {
	ID           int64           `json:"id"`
	OpType       string          `json:"op_type"`
	VersionNo    *int64          `json:"version_no"`
	Status       string          `json:"status"`
	OperatorID   int64           `json:"operator_id"`
	OperatorName string          `json:"operator_name"`
	Detail       json.RawMessage `json:"detail"`
	ErrorMessage string          `json:"error_message"`
	CreatedAt    time.Time       `json:"created_at"`
}

func addOperationMeta(detail map[string]any, triggerType string, taskID int64, taskName string, taskRunID int64) map[string]any {
	if detail == nil {
		detail = map[string]any{}
	}
	if triggerType == "" {
		triggerType = TriggerManual
	}
	detail["trigger_type"] = triggerType
	if taskID > 0 {
		detail["task_id"] = taskID
	}
	if taskName != "" {
		detail["task_name"] = taskName
	}
	if taskRunID > 0 {
		detail["task_run_id"] = taskRunID
	}
	return detail
}

// LogInput 用于写入操作日志。
type LogInput struct {
	OpType       string
	VersionNo    *int64
	Status       string
	OperatorID   int64
	OperatorName string
	Detail       any
	ErrorMessage string
	CreatedAt    time.Time
}
