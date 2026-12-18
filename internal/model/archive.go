package model

import "time"

const (
	BackupStatusSuccess = "success"
	BackupStatusFailed  = "failed"
)

// Archive 表示一个档案库（文件备份功能实体）。
type Archive struct {
	ID               int64      `gorm:"primaryKey" json:"id"`
	Name             string     `gorm:"size:64;not null" json:"name"`
	Description      string     `gorm:"size:512;not null;default:''" json:"description"`
	DataDir          string     `gorm:"size:512;not null" json:"data_dir"`
	BackupDir        string     `gorm:"size:512;not null" json:"backup_dir"`
	LastVersion      int64      `gorm:"not null;default:0" json:"last_version"`
	LastBackupAt     *time.Time `json:"last_backup_at"`
	LastBackupStatus string     `gorm:"size:16;not null;default:''" json:"last_backup_status"`
	LastBackupError  string     `gorm:"size:1024;not null;default:''" json:"last_backup_error"`
	CreatedBy        int64      `gorm:"not null;default:0" json:"created_by"`
	UpdatedBy        int64      `gorm:"not null;default:0" json:"updated_by"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}
