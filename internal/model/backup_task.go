package model

import "time"

const (
	TaskTriggerInterval = "interval"
	TaskTriggerDaily    = "daily"
	TaskTriggerWeekly   = "weekly"
	TaskTriggerMonthly  = "monthly"
)

// BackupTask 表示一个备份任务（备份计划）。
type BackupTask struct {
	ID              int64      `gorm:"primaryKey" json:"id"`
	Name            string     `gorm:"size:64;not null" json:"name"`
	Description     string     `gorm:"size:512;not null;default:''" json:"description"`
	Enabled         bool       `gorm:"not null" json:"enabled"`
	TriggerType     string     `gorm:"size:16;not null" json:"trigger_type"`
	IntervalMinutes int        `gorm:"not null;default:0" json:"interval_minutes"`
	StartAt         *time.Time `json:"start_at"`
	TimeOfDay       string     `gorm:"size:5;not null;default:''" json:"time_of_day"`
	Weekdays        string     `gorm:"size:64;not null;default:'[]'" json:"weekdays"`
	MonthDays       string     `gorm:"size:128;not null;default:'[]'" json:"month_days"`
	NextRunAt       *time.Time `json:"next_run_at"`
	LastRunAt       *time.Time `json:"last_run_at"`
	CreatedBy       int64      `gorm:"not null;default:0" json:"created_by"`
	UpdatedBy       int64      `gorm:"not null;default:0" json:"updated_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// BackupTaskArchive 表示备份任务与档案库的关联。
type BackupTaskArchive struct {
	TaskID    int64 `gorm:"primaryKey" json:"task_id"`
	ArchiveID int64 `gorm:"primaryKey" json:"archive_id"`
}

// BackupTaskStage 表示备份任务的版本保留阶段。
type BackupTaskStage struct {
	ID           int64 `gorm:"primaryKey" json:"id"`
	TaskID       int64 `gorm:"not null;index" json:"task_id"`
	Position     int   `gorm:"not null" json:"position"`
	DurationDays int   `gorm:"not null" json:"duration_days"`
	IntervalDays int   `gorm:"not null;default:0" json:"interval_days"`
}
