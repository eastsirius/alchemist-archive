package model

import "time"

const (
	AuthSourceFnOS  = "fnos"
	AuthSourceLocal = "local"
)

// User 表示飞牛用户或本地账号。
type User struct {
	ID              int64      `gorm:"primaryKey" json:"id"`
	AuthSource      string     `gorm:"size:16;not null" json:"auth_source"`
	ExternalUID     *string    `gorm:"column:external_uid;size:64" json:"-"`
	Username        string     `gorm:"size:64;not null" json:"username"`
	DisplayName     string     `gorm:"size:128;not null;default:''" json:"display_name"`
	PasswordHash    string     `gorm:"size:255" json:"-"`
	IsPlatformAdmin bool       `gorm:"not null;default:false" json:"is_platform_admin"`
	IsDisabled      bool       `gorm:"not null;default:false" json:"is_disabled"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	LastLoginAt     *time.Time `json:"last_login_at"`
}
