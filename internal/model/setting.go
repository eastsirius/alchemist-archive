package model

import "time"

// AppSetting 是全局配置的键值记录。
type AppSetting struct {
	Key       string    `gorm:"primaryKey;size:64" json:"key"`
	Value     string    `gorm:"not null" json:"value"`
	UpdatedBy int64     `gorm:"not null;default:0" json:"updated_by"`
	UpdatedAt time.Time `gorm:"not null" json:"updated_at"`
}
