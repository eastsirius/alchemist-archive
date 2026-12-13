package model

import "time"

// Session 表示本地账号的一次登录会话。
type Session struct {
	ID         int64     `gorm:"primaryKey" json:"id"`
	UserID     int64     `gorm:"not null;index" json:"user_id"`
	TokenHash  string    `gorm:"size:64;not null;uniqueIndex" json:"-"`
	ExpiresAt  time.Time `gorm:"not null;index" json:"expires_at"`
	LastSeenAt time.Time `gorm:"not null" json:"last_seen_at"`
	IP         string    `gorm:"size:64;not null;default:''" json:"ip"`
	UserAgent  string    `gorm:"size:255;not null;default:''" json:"user_agent"`
	CreatedAt  time.Time `gorm:"not null" json:"created_at"`
}
