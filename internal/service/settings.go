package service

import (
	"context"
	"strconv"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
)

const (
	// DefaultAppName 是应用固定显示名称。
	DefaultAppName       = "炼金术师的档案室"
	SettingRetentionDays = "retention_days"
)

// Settings 是可修改的全局配置。
type Settings struct {
	RetentionDays int `json:"retention_days"`
}

// DefaultSettings 返回全局配置默认值。
func DefaultSettings() Settings {
	return Settings{
		RetentionDays: 365,
	}
}

// GetSettings 读取全局配置，未配置项使用默认值。
func (s *Service) GetSettings(ctx context.Context) (Settings, error) {
	rows, err := s.store.ListSettings(ctx)
	if err != nil {
		return Settings{}, err
	}
	out := DefaultSettings()
	if value, ok := rows[SettingRetentionDays]; ok {
		if days, err := strconv.Atoi(value); err == nil && days > 0 {
			out.RetentionDays = days
		}
	}
	return out, nil
}

// UpdateSettings 校验并保存全局配置。
func (s *Service) UpdateSettings(ctx context.Context, actorID int64, in Settings) (Settings, error) {
	if in.RetentionDays < 1 || in.RetentionDays > 3650 {
		return Settings{}, apperr.InvalidSetting
	}
	values := map[string]string{
		SettingRetentionDays: strconv.Itoa(in.RetentionDays),
	}
	if err := s.store.SetSettings(ctx, values, actorID); err != nil {
		return Settings{}, err
	}
	s.wakeRecordCleaner()
	return in, nil
}
